package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGithubSlug(t *testing.T) {
	assert.Equal(t, "apply---since-experimental", githubSlug("`apply --since` (experimental)"))
	assert.Equal(t, "precision-mode-adaptive-sampling", githubSlug("Precision mode (adaptive sampling)"))
	assert.Equal(t, "dash0_metric-names", githubSlug("Dash0_Metric names"))
}

func TestHeadingAnchors_IgnoresCommentsInCodeFences(t *testing.T) {
	content := "# views\n\n```yaml\n# a comment\n```\n\n### Routing rule\n"
	assert.Equal(t, map[string]string{"views": "views", "routing-rule": "Routing rule"}, headingAnchors(content))
}

func TestRewriteAnchors(t *testing.T) {
	skill := map[string]string{"asset-identifiers-and-idempotent-upsert": "Asset identifiers and idempotent upsert"}
	owners := map[string]string{"datasets-delete-experimental": "datasets", "local": "views"}
	content := "# views\n\n### Local\n\n" +
		"See [here](#local), the [routing rule](#routing-rule), [`datasets delete`](#datasets-delete-experimental), and [YAML](#asset-yaml-formats).\n" +
		"```\n[kept](#in-code)\n```\n"

	got := rewriteAnchors(content, "views", skill, owners)

	assert.Contains(t, got, "See [here](#local), the routing rule (see \"Asset identifiers and idempotent upsert\" in `dash0 skill show`), "+
		"`datasets delete` (see `dash0 skill show datasets`), and YAML.")
	assert.Contains(t, got, "[kept](#in-code)")
	assert.Empty(t, unresolvedAnchors("views.md", got))
}

func TestUnresolvedAnchors(t *testing.T) {
	got := unresolvedAnchors("x.md", "# x\n\n[ok](#x) and [bad](#missing)\n")
	assert.Equal(t, []string{"x.md:3: #missing"}, got)
}

func TestLoadTable_SelectsRowsByFirstCell(t *testing.T) {
	lines := []string{
		"| Kind | Identifier field | Notes |",
		"|------|------------------|-------|",
		"| `View` | id | a |",
		"| `PrometheusRule` (recording rules) | id | b |",
		"",
	}
	table, err := loadTable(lines, "| Kind | Identifier field | Notes |")
	assert.NoError(t, err)
	rows, err := table.rows([]string{"PrometheusRule (recording rules)"})
	assert.NoError(t, err)
	assert.Equal(t, lines[0]+"\n"+lines[1]+"\n"+lines[3], rows)
	_, err = table.rows([]string{"Missing"})
	assert.Error(t, err)
}
