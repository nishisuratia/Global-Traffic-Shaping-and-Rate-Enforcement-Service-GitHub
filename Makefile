.PHONY: build run test clean deps

build:
	go build -o traffic-shaping .

run:
	go run . -redis localhost:6379 -port 8080 -shards 16

deps:
	go mod download
	go mod tidy

test:
	go test -v ./...

clean:
	rm -f traffic-shaping

