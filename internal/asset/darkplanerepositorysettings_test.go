package asset

import (
	"context"
	"net/http"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testRepositoryID   = "0b7f1c2e-4a5d-4e8f-9c61-2d3a4b5c6d7e"
	testRepositorySlug = "acme/api"
)

// fakeRepositorySettingsClient serves one repository, acme/api, whose stored
// settings have one protected path rule, and records each call.
type fakeRepositorySettingsClient struct {
	dash0api.Client
	calls []string
	put   *dash0api.RepositorySettingsDefinition
}

func (c *fakeRepositorySettingsClient) FindDarkplaneRepository(_ context.Context, slug string) (*dash0api.RepositoryDefinition, error) {
	c.calls = append(c.calls, "find "+slug)
	if slug != testRepositorySlug {
		return nil, &dash0api.APIError{StatusCode: http.StatusNotFound, Message: "repository not found"}
	}
	id := testRepositoryID
	repository := &dash0api.RepositoryDefinition{}
	repository.Metadata.Name = testRepositorySlug
	repository.Metadata.Labels = dash0api.ResourceLabels{Dash0Comid: &id}
	return repository, nil
}

func (c *fakeRepositorySettingsClient) GetDarkplaneRepositorySettings(_ context.Context, id string) (*dash0api.RepositorySettingsDefinition, error) {
	c.calls = append(c.calls, "get "+id)
	if id != testRepositoryID {
		return nil, &dash0api.APIError{StatusCode: http.StatusNotFound, Message: "repository not found"}
	}
	return storedRepositorySettings(), nil
}

func (c *fakeRepositorySettingsClient) UpdateDarkplaneRepositorySettings(_ context.Context, id string, settings *dash0api.RepositorySettingsDefinition) (*dash0api.RepositorySettingsDefinition, error) {
	c.calls = append(c.calls, "put "+id)
	c.put = settings
	after := storedRepositorySettings()
	after.Spec = settings.Spec
	version := "3"
	after.Metadata.Labels.Dash0Comversion = &version
	return after, nil
}

func storedRepositorySettings() *dash0api.RepositorySettingsDefinition {
	id, version := testRepositoryID, "2"
	settings := &dash0api.RepositorySettingsDefinition{Kind: DarkplaneRepositorySettingsKind}
	settings.Metadata.Name = testRepositorySlug
	settings.Metadata.Labels = dash0api.ResourceLabels{Dash0Comid: &id, Dash0Comversion: &version}
	settings.Spec.SoftThreshold = 75
	rules := []dash0api.RepositoryPathRule{{Level: dash0api.PathRuleLevelProtected, Paths: []string{"deploy/**"}}}
	settings.Spec.PathRules = &rules
	return settings
}

func repositorySettingsDoc(metadata, pathRules string) []byte {
	return []byte("kind: DarkplaneRepositorySettings\nmetadata:\n" + metadata +
		"spec:\n  botMode: auto_approve\n  triggerMode: auto\n  waitForChecks: true\n  softThreshold: 80\n  softRiskCriteria: []\n" + pathRules)
}

const protectedPathRules = "  pathRules:\n  - level: protected\n    paths: [\"deploy/**\"]\n"

func parseTarget(t *testing.T, raw []byte) (*dash0api.RepositorySettingsDefinition, DarkplaneRepositoryRef) {
	t.Helper()
	settings, _, err := ParseDarkplaneRepositorySettings(raw)
	require.NoError(t, err)
	ref, ok := DarkplaneRepositorySettingsTarget(settings)
	require.True(t, ok)
	return settings, ref
}

func TestDarkplaneRepositorySettingsTarget(t *testing.T) {
	cases := map[string]struct {
		metadata string
		want     DarkplaneRepositoryRef
		wantOK   bool
	}{
		"id label wins over the name": {"  name: acme/other\n  labels:\n    dash0.com/id: " + testRepositoryID + "\n", DarkplaneRepositoryRef{ID: testRepositoryID}, true},
		"slug":                        {"  name: acme/api\n", DarkplaneRepositoryRef{Slug: testRepositorySlug}, true},
		"neither":                     {"  labels:\n    team: platform\n", DarkplaneRepositoryRef{}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			settings, _, err := ParseDarkplaneRepositorySettings(repositorySettingsDoc(c.metadata, protectedPathRules))
			require.NoError(t, err)
			ref, ok := DarkplaneRepositorySettingsTarget(settings)
			assert.Equal(t, c.wantOK, ok)
			assert.Equal(t, c.want, ref)
		})
	}
}

func TestPlanDarkplaneRepositorySettings_ResolvesTheSlug(t *testing.T) {
	raw := repositorySettingsDoc("  name: acme/api\n", protectedPathRules)
	settings, ref := parseTarget(t, raw)
	apiClient := &fakeRepositorySettingsClient{}

	plan, err := PlanDarkplaneRepositorySettings(context.Background(), apiClient, raw, settings, ref)

	require.NoError(t, err)
	assert.Equal(t, []string{"find acme/api", "get " + testRepositoryID}, apiClient.calls)
	assert.Equal(t, testRepositoryID, plan.Key)
	assert.Equal(t, ActionUpdated, plan.Action)
	assert.Equal(t, settings, plan.Proposed)
	require.IsType(t, &dash0api.RepositorySettingsDefinition{}, plan.Before)
}

func TestPlanDarkplaneRepositorySettings_IDMustMatchTheResolvedRepository(t *testing.T) {
	raw := repositorySettingsDoc("  name: acme/api\n  labels:\n    dash0.com/id: 7f1c2e04-0d55-4f5e-9a51-2b7c1c1d9e11\n", protectedPathRules)
	settings, _, err := ParseDarkplaneRepositorySettings(raw)
	require.NoError(t, err)
	apiClient := &fakeRepositorySettingsClient{}

	_, err = PlanDarkplaneRepositorySettings(context.Background(), apiClient, raw, settings, ParseDarkplaneRepositoryRef(testRepositorySlug))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "dash0.com/id label is 7f1c2e04")
	assert.Equal(t, []string{"find acme/api"}, apiClient.calls)
}

func TestPlanDarkplaneRepositorySettings_MissingPathRulesKeepsProtectedRules(t *testing.T) {
	raw := repositorySettingsDoc("  name: acme/api\n", "")
	settings, ref := parseTarget(t, raw)

	_, err := PlanDarkplaneRepositorySettings(context.Background(), &fakeRepositorySettingsClient{}, raw, settings, ref)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.pathRules is missing")
}

func TestPlanDarkplaneRepositorySettings_UnknownRepositoryFails(t *testing.T) {
	raw := repositorySettingsDoc("  name: acme/unknown\n", protectedPathRules)
	settings, ref := parseTarget(t, raw)

	_, err := PlanDarkplaneRepositorySettings(context.Background(), &fakeRepositorySettingsClient{}, raw, settings, ref)

	require.Error(t, err)
	assert.True(t, dash0api.IsNotFound(err))
}

func TestImportDarkplaneRepositorySettings_ReplacesTheSettings(t *testing.T) {
	raw := repositorySettingsDoc("  labels:\n    dash0.com/id: "+testRepositoryID+"\n", protectedPathRules)
	settings, ref := parseTarget(t, raw)
	apiClient := &fakeRepositorySettingsClient{}

	result, err := ImportDarkplaneRepositorySettings(context.Background(), apiClient, raw, settings, ref)

	require.NoError(t, err)
	assert.Equal(t, []string{"get " + testRepositoryID, "put " + testRepositoryID}, apiClient.calls, "an id needs no lookup")
	assert.Equal(t, ActionUpdated, result.Action)
	assert.Equal(t, testRepositorySlug, result.Name, "the name comes from the stored settings")
	assert.Equal(t, testRepositoryID, result.ID)
	assert.Equal(t, settings, apiClient.put)

	diff, err := UnifiedDiff(DarkplaneRepositorySettingsDisplayKind, result.Before, result.After)
	require.NoError(t, err)
	assert.Contains(t, diff, "-softThreshold: 75")
	assert.Contains(t, diff, "+softThreshold: 80")
	assert.NotContains(t, diff, "dash0.com/version", "the diff shows only the spec")
}

func TestExplainDarkplaneRepositorySettingsError(t *testing.T) {
	ref := ParseDarkplaneRepositoryRef(testRepositorySlug)
	superseded := &dash0api.APIError{StatusCode: http.StatusBadRequest, Message: "superseded_version"}
	assert.ErrorContains(t, ExplainDarkplaneRepositorySettingsError(superseded, ref), "the AutoMerge settings of acme/api changed since they were read")
	assert.NoError(t, ExplainDarkplaneRepositorySettingsError(&dash0api.APIError{StatusCode: http.StatusForbidden}, ref))
}

func TestExtractIdentifier_DarkplaneRepositorySettings(t *testing.T) {
	withID, err := ExtractIdentifier(repositorySettingsDoc("  name: acme/api\n  labels:\n    dash0.com/id: "+testRepositoryID+"\n", ""))
	require.NoError(t, err)
	assert.Equal(t, testRepositoryID, withID)

	bySlug, err := ExtractIdentifier(repositorySettingsDoc("  name: acme/api\n", ""))
	require.NoError(t, err)
	assert.Equal(t, testRepositorySlug, bySlug)

	none, err := ExtractIdentifier(repositorySettingsDoc("  labels:\n    team: platform\n", ""))
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestValidateDocuments_DarkplaneRepositorySettings(t *testing.T) {
	cases := map[string]struct {
		raw         []byte
		wantError   string
		wantWarning string
	}{
		"valid":            {raw: repositorySettingsDoc("  name: acme/api\n", protectedPathRules)},
		"no repository":    {raw: repositorySettingsDoc("  annotations: {}\n", protectedPathRules), wantError: ErrDarkplaneRepositorySettingsMissingTarget.Error()},
		"missing criteria": {raw: []byte("kind: DarkplaneRepositorySettings\nmetadata:\n  name: acme/api\nspec:\n  botMode: auto_approve\n"), wantError: "spec.softRiskCriteria"},
		"ignored label":    {raw: repositorySettingsDoc("  name: acme/api\n  labels:\n    team: platform\n", protectedPathRules), wantWarning: `metadata.labels["team"]`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			errs, warnings := ValidateDocuments([]Document{{Kind: DarkplaneRepositorySettingsKind, FilePath: "automerge.yaml", Raw: c.raw}})
			if c.wantError == "" {
				assert.Empty(t, errs)
			} else {
				require.Len(t, errs, 1)
				assert.Contains(t, errs[0], c.wantError)
			}
			if c.wantWarning == "" {
				assert.Empty(t, warnings)
			} else {
				require.Len(t, warnings, 1)
				assert.Contains(t, warnings[0], c.wantWarning)
			}
		})
	}
}
