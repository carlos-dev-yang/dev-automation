#!/usr/bin/env bash
set -euo pipefail
# Exercise the actual lint configuration with compilable boundary violations.
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CHECK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/harness-boundaries.XXXXXX")"
trap 'rm -rf "${CHECK_DIR}"' EXIT
cp "${REPO_ROOT}/harness/go.mod" "${CHECK_DIR}/go.mod"
cp "${REPO_ROOT}/harness/.golangci.yml" "${CHECK_DIR}/.golangci.yml"
mkdir -p "${CHECK_DIR}/internal/domain" "${CHECK_DIR}/internal/adapters/process"
cat > "${CHECK_DIR}/internal/domain/bypass.go" <<'GO'
package domain
import "database/sql"
func Bypass(db *sql.DB) error { return db.Ping() }
GO
cd "${CHECK_DIR}"
if golangci-lint run --enable-only=depguard,forbidigo ./... > check.log 2>&1; then
  echo 'FAIL: domain SQL bypass was accepted' >&2
  exit 1
fi
grep -q 'depguard' check.log || { cat check.log; exit 1; }
cat > internal/domain/bypass.go <<'GO'
package domain
import "os/exec"
func Bypass() *exec.Cmd { return exec.Command("fixture") }
GO
if golangci-lint run --enable-only=depguard,forbidigo ./... > check.log 2>&1; then
  echo 'FAIL: direct subprocess bypass was accepted' >&2
  exit 1
fi
grep -q 'forbidigo' check.log || { cat check.log; exit 1; }
rm internal/domain/bypass.go
mkdir -p internal/evolution
cat > internal/evolution/bypass.go <<'GO'
package evolution
import "database/sql"
func Bypass(db *sql.DB) error { return db.Ping() }
GO
if golangci-lint run --enable-only=depguard,forbidigo ./... > check.log 2>&1; then
  echo 'FAIL: evolution SQL bypass was accepted' >&2
  exit 1
fi
grep -q 'depguard' check.log || { cat check.log; exit 1; }
rm internal/evolution/bypass.go
cat > internal/adapters/process/spawn.go <<'GO'
package process
import "os/exec"
func Spawn() *exec.Cmd { return exec.Command("fixture") }
GO
golangci-lint run --enable-only=depguard,forbidigo ./...
echo '[boundaries] domain/evolution SQL and direct exec bypasses rejected; reviewed spawn boundary accepted'
