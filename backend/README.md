# AccessFlow Go backend

Backend is a set of **four independent Go modules**. There is no shared `go.mod`, no shared `go.sum`, no shared Dockerfile and no root `cmd`/`internal`/`pkg` directory.

```text
backend/
├── api-gateway/          # REST edge, JWT, RBAC, rate limit, gRPC clients
├── request-service/      # read model, requests, dashboard, outbox, Kafka consumer
├── integration-service/  # ERPNext adapter, webhooks, directory sync, decision fallback
├── notification-service/ # status receipts and integration failure alerts
├── Makefile              # orchestration only
└── README.md             # this file
```

Each service owns:

- `go.mod` / `go.sum`;
- `Dockerfile` (multi-stage, non-root runtime);
- `Makefile`;
- `config/`;
- `internal/core/` and `internal/features/`;
- `pkg/` only where that service needs it;
- `migrations/` when it uses PostgreSQL;
- `tests/` and unit tests;
- `README.md`, `.env.example`, `.dockerignore`.

## Independent commands

```bash
cd backend/api-gateway
go mod download
go test ./... -count=1
go vet ./...
go build ./...
docker build -t accessflow/api-gateway:local .
```

The same commands work for `request-service`, `integration-service`, `notification-service`.

## Orchestration

```bash
cd backend
make test-all
make build-all
make vet-all
make docker-build-all
```

## Dependency boundaries

- No service imports the `internal` packages of another service.
- `api-gateway` and `request-service`/`integration-service` each keep their own generated protobuf contract under `gen/access/v1`.
- `request-service`, `integration-service` and `notification-service` each embed the SQL migration runner and schema they need.
- The three DB services use **separate logical PostgreSQL databases**: `accessflow_request`, `accessflow_integration`, `accessflow_notification`. Each owns its URL, migrations and repository; there is no cross-database JOIN.
- Docker Compose builds each service from its own build context.

See the root [README.md](../README.md), [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) and [docs/FINAL_AUDIT.md](../docs/FINAL_AUDIT.md).
