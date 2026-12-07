SHELL := /bin/bash
.PHONY: help fmt vet test build frontend compose-up compose-down compose-config flows logs

help:
	@echo "make fmt          - gofmt backend"
	@echo "make vet          - go vet backend"
	@echo "make test         - go test backend"
	@echo "make build        - build all Go services"
	@echo "make frontend     - npm ci && npm run build"
	@echo "make compose-up   - docker compose up -d"
	@echo "make compose-down - docker compose down"
	@echo "make compose-config - validate docker-compose.yml"
	@echo "make flows        - create/update Activepieces flows"
	@echo "make logs         - follow core logs"

fmt:
	cd backend && gofmt -w .

vet:
	cd backend && go vet ./...

test:
	cd backend && go test ./... -count=1

build:
	cd backend && go build ./...

frontend:
	cd frontend && npm ci --no-audit --no-fund && npm run build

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
