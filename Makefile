VERSION := $(shell git describe --tags --match 'v*' --always --dirty 2>/dev/null || echo dev)
COMMIT  := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo "")
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
BIN           := bin/wingmint
GOFUMPT_VER   := v0.9.2
GOIMPORTS_VER := v0.36.0
GOLANGCI_VER  := v2.11.4
GOFUMPT       := .tools/gofumpt-$(GOFUMPT_VER)
GOIMPORTS     := .tools/goimports-$(GOIMPORTS_VER)
GOLANGCI_LINT := .tools/golangci-lint-$(GOLANGCI_VER)

.PHONY: build install fmt fmt-check lint test ci tools clean

build:
	@mkdir -p bin
	@CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/wingmint

install: build
	@mkdir -p "$(HOME)/.local/bin"
	@cp $(BIN) "$(HOME)/.local/bin/wingmint"

fmt: tools
	@$(GOIMPORTS) -local github.com/voska/wingmint -w .
	@$(GOFUMPT) -w .

fmt-check: tools
	@test -z "$$($(GOIMPORTS) -local github.com/voska/wingmint -l .)" || (echo "Run make fmt (goimports needed)" >&2; exit 1)
	@test -z "$$($(GOFUMPT) -l .)" || (echo "Run make fmt (gofumpt needed)" >&2; exit 1)

lint: tools
	@$(GOLANGCI_LINT) run

test:
	@go test -race -vet=off ./...

ci: fmt-check lint test build

tools:
	@mkdir -p .tools
	@test -x $(GOFUMPT) || (GOBIN=$(CURDIR)/.tools go install mvdan.cc/gofumpt@$(GOFUMPT_VER) && mv .tools/gofumpt $(GOFUMPT))
	@test -x $(GOIMPORTS) || (GOBIN=$(CURDIR)/.tools go install golang.org/x/tools/cmd/goimports@$(GOIMPORTS_VER) && mv .tools/goimports $(GOIMPORTS))
	@test -x $(GOLANGCI_LINT) || (GOBIN=$(CURDIR)/.tools go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VER) && mv .tools/golangci-lint $(GOLANGCI_LINT))

clean:
	rm -rf bin/ .tools/
