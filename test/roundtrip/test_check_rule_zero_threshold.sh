#!/usr/bin/env bash
set -euo pipefail

export DASH0_AGENT_MODE=0

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DASH0="${SCRIPT_DIR}/../../build/dash0"
FIXTURES="${SCRIPT_DIR}/fixtures"
TMPDIR="$(mktemp -d)"

ID="$(uuidgen | tr '[:upper:]' '[:lower:]')"
YAML_FILE="${TMPDIR}/check-rule.yaml"

cleanup() {
  "$DASH0" check-rules delete "$ID" --force > /dev/null 2>&1 || true
  rm -rf "$TMPDIR"
}
trap cleanup EXIT

# A threshold of 0 is a real value: the expression reads it through $__threshold.
ID="$ID" yq '.id = env(ID) | .name = .name + " zero " + env(ID) | .thresholds = {"failed": 0}' \
  "$FIXTURES/check-rule.yaml" > "$YAML_FILE"

assert_zero_threshold() {
  local exported="$1"
  if [ "$(yq '.thresholds.failed // .annotations["dash0-threshold-critical"] // "missing"' "$exported")" != "0" ]; then
    echo "FAIL: the exported check rule lost its threshold of 0:"
    cat "$exported"
    exit 1
  fi
}

echo "=== Check rule zero threshold test ==="
echo "ID: $ID"

echo "--- Step 1: Create check rule with failed: 0 ---"
"$DASH0" apply -f "$YAML_FILE"

echo "--- Step 2: Get it back as YAML (expect: threshold 0 kept) ---"
"$DASH0" check-rules get "$ID" -o yaml > "${TMPDIR}/exported.yaml"
assert_zero_threshold "${TMPDIR}/exported.yaml"

echo "--- Step 3: Update the expression (expect: success, threshold 0 kept) ---"
# shellcheck disable=SC2016 # $__threshold is a Dash0 placeholder, not a shell variable.
yq '.expression = "sum(increase({otel_metric_name = \"dash0.logs\"}[5m])) > $__threshold"' \
  "${TMPDIR}/exported.yaml" > "${TMPDIR}/updated.yaml"
"$DASH0" check-rules update -f "${TMPDIR}/updated.yaml"
"$DASH0" check-rules get "$ID" -o yaml > "${TMPDIR}/after-update.yaml"
assert_zero_threshold "${TMPDIR}/after-update.yaml"
if ! grep -q 'otel_metric_name = "dash0.logs"}\[5m\]' "${TMPDIR}/after-update.yaml"; then
  echo "FAIL: the updated expression was not stored"
  exit 1
fi

echo "--- Step 4: Re-apply the export (expect: no changes) ---"
APPLY_OUTPUT=$("$DASH0" apply -f "${TMPDIR}/after-update.yaml")
echo "$APPLY_OUTPUT"
if ! grep -q "no changes" <<< "$APPLY_OUTPUT"; then
  echo "FAIL: expected 'no changes' when re-applying the exported check rule"
  exit 1
fi

echo "--- Step 5: diff a file without the threshold (expect: drift, exit 1) ---"
yq 'del(.thresholds) | del(.annotations["dash0-threshold-critical"])' \
  "${TMPDIR}/after-update.yaml" > "${TMPDIR}/no-threshold.yaml"
set +e
DIFF_OUTPUT=$("$DASH0" --experimental diff -f "${TMPDIR}/no-threshold.yaml")
DIFF_EXIT=$?
set -e
echo "$DIFF_OUTPUT"
if [ "$DIFF_EXIT" -ne 1 ]; then
  echo "FAIL: expected diff to exit 1 (differences pending), got $DIFF_EXIT"
  exit 1
fi
if ! grep -qE '^-.*(failed: 0|dash0-threshold-critical: "0")' <<< "$DIFF_OUTPUT"; then
  echo "FAIL: expected the diff to show the stored threshold of 0 as removed"
  exit 1
fi

echo "=== Check rule zero threshold test PASSED ==="
