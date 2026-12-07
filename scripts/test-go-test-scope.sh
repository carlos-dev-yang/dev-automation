#!/usr/bin/env bash
set -euo pipefail
SCRIPTS="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FIXTURE="$(mktemp -d "${TMPDIR:-/tmp}/rd-test-scope.XXXXXX")"
trap 'rm -rf "$FIXTURE"' EXIT
mkdir -p "$FIXTURE/harness/a/testdata" "$FIXTURE/harness/b" "$FIXTURE/harness/c"
cd "$FIXTURE"
git init -q
git config user.name Fixture
git config user.email fixture@example.invalid
git config core.hooksPath /dev/null
cat > harness/go.mod <<'MOD'
module scopefixture

go 1.26.3
MOD
for pkg in a b c; do
  printf 'package %s\nfunc Keep() {}\n' "$pkg" > "harness/$pkg/keep.go"
done
printf 'package a\nfunc Moved() {}\n' > harness/a/move.go
cat > harness/b/unrelated_test.go <<'GO'
package b
import "testing"
func TestNotPartOfThisSlice(t *testing.T) { t.Fatal("must run only in full suite or explicit impact test") }
GO
git add .
git -c commit.gpgsign=false commit -qm baseline
assert_scope() {
  local actual
  actual="$(bash "$SCRIPTS/go-test-scope.sh" "$FIXTURE" harness)"
  if [ "$actual" != "$1" ]; then
    printf 'scope mismatch: expected <%s>, got <%s>\n' "$1" "$actual" >&2
    exit 1
  fi
}
printf 'package a\nfunc Added() {}\n' > harness/a/added.go
git add harness/a/added.go
assert_scope './a'
# Compiling all packages must not execute unrelated slow/failing scenarios.
(cd harness && go test -run='^$' ./... && go test ./a)
if (cd harness && go test ./... >/dev/null 2>&1); then
  echo 'fixture failed to distinguish full execution' >&2; exit 1
fi
git reset -q
printf 'nested fixture\n' > harness/a/testdata/input.txt
git add harness/a/testdata/input.txt
assert_scope './a'
git reset -q
cp harness/a/keep.go harness/a/real.txt
rm harness/a/keep.go
ln -s real.txt harness/a/keep.go
git add harness/a/keep.go
assert_scope './a'
git reset -q
git mv harness/a/move.go harness/b/move.go
printf 'package b\nfunc Moved() {}\n' > harness/b/move.go
git add harness/b/move.go
assert_scope $'./a\n./b'
git reset -q
git rm -q harness/c/keep.go
assert_scope './...'
git reset -q
printf '\n// dependency metadata changed\n' >> harness/go.mod
git add harness/go.mod
assert_scope './...'
# Compilation failures in an untouched importer remain a repository-wide gate.
printf 'package b\nvar Broken = DoesNotExist\n' > harness/b/broken.go
if (cd harness && go test -run='^$' ./... >/dev/null 2>&1); then
  echo 'compile-only gate missed broken untouched package' >&2; exit 1
fi
echo '[go-test-scope] staged packages, fixture ownership, rename/deletion fallback and compile boundary passed'
