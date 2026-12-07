.PHONY: help build install test vet fmt clean setup lint vulncheck gitleaks gitleaks/git gitleaks/dir gitleaks/all pre-commit/install pre-commit/run upgrade-tools

# The golangci-lint version is pinned in ./Dockerfile.tools (Dependabot updates it).
GOLANGCI_LINT_VERSION := $(shell sed -n 's/^FROM golangci\/golangci-lint:\(v[^ ]*\).*/\1/p' Dockerfile.tools)
GOLANGCI_LINT := $(CURDIR)/bin/golangci-lint

help: ## Show this help
	@grep -E '^[a-z0-9_/-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-20s %s\n", $$1, $$2}'

build: ## Build ./bin/asc
	go build -o bin/asc ./cmd/asc

install: ## Install asc to ~/go/bin (what Claude runs)
	go install ./cmd/asc

test: ## Run tests
	go test ./...

vet: ## Run go vet
	go vet ./...

fmt: ## Format code
	gofmt -w .

setup: ## Install golangci-lint into ./bin (version from Dockerfile.tools)
	@test -n "$(GOLANGCI_LINT_VERSION)" || { echo "version not found in Dockerfile.tools" >&2; exit 1; }
	@if [ "$$($(GOLANGCI_LINT) version --short 2>/dev/null)" != "$(GOLANGCI_LINT_VERSION:v%=%)" ]; then \
		mkdir -p $(CURDIR)/bin && \
		curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/$(GOLANGCI_LINT_VERSION)/install.sh -o $(CURDIR)/bin/install.sh && \
		sh $(CURDIR)/bin/install.sh -b $(CURDIR)/bin $(GOLANGCI_LINT_VERSION); \
	fi

lint: setup ## Run golangci-lint (gosec enabled)
	$(GOLANGCI_LINT) run --enable=gosec

vulncheck: ## Check for known vulnerabilities (version pinned in go.mod)
	go tool govulncheck ./...

gitleaks: ## Scan staged changes for secrets
	gitleaks git --pre-commit --staged --no-banner

gitleaks/git: ## Scan commit history for secrets
	gitleaks git . --no-banner

gitleaks/dir: ## Scan all files for secrets
	gitleaks dir . --no-banner

gitleaks/all: gitleaks/git gitleaks/dir ## Scan commit history and all files

pre-commit/install: ## Install the pre-commit hooks
	pre-commit install

pre-commit/run: ## Run all hooks on all files
	pre-commit run --all-files

upgrade-tools: ## Upgrade Go tools in go.mod (run manually, then commit the diff)
	go get -tool golang.org/x/vuln/cmd/govulncheck@latest

clean: ## Remove ./bin
	rm -rf bin
