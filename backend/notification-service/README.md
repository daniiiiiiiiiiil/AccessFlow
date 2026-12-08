# notification-service

Independent Go microservice of the AccessFlow system. This module has its own go.mod, dependencies, Dockerfile, migrations (if applicable), tests and runtime configuration.

## Build and test

`ash
go mod download
go test ./... -count=1
go vet ./...
go build ./...
`

Or:

`ash
make test
make build
make docker-build
`

## Run locally

Copy .env.example to .env, set the secrets, then:

`ash
go run ./cmd/notification-service
`

## Docker

`ash
docker build -t accessflow/notification-service:local .
`

The container runs as a non-root user. It is built from this directory only; it does not depend on source code of other services.

## Boundaries

- This service does not import internal packages of another service.
- Shared wire contracts are represented by the local generated protobuf package where needed.
- Database migrations are embedded in this module and applied at startup (advisory lock prevents concurrent migration races).