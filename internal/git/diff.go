package git

import (
	"slices"
	"sort"

	"github.com/dash0hq/dash0-cli/internal/asset"
)

// Deletion is one asset --since determined must be deleted: its identifier
// was present in the "before" Snapshot (git, at <ref>) and is absent from
// the "after" Snapshot (current disk contents).
type Deletion struct {
	Kind       string
	Identifier string
	// Path is the path the asset was found at in the "before" snapshot,
	// kept for diagnostic/logging purposes only — deletion is dispatched by
	// (Kind, Identifier), never by path.
	Path string
	// Alias is the origin of a routed document whose Identifier is its id
	// (see asset.ExtractDeleteFallbacks). apply writes at the id when it
	// exists, else at the origin, so the delete falls back to the origin.
	Alias string
	// InferredOriginName is the metadata.name of a routed document that named
	// only a dash0.com/id. apply created it by its inferred origin when the id was
	// not found, so the delete falls back to that origin.
	InferredOriginName string
	// InferredOriginKept reports that the current input has a document of the
	// same kind and name without an origin. apply can write that document at
	// the same inferred origin, so the delete must not fall back to it.
	InferredOriginKept bool
	// IdentifiedByIDOnly reports that the deleted document carried only
	// dash0.com/id, for a kind where that needs a warning; see
	// asset.IdentifiedByIDOnly.
	IdentifiedByIDOnly bool
	// PrometheusAlerts carries every alerting rule the CRD had at the
	// "before" snapshot, when Kind is "prometheusrule" (nil for every other
	// kind, and for a CRD with zero or one alert). A CRD with two or more
	// alerts has each alert's real check rule living at its own derived id
	// (asset.DeriveAlertCheckRuleID), not at the CRD's literal Identifier --
	// the delete dispatch needs this list to compute and delete each of
	// those derived ids individually, since Identifier alone only ever
	// named a check rule for a single-alert CRD.
	PrometheusAlerts []asset.PrometheusAlertName
	// PrometheusHadRecordingRule reports that the CRD had a recording rule at
	// the "before" snapshot, when Kind is "prometheusrule". The preview needs
	// it to list that deletion once it lists a multi-alert CRD per alert.
	PrometheusHadRecordingRule bool
	// Name is the display name of an alert or the recording rules of a
	// PrometheusRule without an identifier, which share one Path. "" means
	// SincePlan.Names has it.
	Name string
	// AtInferredOrigin reports that Identifier is the inferred origin of a
	// document without an identifier. An asset that an earlier dash0 version
	// created, or that was applied with another dataset, is not there.
	AtInferredOrigin bool
}

// RoutedFallback returns the alternate key for a removed asset when its ID
// is absent. An inferred origin still declared by the current input is kept.
func (d Deletion) RoutedFallback(dataset *string, declared map[string]bool) (key string, kept bool) {
	if d.Alias != "" {
		return d.Alias, d.InferredOriginKept
	}
	if d.InferredOriginName == "" || d.InferredOriginKept {
		return "", d.InferredOriginKept
	}
	key = asset.InferKindOrigin(d.Kind, d.InferredOriginName, dataset)
	if declared[key] {
		return "", true
	}
	return key, false
}

// AlertDeletion is a single PrometheusRule alerting rule that disappeared
// from a CRD that otherwise still exists (its own CRD-level identifier is
// present in both snapshots). Detected by (group, alert) name, since the
// CRD's shared identifier cannot distinguish between the alerts it contains.
type AlertDeletion struct {
	// CRDIdentifier is the surviving CRD's own identifier, informational
	// only — dispatch resolves the check rule to delete by name (see
	// PrometheusAlertName.CheckRuleName), not by this identifier.
	CRDIdentifier string
	asset.PrometheusAlertName
}

// DeletionPlan is the result of diffing two Snapshots: everything --since
// determined must be deleted, plus the set of deleted documents that had no
// stable identifier at all (which must fail the whole run rather than be
// silently skipped or silently applied).
type DeletionPlan struct {
	ByIdentifier []Deletion
	AlertsByName []AlertDeletion
	NoIdentifier []string
}

// IsEmpty reports whether the plan calls for no deletions and has no
// no-identifier failures to surface.
func (p DeletionPlan) IsEmpty() bool {
	return len(p.ByIdentifier) == 0 && len(p.AlertsByName) == 0 && len(p.NoIdentifier) == 0
}

// Diff compares before (the Snapshot at <ref>) against after (the Snapshot
// of current disk contents) and returns everything that must be deleted.
// This is a pure two-point comparison — an asset created and deleted again
// between <ref> and now is invisible to it, by design (see design.md).
func Diff(before, after Snapshot) DeletionPlan {
	var plan DeletionPlan

	for key, path := range before.Identifiers {
		if survives(before, after, key) {
			continue
		}
		_, atInferredOrigin := before.Inferred[key]
		deletion := Deletion{
			Kind:               key.Kind,
			Identifier:         key.Identifier,
			Path:               path,
			Alias:              before.Aliases[key],
			InferredOriginName: before.InferredOriginNames[key],
			InferredOriginKept: after.InferredOriginDocuments[IdentifierKey{Kind: asset.InferredOriginKind(key.Kind), Identifier: before.InferredOriginNames[key]}],
			IdentifiedByIDOnly: before.IdentifiedByIDOnly[key],
			Name:               before.Inferred[key],
			AtInferredOrigin:   atInferredOrigin,
		}
		if key.Kind == "prometheusrule" {
			deletion.PrometheusAlerts = before.PrometheusAlertsByIdentifier[key.Identifier]
			deletion.PrometheusHadRecordingRule = before.PrometheusRecordingRoleByIdentifier[key.Identifier]
		}
		plan.ByIdentifier = append(plan.ByIdentifier, deletion)
	}

	// A PrometheusRule CRD that survives (its own identifier is present in
	// both snapshots) can still lose its recording-rule role entirely --
	// e.g. its last `record:` entry removed while an `alert:` entry keeps
	// the CRD's identifier alive. Unlike alerting rules, recording rules
	// have no per-item identity to diff by (Dash0 models a CRD's recording
	// rules as one server-side resource), so this is a coarse
	// presence/absence check rather than a name-based diff like AlertsByName
	// below. A CRD whose identifier disappeared entirely is skipped here:
	// deletePrometheusRuleCRD already attempts the recording-rules endpoint
	// unconditionally for a whole-CRD deletion, so adding a second entry
	// for the same identifier would just double-delete it.
	for identifier, hadRecordingRule := range before.PrometheusRecordingRoleByIdentifier {
		if !hadRecordingRule {
			continue
		}
		hasRecordingRuleNow, crdSurvives := after.PrometheusRecordingRoleByIdentifier[identifier]
		if !crdSurvives || hasRecordingRuleNow {
			continue
		}
		crd := IdentifierKey{Kind: "prometheusrule", Identifier: identifier}
		plan.ByIdentifier = append(plan.ByIdentifier, Deletion{
			Kind:               "recordingrule",
			Identifier:         identifier,
			Path:               before.Identifiers[crd],
			Alias:              before.Aliases[crd],
			InferredOriginName: before.InferredOriginNames[crd],
		})
	}

	for identifier, beforeAlerts := range before.PrometheusAlertsByIdentifier {
		afterAlerts, crdSurvives := after.PrometheusAlertsByIdentifier[identifier]
		if !crdSurvives {
			// Whole CRD deletion is already covered by the Identifiers loop
			// above.
			continue
		}
		afterSet := make(map[asset.PrometheusAlertName]bool, len(afterAlerts))
		for _, name := range afterAlerts {
			afterSet[name] = true
		}
		// An alert's id depends on its sibling count, so moving the CRD between
		// one alert and many relocates a survivor. apply writes the new
		// address and leaves the old one live.
		occupiedNow := asset.CheckRuleIDsOccupiedByCRD(identifier, afterAlerts)
		occupiedBefore := asset.CheckRuleIDsOccupiedByCRD(identifier, beforeAlerts)
		crd := IdentifierKey{Kind: "prometheusrule", Identifier: identifier}
		for i, name := range beforeAlerts {
			if !afterSet[name] {
				plan.AlertsByName = append(plan.AlertsByName, AlertDeletion{
					CRDIdentifier:       identifier,
					PrometheusAlertName: name,
				})
				continue
			}
			if id := occupiedBefore[i]; !slices.Contains(occupiedNow, id) {
				// apply wrote the alert at its id, found or not.
				plan.ByIdentifier = append(plan.ByIdentifier, Deletion{Kind: "checkrule", Identifier: id, Path: before.Identifiers[crd]})
			}
		}
	}
	sort.Slice(plan.ByIdentifier, func(i, j int) bool {
		if plan.ByIdentifier[i].Kind != plan.ByIdentifier[j].Kind {
			return plan.ByIdentifier[i].Kind < plan.ByIdentifier[j].Kind
		}
		return plan.ByIdentifier[i].Identifier < plan.ByIdentifier[j].Identifier
	})

	sort.Slice(plan.AlertsByName, func(i, j int) bool {
		a, b := plan.AlertsByName[i], plan.AlertsByName[j]
		if a.CRDIdentifier != b.CRDIdentifier {
			return a.CRDIdentifier < b.CRDIdentifier
		}
		return a.CheckRuleName() < b.CheckRuleName()
	})

	// A no-identifier document carries no id/origin to track across
	// snapshots, so file existence is the finest-grained signal available —
	// but that signal must be file-existence-AND-count, not file-existence
	// alone: a no-identifier document removed from a multi-document file
	// that otherwise survives is just as much a deletion design.md says must
	// never be silently skipped as one whose whole file disappeared.
	beforeDocPathsByFile := map[string][]string{}
	for docPath, doc := range before.NoIdentifier {
		beforeDocPathsByFile[doc.FilePath] = append(beforeDocPathsByFile[doc.FilePath], docPath)
	}
	afterCountByFile := map[string]int{}
	for _, doc := range after.NoIdentifier {
		afterCountByFile[doc.FilePath]++
	}
	for filePath, docPaths := range beforeDocPathsByFile {
		sort.Strings(docPaths)
		if !after.Paths[filePath] {
			// The whole file is gone; every no-identifier document in it
			// counts as deleted.
			plan.NoIdentifier = append(plan.NoIdentifier, docPaths...)
			continue
		}
		survivingCount := afterCountByFile[filePath]
		if survivingCount < len(docPaths) {
			// Some no-identifier document(s) vanished from this
			// otherwise-surviving file. Which exact document(s) can't be
			// known — no-identifier documents have nothing to correlate by
			// besides file path and count — so the trailing docPaths (by
			// the file's original doc-index order) are reported as a
			// deterministic, stable choice.
			plan.NoIdentifier = append(plan.NoIdentifier, docPaths[survivingCount:]...)
		}
	}
	sort.Strings(plan.NoIdentifier)

	return plan
}

// survives reports whether the asset behind key is still declared in after,
// under its identifier or its alias, in either snapshot. A dashboard file
// that gains an origin keeps its server id as the alias, and apply updates the
// same dashboard, so the old id is not a deletion.
//
// apply upserts Dashboard, EphemeralDashboard, and PersesDashboard documents
// through the same dashboard import (see asset.ApplyDocument), and
// the API keeps all three under one identifier, so a file re-authored from one
// of these kinds to another under the same identifier is still the same live
// dashboard, not a deletion. The key keeps its own
// kind, so a real deletion is still reported under the spelling it had.
func survives(before, after Snapshot, key IdentifierKey) bool {
	names := []string{key.Identifier}
	if alias := before.Aliases[key]; alias != "" {
		names = append(names, alias)
	}
	for _, kind := range sameAssetKinds(key.Kind) {
		// An id-only document in after is written at its inferred origin when
		// its id is not found.
		// ponytail: when the id is found, the asset at the inferred origin is left
		// behind; reading the id would need the API, which --since's plan never calls.
		if _, ok := after.Inferred[IdentifierKey{Kind: kind, Identifier: key.Identifier}]; ok {
			return true
		}
		for _, name := range names {
			if declares(after, IdentifierKey{Kind: kind, Identifier: name}) {
				return true
			}
		}
	}
	return false
}

// declares reports whether snapshot names key as an identifier or an alias.
// ponytail: linear scan of aliases per lookup, fine for a repo's asset count.
func declares(snapshot Snapshot, key IdentifierKey) bool {
	if _, ok := snapshot.Identifiers[key]; ok {
		return true
	}
	for aliasOf, alias := range snapshot.Aliases {
		if aliasOf.Kind == key.Kind && alias == key.Identifier {
			return true
		}
	}
	return false
}

var dashboardKinds = []string{"dashboard", "ephemeraldashboard", "persesdashboard"}

// sameAssetKinds returns the kinds whose documents write the same asset as a
// document of kind.
func sameAssetKinds(kind string) []string {
	if slices.Contains(dashboardKinds, kind) {
		return dashboardKinds
	}
	return []string{kind}
}
