# app-store-connect-toolkit

[![CI](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/ci.yml)
[![Vulncheck](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/vulncheck.yml/badge.svg)](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/vulncheck.yml)
[![CodeQL](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/yu-fukunaga/app-store-connect-toolkit/actions/workflows/github-code-scanning/codeql)

One Go binary, `asc`, that is both a CLI and an MCP server.
The MCP server calls the App Store Connect API; the CLI does not.
The MCP tools, all read-only:

| Tool | What it returns |
| --- | --- |
| `auth_status` | Checks the API key and counts the apps it can see |
| `list_apps` | Apps with their IDs and bundle IDs (other tools take the app ID) |
| `list_builds` | An app's uploaded builds as TestFlight shows them: version, build number, processing state, expiry, TestFlight states, groups |
| `list_beta_groups` | An app's TestFlight groups: internal or external, public link, feedback on or off |
| `list_testflight_feedback` | Tester feedback from TestFlight: comments with screenshots, or crash reports (device, OS, build) |
| `get_testflight_crash_log` | The log of one TestFlight crash report (up to 64 KiB) |
| `list_xcode_cloud_workflows` | An app's Xcode Cloud workflows with their IDs |
| `list_xcode_cloud_runs` | Xcode Cloud build runs of an app or one workflow: branch, commit, status, issue counts, uploaded builds |
| `get_xcode_cloud_run` | One run's actions with their errors, warnings and failed tests (up to 50 of each per action) |
| `get_xcode_cloud_logs` | One action's log bundle: the list of files, or the last 64 KiB of one file |
| `list_app_store_versions` | An app's App Store versions: review and release state, build, phased release |
| `list_review_submissions` | An app's submissions to App Review and their state |
| `list_customer_reviews` | An app's App Store reviews: rating, title, text, territory, the developer's reply (can filter by stars) |
| `echo` | A sample for checking the MCP connection |

Lists return 20 items by default (`limit` up to 200) and say whether there are more.

## Requirements

- Go (version in `go.mod`)
- [pre-commit](https://pre-commit.com/) and [gitleaks](https://github.com/gitleaks/gitleaks): `brew install pre-commit gitleaks`
- [1Password CLI](https://developer.1password.com/docs/cli/) (`op`) with the desktop app integration turned on

## Setup

```sh
make pre-commit/install   # enable the git hooks (once per clone)
make install              # install asc to ~/go/bin
```

In Claude Code cloud sessions, `.claude/hooks/session-start.sh` does the first step: it installs pre-commit and gitleaks (versions pinned in the script) and enables the git hooks.

Run `make install` again after changing the code.

## Use

```sh
asc echo --upper hello   # CLI
asc mcp                  # MCP server over stdio (Claude starts this)
```

## API key

1. In App Store Connect, go to Users and Access → Integrations → App Store Connect API → Team Keys and create a key with the lowest role that is enough (for example Developer). The `.p8` can be downloaded only once.
2. In 1Password, create one item with:
   - a text field labelled `Key ID`
   - a text field labelled `Issuer ID`
   - the `.p8` as its only `.p8` attachment (any file name)
3. Delete the downloaded `.p8`.
4. Copy the item's ID (Copy Item UUID in the app, or `op item list`).

The private key never leaves 1Password except while a token is signed: `asc` reads it with `op read`, signs a JWT that lasts 19 minutes, and clears it. Tokens are kept in memory only and re-signed shortly before they expire.

## Register with Claude Code

```sh
claude mcp add --scope user AppStoreConnect -e ASC_OP_ITEM_ID=<item ID> -- "$HOME/go/bin/asc" mcp
```

Put the server name before `-e`: `-e` takes every following `KEY=value`. The item ID is not a secret.
Then ask Claude to run `auth_status`. 1Password may ask for Touch ID on the first call.

While changing the tools, register it with `mcp --dev` instead:

```sh
claude mcp add --scope user AppStoreConnect -e ASC_OP_ITEM_ID=<item ID> -- "$HOME/go/bin/asc" mcp --dev
```

Then `make install` is enough: the server restarts with the new build and Claude reloads the tool list, with no reconnect.
`--dev` runs a small proxy that keeps the connection to Claude and runs `asc mcp` as a child. It never reads the key; the child does, so a new build reads it again from 1Password on its first API call.
A change to the proxy itself (`internal/devproxy`) still needs a reconnect.

## Development

`make help` lists all targets.

| Command | What it does |
| --- | --- |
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
- govulncheck is pinned as a Go tool in `go.mod`; Dependabot updates it. `go.mod` marks tools as indirect, so `.github/dependabot.yml` allows it by name. `make upgrade-tools` upgrades it by hand.

## Layout

| Path | Role |
| --- | --- |
| `cmd/asc` | Entry point: `echo`, `mcp` (`--dev`), `version`. Wires the parts: reads `ASC_OP_ITEM_ID` and turns the 1Password item into API credentials |
| `internal/echo` | Logic shared by the CLI and the MCP tool |
| `internal/ascapi` | App Store Connect API client: ES256 JWT signing (standard library only), token reuse, and the read calls behind the tools. Takes a credentials loader; knows nothing about 1Password or the environment |
| `internal/onepassword` | Generic 1Password CLI (`op`) wrapper: read an item, read a secret |
| `internal/mcpserver` | MCP tool definitions (official Go SDK). Gets the API client from `cmd/asc` |
| `internal/devproxy` | `asc mcp --dev`: keeps the stdio connection, restarts the server when the binary changes and replays the handshake |

On the stdio transport, stdout carries the protocol. Print diagnostics to stderr only.
