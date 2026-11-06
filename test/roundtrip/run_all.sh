#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DASH0="${DASH0_BIN:-${SCRIPT_DIR}/../../build/dash0}"
export DASH0_BIN="$DASH0"

PASSED=0
FAILED=0
SKIPPED=0
FAILURES=()

# Local-only tests exercise commands that don't touch the Dash0 API or OTLP
# endpoint (`skill install`, `skill show`, and similar). They need no
# profile and no credentials, so they run before the active-profile guard
# below — a fresh contributor with no Dash0 account can still run and rely
# on them.
LOCAL_TESTS=(
  "${SCRIPT_DIR}/test_skill_install.sh"
)

if [ "${#LOCAL_TESTS[@]}" -gt 0 ]; then
  echo "Running local-only round-trip tests..."
  echo
  for script in "${LOCAL_TESTS[@]}"; do
    name="$(basename "$script" .sh)"
    echo "========================================"
    echo "Running: $name"
    echo "========================================"
    if bash "$script"; then
      PASSED=$((PASSED + 1))
    else
      status=$?
      if [ "$status" -eq 77 ]; then
        SKIPPED=$((SKIPPED + 1))
      else
        FAILED=$((FAILED + 1))
        FAILURES+=("$name")
      fi
    fi
    echo
  done
fi

# Verify that an active profile is configured before running any API tests.
if ! "$DASH0" config show >/dev/null 2>&1; then
  echo "Error: no active profile configured."
  echo "Create one with: dash0 config profiles create <name> --api-url <url> --auth-token <token>"
  if [ "$FAILED" -gt 0 ]; then
    echo "Local-only tests already failed above."
    exit 1
  fi
  exit 1
fi

echo "Active profile:"
"$DASH0" config show
echo
echo "Running API round-trip tests..."
echo

# API-side round-trip tests only need DASH0_API_URL + DASH0_AUTH_TOKEN.
API_TESTS=(
  "${SCRIPT_DIR}/test_dashboard_roundtrip.sh"
  "${SCRIPT_DIR}/test_check_rule_roundtrip.sh"
  "${SCRIPT_DIR}/test_synthetic_check_roundtrip.sh"
  "${SCRIPT_DIR}/test_slo_roundtrip.sh"
  "${SCRIPT_DIR}/test_view_roundtrip.sh"
  "${SCRIPT_DIR}/test_apply_dashboard_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_check_rule_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_view_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_view_inferred_origin.sh"
  "${SCRIPT_DIR}/test_apply_check_rule_creates_at_id.sh"
  "${SCRIPT_DIR}/test_apply_synthetic_check_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_slo_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_spam_filter_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_recording_rule_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_notification_channel_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_notification_channel_assets_warning.sh"
  "${SCRIPT_DIR}/test_apply_time_series_aggregation_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_telemetry_transformation_rule_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_agent0_skill_idempotency.sh"
  "${SCRIPT_DIR}/test_agent0_skill_roundtrip.sh"
  "${SCRIPT_DIR}/test_apply_eval_idempotency.sh"
  "${SCRIPT_DIR}/test_eval_roundtrip.sh"
  "${SCRIPT_DIR}/test_apply_dataset_idempotency.sh"
  "${SCRIPT_DIR}/test_dashboard_annotations.sh"
  "${SCRIPT_DIR}/test_view_annotations.sh"
  "${SCRIPT_DIR}/test_synthetic_check_annotations.sh"
  "${SCRIPT_DIR}/test_prometheus_rule_roundtrip.sh"
  "${SCRIPT_DIR}/test_recording_rule_roundtrip.sh"
  "${SCRIPT_DIR}/test_perses_dashboard_roundtrip.sh"
  "${SCRIPT_DIR}/test_ephemeral_dashboard_roundtrip.sh"
  "${SCRIPT_DIR}/test_notification_channel_roundtrip.sh"
  "${SCRIPT_DIR}/test_spam_filter_roundtrip.sh"
  "${SCRIPT_DIR}/test_spam_filter_v1alpha2_roundtrip.sh"
  "${SCRIPT_DIR}/test_spam_filter_disabled_roundtrip.sh"
  "${SCRIPT_DIR}/test_spam_filter_concurrent_create.sh"
  "${SCRIPT_DIR}/test_team_roundtrip.sh"
  "${SCRIPT_DIR}/test_team_declarative_roundtrip.sh"
  "${SCRIPT_DIR}/test_time_series_aggregation_roundtrip.sh"
  "${SCRIPT_DIR}/test_signal_to_metrics_rule_roundtrip.sh"
  "${SCRIPT_DIR}/test_apply_signal_to_metrics_rule_idempotency.sh"
  "${SCRIPT_DIR}/test_sampling_rule_roundtrip.sh"
  "${SCRIPT_DIR}/test_apply_sampling_rule_idempotency.sh"
  "${SCRIPT_DIR}/test_telemetry_transformation_rule_roundtrip.sh"
  "${SCRIPT_DIR}/test_dataset_roundtrip.sh"
  "${SCRIPT_DIR}/test_auth_token_roundtrip.sh"
  "${SCRIPT_DIR}/test_aws_metric_scrape_config_roundtrip.sh"
  "${SCRIPT_DIR}/test_apply_since_roundtrip.sh"
  "${SCRIPT_DIR}/test_apply_since_idempotency.sh"
  "${SCRIPT_DIR}/test_apply_since_ref_edge_cases.sh"
)

# OTLP-based round-trip tests additionally need DASH0_OTLP_URL.
OTLP_TESTS=(
  "${SCRIPT_DIR}/test_log_roundtrip.sh"
  "${SCRIPT_DIR}/test_metrics_instant_roundtrip.sh"
  "${SCRIPT_DIR}/test_span_roundtrip.sh"
)

TESTS=("${API_TESTS[@]}")
OTLP_URL_FROM_PROFILE=$("$DASH0" config show -o json 2>/dev/null | sed -n 's/.*"otlpUrl":[[:space:]]*{[[:space:]]*"value":[[:space:]]*"\([^"]*\)".*/\1/p')
if [ -n "${DASH0_OTLP_URL:-}" ] || [ -n "$OTLP_URL_FROM_PROFILE" ]; then
  TESTS+=("${OTLP_TESTS[@]}")
else
  echo "Note: DASH0_OTLP_URL is not configured; skipping OTLP round-trip tests."
  echo
  SKIPPED=$((SKIPPED + ${#OTLP_TESTS[@]}))
fi

for script in "${TESTS[@]}"; do

  name="$(basename "$script" .sh)"
  echo "========================================"
  echo "Running: $name"
  echo "========================================"
  if bash "$script"; then
    PASSED=$((PASSED + 1))
  else
    status=$?
    if [ "$status" -eq 77 ]; then
      SKIPPED=$((SKIPPED + 1))
    else
      FAILED=$((FAILED + 1))
      FAILURES+=("$name")
    fi
  fi
  echo
done

echo "========================================"
if [ "$SKIPPED" -gt 0 ]; then
  echo "Results: $PASSED passed, $FAILED failed, $SKIPPED skipped"
else
  echo "Results: $PASSED passed, $FAILED failed"
fi
if [ "$FAILED" -gt 0 ]; then
  echo "Failures:"
  for f in "${FAILURES[@]}"; do
    echo "  - $f"
  done
  exit 1
fi
echo "All tests passed!"
