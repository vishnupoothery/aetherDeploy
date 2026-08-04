# AetherDeploy Makefile

BIN      := aetherdeploy
OUT      := bin/$(BIN)
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.1.0-dev)
LDFLAGS  := -s -w -X main.version=$(VERSION)

.PHONY: all build frontend dev-api dev-web test lint vet tidy clean install docs

all: build

## build: compile the single static binary (embeds frontend)
build: frontend
	@mkdir -p bin
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(OUT) ./cmd/aetherdeploy
	@echo "built $(OUT) (version $(VERSION))"

## frontend: install deps and build the SPA into web/dist
frontend:
	@cd frontend && npm install --no-audit --no-fund >/dev/null 2>&1 && npm run build

## dev-api: run the API with local data dir
dev-api:
	@mkdir -p .devdata
	AETHER_DATA_DIR=$(CURDIR)/.devdata AETHER_ADMIN_USERNAME=admin AETHER_ADMIN_PASSWORD=admin \
		go run ./cmd/aetherdeploy serve

## dev-web: run the Vite dev server (proxies /api to :8080)
dev-web:
	@cd frontend && npm run dev

## test: run all Go tests
test:
	go test ./... -count=1

## test-verbose: run tests with output
test-verbose:
	go test ./... -v -count=1

## lint: static analysis
lint:
	go vet ./...

## tidy: clean module deps
tidy:
	go mod tidy

## clean: remove build artifacts
clean:
	rm -rf bin .devdata frontend/node_modules web/dist

## install: install binary + systemd unit locally (needs a Linux box)
install: build
	install -m 0755 $(OUT) /usr/local/bin/$(BIN)
	install -m 0644 deploy/systemd/aetherdeploy.service /etc/systemd/system/
	systemctl daemon-reload
	@echo "run: systemctl enable --now aetherdeploy"

docs:
	@echo "docs live in docs/ (see docs/00-README.md for the index)"
