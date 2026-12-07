# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS builder

WORKDIR /src
RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api-gateway ./api-gateway/cmd/api-gateway \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/request-service ./request-service/cmd/request-service \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/integration-service ./integration-service/cmd/integration-service \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/notification-service ./notification-service/cmd/notification-service \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./migrate/cmd/migrate

FROM alpine:3.22 AS runtime
RUN apk add --no-cache ca-certificates tzdata wget \
 && addgroup -S app && adduser -S -G app app
WORKDIR /app
USER app

FROM runtime AS api-gateway
COPY --from=builder /out/api-gateway /app/service
ENTRYPOINT ["/app/service"]

FROM runtime AS request-service
COPY --from=builder /out/request-service /app/service
ENTRYPOINT ["/app/service"]

FROM runtime AS integration-service
COPY --from=builder /out/integration-service /app/service
ENTRYPOINT ["/app/service"]

FROM runtime AS notification-service
COPY --from=builder /out/notification-service /app/service
ENTRYPOINT ["/app/service"]

FROM runtime AS migrate
COPY --from=builder /out/migrate /app/service
ENTRYPOINT ["/app/service"]
