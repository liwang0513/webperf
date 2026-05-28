# Engineering User Guide

## Day-to-Day Commands

Start the platform:

```bash
make up
```

Check what is running:

```bash
make ps
```

Follow logs:

```bash
make logs
```

Seed demo events:

```bash
make seed
```

Run health checks:

```bash
make smoke
```

Stop everything:

```bash
make down
```

## Useful URLs

- Frontend dashboard: http://localhost:8080
- API docs: http://localhost:8000/docs
- Prometheus: http://localhost:9090
- Grafana: http://localhost:3000 (`admin` / `admin`)

## Deploying a Code Change Locally

Edit the service code, then rebuild and restart:

```bash
make up
```

For a fast restart without a rebuild:

```bash
make restart-api
make restart-worker
```

## Adding a Fourth Service

1. Create `services/<name>/`.
2. Add a Dockerfile that starts the service and writes logs to stdout.
3. Expose `GET /healthz` if the service speaks HTTP.
4. Expose Prometheus metrics at `/metrics` if the service owns runtime behavior.
5. Add `services/<name>/compose.yml` with the service stanza. `make up` automatically includes `services/*/compose.yml`.
6. Add `platform/prometheus/targets/<name>.yml` if the service exposes metrics.
7. Document its inputs, outputs, and state in `docs/design.md`.

The platform abstraction is the container contract: image, environment, health check, logs, and metrics. A new service should fit that contract without changing API, worker, frontend, Redis, Prometheus, Grafana, the Makefile, or the base Compose file.

## Operational Expectations

Services should fail loudly, restart cleanly, and expose enough metrics to answer: is it up, is it doing work, and is work backing up? Keep configuration in environment variables. Keep service-specific docs near the service and platform-level docs under `docs/`.
