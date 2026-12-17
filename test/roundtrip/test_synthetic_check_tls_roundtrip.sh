#!/usr/bin/env bash
set -euo pipefail

export DASH0_AGENT_MODE=0

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DASH0="${SCRIPT_DIR}/../../build/dash0"
FIXTURES="${SCRIPT_DIR}/fixtures"
TMPDIR="$(mktemp -d)"
ORIGIN=""
DELETED=0
cleanup() {
  if [ -n "$ORIGIN" ] && [ "$DELETED" = 0 ]; then
    "$DASH0" synthetic-checks delete "$ORIGIN" --force > /dev/null 2>&1 || true
  fi
  rm -rf "$TMPDIR"
}
trap cleanup EXIT

ORIGIN="cli-roundtrip-$(uuidgen | tr '[:upper:]' '[:lower:]')"
YAML_FILE="${TMPDIR}/synthetic-check-tls.yaml"
ORIGIN="$ORIGIN" yq '.metadata.labels."dash0.com/origin" = env(ORIGIN)' "$FIXTURES/synthetic-check-tls.yaml" > "$YAML_FILE"

echo "=== Synthetic check TLS assertions round-trip test ==="
echo "Origin: $ORIGIN"

echo "--- Step 1: Apply fixture with TLS assertions (expect: created) ---"
APPLY1=$("$DASH0" apply -f "$YAML_FILE")
echo "$APPLY1"
if ! echo "$APPLY1" | grep -q "created"; then
  echo "FAIL: expected 'created' in first apply output"
  exit 1
fi

echo "--- Step 2: Export to YAML ---"
if ! "$DASH0" synthetic-checks get "$ORIGIN" -o yaml > "${TMPDIR}/exported.yaml"; then
  echo "FAIL: synthetic-checks get -o yaml failed"
  exit 1
fi

echo "--- Step 3: Compare the exported assertions with the fixture ---"
ASSERTIONS='.spec.plugin.spec.assertions'
EXPECTED=$(yq -o=json "$ASSERTIONS" "$YAML_FILE" | jq -S .)
ACTUAL=$(yq -o=json "$ASSERTIONS" "${TMPDIR}/exported.yaml" | jq -S .)
if [ "$EXPECTED" != "$ACTUAL" ]; then
  echo "FAIL: exported assertions differ from the fixture"
  diff <(echo "$EXPECTED") <(echo "$ACTUAL") || true
  exit 1
fi

echo "--- Step 4: Re-apply the export (expect: no duplicate created) ---"
APPLY4=$("$DASH0" apply -f "${TMPDIR}/exported.yaml")
echo "$APPLY4"
if echo "$APPLY4" | grep -q "created"; then
  echo "FAIL: unexpected 'created' on re-apply"
  exit 1
fi

echo "--- Step 5: Compare the assertions again after the re-apply ---"
if ! "$DASH0" synthetic-checks get "$ORIGIN" -o yaml > "${TMPDIR}/reapplied.yaml"; then
  echo "FAIL: synthetic-checks get -o yaml failed after re-apply"
  exit 1
fi
REAPPLIED=$(yq -o=json "$ASSERTIONS" "${TMPDIR}/reapplied.yaml" | jq -S .)
if [ "$EXPECTED" != "$REAPPLIED" ]; then
  echo "FAIL: assertions differ from the fixture after re-apply"
  diff <(echo "$EXPECTED") <(echo "$REAPPLIED") || true
  exit 1
fi

echo "--- Step 6: Delete ---"
DELETE6=$("$DASH0" synthetic-checks delete "$ORIGIN" --force)
echo "$DELETE6"
if ! echo "$DELETE6" | grep -q "deleted"; then
  echo "FAIL: expected 'deleted' in delete output"
  exit 1
fi
DELETED=1

echo "=== Synthetic check TLS assertions round-trip test PASSED ==="
