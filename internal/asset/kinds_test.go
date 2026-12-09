package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A kind that apply accepts in validation but lacks a behavior would fail
// only when a user runs the command that needs it.
func TestKinds_EveryValidKindHasEveryBehavior(t *testing.T) {
	for _, kind := range ValidKinds {
		behavior, ok := kinds[kind]
		require.Truef(t, ok, "kind %q is in ValidKinds but not in kinds", kind)
		assert.NotEmptyf(t, behavior.displayName, "kind %q has no display name", kind)
		assert.NotNilf(t, behavior.decodeHeader, "kind %q has no header decoder", kind)
		assert.NotNilf(t, behavior.apply, "kind %q has no apply", kind)
		assert.NotNilf(t, behavior.plan, "kind %q has no plan", kind)
		// internal/apply deletes a whole PrometheusRule, because it needs the
		// alerts and declared check rule ids from the --since plan.
		if kind != "prometheusrule" {
			assertDeletes(t, kind)
		}
	}
	// Not in ValidKinds: --since deletes it when a CRD loses its recording rules.
	assertDeletes(t, "recordingrule")
}

func assertDeletes(t *testing.T, kind string) {
	t.Helper()
	behavior, ok := DeleteBehaviorOf(kind)
	if assert.Truef(t, ok, "kind %q has no --since delete", kind) {
		assert.NotNilf(t, behavior.Delete, "kind %q has a --since delete without Delete", kind)
	}
}

// The document does not parse, so no kind reaches the API.
func TestApplyDocument_AppliesEveryValidKind(t *testing.T) {
	for _, kind := range ValidKinds {
		t.Run(kind, func(t *testing.T) {
			_, err := ApplyDocument(context.Background(), nil, Document{Kind: kind, Raw: []byte("{")}, nil)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "unsupported kind")
		})
	}
}
