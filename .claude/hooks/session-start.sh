#!/bin/bash
# Claude Code cloud sessions start from a fresh clone, with no pre-commit,
# no gitleaks and no git hooks. Install them so commits and pushes there run
# the same hooks as a local clone (see .pre-commit-config.yaml).
set -euo pipefail

if [ "${CLAUDE_CODE_REMOTE:-}" != "true" ]; then
  exit 0
fi

PRE_COMMIT_VERSION=4.7.0
GITLEAKS_VERSION=v8.30.1

cd "${CLAUDE_PROJECT_DIR:-.}"

if [ "$(pre-commit --version 2>/dev/null)" != "pre-commit ${PRE_COMMIT_VERSION}" ]; then
  python3 -m pip install --quiet --root-user-action=ignore "pre-commit==${PRE_COMMIT_VERSION}"
fi

# go install leaves `gitleaks version` empty, so read the module version from the binary.
# Read it into a variable first: `| grep -q` under pipefail can fail from SIGPIPE.
gitleaks_info=$(command -v gitleaks >/dev/null && go version -m "$(command -v gitleaks)" || true)
if ! grep -qE "^[[:space:]]*mod[[:space:]]+github.com/zricethezav/gitleaks/v8[[:space:]]+${GITLEAKS_VERSION}[[:space:]]" <<<"$gitleaks_info"; then
  GOBIN=/usr/local/bin go install "github.com/zricethezav/gitleaks/v8@${GITLEAKS_VERSION}"
fi

# Writes .git/hooks/pre-commit and pre-push (default_install_hook_types), and
# fetches the hook repositories so the first commit doesn't wait for them.
if [ ! -f .git/hooks/pre-commit ] || [ ! -f .git/hooks/pre-push ]; then
  make pre-commit/install
fi
pre-commit install-hooks
