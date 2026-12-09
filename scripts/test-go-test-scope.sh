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
# Documentation with no owning Go package must not trigger the full suite.
printf '# Public usage\n' > harness/README.md
git add harness/README.md
assert_scope ''
git reset -q
# Markdown inside a package is still data that its tests may consume.
printf '# Input fixture\n' > harness/a/testdata/input.md
git add harness/a/testdata/input.md
assert_scope './a'
git reset -q
# A module-root Go package can embed/read root Markdown: preserve its tests.
printf 'package root\nfunc Root() {}\n' > harness/root.go
git add harness/README.md
assert_scope '.'
git reset -q
rm harness/root.go
# Unknown unowned configuration is not classified as documentation.
printf 'setting: changed\n' > harness/runtime.yaml
git add harness/runtime.yaml
assert_scope './...'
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

# Exercise the real hook dispatch too: the selector cannot protect a rename
# if the hook never calls it. The fixture verifier only records dispatch.
mkdir -p "$FIXTURE/hook/harness" "$FIXTURE/hook/docs" "$FIXTURE/hook/scripts"
cd "$FIXTURE/hook"
git init -q
git config user.name Fixture
git config user.email fixture@example.invalid
git config core.hooksPath /dev/null
printf 'package original\nfunc Exported() {}\n' > harness/original.go
printf '#!/usr/bin/env bash\nprintf "%%s" "$1" > invoked\n' > scripts/verify-go.sh
git add .
git -c commit.gpgsign=false commit -qm baseline
git mv harness/original.go docs/original.go
bash "$SCRIPTS/../.githooks/pre-commit"
if [ ! -f invoked ] || [ "$(cat invoked)" != staged ]; then
  echo 'hook missed Go file renamed out of harness' >&2; exit 1
fi
echo '[go-test-scope] real hook routes renamed-out Go files to staged verification'

# A checkpoint must not execute other scenarios, even in the same package.
mkdir -p "$FIXTURE/checkpoint/harness/a" "$FIXTURE/checkpoint/scripts"
cp "$SCRIPTS/verify-go.sh" "$FIXTURE/checkpoint/scripts/"
cp "$SCRIPTS/go-test-scope.sh" "$FIXTURE/checkpoint/scripts/"
cp "$FIXTURE/harness/go.mod" "$FIXTURE/checkpoint/harness/"
cat > "$FIXTURE/checkpoint/harness/a/checkpoint_test.go" <<'GO'
package a
import "testing"
func TestCheckpoint(t *testing.T) {}
func TestParent(t *testing.T) {
 t.Run("Selected", func(t *testing.T) {})
 t.Run("Unrelated", func(t *testing.T) { t.Fatal("sibling must not run") })
}
func TestUnrelated(t *testing.T) { t.Fatal("unrelated test must not run") }
GO
bash "$FIXTURE/checkpoint/scripts/verify-go.sh" checkpoint ./a '^TestCheckpoint$'
bash "$FIXTURE/checkpoint/scripts/verify-go.sh" checkpoint ./a '^TestParent$/^Selected$'
if bash "$FIXTURE/checkpoint/scripts/verify-go.sh" checkpoint ./a '^TestParent$/^Missing$' >/dev/null 2>&1; then
  echo 'checkpoint accepted a parent without the selected subtest' >&2; exit 1
fi
if bash "$FIXTURE/checkpoint/scripts/verify-go.sh" checkpoint ./a '^TestMissing$' >/dev/null 2>&1; then
  echo 'checkpoint accepted an empty test selection' >&2; exit 1
fi
if bash "$FIXTURE/checkpoint/scripts/verify-go.sh" checkpoint ./a '^TestParent$/^Unrelated$' >/dev/null 2>&1; then
  echo 'checkpoint hid a selected failing subtest' >&2; exit 1
fi
if bash "$FIXTURE/checkpoint/scripts/verify-go.sh" checkpoint ./... '.*' >/dev/null 2>&1; then
  echo 'checkpoint accepted a full-suite selector' >&2; exit 1
fi
# Run the actual staged branch; lint is stubbed because this fixture tests
# selection, not the lint configuration. The unrelated failing test must not run.
cd "$FIXTURE/checkpoint"
git init -q
git config user.name Fixture
git config user.email fixture@example.invalid
git config core.hooksPath /dev/null
git add .
git -c commit.gpgsign=false commit -qm baseline
printf '\n// checkpoint change\n' >> harness/a/checkpoint_test.go
gofmt -w harness/a/checkpoint_test.go
git add harness/a/checkpoint_test.go
golangci-lint() { return 0; }
export -f golangci-lint
bash scripts/verify-go.sh staged
unset -f golangci-lint
echo '[go-test-scope] checkpoint executes only selected scenarios; staged does not repeat package tests'
