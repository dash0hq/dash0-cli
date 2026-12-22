package metrics

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveStep(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name, from, to, step, want string
	}{
		{"default range gets a 1m step", "now-1h", "now", "", "60s"},
		{"24 hours get a 24m step", "now-24h", "now", "", "1440s"},
		{"a short range gets at least 1s", "now-10s", "now", "", "1s"},
		{"a range that does not divide evenly rounds up", "now-61s", "now", "", "2s"},
		{"absolute times", "2026-12-22T10:00:00.000Z", "2026-12-22T11:00:00.000Z", "", "60s"},
		{"an explicit step is sent as given", "now-24h", "now", "1h", "1h"},
		{"a number of seconds", "now-1h", "now", "30", "30"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveStep(tc.from, tc.to, tc.step, now)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestResolveStep_Rejects(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name, from, to, step, wantErr string
	}{
		{"from after to", "now", "now-1h", "", "--from (now) must be before --to (now-1h)"},
		{"from equals to", "now-1h", "now-1h", "", "must be before"},
		{"a step that is not a duration", "now-1h", "now", "hourly", `invalid --step "hourly"`},
		{"a zero step", "now-1h", "now", "0s", "greater than zero"},
		{"a negative step", "now-1h", "now", "-5m", "greater than zero"},
		{"a from that cannot be parsed", "yesterday", "now", "", `invalid --from "yesterday"`},
		{"a day unit, which Go durations lack", "now-1d", "now", "", `invalid --from "now-1d"`},
		{"a to that cannot be parsed", "now-1h", "soon", "", `invalid --to "soon"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resolveStep(tc.from, tc.to, tc.step, now)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}
