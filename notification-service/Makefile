.PHONY: run run-worker build build-worker test vet tidy

run:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

build:
	go build -o bin/notification-service ./cmd/api

build-worker:
	go build -o bin/notification-worker ./cmd/worker

test:
	go test -race -v ./...

vet:
	go vet ./...

tidy:
	go mod tidy
