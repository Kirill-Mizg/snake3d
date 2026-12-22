BIN := bin/snake

.PHONY: build run test fmt lint clean

build:
	go build -o $(BIN) .

run:
	go run .

test:
	go test ./...

fmt:
	gofmt -w .

lint:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	go vet ./...

clean:
	rm -rf bin
