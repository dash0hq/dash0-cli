package asset

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Every kind decides whether `apply --since` warns before it deletes an id-only
// document, so a new kind fails here until it is added to this map.
func TestIDOnlyDeleteWarning_EveryKindDecides(t *testing.T) {
	warns := map[string]bool{
		"dashboard":                        false,
		"ephemeraldashboard":               false,
		"checkrule":                        false,
		"syntheticcheck":                   false,
		"slo":                              true,
		"view":                             false,
		"prometheusrule":                   false,
		"persesdashboard":                  false,
		"spamfilter":                       true,
		"notificationchannel":              false,
		"team":                             true,
		"timeseriesaggregation":            false,
		"dataset":                          false,
		"skill":                            false,
		"awsmetricscrapeconfig":            false,
		"awsloggroupinstrumentationpolicy": false,
		"generativeaievaluation":           true,
		"signaltometrics":                  true,
		"sampling":                         true,
		"telemetrytransformationrule":      false,
		"darkplanerepositorysettings":      false,
	}
	for _, kind := range ValidKinds {
		want, decided := warns[kind]
		if !assert.Truef(t, decided, "kind %q: add it to this map with whether it warns", kind) {
			continue
		}
		assert.Equalf(t, want, kinds[kind].idOnlyDelete != nil, "kind %q", kind)
		if want {
			assert.NotEmptyf(t, IDOnlyDeleteWarning(kind, `"name" (id)`), "kind %q", kind)
		}
	}
}

func TestIdentifiedByIDOnly(t *testing.T) {
	idOnly := []byte("kind: Dash0Team\nmetadata:\n  labels:\n    dash0.com/id: team-1\n")
	withOrigin := []byte("kind: Dash0Team\nmetadata:\n  labels:\n    dash0.com/id: team-1\n    dash0.com/origin: backend\n")

	got, err := IdentifiedByIDOnly("team", idOnly)
	assert.NoError(t, err)
	assert.True(t, got)

	got, err = IdentifiedByIDOnly("team", withOrigin)
	assert.NoError(t, err)
	assert.False(t, got)

	got, err = IdentifiedByIDOnly("view", idOnly)
	assert.NoError(t, err)
	assert.False(t, got, "a kind without the warning is never reported")

	_, err = IdentifiedByIDOnly("team", []byte("metadata: ["))
	assert.ErrorContains(t, err, "failed to determine team identifier source")
}
