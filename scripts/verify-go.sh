#!/usr/bin/env bash
set -euo pipefail

# Repository gate during the v2 rebuild. An empty Go module is a scaffold,
# never a successful harness build/test. Go checks activate when source returns.
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:${HOME}/go/bin:${PATH}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
HARNESS_DIR="${REPO_ROOT}/harness"
MODE="${1:-full}"
shift || true

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "[verify-go] ERROR: required command '$1' not found" >&2
    exit 127
  }
}

case "${MODE}" in
  staged|fast|static|test|build|smoke|fuzz|full|audit) ;;
  *) echo "Usage: $0 {staged|fast [pkg...]|static|test|build|smoke|fuzz|full|audit}" >&2; exit 2 ;;
esac

verify_scaffold() {
  require_cmd node
  require_cmd go
  require_cmd golangci-lint
  test -f "${HARNESS_DIR}/go.mod"
  (cd "${HARNESS_DIR}" && go mod edit -json >/dev/null && golangci-lint config verify)
  local script
  for script in "${SCRIPT_DIR}"/*.sh "${REPO_ROOT}"/.githooks/pre-*; do
    bash -n "${script}"
  done
  for script in "${SCRIPT_DIR}"/*.mjs; do
    node --check "${script}"
  done
  node "${SCRIPT_DIR}/validate-skills.mjs"
}

sources="$(find "${HARNESS_DIR}" -type f -name '*.go' -not -path '*/vendor/*' -not -path '*/testdata/*')"
if [ -z "${sources}" ]; then
  case "${MODE}" in
    staged|fast|static|full|audit)
      verify_scaffold
      echo "[verify-go:${MODE}] SCAFFOLD ONLY: repository checks passed; no Go implementation exists."
      echo "[verify-go:${MODE}] Go build, tests, race, fuzz, runtime smoke and Go audit: NOT APPLICABLE."
      exit 0
      ;;
    *)
      echo "[verify-go:${MODE}] UNAVAILABLE: v1 source was removed; v2 is not implemented." >&2
      exit 2
      ;;
  esac
fi

require_cmd go
cd "${HARNESS_DIR}"

check_gofmt() {
  local unformatted
  unformatted="$(gofmt -l .)"
  if [ -n "${unformatted}" ]; then
    echo "[verify-go] FAIL: unformatted Go files:" >&2
    echo "${unformatted}" >&2
    exit 1
  fi
}

run_static() {
  require_cmd golangci-lint
  check_gofmt
  golangci-lint run ./...
  go vet ./...
  bash "${SCRIPT_DIR}/verify-boundaries.sh"
  bash "${SCRIPT_DIR}/test-go-test-scope.sh"
}

run_fuzz() {
  local pkg target targets found=0
  local packages
  packages="$(go list ./...)"
  for pkg in ${packages}; do
    targets="$(go test -list '^Fuzz' "${pkg}")"
    while IFS= read -r target; do
      if [[ "${target}" =~ ^Fuzz[A-Za-z0-9_]+$ ]]; then
        found=1
        go test -run='^$' -fuzz="^${target}$" -fuzztime=1s "${pkg}"
      fi
    done <<< "${targets}"
  done
  if [ "${found}" -eq 0 ]; then
    echo "[verify-go:fuzz] NOT APPLICABLE: no fuzz targets defined."
  fi
}

run_smoke() {
  if [ ! -f "${SCRIPT_DIR}/smoke-harness.sh" ]; then
    echo "[verify-go:smoke] UNAVAILABLE: implement scripts/smoke-harness.sh with the v2 executable." >&2
    return 2
  fi
  # The smoke implementation must use temporary runtime state, never ~/.dev-automation.
  bash "${SCRIPT_DIR}/smoke-harness.sh"
}

case "${MODE}" in
  staged)
    verify_scaffold
    check_gofmt
    # Compile every package/test and check every import/lint boundary even when
    # executing only changed package tests. Impact scenarios are run explicitly.
    golangci-lint run --new-from-rev=HEAD ./...
    go test -run='^$' ./...
    scope="$(bash "${SCRIPT_DIR}/go-test-scope.sh" "${REPO_ROOT}" harness)"
    packages=()
    count=0
    while IFS= read -r package; do
      if [ -n "$package" ]; then packages[$count]="$package"; count=$((count+1)); fi
    done <<< "$scope"
    if [ "$count" -gt 0 ]; then
      go test "${packages[@]}"
    fi
    ;;
  fast)
    verify_scaffold
    check_gofmt
    if [ "$#" -eq 0 ]; then set -- ./...; fi
    golangci-lint run --new-from-rev=HEAD "$@"
    go test "$@"
    ;;
  static) verify_scaffold; run_static ;;
  test) go test -race -count=1 ./... ;;
  build) go build ./... ;;
  smoke) run_smoke ;;
  fuzz) run_fuzz ;;
  full|audit)
    verify_scaffold
    run_static
    go test -race -count=1 ./...
    go build ./...
    run_fuzz
    main_packages="$(go list -f '{{if eq .Name "main"}}{{.ImportPath}}{{end}}' ./...)"
    if [ -n "${main_packages}" ]; then
      run_smoke
    else
      echo "[verify-go:smoke] NOT APPLICABLE: no executable package exists."
    fi
    if [ "${MODE}" = audit ]; then
      if command -v govulncheck >/dev/null 2>&1; then
        govulncheck ./...
      else
        echo "[verify-go:audit] NOT RUN: govulncheck is not installed."
      fi
      if command -v deadcode >/dev/null 2>&1; then
        deadcode ./...
      else
        echo "[verify-go:audit] NOT RUN: deadcode is not installed."
      fi
      go test -cover ./...
    fi
    ;;
esac

echo "[verify-go:${MODE}] completed (see NOT APPLICABLE / NOT RUN entries above)."
