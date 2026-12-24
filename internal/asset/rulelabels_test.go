package asset

import (
	"strings"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateRuleLabels(t *testing.T) {
	require.NoError(t, ValidateRuleLabels([]string{"shared", "cluster:prod-1", "team=a/b.c_d", strings.Repeat("a", 128)}))
	for _, label := range []string{"", " shared", "a,b", "-a", "a:", "ä", strings.Repeat("a", 129)} {
		assert.ErrorContains(t, ValidateRuleLabels([]string{"shared", label}), "invalid --label", "label %q", label)
	}
}

func TestFilterByRuleLabels(t *testing.T) {
	both := &dash0api.RuleLabels{"cluster:a", "shared"}
	one := &dash0api.RuleLabels{"shared"}
	empty := &dash0api.RuleLabels{}
	rules := []*dash0api.RuleLabels{both, one, empty, nil}
	identity := func(labels *dash0api.RuleLabels) *dash0api.RuleLabels { return labels }

	assert.Equal(t, rules, FilterByRuleLabels(rules, nil, identity), "no --label lists every rule")
	assert.Equal(t, []*dash0api.RuleLabels{both, one}, FilterByRuleLabels(rules, []string{"shared"}, identity))
	assert.Equal(t, []*dash0api.RuleLabels{both}, FilterByRuleLabels(rules, []string{"shared", "cluster:a"}, identity), "every label is required")
	assert.Empty(t, FilterByRuleLabels(rules, []string{"Shared"}, identity), "labels are case-sensitive")
}
