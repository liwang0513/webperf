import json
import os
from datetime import datetime, timezone
from typing import Any

import redis
from fastapi import FastAPI, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import Response
from pydantic import BaseModel, Field
from prometheus_client import CONTENT_TYPE_LATEST, Counter, Gauge, Histogram, generate_latest


REDIS_URL = os.getenv("REDIS_URL", "redis://localhost:6379/0")
QUEUE_NAME = os.getenv("QUEUE_NAME", "perf_events")

redis_client = redis.Redis.from_url(REDIS_URL, decode_responses=True)

events_ingested = Counter("api_events_ingested_total", "Events accepted by the ingestion endpoint")
events_rejected = Counter("api_events_rejected_total", "Events rejected by validation or Redis errors")
request_latency = Histogram("api_request_duration_seconds", "API request latency", ["route"])
queue_depth = Gauge("perf_event_queue_depth", "Number of events waiting for the worker")

app = FastAPI(title="WebPerf API", version="0.1.0")

origins = [origin.strip() for origin in os.getenv("CORS_ORIGINS", "*").split(",")]
app.add_middleware(
    CORSMiddleware,
    allow_origins=origins,
    allow_credentials=False,
    allow_methods=["*"],
    allow_headers=["*"],
)


class PerfEvent(BaseModel):
    site_id: str = Field(min_length=1, max_length=64)
    page_url: str = Field(min_length=1, max_length=2048)
    lcp_ms: float = Field(ge=0)
    timestamp: datetime
    session_id: str = Field(min_length=1, max_length=128)


DEFAULT_CONFIGS: dict[str, dict[str, Any]] = {
    "acme": {
        "site_id": "acme",
        "sampling_rate": 1.0,
        "active_experiments": [
            {"id": "checkout-copy", "name": "Checkout copy", "variants": ["control", "short-copy"]},
            {"id": "hero-image", "name": "Hero image", "variants": ["control", "product-photo"]},
        ],
    },
    "demo": {
        "site_id": "demo",
        "sampling_rate": 0.5,
        "active_experiments": [
            {"id": "pricing-layout", "name": "Pricing layout", "variants": ["cards", "table"]},
        ],
    },
}


@app.get("/healthz")
def healthz() -> dict[str, str]:
    redis_client.ping()
    return {"status": "ok"}


@app.post("/events", status_code=202)
def ingest_event(event: PerfEvent) -> dict[str, str]:
    with request_latency.labels("/events").time():
        try:
            redis_client.lpush(QUEUE_NAME, event.model_dump_json())
            events_ingested.inc()
            queue_depth.set(redis_client.llen(QUEUE_NAME))
        except redis.RedisError as exc:
            events_rejected.inc()
            raise HTTPException(status_code=503, detail="queue unavailable") from exc
    return {"status": "queued"}


@app.get("/config/{site_id}")
def site_config(site_id: str) -> dict[str, Any]:
    with request_latency.labels("/config/{site_id}").time():
        return DEFAULT_CONFIGS.get(
            site_id,
            {"site_id": site_id, "sampling_rate": 1.0, "active_experiments": []},
        )


@app.get("/dashboard/{site_id}")
def dashboard(site_id: str) -> dict[str, Any]:
    with request_latency.labels("/dashboard/{site_id}").time():
        pages = []
        for page_url, score in redis_client.zrevrange(f"pages:{site_id}", 0, 9, withscores=True):
            raw = redis_client.hgetall(f"agg:{site_id}:{page_url}")
            if raw:
                pages.append(
                    {
                        "page_url": page_url,
                        "event_count": int(float(raw.get("event_count", score))),
                        "p95_lcp_ms": float(raw.get("p95_lcp_ms", 0)),
                        "last_seen": raw.get("last_seen"),
                    }
                )

        trend = []
        for item in redis_client.lrange(f"trend:{site_id}", 0, 49):
            try:
                trend.append(json.loads(item))
            except json.JSONDecodeError:
                continue
        trend.reverse()

        queue_depth.set(redis_client.llen(QUEUE_NAME))
        return {
            "site_id": site_id,
            "queue_depth": redis_client.llen(QUEUE_NAME),
            "top_pages": pages,
            "trend": trend,
            "config": DEFAULT_CONFIGS.get(site_id, {"site_id": site_id, "sampling_rate": 1.0, "active_experiments": []}),
        }


@app.get("/metrics")
def metrics() -> Response:
    try:
        queue_depth.set(redis_client.llen(QUEUE_NAME))
    except redis.RedisError:
        queue_depth.set(-1)
    return Response(generate_latest(), media_type=CONTENT_TYPE_LATEST)


@app.post("/demo/events")
def demo_event(site_id: str = "acme", page_url: str = "/pricing", lcp_ms: float = 1800) -> dict[str, str]:
    event = PerfEvent(
        site_id=site_id,
        page_url=page_url,
        lcp_ms=lcp_ms,
        timestamp=datetime.now(timezone.utc),
        session_id=f"demo-{datetime.now(timezone.utc).timestamp()}",
    )
    return ingest_event(event)

