GO ?= go
BIN_DIR ?= bin
APP_ENV ?= dev
APP_ADDR ?= 127.0.0.1:19090
GOCACHE ?= $(CURDIR)/.cache/go-build
CGO_ENABLED ?= 0
export GOCACHE

.PHONY: help dev run build

help:
	@printf '%s\n' \
		'make dev                  启动本地开发实例' \
		'make run ARGS="version"   在 runtime/ 执行应用命令' \
		'make build                编译 Go 程序到 bin/'

dev:
	APP_ENV="$(APP_ENV)" APP_ADDR="$(APP_ADDR)" $(GO) -C runtime run ../cmd/sparq run

run:
	$(GO) -C runtime run ../cmd/sparq $(ARGS)

build:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build -trimpath -tags "$(TAGS)" -ldflags "$(LDFLAGS)" -o "$(BIN_DIR)/" ./cmd/sparq
