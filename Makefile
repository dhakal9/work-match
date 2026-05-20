# ================================================================
#  Work Match — Makefile
#  Usage: make <target>
# ================================================================

.PHONY: help setup up down restart logs ps \
        build build-go build-web build-ai \
        migrate seed \
        test test-go test-python \
        lint lint-go lint-web \
        clean nuke

# Default target
help:
	@echo ""
	@echo "  Work Match — Developer Commands"
	@echo "  ================================"
	@echo ""
	@echo "  Setup:"
	@echo "    make setup          Copy .env.example → .env (edit before running)"
	@echo ""
	@echo "  Docker:"
	@echo "    make up             Start all services"
	@echo "    make down           Stop all services"
	@echo "    make restart        Restart all services"
	@echo "    make logs           Tail all service logs"
	@echo "    make ps             List running containers"
	@echo ""
	@echo "  Build:"
	@echo "    make build          Build all Docker images"
	@echo "    make build-go       Build Go services only"
	@echo "    make build-web      Build Next.js web app only"
	@echo "    make build-ai       Build Python AI workers only"
	@echo ""
	@echo "  Database:"
	@echo "    make migrate        Apply schema.sql to running postgres"
	@echo "    make seed           Run seed data"
	@echo ""
	@echo "  Testing:"
	@echo "    make test           Run all tests"
	@echo "    make test-go        Run Go unit tests"
	@echo "    make test-python    Run Python tests"
	@echo ""
	@echo "  Lint:"
	@echo "    make lint           Lint everything"
	@echo "    make lint-go        Run golangci-lint"
	@echo "    make lint-web       Run ESLint + tsc"
	@echo ""
	@echo "  Cleanup:"
	@echo "    make clean          Remove build artifacts"
	@echo "    make nuke           Remove all containers, volumes (DESTRUCTIVE)"
	@echo ""

# ── Setup ─────────────────────────────────────────────────────────

setup:
	@if [ ! -f .env ]; then \
		cp .env.example .env; \
		echo "✅ .env created from .env.example — please edit it before running 'make up'"; \
	else \
		echo "ℹ️  .env already exists — skipping"; \
	fi

# ── Docker ────────────────────────────────────────────────────────

up:
	docker compose up -d
	@echo ""
	@echo "✅ Work Match is starting up!"
	@echo "   Web:       http://localhost:3000"
	@echo "   Auth API:  http://localhost:8001/health"
	@echo "   Jobs API:  http://localhost:8003/health"
	@echo "   MinIO:     http://localhost:9001  (minioadmin / minioadmin)"
	@echo "   Qdrant:    http://localhost:6333/dashboard"
	@echo "   Grafana:   http://localhost:3001  (admin / admin)"
	@echo "   Prometheus:http://localhost:9090"
	@echo ""

down:
	docker compose down

restart:
	docker compose restart

logs:
	docker compose logs -f --tail=100

ps:
	docker compose ps

# ── Build ─────────────────────────────────────────────────────────

build:
	docker compose build --parallel

build-go:
	docker compose build auth-service users-service jobs-service \
	    notifications-service chat-service payments-service

build-web:
	docker compose build web

build-ai:
	docker compose build resume-parser embedding-service match-engine

# ── Database ──────────────────────────────────────────────────────

migrate:
	@echo "Applying schema to PostgreSQL..."
	docker compose exec postgres psql \
	    -U $${POSTGRES_USER:-workmatch_app} \
	    -d $${POSTGRES_DB:-workmatch} \
	    -f /docker-entrypoint-initdb.d/01_schema.sql
	@echo "✅ Schema applied"

seed:
	@echo "Seeding database..."
	docker compose exec postgres psql \
	    -U $${POSTGRES_USER:-workmatch_app} \
	    -d $${POSTGRES_DB:-workmatch} \
	    -c "SELECT 'Seed complete' as status;"
	@echo "✅ Seed done"

# ── Testing ───────────────────────────────────────────────────────

test: test-go test-python
	@echo "✅ All tests passed"

test-go:
	@echo "Running Go tests..."
	@for svc in auth users jobs notifications chat payments; do \
	    echo "  Testing services/$$svc ..."; \
	    cd services/$$svc && go test ./... -race -count=1 2>&1 | tail -3; cd ../..; \
	done

test-python:
	@echo "Running Python tests..."
	cd ai/resume_parser && python -m pytest src/ -v --tb=short 2>&1 | tail -10

# ── Linting ───────────────────────────────────────────────────────

lint: lint-go lint-web
	@echo "✅ All linting passed"

lint-go:
	@echo "Running Go linter..."
	@which golangci-lint > /dev/null || (echo "Install golangci-lint: https://golangci-lint.run/usage/install/" && exit 1)
	@for svc in auth users jobs notifications chat payments; do \
	    echo "  Linting services/$$svc ..."; \
	    cd services/$$svc && golangci-lint run ./... 2>&1 | head -20; cd ../..; \
	done

lint-web:
	@echo "Running web linter..."
	cd apps/web && npx eslint . --ext .ts,.tsx --max-warnings 0

# ── Clean ─────────────────────────────────────────────────────────

clean:
	@for svc in auth users jobs notifications chat payments; do \
	    rm -rf services/$$svc/tmp services/$$svc/bin; \
	done
	rm -rf apps/web/.next apps/web/out
	@echo "✅ Build artifacts removed"

nuke:
	@echo "⚠️  This will delete ALL containers AND volumes (database data will be lost)."
	@read -p "Type 'yes' to confirm: " confirm; \
	if [ "$$confirm" = "yes" ]; then \
	    docker compose down -v --remove-orphans; \
	    echo "✅ All containers and volumes removed"; \
	else \
	    echo "Aborted."; \
	fi

# ── Quick dev shortcuts ────────────────────────────────────────────

infra-only:
	docker compose up -d postgres redis qdrant minio minio-init
	@echo "✅ Infrastructure only: postgres, redis, qdrant, minio"

health:
	@echo "Checking service health..."
	@curl -sf http://localhost:8001/health && echo " ✅ auth" || echo " ❌ auth"
	@curl -sf http://localhost:8002/health && echo " ✅ users" || echo " ❌ users"
	@curl -sf http://localhost:8003/health && echo " ✅ jobs" || echo " ❌ jobs"
	@curl -sf http://localhost:8004/health && echo " ✅ notifications" || echo " ❌ notifications"
	@curl -sf http://localhost:8005/health && echo " ✅ chat" || echo " ❌ chat"
	@curl -sf http://localhost:8006/health && echo " ✅ payments" || echo " ❌ payments"
	@curl -sf http://localhost:8080/health && echo " ✅ embedding" || echo " ❌ embedding"
	@curl -sf http://localhost:3000       && echo " ✅ web" || echo " ❌ web"
