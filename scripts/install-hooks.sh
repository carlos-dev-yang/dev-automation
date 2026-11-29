#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
chmod +x "${REPO_ROOT}/.githooks/pre-commit" "${REPO_ROOT}/.githooks/pre-push" "${REPO_ROOT}/scripts/verify-go.sh"
git -C "${REPO_ROOT}" config core.hooksPath .githooks
echo "Installed git hooks via core.hooksPath=.githooks"
