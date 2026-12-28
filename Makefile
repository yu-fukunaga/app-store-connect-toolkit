.PHONY: help setup install test fmt lint vulncheck gitleaks gitleaks/git gitleaks/dir gitleaks/all

help: ## Show this help
	@grep -E '^[a-z0-9_/-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-20s %s\n", $$1, $$2}'

setup: ## Set up after cloning: git hooks and asc
	@echo "Setting up..."
	pre-commit install
	$(MAKE) install

install: ## Install asc to ~/go/bin (what Claude runs)
	go install ./cmd/asc

test: ## Run tests
	go test ./...

fmt: ## Format code
	gofmt -w .

# golangci-lint is pinned as a Go tool in its own module, tools/golangci-lint
# (Dependabot updates it), so its dependencies stay out of this module's go.mod.
lint: ## Run golangci-lint (gosec enabled)
	GOTOOLCHAIN=auto go tool -modfile=tools/golangci-lint/go.mod golangci-lint run --enable=gosec

vulncheck: ## Check for known vulnerabilities (version pinned in go.mod)
	go tool govulncheck ./...

gitleaks: ## Scan staged changes for secrets
	gitleaks git --pre-commit --staged --no-banner

gitleaks/git: ## Scan commit history for secrets
	gitleaks git . --no-banner

gitleaks/dir: ## Scan all files for secrets
	gitleaks dir . --no-banner

gitleaks/all: gitleaks/git gitleaks/dir ## Scan commit history and all files
