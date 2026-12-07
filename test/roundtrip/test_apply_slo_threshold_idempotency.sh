#!/usr/bin/env bash
set -euo pipefail

export DASH0_AGENT_MODE=0

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DASH0="${SCRIPT_DIR}/../../build/dash0"
FIXTURES="${SCRIPT_DIR}/fixtures"
FIXTURE="${FIXTURES}/slo-threshold.yaml"
TMPDIR="$(mktemp -d)"
ORIGIN="cli-roundtrip-$(uuidgen | tr '[:upper:]' '[:lower:]')"
YAML_FILE="${TMPDIR}/slo.yaml"
EXPORTED_FILE="${TMPDIR}/exported.yaml"
QUERY="$(yq '.spec.indicator.spec.thresholdMetric.metricSource.spec.query' "$FIXTURE")"

cleanup() {
  "$DASH0" slos delete "$ORIGIN" --force > /dev/null 2>&1 || true
  rm -rf "$TMPDIR"
}
trap cleanup EXIT

wait_for_origin_count() {
  local expected="$1"
  local max_attempts=6
  local delay=2
  local attempt count
  for attempt in $(seq 1 "$max_attempts"); do
    count=$("$DASH0" slos list --all -o json \
      | jq --arg o "$ORIGIN" '[.[] | select(.metadata.labels["dash0.com/origin"] == $o)] | length')
    if [ "$count" = "$expected" ]; then
      echo "Matching SLOs: $count (attempt $attempt)"
      return 0
    fi
    if [ "$attempt" -eq "$max_attempts" ]; then
      echo "FAIL: expected exactly $expected SLO(s) with origin '$ORIGIN', found $count after $max_attempts attempts"
      return 1
    fi
    echo "Attempt $attempt/$max_attempts: found $count, expected $expected — retrying in ${delay}s..."
    sleep "$delay"
    delay=$((delay * 2))
  done
}

assert_apply_no_changes() {
  local output="$1"
  if ! echo "$output" | grep -q 'no changes'; then
    echo "FAIL: apply did not report 'no changes'"
    exit 1
  fi
  if echo "$output" | grep -qE '(created|updated)[[:space:]]*$'; then
    echo "FAIL: apply reported 'created' or 'updated' — expected a no-op reporting 'no changes'"
    exit 1
  fi
}

echo "=== Threshold SLO apply idempotency test ==="
echo "Origin: $ORIGIN"

ORIGIN="$ORIGIN" yq '.metadata.labels."dash0.com/origin" = env(ORIGIN)' "$FIXTURE" > "$YAML_FILE"

echo "--- Step 1: First apply (expect: created) ---"
APPLY1=$("$DASH0" apply -f "$YAML_FILE")
echo "$APPLY1"
if ! echo "$APPLY1" | grep -qE 'created[[:space:]]*$'; then
  echo "FAIL: expected 'created' in first apply output"
  exit 1
fi

echo "--- Step 2: Stored SLO keeps the threshold SLI and the time slice objective ---"
STORED=$("$DASH0" slos get "$ORIGIN" -o json)
echo "$STORED" | jq '{budgetingMethod: .spec.budgetingMethod, indicator: .spec.indicator.spec, objectives: .spec.objectives}'
if ! echo "$STORED" | jq -e --arg q "$QUERY" '
  .spec.budgetingMethod == "Timeslices"
  and .spec.indicator.spec.ratioMetric == null
  and .spec.indicator.spec.thresholdMetric.metricSource.type == "Prometheus"
  and .spec.indicator.spec.thresholdMetric.metricSource.spec.query == $q
  and (.spec.objectives | length) == 1
  and .spec.objectives[0].op == "lte"
  and .spec.objectives[0].value == 500
  and .spec.objectives[0].target == 0.99
' > /dev/null; then
  echo "FAIL: the stored SLO does not match the threshold fixture"
  exit 1
fi

echo "--- Step 3: Second apply (expect: no changes) ---"
APPLY3=$("$DASH0" apply -f "$YAML_FILE")
echo "$APPLY3"
assert_apply_no_changes "$APPLY3"

echo "--- Step 4: Re-apply the exported YAML (expect: no changes) ---"
"$DASH0" slos get "$ORIGIN" -o yaml > "$EXPORTED_FILE"
APPLY4=$("$DASH0" apply -f "$EXPORTED_FILE")
echo "$APPLY4"
assert_apply_no_changes "$APPLY4"

echo "--- Step 5: Verify a single SLO with the expected origin ---"
if ! wait_for_origin_count 1; then
  echo "FAIL: expected exactly 1 SLO with origin '$ORIGIN' after the second apply (duplicate created)"
  exit 1
fi

echo "--- Step 6: Delete ---"
DELETE6=$("$DASH0" slos delete "$ORIGIN" --force)
echo "$DELETE6"
if ! echo "$DELETE6" | grep -qE 'deleted[[:space:]]*$'; then
  echo "FAIL: expected 'deleted' in delete output"
  exit 1
fi

echo "--- Step 7: Get after delete (expect: Deleted line) ---"
GET7=$("$DASH0" slos get "$ORIGIN")
echo "$GET7"
if ! echo "$GET7" | grep -q "^Deleted: "; then
  echo "FAIL: expected a 'Deleted:' line in slos get output after delete"
  exit 1
fi

echo "--- Step 8: Apply after delete (expect: restored) ---"
APPLY8=$("$DASH0" apply -f "$YAML_FILE")
echo "$APPLY8"
if ! echo "$APPLY8" | grep -qE 'restored[[:space:]]*$'; then
  echo "FAIL: expected 'restored' in apply output after delete"
  exit 1
fi

echo "--- Step 9: Verify restored asset is active ---"
if ! GET9=$("$DASH0" slos get "$ORIGIN"); then
  echo "FAIL: slos get '$ORIGIN' failed after re-apply"
  exit 1
fi
if echo "$GET9" | grep -q "^Deleted: "; then
  echo "FAIL: slos get still shows '$ORIGIN' as deleted after re-apply"
  exit 1
fi
if ! wait_for_origin_count 1; then
  echo "FAIL: expected exactly 1 SLO with origin '$ORIGIN' after re-apply"
  exit 1
fi

echo "--- Step 10: Cleanup ---"
CLEANUP=$("$DASH0" slos delete "$ORIGIN" --force)
echo "$CLEANUP"
if ! echo "$CLEANUP" | grep -qE 'deleted[[:space:]]*$'; then
  echo "FAIL: expected 'deleted' in cleanup output"
  exit 1
fi

echo "=== Threshold SLO apply idempotency test PASSED ==="
