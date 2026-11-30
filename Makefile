VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test lint run clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o lanlord ./cmd/lanlord

test:
	go test ./...

lint:
	golangci-lint run

run: build
	./lanlord serve

clean:
	rm -f lanlord lanlord.exe
	rm -rf dist
