# ============================================================================
# VoteNet 2026 — Makefile
# ============================================================================

.PHONY: dev build test benchmark clean logs seed help

# Default target
help: ## Show this help message
	@echo "VoteNet 2026 — Available Commands:"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'

dev: ## Start all services in development mode
	docker compose up --build

build: ## Build all Docker images without starting
	docker compose build

test: ## Run Go unit tests (Merkle tree + all packages)
	cd backend && go test ./... -v -count=1 -race

benchmark: ## Run k6 stress test suite
	chmod +x benchmarks/run-benchmarks.sh
	./benchmarks/run-benchmarks.sh

seed: ## Seed the database with test voters (run after dev is up)
	@echo "Registering 100 test voters for the default election..."
	curl -s -X POST http://localhost:8080/api/v1/elections/a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11/register-voters \
		-H "Content-Type: application/json" \
		-d '{"count": 100}' | head -c 200
	@echo ""
	@echo "Done! First few voter tokens are shown above."

logs: ## Follow logs from all services
	docker compose logs -f

clean: ## Stop and remove all containers, volumes, and images
	docker compose down -v --rmi local
	@echo "Cleaned up all containers and volumes."

down: ## Stop all services
	docker compose down

status: ## Show status of all services
	docker compose ps
