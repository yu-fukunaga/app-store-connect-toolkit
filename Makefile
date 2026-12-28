.PHONY: help install test fmt clean setup install-tools lint vulncheck gitleaks gitleaks/git gitleaks/dir gitleaks/all pre-commit/install pre-commit/run upgrade-tools

# golangci-lint is pinned as a Go tool in its own module, tools/golangci-lint
# (Dependabot updates it), so its dependencies stay out of this module's go.mod.
GOLANGCI_LINT_DIR := tools/golangci-lint
GOLANGCI_LINT := $(CURDIR)/bin/golangci-lint

help: ## Show this help
	@grep -E '^[a-z0-9_/-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-20s %s\n", $$1, $$2}'

install: ## Install asc to ~/go/bin (what Claude runs)
	go install ./cmd/asc

test: ## Run tests
	go test ./...

fmt: ## Format code
	gofmt -w .

setup: install-tools ## Set up the development tools

# Always runs go build: Go's build cache skips it when nothing changed, and
# rebuilds when the version in tools/golangci-lint/go.mod or the Go toolchain changes.
install-tools: ## Build golangci-lint into ./bin (version from tools/golangci-lint/go.mod)
	cd $(GOLANGCI_LINT_DIR) && GOTOOLCHAIN=auto go build -o $(CURDIR)/bin/ tool

lint: install-tools ## Run golangci-lint (gosec enabled)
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

upgrade-tools: ## Upgrade Go tools (run manually, then commit the diff)
	go get -tool golang.org/x/vuln/cmd/govulncheck@latest
	go mod tidy
	cd $(GOLANGCI_LINT_DIR) && go get -tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest && go mod tidy

clean: ## Remove ./bin
	rm -rf bin
