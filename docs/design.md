# Design

## Goal

This platform is the minimum I would hand to a five-person company that needs to stop SSHing into production but is not ready for Kubernetes. It gives the team one local deploy workflow, health checks, metrics, dashboards, repeatable service packaging, and a clear path for adding services without inventing a platform team too early.

## Service Shapes

The API is a FastAPI service. It accepts `POST /events` from the browser SDK with `site_id`, `page_url`, `lcp_ms`, `timestamp`, and `session_id`, then writes the event to a Redis-backed queue. It also serves `GET /config/{site_id}` for SDK configuration and `GET /dashboard/{site_id}` for dashboard data. Its durable-ish state lives in Redis for this assignment; static site config lives in process memory because the config surface is intentionally tiny.

The worker is a Go service. It blocks on the Redis event queue, validates JSON events, keeps a small rolling in-memory sample window per `(site_id, page_url)`, computes event count, p95 LCP, and last-seen timestamp, then writes aggregate views back to Redis. It exposes Prometheus metrics and a health endpoint on port 9100.

The frontend is static HTML, CSS, and JavaScript served by Nginx. It calls the API through an Nginx `/api` proxy and renders top pages, recent p95 samples, queue depth, sampling rate, and active experiments. It has no local state beyond browser memory.

## Platform Shape

Docker Compose is the deploy substrate. Every service is packaged as an image, has a health check, emits logs to stdout, and exposes health/metrics surfaces where appropriate. Redis provides the queue and aggregate store. Prometheus scrapes API and worker metrics from file-discovered target definitions. Grafana is provisioned with a default dashboard.

The intended local deployment command is:

```bash
make up
```

## Stack Choices

Docker Compose was chosen over Kubernetes because the company has three services and one VPS today. Compose is easy to understand, runs on a laptop, and maps cleanly to a near-term single-host production setup. I would move to Kubernetes after the team has multiple hosts, autoscaling needs, or enough services that scheduling and service discovery become recurring work.

Redis lists were chosen over Kafka/NATS/SQS because the event flow needs a simple buffer, not a full streaming platform. Redis is operationally small, easy to run locally, and good enough for a first platform. I would switch to a managed queue or log once replay, consumer groups, multi-tenant retention, or strict delivery semantics matter.

Redis was also used for aggregates instead of Postgres or SQLite to keep the local platform small. For production analytics, I would prefer Postgres, ClickHouse, or another OLAP-friendly store depending on data volume and query shape. Redis is acceptable here because the assignment asks for rolling aggregates, not historical reporting.

Prometheus and Grafana were chosen over a hosted observability vendor because the assignment must run on a laptop. In a real startup, I would strongly consider a hosted product to reduce operational load, but I would keep the same basic contract: metrics, health checks, logs, and dashboarded failure modes.

Nginx plus static files was chosen over a full SPA toolchain because the dashboard is a substrate for the platform demonstration. A framework would be warranted when routing, shared state, testing, or a larger UI team appears.

## Least Confident Decision

The least confident decision is using Redis as both queue and aggregate store. It keeps the platform compact and demonstrable, but it blends two concerns and could hide future data-model pressure. The trigger to split it would be a requirement for historical analytics, replay, stronger delivery semantics, or customer-facing data correctness guarantees.

## Deliberately Not Built

I did not build authentication, TLS, a CI/CD pipeline, database migrations, log aggregation, alert routing, secret management, canary deploys, autoscaling, or multi-environment promotion. Those are real platform concerns, but they would be premature for the stated week-one/week-two objective.

The triggers are straightforward: add auth/TLS before real customers use it; add CI/CD when more than one engineer deploys; add migrations when state leaves Redis; add centralized logs and alerts when the on-call rotation starts; add secrets management before production credentials exist; add canaries/rollbacks when deploy frequency and blast radius justify them.

## Failure Mode Demonstrated

The demo failure is a worker outage. Stop the worker with `make fail`, keep sending events with `make seed`, observe queue depth rise, then restart with `make recover` and watch the worker drain the queue.
