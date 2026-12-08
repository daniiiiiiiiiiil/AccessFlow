APP := notification-service
.PHONY: tidy test vet build run docker-build

tidy:
	go mod tidy
test:
	go test ./... -count=1
vet:
	go vet ./...
build:
	go build ./...
run:
	go run ./cmd/$(APP)
docker-build:
	docker build -t accessflow/$(APP):local .