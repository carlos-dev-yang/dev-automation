#!/usr/bin/env bash
set -euo pipefail
# Select direct staged package owners. This deliberately does not pretend to
# infer semantic impact: callers still run focused integration scenarios.
REPO="$(cd "$1" && pwd -P)"
MODULE="$2"
MODE="${3:-impact}"
MODULE_ROOT="$(cd "$REPO/$MODULE" && pwd -P)"
STAGED_FILE="$(mktemp "${TMPDIR:-/tmp}/rd-staged-go.XXXXXX")"
trap 'rm -f "$STAGED_FILE"' EXIT
# Treat a rename as deletion + addition so both package owners are checked.
git -C "$REPO" diff --cached --name-only --no-renames --diff-filter=ACMTD -z > "$STAGED_FILE"
WIDE=false
while IFS= read -r -d '' name; do
  case "$name" in
    "$MODULE/go.mod"|"$MODULE/go.sum"|"$MODULE/.golangci"*|scripts/*.sh|.githooks/*|rd-project.yaml) WIDE=true ;;
  esac
done < "$STAGED_FILE"
if [ "$WIDE" = true ] && [ "$MODE" != direct ]; then printf './...\n'; exit 0; fi
cd "$MODULE_ROOT"
PACKAGES="$(go list -f '{{.Dir}}' ./...)"
SELECTED=()
COUNT=0
while IFS= read -r -d '' name; do
  case "$name" in "$MODULE/"*) ;; *) continue ;; esac
  best=''
  while IFS= read -r directory; do
    case "$REPO/$name" in
      "$directory/"*)
        if [ "${#directory}" -gt "${#best}" ]; then best="$directory"; fi
        ;;
    esac
  done <<< "$PACKAGES"
  if [ -z "$best" ]; then
    # Root Markdown with no owning Go package is documentation. Package-owned
    # Markdown (including fixtures and embedded files) still selects its owner.
    if [ "${name%/*}" = "$MODULE" ] && [[ "$name" == *.md ]]; then
      continue
    fi
    # A deleted package or unowned module file cannot safely narrow the suite.
    if [ "$MODE" = direct ]; then continue; fi
    printf './...\n'; exit 0
  fi
  if [ "$best" = "$MODULE_ROOT" ]; then
    SELECTED[$COUNT]='.'
  else
    SELECTED[$COUNT]="./${best#"$MODULE_ROOT/"}"
  fi
  COUNT=$((COUNT+1))
done < "$STAGED_FILE"
if [ "$COUNT" -gt 0 ]; then printf '%s\n' "${SELECTED[@]}" | LC_ALL=C sort -u; fi
