package asset

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal"
	"github.com/dash0hq/dash0-cli/internal/output"
	"github.com/spf13/cobra"
)

// ruleLabelPattern is the pattern the API requires for a label in spec.labels.
var ruleLabelPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._:/=-]{0,126}[A-Za-z0-9])?$`)

// RegisterRuleLabelFlag adds the repeatable --label filter to the list command
// of a SignalControl rule type.
func RegisterRuleLabelFlag(cmd *cobra.Command, labels *[]string) {
	cmd.Flags().StringArrayVar(labels, "label", nil, "Only list rules that carry this label in spec.labels; repeat the flag to require several labels")
}

// ValidateRuleLabels rejects --label values that no rule can carry.
func ValidateRuleLabels(labels []string) error {
	for _, label := range labels {
		if !ruleLabelPattern.MatchString(label) {
			return fmt.Errorf("invalid --label %q: a label is 1 to 128 letters, digits, '.', '_', ':', '/', '=' or '-', and starts and ends with a letter or digit"+
				"\nHint: repeat --label to require several labels", label)
		}
	}
	return nil
}

// FilterByRuleLabels returns the rules that carry every wanted label.
func FilterByRuleLabels[T any](rules []T, wanted []string, labelsOf func(T) *dash0api.RuleLabels) []T {
	if len(wanted) == 0 {
		return rules
	}
	var matching []T
	for _, rule := range rules {
		labels := labelsOf(rule)
		if labels != nil && !slices.ContainsFunc(wanted, func(label string) bool { return !slices.Contains(*labels, label) }) {
			matching = append(matching, rule)
		}
	}
	return matching
}

// RenderRuleLabels renders the labels of a rule for a table or CSV cell.
func RenderRuleLabels(labels *dash0api.RuleLabels) string {
	if labels == nil {
		return ""
	}
	return strings.Join(*labels, ", ")
}

// OriginAndLabelsColumns returns the last two columns of a wide or CSV rule
// list. A table cuts every column but the last to its width, so ORIGIN ends the
// table. LABELS ends the CSV, so the position of the other columns is stable.
func OriginAndLabelsColumns(format output.Format, origin func(any) string, labels func(any) *dash0api.RuleLabels) []output.Column {
	originColumn := output.Column{Header: internal.HEADER_ORIGIN, Width: 40, Value: origin}
	labelsColumn := output.Column{Header: internal.HEADER_LABELS, Width: 30, Value: func(item any) string {
		return RenderRuleLabels(labels(item))
	}}
	if format == output.FormatCSV {
		return []output.Column{originColumn, labelsColumn}
	}
	return []output.Column{labelsColumn, originColumn}
}
