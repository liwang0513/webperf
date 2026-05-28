COMPOSE := $(shell docker compose version >/dev/null 2>&1 && echo docker compose || echo docker-compose)
COMPOSE_FILES := -f docker-compose.yml $(patsubst %,-f %,$(wildcard services/*/compose.yml))
COMPOSE_CMD := $(COMPOSE) $(COMPOSE_FILES)

.PHONY: up down build logs ps seed smoke fail recover restart-api restart-worker

up:
	$(COMPOSE_CMD) up --build -d

down:
	$(COMPOSE_CMD) down --remove-orphans

build:
	$(COMPOSE_CMD) build

logs:
	$(COMPOSE_CMD) logs -f --tail=100

ps:
	$(COMPOSE_CMD) ps

seed:
	./scripts/seed.sh

smoke:
	curl -fsS http://localhost:8000/healthz
	curl -fsS http://localhost:8080/ >/dev/null
	curl -fsS http://localhost:9100/healthz

fail:
	$(COMPOSE_CMD) stop worker

recover:
	$(COMPOSE_CMD) up -d worker

restart-api:
	$(COMPOSE_CMD) restart api

restart-worker:
	$(COMPOSE_CMD) restart worker
