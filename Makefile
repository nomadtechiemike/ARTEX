# ARTEX / KORTEX dev convenience targets.
#
# The isolated local dev stack MUST run under a dedicated Compose project name
# and the dev env file, or it collides with other instances and fails Postgres
# auth (the default `.env` password differs from `.env.dev`, and the Postgres
# volume is initialised from `.env.dev`). These targets bake that invocation in
# so it is never retyped by hand. See the header of docker-compose.dev.yml.

# Single source of truth for the dev invocation.
DEV := docker compose -p artex-dev --env-file .env.dev \
	-f docker-compose.yml -f docker-compose.dev.yml

.PHONY: dev-up dev-build dev-restart dev-down dev-logs dev-ps dev-psql help

help: ## List dev targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN{FS=":.*?## "}{printf "  %-12s %s\n", $$1, $$2}'

dev-up: ## Start the dev stack (panel on 127.0.0.1:18787)
	$(DEV) up -d

dev-build: ## Rebuild the artex image from this checkout
	$(DEV) build artex

dev-restart: ## Rebuild artex and recreate just the panel (picks up Go changes + re-runs seeds)
	$(DEV) build artex
	$(DEV) up -d artex

dev-down: ## Stop and remove the dev stack (named Postgres volume is kept)
	$(DEV) down

dev-logs: ## Follow the panel log
	$(DEV) logs -f artex

dev-ps: ## Show dev stack containers
	$(DEV) ps

dev-psql: ## Open a psql shell on the dev database
	docker exec -it artex-dev-postgres-1 psql -U artex -d artex
