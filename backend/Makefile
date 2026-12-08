SERVICES := api-gateway request-service integration-service notification-service

.PHONY: help test-all build-all tidy-all vet-all docker-build-all

help:
	@echo "Independent Go services: $(SERVICES)"
	@echo "make test-all      - run tests for every service"
	@echo "make build-all     - build every service"
	@echo "make tidy-all      - go mod tidy for every service"
	@echo "make vet-all       - go vet for every service"
	@echo "make docker-build-all - build every service image"

test-all:
	@set -e; for s in $(SERVICES); do echo "== $$s =="; (cd $$s && go test ./... -count=1); done

build-all:
	@set -e; for s in $(SERVICES); do echo "== $$s =="; (cd $$s && go build ./...); done

tidy-all:
	@set -e; for s in $(SERVICES); do echo "== $$s =="; (cd $$s && go mod tidy); done

vet-all:
	@set -e; for s in $(SERVICES); do echo "== $$s =="; (cd $$s && go vet ./...); done

docker-build-all:
	@set -e; for s in $(SERVICES); do echo "== $$s =="; docker build -t accessflow/$$s:local ./$$s; done
