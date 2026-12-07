#!/usr/bin/env bash
set -euo pipefail
unset RD_ATTEMPT_TOKEN
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
SMOKE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/rd-harness-smoke.XXXXXX")"
trap 'rm -rf "${SMOKE_DIR}"' EXIT
(cd "${REPO_ROOT}/harness" && go build -o "${SMOKE_DIR}/rd-harness" ./cmd/rd-harness)
"${SMOKE_DIR}/rd-harness" version >"${SMOKE_DIR}/version.json"
rg -q 'standalone-guide-read' "${SMOKE_DIR}/version.json"
cat >"${SMOKE_DIR}/guide.json" <<'JSON'
{"schema_version":"v2","guide":{"role":"implementer","channel":"dev","required_ids":["impl-design-driven"],"context_budget_bytes":16384}}
JSON
"${SMOKE_DIR}/rd-harness" guide --skills-root "${REPO_ROOT}/skills" --request "${SMOKE_DIR}/guide.json" >"${SMOKE_DIR}/bundle.json"
rg -q '"preview":true' "${SMOKE_DIR}/bundle.json"
rg -q '"name":"impl-design-driven"' "${SMOKE_DIR}/bundle.json"
cat >"${SMOKE_DIR}/catalog.json" <<'JSON'
{"schema_version":"v2","read":{"resource_type":"catalog"}}
JSON
"${SMOKE_DIR}/rd-harness" read --skills-root "${REPO_ROOT}/skills" --request "${SMOKE_DIR}/catalog.json" >"${SMOKE_DIR}/catalog-result.json"
rg -q '"name":"impl-design-driven"' "${SMOKE_DIR}/catalog-result.json"
cat >"${SMOKE_DIR}/submit.json" <<'JSON'
{"schema_version":"v2","command_id":"smoke","payload":{"text":"must not execute"}}
JSON
set +e
"${SMOKE_DIR}/rd-harness" submit --request "${SMOKE_DIR}/submit.json" >"${SMOKE_DIR}/unavailable.json"
result=$?
set -e
[ "${result}" -eq 2 ]
rg -q '"code":"kernel_unavailable"' "${SMOKE_DIR}/unavailable.json"
echo '[smoke] real binary guide/read preview boundary verified; managed runtime scenarios are verified separately by app tests'
