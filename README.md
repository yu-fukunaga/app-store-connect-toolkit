# app-store-connect-toolkit

[![CI](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/ci.yml)
[![Vulncheck](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/vulncheck.yml/badge.svg)](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/vulncheck.yml)
[![CodeQL](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/github-code-scanning/codeql)

One Go binary, `asc`, that is both a CLI and an MCP server.
Right now it only contains a sample `echo` tool to check the plumbing.

## Requirements

- Go (version in `go.mod`)
- [pre-commit](https://pre-commit.com/) and [gitleaks](https://github.com/gitleaks/gitleaks): `brew install pre-commit gitleaks`

## Setup

```sh
make pre-commit/install   # enable the git hooks (once per clone)
make install              # install asc to ~/go/bin
```

Run `make install` again after changing the code.

## Use

```sh
asc echo --upper hello   # CLI
asc mcp                  # MCP server over stdio (Claude starts this)
```

## Register with Claude Code

```sh
claude mcp add --scope user AppStoreConnect -- "$HOME/go/bin/asc" mcp
```

## Development

`make help` lists all targets.

| Command | What it does |
| --- | --- |
| `make build` | Build `./bin/asc` |
| `make test` | Run tests |
| `make lint` | Run golangci-lint with gosec (installed into `./bin`) |
| `make vulncheck` | Run govulncheck |
| `make gitleaks` | Scan staged changes for secrets |
| `make gitleaks/git` | Scan commit history for secrets |
| `make gitleaks/dir` | Scan all files for secrets |
| `make gitleaks/all` | Both of the above |
| `make pre-commit/run` | Run all hooks on all files |
| `make upgrade-tools` | Upgrade govulncheck in `go.mod` |

## CI and updates

- `.github/workflows/ci.yml`: test, lint and govulncheck on pull requests and pushes to `main`
- `.github/workflows/vulncheck.yml`: govulncheck every day
- `.github/workflows/release.yml`: on each push to `main`, a "Next release" issue collects unreleased changes. Comment `/release` on it to create the tag and GitHub Release. Only Go code changes count; docs, CI and tooling files are excluded. See [release-workflows](https://github.com/yu-fukunaga/release-workflows).
- golangci-lint is pinned in `Dockerfile.tools`. The image is never built or run; Dependabot updates the version.
- govulncheck is pinned as a Go tool in `go.mod` and upgraded by hand with `make upgrade-tools`.

## Layout

| Path | Role |
| --- | --- |
| `cmd/asc` | Entry point: `echo`, `mcp`, `version` |
| `internal/echo` | Logic shared by the CLI and the MCP tool |
| `internal/mcpserver` | MCP tool definitions (official Go SDK) |

On the stdio transport, stdout carries the protocol. Print diagnostics to stderr only.
