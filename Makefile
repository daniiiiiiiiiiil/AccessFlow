SHELL := /bin/bash
SERVICES := api-gateway request-service integration-service notification-service
.PHONY: help fmt vet test build frontend encoding compose-up compose-down compose-config flows logs

help:
	@echo "make fmt           - gofmt every independent service"
	@echo "make vet           - go vet every service"
	@echo "make test          - go test every service"
	@echo "make build         - build every service"
	@echo "make frontend      - npm ci && npm run build"
	@echo "make encoding      - detect mojibake in flows and UI text"
	@echo "make compose-up    - docker compose up -d"
	@echo "make compose-down  - docker compose down"
	@echo "make compose-config- validate docker-compose.yml"
	@echo "make flows         - create/update Activepieces flows"
	@echo "make logs          - follow core logs"

fmt:
	@set -e; for s in $(SERVICES); do (cd backend/$$s && gofmt -w .); done

vet:
	$(MAKE) -C backend vet-all

test:
	$(MAKE) -C backend test-all

build:
	$(MAKE) -C backend build-all

frontend:
	cd frontend && npm ci --no-audit --no-fund && npm run build

encoding:
	node scripts/check-mojibake.mjs

compose-up:
	docker compose up -d

compose-down:
	docker compose down

compose-config:
	docker compose config --quiet

flows:
	node activepieces/scripts/setup-flows.mjs

logs:
	docker compose logs -f api-gateway request-service integration-service ap-app
