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

func TestRewriteAnchors_NamesTheDestinationAfterSee(t *testing.T) {
	skill := map[string]string{
		"asset-identifiers-and-idempotent-upsert": "Asset identifiers and idempotent upsert",
		"explorer-deep-links":                     "Explorer deep links",
	}
	owners := map[string]string{"apply---since-experimental": "apply"}
	resolve := func(line string) string {
		return rewriteAnchors("# teams\n\n"+line+"\n", "teams", skill, owners)
	}

	assert.Contains(t, resolve("Results — see [explorer deep links](#explorer-deep-links)."),
		"Results — see \"Explorer deep links\" in `dash0 skill show`.")
	assert.Contains(t, resolve("As `apply` does; see the [routing rule](#routing-rule)."),
		"As `apply` does; see \"Asset identifiers and idempotent upsert\" in `dash0 skill show`.")
	assert.Contains(t, resolve("See the [Asset identifiers and idempotent upsert](#asset-identifiers-and-idempotent-upsert) section for the rationale."),
		"See the \"Asset identifiers and idempotent upsert\" section of `dash0 skill show` for the rationale.")
	assert.Contains(t, resolve("Computed (see [`apply --since`](#apply---since-experimental) for the semantics) — by identifier."),
		"Computed (see `apply --since` in `dash0 skill show apply` for the semantics) — by identifier.")
}

func TestRewriteAnchors_KeepsAPossessiveOnTheLinkText(t *testing.T) {
	owners := map[string]string{"apply---since-experimental": "apply"}
	resolve := func(line string) string {
		return rewriteAnchors("# check-rules\n\n"+line+"\n", "check-rules", map[string]string{}, owners)
	}

	assert.Contains(t, resolve("A delete-and-recreate (see [`apply --since`](#apply---since-experimental)'s CRD handling) — there is none."),
		"A delete-and-recreate (see `apply --since`'s CRD handling in `dash0 skill show apply`) — there is none.")
	assert.Contains(t, resolve("Unlike [`apply --since`](#apply---since-experimental)'s CRD handling, this keeps it."),
		"Unlike `apply --since`'s CRD handling (see `dash0 skill show apply`), this keeps it.")
}

func TestCodeList(t *testing.T) {
	assert.Equal(t, "`get`", codeList([]string{"get"}))
	assert.Equal(t, "`get` and `update`", codeList([]string{"get", "update"}))
	assert.Equal(t, "`get`, `update`, and `delete`", codeList([]string{"get", "update", "delete"}))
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
