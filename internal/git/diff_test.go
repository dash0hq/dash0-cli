package git

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiff_WholeFileDeletion(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "dashboard", Identifier: "id-1"}] = "dashboard.yaml"
	before.Paths["dashboard.yaml"] = true

	after := newSnapshot()

	plan := Diff(before, after)
	require.Len(t, plan.ByIdentifier, 1)
	assert.Equal(t, Deletion{Kind: "dashboard", Identifier: "id-1", Path: "dashboard.yaml"}, plan.ByIdentifier[0])
	assert.Empty(t, plan.AlertsByName)
	assert.Empty(t, plan.NoIdentifier)
	assert.False(t, plan.IsEmpty())
}

func TestDiff_NoChangeWhenIdentifierSurvives(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "dashboard", Identifier: "id-1"}] = "dashboard.yaml"

	after := newSnapshot()
	after.Identifiers[IdentifierKey{Kind: "dashboard", Identifier: "id-1"}] = "renamed.yaml"

	plan := Diff(before, after)
	assert.True(t, plan.IsEmpty(), "identifier survived under a different path — not a deletion")
}

func TestDiff_PrometheusAlertPartialRemoval(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	before.PrometheusAlertsByIdentifier["crd-1"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "A"},
		{GroupName: "g", AlertName: "B"},
	}

	after := newSnapshot()
	after.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	after.PrometheusAlertsByIdentifier["crd-1"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "A"},
	}

	plan := Diff(before, after)
	require.Len(t, plan.AlertsByName, 1)
	assert.Equal(t, "crd-1", plan.AlertsByName[0].CRDIdentifier)
	assert.Equal(t, "g - B", plan.AlertsByName[0].CheckRuleName())
	// The survivor moves from its derived id back to the literal one, so the
	// derived id is abandoned and apply's write there would leave a duplicate.
	require.Len(t, plan.ByIdentifier, 1)
	assert.Equal(t, Deletion{Kind: "checkrule", Identifier: "crd-1--g-a", Path: "rules.yaml"}, plan.ByIdentifier[0])
}

// TestDiff_PrometheusRecordingRoleDroppedWhileCRDSurvives is a regression
// test for a bug where a PrometheusRule CRD losing its last recording rule
// (while an alerting rule kept the CRD's identifier alive) produced no
// deletion signal at all: applyPrometheusRule simply stops calling
// ImportRecordingRule once RecordingOnlyPrometheusRule returns nil, so the
// recording rule created back when the CRD still had a record is left
// stale in Dash0 forever, and --since reported "no deletions" -- a false
// all-clear on a state that no longer matches git. Unlike alerting rules
// (tracked per-alert by name via PrometheusAlertsByIdentifier/AlertsByName),
// recording rules have no per-item identity, so this is a coarse
// presence/absence signal, surfaced as a "recordingrule"-kind entry in
// ByIdentifier rather than a new AlertsByName-shaped slice.
func TestDiff_PrometheusRecordingRoleDroppedWhileCRDSurvives(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	before.PrometheusRecordingRoleByIdentifier["crd-1"] = true

	after := newSnapshot()
	after.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	after.PrometheusRecordingRoleByIdentifier["crd-1"] = false

	plan := Diff(before, after)
	require.Len(t, plan.ByIdentifier, 1)
	assert.Equal(t, Deletion{Kind: "recordingrule", Identifier: "crd-1", Path: "rules.yaml"}, plan.ByIdentifier[0])
}

// TestDiff_PrometheusRecordingRoleSurvivesIsNotADeletion pins the negative
// case: a CRD that still has a recording rule in both snapshots must not
// produce any "recordingrule" deletion entry.
func TestDiff_PrometheusRecordingRoleSurvivesIsNotADeletion(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	before.PrometheusRecordingRoleByIdentifier["crd-1"] = true

	after := newSnapshot()
	after.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	after.PrometheusRecordingRoleByIdentifier["crd-1"] = true

	plan := Diff(before, after)
	assert.True(t, plan.IsEmpty())
}

// TestDiff_PrometheusWholeCRDDeletionSkipsRecordingRoleCheck is a regression
// test for a bug where a whole-CRD deletion (identifier gone entirely, not
// just its recording role) would double-report the recording rule: once as
// the "prometheusrule"-kind whole-CRD entry (whose dispatch,
// deletePrometheusRuleCRD, already attempts DeleteRecordingRule
// unconditionally) and again as a standalone "recordingrule"-kind entry,
// which would call DeleteRecordingRule a second, redundant time.
func TestDiff_PrometheusWholeCRDDeletionSkipsRecordingRoleCheck(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	before.PrometheusRecordingRoleByIdentifier["crd-1"] = true

	after := newSnapshot()

	plan := Diff(before, after)
	require.Len(t, plan.ByIdentifier, 1)
	assert.Equal(t, "prometheusrule", plan.ByIdentifier[0].Kind)
}

func TestDiff_PrometheusWholeCRDDeletionSkipsAlertCheck(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	before.PrometheusAlertsByIdentifier["crd-1"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "A"},
	}

	after := newSnapshot()

	plan := Diff(before, after)
	require.Len(t, plan.ByIdentifier, 1)
	assert.Equal(t, "prometheusrule", plan.ByIdentifier[0].Kind)
	assert.Empty(t, plan.AlertsByName, "whole-CRD deletion must not also be reported as an alert removal")
}

// TestDiff_PrometheusWholeCRDDeletionCarriesAlertNames is a regression test
// for a bug where a whole-CRD deletion's Deletion entry carried only the
// CRD's own identifier, with no way for the delete dispatch to know the
// CRD's alerts each got their own derived check-rule id (see
// asset.DeriveAlertCheckRuleID) once the CRD has two or more of them --
// dispatch had no choice but to (wrongly) delete by the literal identifier
// alone, missing every alert's real check rule entirely.
func TestDiff_PrometheusWholeCRDDeletionCarriesAlertNames(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	before.PrometheusAlertsByIdentifier["crd-1"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "A"},
		{GroupName: "g", AlertName: "B"},
	}

	after := newSnapshot()

	plan := Diff(before, after)
	require.Len(t, plan.ByIdentifier, 1)
	assert.Equal(t, []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "A"},
		{GroupName: "g", AlertName: "B"},
	}, plan.ByIdentifier[0].PrometheusAlerts)
}

// TestDiff_NonPrometheusRuleDeletionHasNoAlerts pins that PrometheusAlerts
// is only ever populated for kind "prometheusrule", never accidentally
// carried over for an unrelated kind that happens to share PrometheusAlertsByIdentifier's
// map (it doesn't, but the zero-value contract is worth pinning directly).
func TestDiff_NonPrometheusRuleDeletionHasNoAlerts(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "dashboard", Identifier: "id-1"}] = "dashboard.yaml"

	after := newSnapshot()

	plan := Diff(before, after)
	require.Len(t, plan.ByIdentifier, 1)
	assert.Empty(t, plan.ByIdentifier[0].PrometheusAlerts)
}

func TestDiff_NoIdentifierFileDeleted(t *testing.T) {
	before := newSnapshot()
	before.NoIdentifier["orphan.yaml"] = NoIdentifierDoc{Kind: "dashboard", FilePath: "orphan.yaml"}
	before.Paths["orphan.yaml"] = true

	after := newSnapshot()

	plan := Diff(before, after)
	require.Len(t, plan.NoIdentifier, 1)
	assert.Equal(t, "orphan.yaml", plan.NoIdentifier[0])
}

func TestDiff_NoIdentifierFileSurvivesIsNotADeletion(t *testing.T) {
	before := newSnapshot()
	before.NoIdentifier["orphan.yaml"] = NoIdentifierDoc{Kind: "dashboard", FilePath: "orphan.yaml"}
	before.Paths["orphan.yaml"] = true

	after := newSnapshot()
	// The document itself survives, not just the file path — this is what a
	// real BuildSnapshotFromRef/BuildSnapshotFromDisk pass would produce for
	// an untouched no-identifier document.
	after.NoIdentifier["orphan.yaml"] = NoIdentifierDoc{Kind: "dashboard", FilePath: "orphan.yaml"}
	after.Paths["orphan.yaml"] = true

	plan := Diff(before, after)
	assert.True(t, plan.IsEmpty())
}

func TestDiff_NoIdentifierMultiDocumentUsesFilePathNotDocPath(t *testing.T) {
	// Regression test: a no-identifier document that is the 2nd+ document in
	// a multi-document file is keyed as "file.yaml#1" in one snapshot, but
	// could just as well be keyed "file.yaml" (index 0) in the other if the
	// file's document order shifted — e.g. an earlier document in the same
	// file was removed, re-indexing everything after it. The document itself
	// still survives, just under a different docPath, so this must not be
	// misreported as a deletion; Diff's per-file document *count* comparison
	// (not exact docPath string matching) is what makes that work.
	before := newSnapshot()
	before.NoIdentifier["combined.yaml#1"] = NoIdentifierDoc{Kind: "dashboard", FilePath: "combined.yaml"}
	before.Paths["combined.yaml"] = true

	after := newSnapshot()
	after.NoIdentifier["combined.yaml"] = NoIdentifierDoc{Kind: "dashboard", FilePath: "combined.yaml"}
	after.Paths["combined.yaml"] = true

	plan := Diff(before, after)
	assert.True(t, plan.IsEmpty())
}

// TestDiff_NoIdentifierDocRemovedFromSurvivingMultiDocFile is a regression
// test for a bug where a no-identifier document removed from a file that
// otherwise survives produced no signal at all: Diff's old check only
// compared file existence (after.Paths[doc.FilePath]), so as long as the
// file was still there — regardless of how many of its documents remained —
// nothing was ever reported. design.md's invariant is that a disappearing
// no-identifier document must always fail the run loudly, so a per-file
// count comparison is required, not just existence.
func TestDiff_NoIdentifierDocRemovedFromSurvivingMultiDocFile(t *testing.T) {
	before := newSnapshot()
	// Two no-identifier documents in the same file, plus one identified View
	// that survives untouched.
	before.NoIdentifier["combined.yaml"] = NoIdentifierDoc{Kind: "dashboard", FilePath: "combined.yaml"}
	before.NoIdentifier["combined.yaml#1"] = NoIdentifierDoc{Kind: "dashboard", FilePath: "combined.yaml"}
	before.Identifiers[IdentifierKey{Kind: "view", Identifier: "keep-id"}] = "combined.yaml#2"
	before.Paths["combined.yaml"] = true

	after := newSnapshot()
	// Only one no-identifier document survives; the View survives too.
	after.NoIdentifier["combined.yaml"] = NoIdentifierDoc{Kind: "dashboard", FilePath: "combined.yaml"}
	after.Identifiers[IdentifierKey{Kind: "view", Identifier: "keep-id"}] = "combined.yaml#1"
	after.Paths["combined.yaml"] = true

	plan := Diff(before, after)
	require.Len(t, plan.NoIdentifier, 1, "one of the two no-identifier documents vanished from the surviving file and must be reported")
	assert.Equal(t, "combined.yaml#1", plan.NoIdentifier[0])
	assert.Empty(t, plan.ByIdentifier, "the surviving View must not be affected")
}

func TestDiff_EmptyWhenBothSnapshotsEmpty(t *testing.T) {
	plan := Diff(newSnapshot(), newSnapshot())
	assert.True(t, plan.IsEmpty())
}

func TestDiff_ByIdentifierSortOrder(t *testing.T) {
	// Four deletions across three kinds, with two identifiers sharing the
	// same "dashboard" kind, so the sort must break ties on Identifier
	// rather than stopping at the Kind comparison. Map iteration order is
	// randomized on every run, so this alone is enough to exercise both
	// branches of the comparator regardless of insertion order.
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "view", Identifier: "z"}] = "view.yaml"
	before.Identifiers[IdentifierKey{Kind: "dashboard", Identifier: "b"}] = "dashboard-b.yaml"
	before.Identifiers[IdentifierKey{Kind: "dashboard", Identifier: "a"}] = "dashboard-a.yaml"
	before.Identifiers[IdentifierKey{Kind: "checkrule", Identifier: "m"}] = "checkrule.yaml"

	after := newSnapshot()

	plan := Diff(before, after)
	require.Len(t, plan.ByIdentifier, 4)
	assert.Equal(t, []Deletion{
		{Kind: "checkrule", Identifier: "m", Path: "checkrule.yaml"},
		{Kind: "dashboard", Identifier: "a", Path: "dashboard-a.yaml"},
		{Kind: "dashboard", Identifier: "b", Path: "dashboard-b.yaml"},
		{Kind: "view", Identifier: "z", Path: "view.yaml"},
	}, plan.ByIdentifier)
}

func TestDiff_AlertsByNameSortOrder(t *testing.T) {
	// Two surviving CRDs, each losing alerts, with "crd-2" losing two so the
	// sort must break ties on CheckRuleName within the same CRDIdentifier.
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules1.yaml"
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-2"}] = "rules2.yaml"
	before.PrometheusAlertsByIdentifier["crd-1"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "B"},
		{GroupName: "g", AlertName: "A"},
	}
	before.PrometheusAlertsByIdentifier["crd-2"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "Z"},
		{GroupName: "g", AlertName: "A"},
	}

	after := newSnapshot()
	after.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules1.yaml"
	after.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-2"}] = "rules2.yaml"
	after.PrometheusAlertsByIdentifier["crd-1"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "A"},
	}
	after.PrometheusAlertsByIdentifier["crd-2"] = nil

	plan := Diff(before, after)
	require.Len(t, plan.AlertsByName, 3)
	names := make([]string, len(plan.AlertsByName))
	crds := make([]string, len(plan.AlertsByName))
	for i, d := range plan.AlertsByName {
		names[i] = d.CheckRuleName()
		crds[i] = d.CRDIdentifier
	}
	assert.Equal(t, []string{"crd-1", "crd-2", "crd-2"}, crds)
	assert.Equal(t, []string{"g - B", "g - A", "g - Z"}, names)
}

// TestDiff_PrometheusAlertThresholdCrossing_OneToMany covers the other
// direction: both alerts move to derived ids, abandoning the literal one.
func TestDiff_PrometheusAlertThresholdCrossing_OneToMany(t *testing.T) {
	before := newSnapshot()
	before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	before.PrometheusAlertsByIdentifier["crd-1"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "A"},
	}

	after := newSnapshot()
	after.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
	after.PrometheusAlertsByIdentifier["crd-1"] = []asset.PrometheusAlertName{
		{GroupName: "g", AlertName: "A"},
		{GroupName: "g", AlertName: "B"},
	}

	plan := Diff(before, after)
	assert.Empty(t, plan.AlertsByName, "no alert was removed")
	require.Len(t, plan.ByIdentifier, 1)
	assert.Equal(t, Deletion{Kind: "checkrule", Identifier: "crd-1", Path: "rules.yaml"}, plan.ByIdentifier[0])
}

// TestDiff_PrometheusAlertNoAbandonedAddress pins the cases where no survivor
// changes address.
func TestDiff_PrometheusAlertNoAbandonedAddress(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after []asset.PrometheusAlertName
	}{
		{
			name:   "three alerts down to two, both derived",
			before: []asset.PrometheusAlertName{{GroupName: "g", AlertName: "A"}, {GroupName: "g", AlertName: "B"}, {GroupName: "g", AlertName: "C"}},
			after:  []asset.PrometheusAlertName{{GroupName: "g", AlertName: "A"}, {GroupName: "g", AlertName: "B"}},
		},
		{
			// Survives as recording-rule-only; the alert goes by name.
			name:   "one alert down to none, both literal",
			before: []asset.PrometheusAlertName{{GroupName: "g", AlertName: "A"}},
			after:  nil,
		},
		{
			// Nothing was at the literal id to reclaim.
			name:   "no alerts up to two",
			before: nil,
			after:  []asset.PrometheusAlertName{{GroupName: "g", AlertName: "A"}, {GroupName: "g", AlertName: "B"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := newSnapshot()
			before.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
			before.PrometheusAlertsByIdentifier["crd-1"] = tc.before

			after := newSnapshot()
			after.Identifiers[IdentifierKey{Kind: "prometheusrule", Identifier: "crd-1"}] = "rules.yaml"
			after.PrometheusAlertsByIdentifier["crd-1"] = tc.after

			assert.Empty(t, Diff(before, after).ByIdentifier)
		})
	}
}

// A routed document is keyed by its id, with its origin as the alias, so
// adding or removing one of the two labels keeps the asset.
func TestDiff_RoutedDocumentThatGainsOrDropsALabelIsNotADeletion(t *testing.T) {
	documents := map[string]string{
		"both":   "    dash0.com/id: i\n    dash0.com/origin: o\n",
		"id":     "    dash0.com/id: i\n",
		"origin": "    dash0.com/origin: o\n",
	}
	for _, kind := range []string{"Dashboard", "Dash0Team", "Dash0NotificationChannel", "Dash0TimeSeriesAggregation", "Dash0SpamFilter"} {
		for _, change := range [][2]string{{"both", "id"}, {"both", "origin"}, {"id", "both"}, {"origin", "both"}} {
			t.Run(kind+"/"+change[0]+"->"+change[1], func(t *testing.T) {
				snapshot := func(labels string) Snapshot {
					snap := newSnapshot()
					doc := "kind: " + kind + "\nmetadata:\n  name: n\n  labels:\n" + labels
					require.NoError(t, ingestDocuments(&snap, "a.yaml", []byte(doc), nil))
					return snap
				}
				plan := Diff(snapshot(documents[change[0]]), snapshot(documents[change[1]]))
				assert.Empty(t, plan.ByIdentifier)
			})
		}
	}
}

// An AutoMerge settings file that only switches between naming its repository by
// slug and by id, or only changes the slug's case, still names the same repository.
func TestDiff_DarkplaneRepositorySettingsSwitchingBetweenSlugAndIDIsNotADeletion(t *testing.T) {
	documents := map[string]string{
		"slug":       "  name: acme/api\n",
		"upper slug": "  name: Acme/API\n",
		"id":         "  name: acme/api\n  labels:\n    dash0.com/id: repo-1\n",
		"upper id":   "  name: Acme/API\n  labels:\n    dash0.com/id: repo-1\n",
	}
	for _, change := range [][2]string{{"slug", "id"}, {"id", "slug"}, {"slug", "upper slug"}, {"upper id", "slug"}, {"upper slug", "id"}} {
		t.Run(change[0]+"->"+change[1], func(t *testing.T) {
			snapshot := func(metadata string) Snapshot {
				snap := newSnapshot()
				doc := "apiVersion: dash0.com/v1alpha1\nkind: DarkplaneRepositorySettings\nmetadata:\n" + metadata + "spec:\n  botMode: auto_approve\n"
				require.NoError(t, ingestDocuments(&snap, "a.yaml", []byte(doc), nil))
				return snap
			}
			plan := Diff(snapshot(documents[change[0]]), snapshot(documents[change[1]]))
			assert.Empty(t, plan.ByIdentifier)
		})
	}

	t.Run("a different repository is still a deletion", func(t *testing.T) {
		before, after := newSnapshot(), newSnapshot()
		doc := "apiVersion: dash0.com/v1alpha1\nkind: DarkplaneRepositorySettings\nmetadata:\n  name: %s\nspec:\n  botMode: auto_approve\n"
		require.NoError(t, ingestDocuments(&before, "a.yaml", []byte(fmt.Sprintf(doc, "acme/api")), nil))
		require.NoError(t, ingestDocuments(&after, "a.yaml", []byte(fmt.Sprintf(doc, "acme/web")), nil))
		plan := Diff(before, after)
		require.Len(t, plan.ByIdentifier, 1)
		assert.Equal(t, "acme/api", plan.ByIdentifier[0].Identifier)
	})
}

// A PersesDashboard and a Dashboard with the same metadata.name write the same
// inferred origin, so switching kinds keeps the asset there.
func TestDiff_PersesDashboardSwitchedToDashboardKeepsItsInferredOrigin(t *testing.T) {
	before := newSnapshot()
	require.NoError(t, ingestDocuments(&before, "dashboard.yaml", []byte(
		"apiVersion: perses.dev/v1alpha1\nkind: PersesDashboard\nmetadata:\n  name: checkout\n  labels:\n    dash0.com/id: old-id\nspec:\n  display:\n    name: Checkout\n"), nil))
	after := newSnapshot()
	require.NoError(t, ingestDocuments(&after, "dashboard.yaml", []byte(
		"kind: Dashboard\nmetadata:\n  name: checkout\nspec:\n  display:\n    name: Checkout\n"), nil))

	plan := Diff(before, after)

	require.Len(t, plan.ByIdentifier, 1)
	assert.Equal(t, "old-id", plan.ByIdentifier[0].Identifier)
	assert.True(t, plan.ByIdentifier[0].InferredOriginKept, "the Dashboard writes the origin the PersesDashboard fell back to")
}

// A PersesDashboard without an identifier that becomes a Dashboard with only
// an id writes the same inferred origin when the id is not found.
func TestDiff_PersesDashboardWithoutIdentifierSwitchedToDashboardWithAnIDKeepsItsInferredOrigin(t *testing.T) {
	before := newSnapshot()
	require.NoError(t, ingestDocuments(&before, "dashboard.yaml", []byte(
		"apiVersion: perses.dev/v1alpha1\nkind: PersesDashboard\nmetadata:\n  name: orders\nspec:\n  display:\n    name: Orders\n"), nil))
	after := newSnapshot()
	require.NoError(t, ingestDocuments(&after, "dashboard.yaml", []byte(
		"kind: Dashboard\nmetadata:\n  name: orders\n  labels:\n    dash0.com/id: new-id\nspec:\n  display:\n    name: Orders\n"), nil))

	plan := Diff(before, after)

	assert.True(t, plan.IsEmpty(), "got %+v", plan)
}

// When the id was not found, apply wrote the alert by the CRD's origin or its
// inferred origin, so the deletion of the abandoned id carries that fallback.
func TestDiff_PrometheusAlertThresholdCrossingDeletesAtTheID(t *testing.T) {
	alerts := func(names ...string) []byte {
		doc := "apiVersion: monitoring.coreos.com/v1\nkind: PrometheusRule\nmetadata:\n  name: rules\n  labels:\n    dash0.com/id: crd-1\n%s\nspec:\n  groups:\n    - name: g\n      rules:\n"
		for _, name := range names {
			doc += "        - alert: " + name + "\n          expr: up == 0\n"
		}
		return []byte(doc)
	}
	for _, tc := range []struct {
		name        string
		originLabel string
	}{
		{name: "explicit origin", originLabel: "    dash0.com/origin: crd-origin"},
		{name: "inferred origin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := newSnapshot(), newSnapshot()
			require.NoError(t, ingestDocuments(&before, "rules.yaml", []byte(fmt.Sprintf(string(alerts("A")), tc.originLabel)), nil))
			require.NoError(t, ingestDocuments(&after, "rules.yaml", []byte(fmt.Sprintf(string(alerts("A", "B")), tc.originLabel)), nil))

			plan := Diff(before, after)

			require.Len(t, plan.ByIdentifier, 1)
			assert.Equal(t, "crd-1", plan.ByIdentifier[0].Identifier)
			// apply writes an alert at its id whether or not it was found.
			assert.Empty(t, plan.ByIdentifier[0].Alias)
			assert.False(t, plan.ByIdentifier[0].InferredOriginKept)
		})
	}
}

// A document without an id or an origin is written at its inferred origin, so
// --since deletes it there instead of failing the run.
func TestDiff_DocumentWithoutIdentifierIsDeletedAtItsInferredOrigin(t *testing.T) {
	dataset := "prod"
	doc := func(kind, name, labels string) string {
		return "kind: " + kind + "\nmetadata:\n  name: " + name + "\n" + labels
	}
	snapshot := func(t *testing.T, docs ...string) Snapshot {
		snap := newSnapshot()
		for index, document := range docs {
			require.NoError(t, ingestDocuments(&snap, fmt.Sprintf("doc-%d.yaml", index), []byte(document), &dataset))
		}
		return snap
	}
	for _, kind := range []string{"View", "Dashboard", "SyntheticCheck", "Dash0Team", "Dash0NotificationChannel", "Dash0Skill"} {
		normalized := asset.NormalizeKind(kind)
		original := doc(kind, "checkout", "")
		origin := asset.InferKindOrigin(normalized, "checkout", &dataset)

		t.Run(kind+"/removed", func(t *testing.T) {
			plan := Diff(snapshot(t, original), snapshot(t))
			assert.Empty(t, plan.NoIdentifier)
			require.Len(t, plan.ByIdentifier, 1)
			assert.Equal(t, normalized, plan.ByIdentifier[0].Kind)
			assert.Equal(t, origin, plan.ByIdentifier[0].Identifier)
		})
		t.Run(kind+"/unchanged", func(t *testing.T) {
			assert.True(t, Diff(snapshot(t, original), snapshot(t, original)).IsEmpty())
		})
		t.Run(kind+"/renamed", func(t *testing.T) {
			plan := Diff(snapshot(t, original), snapshot(t, doc(kind, "payments", "")))
			require.Len(t, plan.ByIdentifier, 1)
			assert.Equal(t, origin, plan.ByIdentifier[0].Identifier)
		})
		t.Run(kind+"/gained an origin", func(t *testing.T) {
			plan := Diff(snapshot(t, original), snapshot(t, doc(kind, "checkout", "  labels:\n    dash0.com/origin: o\n")))
			require.Len(t, plan.ByIdentifier, 1)
			assert.Equal(t, origin, plan.ByIdentifier[0].Identifier)
		})
		t.Run(kind+"/gained only an id", func(t *testing.T) {
			// apply writes the inferred origin again when the id is not found.
			plan := Diff(snapshot(t, original), snapshot(t, doc(kind, "checkout", "  labels:\n    dash0.com/id: i\n")))
			assert.True(t, plan.IsEmpty(), "got %+v", plan)
		})
	}
}

func TestDiff_InferredOriginUsesTheRunDataset(t *testing.T) {
	staging := "staging"
	snap := newSnapshot()
	require.NoError(t, ingestDocuments(&snap, "a.yaml", []byte("kind: View\nmetadata:\n  name: checkout\n"), &staging))
	require.NoError(t, ingestDocuments(&snap, "b.yaml", []byte("kind: Dash0Team\nmetadata:\n  name: backend\n"), &staging))

	assert.Contains(t, snap.Identifiers, IdentifierKey{Kind: "view", Identifier: asset.InferOrigin("view", "checkout", "staging")})
	// Teams are organization-level, so their inferred origin has no dataset.
	assert.Contains(t, snap.Identifiers, IdentifierKey{Kind: "team", Identifier: asset.InferOrigin("team", "backend", "")})
}

// A dataset without a slug, an AWS metric scrape config without an id, and
// AutoMerge settings that name no repository have no inferred origin, so
// --since still cannot tell which asset they were.
func TestDiff_KindsWithoutAnInferredOriginStillFailWithoutAnIdentifier(t *testing.T) {
	for _, document := range []string{
		"apiVersion: dash0.com/v1alpha1\nkind: Dash0Dataset\nmetadata:\n  name: Staging\n",
		"apiVersion: dash0.com/v1alpha1\nkind: Dash0AwsMetricScrapeConfig\nmetadata:\n  name: prod\nspec:\n  namespaces: []\n",
		"apiVersion: dash0.com/v1alpha1\nkind: DarkplaneRepositorySettings\nmetadata:\n  labels:\n    team: platform\nspec:\n  botMode: auto_approve\n",
	} {
		before := newSnapshot()
		require.NoError(t, ingestDocuments(&before, "a.yaml", []byte(document), nil))
		plan := Diff(before, newSnapshot())
		assert.Equal(t, []string{"a.yaml"}, plan.NoIdentifier)
		assert.Empty(t, plan.ByIdentifier)
	}
}

// A PrometheusRule without an id or an origin writes each alert and its
// recording rules at their own inferred origins, so --since deletes each one
// there.
func TestDiff_PrometheusRuleWithoutIdentifierIsDeletedAtEachInferredOrigin(t *testing.T) {
	crd := func(record bool, alerts ...string) []byte {
		doc := "apiVersion: monitoring.coreos.com/v1\nkind: PrometheusRule\nmetadata:\n  name: rules\nspec:\n  groups:\n    - name: g\n      rules:\n"
		for _, alert := range alerts {
			doc += "        - alert: " + alert + "\n          expr: up == 0\n"
		}
		if record {
			doc += "        - record: r\n          expr: up\n"
		}
		return []byte(doc)
	}
	snapshot := func(t *testing.T, data []byte) Snapshot {
		snap := newSnapshot()
		if data != nil {
			require.NoError(t, ingestDocuments(&snap, "rules.yaml", data, nil))
		}
		return snap
	}
	alertOrigin := func(alert string) string {
		return asset.InferKindOrigin("prometheusrule", "rules\x00g - "+alert, nil)
	}
	recordingOrigin := asset.InferKindOrigin("recordingrule", "rules", nil)

	t.Run("removed", func(t *testing.T) {
		plan := Diff(snapshot(t, crd(true, "A", "B")), snapshot(t, nil))
		assert.Empty(t, plan.NoIdentifier)
		assert.Empty(t, plan.AlertsByName)
		assert.ElementsMatch(t, []Deletion{
			{Kind: "checkrule", Identifier: alertOrigin("A"), Path: "rules.yaml", Name: "g - A", AtInferredOrigin: true},
			{Kind: "checkrule", Identifier: alertOrigin("B"), Path: "rules.yaml", Name: "g - B", AtInferredOrigin: true},
			{Kind: "recordingrule", Identifier: recordingOrigin, Path: "rules.yaml", Name: "rules", AtInferredOrigin: true},
		}, plan.ByIdentifier)
	})
	t.Run("one alert removed", func(t *testing.T) {
		plan := Diff(snapshot(t, crd(false, "A", "B")), snapshot(t, crd(false, "A")))
		assert.Equal(t, []Deletion{{Kind: "checkrule", Identifier: alertOrigin("B"), Path: "rules.yaml", Name: "g - B", AtInferredOrigin: true}}, plan.ByIdentifier)
		assert.Empty(t, plan.AlertsByName)
	})
	t.Run("an alert added keeps the others where they are", func(t *testing.T) {
		assert.True(t, Diff(snapshot(t, crd(false, "A")), snapshot(t, crd(false, "A", "B"))).IsEmpty())
	})
	t.Run("recording rules removed", func(t *testing.T) {
		plan := Diff(snapshot(t, crd(true, "A")), snapshot(t, crd(false, "A")))
		assert.Equal(t, []Deletion{{Kind: "recordingrule", Identifier: recordingOrigin, Path: "rules.yaml", Name: "rules", AtInferredOrigin: true}}, plan.ByIdentifier)
	})
	t.Run("gained only an id", func(t *testing.T) {
		// apply creates an alert at its id when the id is not found, so the
		// alert at the inferred origin is abandoned. The recording rules still
		// fall back to their inferred origin.
		withID := []byte(strings.Replace(string(crd(true, "A")), "  name: rules\n", "  name: rules\n  labels:\n    dash0.com/id: crd-1\n", 1))
		plan := Diff(snapshot(t, crd(true, "A")), snapshot(t, withID))
		assert.Equal(t, []Deletion{{Kind: "checkrule", Identifier: alertOrigin("A"), Path: "rules.yaml", Name: "g - A", AtInferredOrigin: true}}, plan.ByIdentifier)
	})
}
