#!/usr/bin/env bash
set -euo pipefail
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FIXTURE="$(mktemp -d "${TMPDIR:-/tmp}/rd-push-policy.XXXXXX")"
trap 'rm -rf "$FIXTURE"' EXIT
mkdir -p "$FIXTURE/scripts"
git -C "$FIXTURE" init -q
cat > "$FIXTURE/scripts/verify-go.sh" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$RD_HOOK_TEST_LOG"
exit "${RD_HOOK_TEST_EXIT:-0}"
SH
export RD_HOOK_TEST_LOG="$FIXTURE/calls"
cd "$FIXTURE"
feature='refs/heads/codex/work a refs/heads/codex/work b'
protected='refs/heads/codex/work a refs/heads/main b'
invoke() {
  local refs="$1" mode="$2" reason="$3" code="$4"
  printf '%s\n' "$refs" | RD_PUSH_VERIFY="$mode" RD_PUSH_VERIFY_REASON="$reason" RD_HOOK_TEST_EXIT="$code" ALLOW_MAIN_PUSH=0 bash "$REPO/.githooks/pre-push" > "$FIXTURE/output" 2>&1
}
# Ordinary intermediate pushes neither execute nor claim full validation.
invoke "$feature" '' '' 0
if [ -e "$RD_HOOK_TEST_LOG" ]; then echo 'ordinary push ran full verification' >&2; exit 1; fi
# Protected refs are checked across the whole batch before any validation.
if invoke "$feature
$protected" independent-full 'independent release scenario' 0; then echo 'protected push accepted' >&2; exit 1; fi
if [ -e "$RD_HOOK_TEST_LOG" ]; then echo 'validation ran before protected-ref rejection' >&2; exit 1; fi
if invoke "$feature" independent-full '   ' 0; then echo 'unjustified full accepted' >&2; exit 1; fi
if invoke "$feature" typo '' 0; then echo 'invalid mode accepted' >&2; exit 1; fi
if [ -e "$RD_HOOK_TEST_LOG" ]; then echo 'invalid request ran verification' >&2; exit 1; fi
# Explicit independent verification executes once; failure blocks the push.
invoke "$feature" independent-full 'different operating scenario after implementation completion' 0
[ "$(cat "$RD_HOOK_TEST_LOG")" = full ]
: > "$RD_HOOK_TEST_LOG"
if invoke "$feature" independent-full 'recheck changed shared contract' 7; then echo 'failed validation accepted' >&2; exit 1; fi
[ "$(cat "$RD_HOOK_TEST_LOG")" = full ]
echo '[pre-push-policy] scoped default, protected refs, explicit full and failure propagation passed'
