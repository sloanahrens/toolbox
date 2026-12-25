# toolbox: the operator's machine-local tools, one Go command per tool.
# gate = lint + test (what the Forgejo landing gate runs); presubmit stays light.
GO ?= go
BIN ?= $(HOME)/go/bin

.PHONY: build test lint gate presubmit install

build:
	$(GO) build ./...

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...
	@out="$$(gofmt -l . 2>&1)" && test -z "$$out" || { echo "$$out"; exit 1; }
	$(GO) run ./internal/hygiene/cmd/hygienescan

gate: lint test

presubmit: lint build

install:
	$(GO) install ./cmd/...
