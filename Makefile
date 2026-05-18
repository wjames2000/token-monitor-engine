# OpenCode Token Monitor Plugin — Build System

GO ?= go
TSC ?= npx tsc
NPM ?= npm

ENGINE_BIN = token-monitor-engine
TS_SRC = ts/*.ts

PLATFORMS = linux-x64 linux-arm64 darwin-x64 darwin-arm64 win-x64

.PHONY: all build-go build-ts build lint test-go test-ts test clean install

all: build

# ─── Go Engine ───────────────────────────────────────────────

build-go:
	$(GO) build -o $(ENGINE_BIN) ./cmd/

build-go-linux-x64:
	GOOS=linux GOARCH=amd64 $(GO) build -o bin/linux-x64/$(ENGINE_BIN) ./cmd/

build-go-linux-arm64:
	GOOS=linux GOARCH=arm64 $(GO) build -o bin/linux-arm64/$(ENGINE_BIN) ./cmd/

build-go-darwin-x64:
	GOOS=darwin GOARCH=amd64 $(GO) build -o bin/darwin-x64/$(ENGINE_BIN) ./cmd/

build-go-darwin-arm64:
	GOOS=darwin GOARCH=arm64 $(GO) build -o bin/darwin-arm64/$(ENGINE_BIN) ./cmd/

build-go-win-x64:
	GOOS=windows GOARCH=amd64 $(GO) build -o bin/win-x64/$(ENGINE_BIN).exe ./cmd/

build-go-all: build-go-linux-x64 build-go-linux-arm64 build-go-darwin-x64 build-go-darwin-arm64 build-go-win-x64

# ─── TS Adapter ─────────────────────────────────────────────

build-ts:
	$(TSC)

# ─── Combined Build ─────────────────────────────────────────

build: build-go build-ts

build-all: build-go-all build-ts

# ─── Testing ────────────────────────────────────────────────

test-go:
	$(GO) test ./... -count=1

test-go-race:
	$(GO) test -race ./... -count=1

test-go-vet:
	$(GO) vet ./...

test-ts:
	$(NPM) test

test-smoke: $(ENGINE_BIN)
	./scripts/smoke-test.sh $(ENGINE_BIN)

test: test-go test-go-vet

# ─── Lint ───────────────────────────────────────────────────

lint:
	$(GO) vet ./...
	$(TSC) --noEmit

# ─── Clean ──────────────────────────────────────────────────

clean:
	rm -f $(ENGINE_BIN)
	rm -rf ts/*.js ts/*.d.ts ts/*.js.map ts/*.d.ts.map
	rm -rf bin/*/$(ENGINE_BIN) bin/*/$(ENGINE_BIN).exe

# ─── Install ────────────────────────────────────────────────

install:
	$(GO) install ./cmd/
	$(NPM) install

# ─── Help ───────────────────────────────────────────────────

help:
	@echo "OpenCode Token Monitor — Build Targets"
	@echo "  make build       Build Go engine (current platform) + TS adapter"
	@echo "  make build-all   Build Go engine (all platforms) + TS adapter"
	@echo "  make test        Run Go unit tests + vet"
	@echo "  make test-go     Run Go unit tests"
	@echo "  make test-go-race Run Go unit tests with race detection"
	@echo "  make test-smoke  Run end-to-end smoke tests (requires build first)"
	@echo "  make lint        Run linters"
	@echo "  make clean       Remove build artifacts"
