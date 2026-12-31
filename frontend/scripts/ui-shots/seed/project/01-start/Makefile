.PHONY: build test

build:
	go build -o bin/agentlog .

test:
	go vet ./...
	go test ./...
