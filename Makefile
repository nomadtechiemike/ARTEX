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

.PHONY: dev-up dev-build dev-restart dev-down dev-logs dev-ps dev-psql dev-status dev-nuke help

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

dev-status: ## Show EVERY artex container (incl. strays) + any live worker LLM processes
	@echo "== all artex-* containers (running + stopped) =="
	@docker ps -a --filter 'name=artex' \
		--format 'table {{.Names}}\t{{.Status}}\t{{.Image}}' || true
	@echo
	@echo "== live worker/planner LLM processes (should be none when idle) =="
	@p=$$(pgrep -af 'claude-agent-sdk-linux-x64/claude|claude-bridge/dist/main' | grep -v 'sh -c'); \
		if [ -n "$$p" ]; then echo "$$p" | sed 's/--allowedTools.*//'; else echo "  none"; fi

dev-nuke: ## Full teardown: dev-down + remove ALL stray artex containers, then verify
	-$(DEV) down
	-@docker rm -f $$(docker ps -aq --filter 'name=artex-worker' \
		--filter 'name=artex-egress' --filter 'name=artex-vpn' \
		--filter 'name=artex-testpg') 2>/dev/null
	-@docker network rm capture-net 2>/dev/null
	@echo "== remaining artex containers (want: none) =="
	@docker ps --filter 'name=artex' --format '{{.Names}} {{.Status}}' \
		| grep . || echo "  clean — nothing ARTEX running"
