# Runbook: Worker Outage

## Symptom

Events are accepted by the API, but dashboard aggregates stop updating. In Grafana, queue depth rises while worker processing rate is flat or missing.

## Confirm

Check service status:

```bash
make ps
```

Check worker logs:

```bash
docker compose logs --tail=100 worker
```

Check API health:

```bash
curl -fsS http://localhost:8000/healthz
```

Check worker health:

```bash
curl -fsS http://localhost:9100/healthz
```

## Immediate Recovery

Restart the worker:

```bash
make recover
```

Then watch logs and metrics:

```bash
docker compose logs -f worker
```

Expected result: `worker_events_processed_total` starts increasing and `perf_event_queue_depth` trends down.

## Demo Failure

Induce the failure:

```bash
make fail
make seed
make seed
```

Recover:

```bash
make recover
```

## Escalation

If the worker restarts but cannot process events, inspect Redis connectivity and payload errors in worker logs. If payload errors dominate, the API contract changed and the worker parser needs to be updated. If Redis is unavailable, recover Redis first because both the queue and aggregate store depend on it.

## Follow-Up

After recovery, record the incident cause, queue depth peak, time to drain, and whether any events were dropped. In production, this is the point where I would add alerting on queue depth and worker processing rate.

