.PHONY: help build test test-race vet fmt fmt-check check demo example-reset clean

BINARY := bin/skillup
EXAMPLE_DIR := example

help:
	@echo "skillup — common workflows"
	@echo ""
	@echo "  make build          Build the binary at $(BINARY)"
	@echo "  make test           Run go test ./..."
	@echo "  make test-race      Run go test -race ./..."
	@echo "  make vet            Run go vet ./..."
	@echo "  make fmt            Format Go source"
	@echo "  make fmt-check      Check gofmt formatting"
	@echo "  make check          gofmt check, go vet, go test"
	@echo "  make demo           Build, test, then open the TUI on example/"
	@echo "  make demo-no-check  Build, test, then open example/ without update check"
	@echo "  make example-reset  Restore example/ to its initial state"
	@echo "  make clean          Remove bin/"

build:
	@mkdir -p bin
	go build -o $(BINARY) ./cmd/skillup

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	@test -z "$$(gofmt -l cmd internal)" || (echo "gofmt needed:"; gofmt -l cmd internal; exit 1)

check: fmt-check vet test

demo: build test
	./$(BINARY) --dir $(EXAMPLE_DIR)

demo-no-check: build test
	./$(BINARY) --dir $(EXAMPLE_DIR) --no-check

example-reset:
	./$(EXAMPLE_DIR)/reset.sh

clean:
	rm -rf bin
