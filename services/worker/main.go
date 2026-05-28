package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Event struct {
	SiteID    string  `json:"site_id"`
	PageURL   string  `json:"page_url"`
	LCPMS     float64 `json:"lcp_ms"`
	Timestamp string  `json:"timestamp"`
	SessionID string  `json:"session_id"`
}

type PageState struct {
	Values    []float64
	Count     int
	P95       float64
	LastSeen  string
	UpdatedAt time.Time
}

type Metrics struct {
	mu        sync.Mutex
	processed int
	errors    int
	lastEvent int64
}

func (m *Metrics) incProcessed() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.processed++
	m.lastEvent = time.Now().Unix()
}

func (m *Metrics) incErrors() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.errors++
}

func (m *Metrics) render() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fmt.Sprintf(`# HELP worker_events_processed_total Events successfully processed by the worker.
# TYPE worker_events_processed_total counter
worker_events_processed_total %d
# HELP worker_errors_total Worker processing errors.
# TYPE worker_errors_total counter
worker_errors_total %d
# HELP worker_last_event_timestamp_seconds Unix timestamp for the last processed event.
# TYPE worker_last_event_timestamp_seconds gauge
worker_last_event_timestamp_seconds %d
`, m.processed, m.errors, m.lastEvent)
}

type RedisClient struct {
	addr string
	conn net.Conn
	r    *bufio.Reader
}

func NewRedisClient(addr string) (*RedisClient, error) {
	c := &RedisClient{addr: addr}
	return c, c.connect()
}

func (c *RedisClient) connect() error {
	conn, err := net.DialTimeout("tcp", c.addr, 5*time.Second)
	if err != nil {
		return err
	}
	c.conn = conn
	c.r = bufio.NewReader(conn)
	return nil
}

func (c *RedisClient) reconnect() error {
	if c.conn != nil {
		_ = c.conn.Close()
	}
	time.Sleep(time.Second)
	return c.connect()
}

func (c *RedisClient) Do(args ...string) (any, error) {
	if c.conn == nil {
		if err := c.connect(); err != nil {
			return nil, err
		}
	}
	if _, err := c.conn.Write([]byte(encodeRESP(args))); err != nil {
		if reconnectErr := c.reconnect(); reconnectErr != nil {
			return nil, reconnectErr
		}
		if _, err = c.conn.Write([]byte(encodeRESP(args))); err != nil {
			return nil, err
		}
	}
	return c.read()
}

func encodeRESP(args []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	return b.String()
}

func (c *RedisClient) read() (any, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if len(line) == 0 {
		return nil, fmt.Errorf("empty redis response")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, fmt.Errorf("redis error: %s", line[1:])
	case ':':
		return strconv.Atoi(line[1:])
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "", nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(c.r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return nil, nil
		}
		items := make([]any, 0, n)
		for i := 0; i < n; i++ {
			item, err := c.read()
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	default:
		return nil, fmt.Errorf("unknown redis response: %s", line)
	}
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	copied := append([]float64(nil), values...)
	sort.Float64s(copied)
	idx := int(math.Ceil((p/100)*float64(len(copied)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(copied) {
		idx = len(copied) - 1
	}
	return copied[idx]
}

func main() {
	redisAddr := env("REDIS_ADDR", "localhost:6379")
	queueName := env("QUEUE_NAME", "perf_events")
	metricsAddr := env("METRICS_ADDR", ":9100")

	metrics := &Metrics{}
	state := map[string]*PageState{}

	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	http.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write([]byte(metrics.render()))
	})
	go func() {
		log.Printf("metrics listening on %s", metricsAddr)
		log.Fatal(http.ListenAndServe(metricsAddr, nil))
	}()

	redisClient, err := NewRedisClient(redisAddr)
	if err != nil {
		log.Fatalf("connect redis: %v", err)
	}
	log.Printf("worker consuming queue %q from %s", queueName, redisAddr)

	for {
		reply, err := redisClient.Do("BRPOP", queueName, "5")
		if err != nil {
			metrics.incErrors()
			log.Printf("queue read failed: %v", err)
			_ = redisClient.reconnect()
			continue
		}
		items, ok := reply.([]any)
		if !ok || len(items) != 2 {
			continue
		}
		payload, ok := items[1].(string)
		if !ok {
			metrics.incErrors()
			continue
		}

		var event Event
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			metrics.incErrors()
			log.Printf("bad event payload: %v", err)
			continue
		}

		key := event.SiteID + "\x00" + event.PageURL
		page := state[key]
		if page == nil {
			page = &PageState{}
			state[key] = page
		}
		page.Values = append(page.Values, event.LCPMS)
		if len(page.Values) > 200 {
			page.Values = page.Values[len(page.Values)-200:]
		}
		page.Count++
		page.P95 = percentile(page.Values, 95)
		page.LastSeen = event.Timestamp
		page.UpdatedAt = time.Now()

		if err := persist(redisClient, event, page); err != nil {
			metrics.incErrors()
			log.Printf("persist aggregate failed: %v", err)
			continue
		}
		metrics.incProcessed()
	}
}

func persist(client *RedisClient, event Event, page *PageState) error {
	aggKey := fmt.Sprintf("agg:%s:%s", event.SiteID, event.PageURL)
	if _, err := client.Do(
		"HSET", aggKey,
		"event_count", strconv.Itoa(page.Count),
		"p95_lcp_ms", fmt.Sprintf("%.0f", page.P95),
		"last_seen", page.LastSeen,
		"page_url", event.PageURL,
	); err != nil {
		return err
	}
	if _, err := client.Do("ZADD", "pages:"+event.SiteID, strconv.Itoa(page.Count), event.PageURL); err != nil {
		return err
	}
	trendPayload, _ := json.Marshal(map[string]any{
		"timestamp":  event.Timestamp,
		"page_url":   event.PageURL,
		"p95_lcp_ms": page.P95,
	})
	if _, err := client.Do("LPUSH", "trend:"+event.SiteID, string(trendPayload)); err != nil {
		return err
	}
	_, err := client.Do("LTRIM", "trend:"+event.SiteID, "0", "49")
	return err
}

func env(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
