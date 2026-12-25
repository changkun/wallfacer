.PHONY: build test

build:
	go build -o bin/tally .

test:
	go vet ./...
	go test ./...
