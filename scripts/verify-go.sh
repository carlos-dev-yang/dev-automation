#!/usr/bin/env bash
set -euo pipefail

# Deterministic, fast mechanical verification pipeline for dev-automation/harness (Go) + skills.
# Modes:
#   fast [pkg...]  - Sub-second / ~2s inner loop: gofmt + incremental golangci-lint + targeted go test
#   static         - Full gofmt + golangci-lint (incl. depguard) + go vet + validate-skills
#   test           - Full go test -race -count=1 ./...
#   build          - Compile rd-harness binary to a temporary path
#   smoke          - Build rd-harness and execute real CLI/HTTP protocol round-trip smoke test (--mock)
#   full           - Complete mechanical exit gate before Stage 3 Golden Set (static + test + smoke)
#   audit          - Full gate + govulncheck + deadcode + coverage summary

export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:${HOME}/go/bin:${PATH}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
HARNESS_DIR="${REPO_ROOT}/harness"

MODE="${1:-full}"
shift || true

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "[verify-go] ERROR: required command '$1' not found in PATH." >&2
    exit 127
  fi
}

check_gofmt() {
  local files=("$@")
  local unformatted
  if [ ${#files[@]} -gt 0 ]; then
    unformatted="$(gofmt -l "${files[@]}")"
  else
    unformatted="$(cd "${HARNESS_DIR}" && gofmt -l .)"
  fi
  if [ -n "${unformatted}" ]; then
    echo "[verify-go] FAIL: unformatted Go files (run 'gofmt -w harness/'):" >&2
    echo "${unformatted}" >&2
    exit 1
  fi
}

validate_skills_if_available() {
  if command -v node >/dev/null 2>&1 && [ -f "${REPO_ROOT}/scripts/validate-skills.mjs" ]; then
    (cd "${REPO_ROOT}" && node scripts/validate-skills.mjs >/dev/null)
    echo "[verify-go] OK: validate-skills.mjs"
  fi
}

run_smoke() {
  require_cmd go
  require_cmd curl

  local tmp_dir
  tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/rd-harness-smoke.XXXXXX")"
  local srv_pid=""
  cleanup_smoke() {
    if [ -n "${srv_pid}" ] && kill -0 "${srv_pid}" 2>/dev/null; then
      kill "${srv_pid}" 2>/dev/null || true
      wait "${srv_pid}" 2>/dev/null || true
    fi
    rm -rf "${tmp_dir}"
  }
  trap cleanup_smoke RETURN

  local bin="${tmp_dir}/rd-harness"
  local rt="${tmp_dir}/runtime"
  local port
  port="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
  local addr="127.0.0.1:${port}"
  local endpoint="http://${addr}"

  echo "[verify-go] building rd-harness for CLI smoke test..."
  (cd "${HARNESS_DIR}" && go build -o "${bin}" ./cmd/rd-harness)

  RD_HARNESS_HOME="${rt}" "${bin}" init-config --central "${REPO_ROOT}" >/dev/null
  test -f "${rt}/config.yaml"
  test -f "${rt}/.env"

  RD_HARNESS_HOME="${rt}" "${bin}" serve --protocol-only --mock --addr "${addr}" >"${tmp_dir}/serve.log" 2>&1 &
  srv_pid=$!

  local ready=0
  for _ in $(seq 1 40); do
    if curl -fsS "${endpoint}/v1/health" >/dev/null 2>&1; then
      ready=1
      break
    fi
    sleep 0.1
  done
  if [ "${ready}" -ne 1 ]; then
    echo "[verify-go] FAIL: protocol server did not become healthy at ${endpoint}" >&2
    cat "${tmp_dir}/serve.log" >&2 || true
    exit 1
  fi

  local health ping_out plain_out chat_out tasks_out nodes_out
  health="$(curl -fsS "${endpoint}/v1/health")"
  echo "${health}" | grep -q '"status":"ok"'

  ping_out="$(RD_HARNESS_HOME="${rt}" "${bin}" send --endpoint "${endpoint}" --channel http --chat-id smoke-1 "/ping")"
  echo "${ping_out}" | grep -q "pong"

  # B-02 regression smoke: plain text without /bind or active run must fall back to two-tier /chat
  plain_out="$(RD_HARNESS_HOME="${rt}" "${bin}" send --endpoint "${endpoint}" --channel http --chat-id smoke-1 "안녕하세요 우선순위 확인해줘")"
  echo "${plain_out}" | grep -q "mock"

  chat_out="$(RD_HARNESS_HOME="${rt}" "${bin}" send --endpoint "${endpoint}" --channel http --chat-id smoke-1 "/chat 우선순위대로 정리해줘")"
  echo "${chat_out}" | grep -q "mock"

  tasks_out="$(RD_HARNESS_HOME="${rt}" "${bin}" send --endpoint "${endpoint}" --channel http --chat-id smoke-1 "/tasks")"
  echo "${tasks_out}" | grep -q "Remaining:"

  nodes_out="$(RD_HARNESS_HOME="${rt}" "${bin}" send --endpoint "${endpoint}" --channel http --chat-id smoke-1 "/nodes")"
  echo "${nodes_out}" | grep -q "Indexed Skills"

  # VR-1 E2E persistence check: restart rd-harness serve against the SAME SQLite runtime dir and verify /tasks survives
  kill "${srv_pid}" 2>/dev/null || true
  wait "${srv_pid}" 2>/dev/null || true
  srv_pid=""

  RD_HARNESS_HOME="${rt}" "${bin}" serve --protocol-only --mock --addr "${addr}" >"${tmp_dir}/serve-restart.log" 2>&1 &
  srv_pid=$!

  ready=0
  for _ in $(seq 1 40); do
    if curl -fsS "${endpoint}/v1/health" >/dev/null 2>&1; then
      ready=1
      break
    fi
    sleep 0.1
  done
  if [ "${ready}" -ne 1 ]; then
    echo "[verify-go] FAIL: restarted protocol server did not become healthy at ${endpoint}" >&2
    cat "${tmp_dir}/serve-restart.log" >&2 || true
    exit 1
  fi

  local tasks_after_restart
  tasks_after_restart="$(RD_HARNESS_HOME="${rt}" "${bin}" send --endpoint "${endpoint}" --channel http --chat-id smoke-1 "/tasks")"
  echo "${tasks_after_restart}" | grep -q "Remaining: 2"
  echo "${tasks_after_restart}" | grep -q "T-1"

  # VR-10 narrow 5-door CLI/HTTP round-trip smoke: guide, submit, report, read, report triage, /reports
  local guide_out submit_out report_out read_rep_out chat_reports_out
  guide_out="$(RD_HARNESS_HOME="${rt}" "${bin}" guide --endpoint "${endpoint}" --stack go --json "Go 린터 구현")"
  echo "${guide_out}" | grep -q '"routed_domain": "dev"'
  echo "${guide_out}" | grep -q '"setup-go-guardrails"'

  submit_out="$(RD_HARNESS_HOME="${rt}" "${bin}" submit --endpoint "${endpoint}" --project smoke-proj --title "Queue smoke task" --json "Run smoke automation")"
  echo "${submit_out}" | grep -q '"routed_pipeline": "orchestrator-queue"'

  report_out="$(RD_HARNESS_HOME="${rt}" "${bin}" report --endpoint "${endpoint}" --project smoke-proj --cmd "rd-harness guide" --json "rd-harness guide 옵션이 헷갈리고 불편함")"
  echo "${report_out}" | grep -q '"target": "cli"'
  echo "${report_out}" | grep -q '"status": "RECEIVED"'

  read_rep_out="$(RD_HARNESS_HOME="${rt}" "${bin}" read --endpoint "${endpoint}" --kind report --target cli --status open --json)"
  echo "${read_rep_out}" | grep -q "rd-harness guide"

  chat_reports_out="$(RD_HARNESS_HOME="${rt}" "${bin}" send --endpoint "${endpoint}" --channel http --chat-id smoke-1 "/reports")"
  echo "${chat_reports_out}" | grep -q "External Reports"

  echo "[verify-go] OK: CLI & HTTP protocol + 5-door capability smoke test including restart persistence (${endpoint})"
}

case "${MODE}" in
  fast)
    require_cmd go
    require_cmd golangci-lint
    pkgs=("$@")
    if [ ${#pkgs[@]} -eq 0 ]; then
      pkgs=("./...")
    fi
    echo "[verify-go:fast] gofmt + golangci-lint (incremental) + go test ${pkgs[*]}"
    check_gofmt
    (cd "${HARNESS_DIR}" && golangci-lint run --new-from-rev=HEAD "${pkgs[@]}")
    (cd "${HARNESS_DIR}" && go test "${pkgs[@]}")
    echo "[verify-go:fast] PASS"
    ;;

  static)
    require_cmd go
    require_cmd golangci-lint
    echo "[verify-go:static] gofmt + golangci-lint (full + depguard) + go vet + validate-skills"
    check_gofmt
    (cd "${HARNESS_DIR}" && golangci-lint run ./...)
    (cd "${HARNESS_DIR}" && go vet ./...)
    validate_skills_if_available
    echo "[verify-go:static] PASS"
    ;;

  test)
    require_cmd go
    echo "[verify-go:test] go test -race -count=1 ./..."
    (cd "${HARNESS_DIR}" && go test -race -count=1 ./...)
    echo "[verify-go:test] PASS"
    ;;

  build)
    require_cmd go
    tmp_bin="$(mktemp "${TMPDIR:-/tmp}/rd-harness-build.XXXXXX")"
    trap 'rm -f "${tmp_bin}"' EXIT
    (cd "${HARNESS_DIR}" && go build -o "${tmp_bin}" ./cmd/rd-harness)
    echo "[verify-go:build] PASS"
    ;;

  smoke)
    run_smoke
    echo "[verify-go:smoke] PASS"
    ;;

  fuzz)
    require_cmd go
    echo "[verify-go:fuzz] Running Go native fuzz smoke (1s each)..."
    (cd "${HARNESS_DIR}" && go test -run=^$ -fuzz=^FuzzSplitMessage$ -fuzztime=1s ./internal/gateway)
    (cd "${HARNESS_DIR}" && go test -run=^$ -fuzz=^FuzzExtractJSONObject$ -fuzztime=1s ./internal/executor)
    echo "[verify-go:fuzz] PASS"
    ;;

  full)
    require_cmd go
    require_cmd golangci-lint
    echo "[verify-go:full] Running complete mechanical gate..."
    check_gofmt
    (cd "${HARNESS_DIR}" && golangci-lint run ./...)
    (cd "${HARNESS_DIR}" && go vet ./...)
    (cd "${HARNESS_DIR}" && go test -race -count=1 ./...)
    (cd "${HARNESS_DIR}" && go test -run=^$ -fuzz=^FuzzSplitMessage$ -fuzztime=1s ./internal/gateway)
    (cd "${HARNESS_DIR}" && go test -run=^$ -fuzz=^FuzzExtractJSONObject$ -fuzztime=1s ./internal/executor)
    run_smoke
    validate_skills_if_available
    echo "[verify-go:full] ALL MECHANICAL GATES PASSED"
    ;;

  audit)
    require_cmd go
    require_cmd golangci-lint
    echo "[verify-go:audit] Running full gate + govulncheck + deadcode + coverage..."
    "${BASH_SOURCE[0]}" full
    if command -v govulncheck >/dev/null 2>&1; then
      (cd "${HARNESS_DIR}" && govulncheck ./...)
      echo "[verify-go:audit] OK: govulncheck"
    else
      echo "[verify-go:audit] WARN: govulncheck not installed (go install golang.org/x/vuln/cmd/govulncheck@latest)"
    fi
    if command -v deadcode >/dev/null 2>&1; then
      echo "[verify-go:audit] deadcode report (informational):"
      (cd "${HARNESS_DIR}" && deadcode ./cmd/rd-harness || true)
    else
      echo "[verify-go:audit] WARN: deadcode not installed (go install golang.org/x/tools/cmd/deadcode@latest)"
    fi
    cov_file="$(mktemp "${TMPDIR:-/tmp}/rd-harness-cov.XXXXXX")"
    trap 'rm -f "${cov_file}"' EXIT
    (cd "${HARNESS_DIR}" && go test -coverprofile="${cov_file}" ./... >/dev/null && go tool cover -func="${cov_file}" | tail -n 1)
    echo "[verify-go:audit] DONE"
    ;;

  *)
    echo "Usage: $0 {fast [pkg...]|static|test|build|smoke|full|audit}" >&2
    exit 2
    ;;
esac
