# Common tasks. Run `make help` to list them.
# (Makefile recipes must be indented with a TAB character, not spaces.)

BINARY  := sysmon
IMAGE   := sysmon
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
ARGS    ?= all
# Architecture of the machine running Docker (arm64 on Apple Silicon).
GOARCH  ?= $(shell go env GOARCH)

.DEFAULT_GOAL := help
.PHONY: help build build-linux test cover vet fmt lint docker-build docker-run docker-test demo clean

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

build: ## Build for the current OS into bin/
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/sysmon

build-linux: ## Cross-compile a static Linux binary into bin/
	CGO_ENABLED=0 GOOS=linux GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY)-linux ./cmd/sysmon

test: ## Run unit tests (with the race detector)
	go test -race ./...

cover: ## Run tests and open an HTML coverage report
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out

vet: ## Static checks for the host OS and for Linux
	go vet ./...
	GOOS=linux go vet ./...

fmt: ## Format all Go code
	gofmt -w .

lint: ## Fail if any file is not gofmt-formatted
	@test -z "$$(gofmt -l .)" || (echo "Run 'make fmt' on:"; gofmt -l .; exit 1)

docker-build: ## Build the Docker image
	docker build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

docker-run: docker-build ## Run sysmon in Linux, e.g. make docker-run ARGS="procs --top 5"
	docker run --rm -it --pid=host $(IMAGE) $(ARGS)

docker-test: ## Run the test suite inside a Linux container
	docker run --rm -v "$(CURDIR)":/src -w /src golang:1.25-alpine go test ./...

demo: build-linux ## Record demo.gif with vhs (runs in Docker)
	docker run --rm -v "$(CURDIR)":/vhs ghcr.io/charmbracelet/vhs demo.tape

clean: ## Remove build output
	rm -rf bin dist coverage.out
