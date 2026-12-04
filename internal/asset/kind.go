package asset

import (
	"slices"
	"strings"
)

// NormalizeKind lowercases kind, strips "-"/"_", and trims a leading "dash0"
// prefix, so callers can compare kind strings regardless of how they were
// cased or hyphenated in the source document (e.g. "Dash0Team" and "team"
// both normalize to "team").
func NormalizeKind(kind string) string {
	k := strings.ToLower(kind)
	k = strings.ReplaceAll(k, "-", "")
	k = strings.ReplaceAll(k, "_", "")
	return strings.TrimPrefix(k, "dash0")
}

// IsValidKind reports whether kind (in any casing/hyphenation NormalizeKind
// accepts) is one of the Dash0 asset kinds apply/create/--since know how to
// handle. Used to distinguish a genuine Dash0 document from unrelated YAML
// (e.g. a stray Kubernetes ConfigMap) that happens to sit in a scanned scope.
func IsValidKind(kind string) bool {
	return slices.Contains(ValidKinds, NormalizeKind(kind))
}

// ValidKinds lists every normalized kind apply accepts. Tests check that
// ParseDocumentHeader, applyDocument, and diff's planDocument each handle every
// one, so a kind missing from any of them fails a test.
var ValidKinds = []string{"dashboard", "ephemeraldashboard", "checkrule", "syntheticcheck", "slo", "view", "prometheusrule", "persesdashboard", "spamfilter", "notificationchannel", "team", "timeseriesaggregation", "dataset", "skill", "awsmetricscrapeconfig", "generativeaievaluation", "signaltometrics", "sampling", "telemetrytransformationrule", "darkplanerepositorysettings"}

// KindDisplayName returns the human-readable name for an asset kind.
// Multi-word kinds like "CheckRule" become "Check rule" and "SyntheticCheck"
// becomes "Synthetic check".
func KindDisplayName(kind string) string {
	k := NormalizeKind(kind)
	switch k {
	case "dashboard":
		return "Dashboard"
	case "ephemeraldashboard":
		return "Ephemeral dashboard"
	case "checkrule":
		return "Check rule"
	case "syntheticcheck":
		return "Synthetic check"
	case "slo":
		return "SLO"
	case "view":
		return "View"
	case "prometheusrule":
		return "PrometheusRule"
	case "persesdashboard":
		return "PersesDashboard"
	case "recordingrule":
		return "Recording rule"
	case "notificationchannel":
		return "Notification channel"
	case "spamfilter":
		return "Spam filter"
	case "team":
		return "Team"
	case "timeseriesaggregation":
		return "Time series aggregation"
	case "telemetrytransformationrule":
		return "Telemetry transformation rule"
	case "dataset":
		return "Dataset"
	case "authtoken":
		return "Auth token"
	case "awsmetricscrapeconfig":
		return "AWS metric scrape config"
	case "darkplanerepositorysettings":
		return DarkplaneRepositorySettingsDisplayKind
	case "skill":
		return "Agent0 skill"
	case "generativeaievaluation":
		return GenerativeAiEvaluationDisplayName
	case "signaltometrics":
		return SignalToMetricsRuleDisplayKind
	case "sampling":
		return SamplingRuleDisplayKind
	default:
		return kind
	}
}
