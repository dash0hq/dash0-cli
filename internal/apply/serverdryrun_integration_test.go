//go:build integration

package apply

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dash0hq/dash0-cli/internal/testutil"
)

const serverDryRunCheckRule = `kind: CheckRule
name: test-check-rule
expression: up == 0
`

const serverDryRunDashboard = `kind: Dashboard
metadata:
  name: test-dashboard
spec:
  display:
    name: Test Dashboard
  layouts:
    - kind: Grid
      spec:
        items: []
  panels: {}
`

const serverDryRunDataset = `apiVersion: dash0.com/v1alpha1
kind: Dash0Dataset
metadata:
  name: test-dataset
spec:
  slug: test-dataset
`

func writeServerDryRunFile(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "assets.yaml")
	require.NoError(t, os.WriteFile(file, []byte(content), 0644))
	return file
}

func TestApply_ServerDryRun_SendsEachWriteAsADryRun(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunCheckRule+"---\n"+serverDryRunDashboard+"---\n"+serverDryRunDataset)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureCheckRulesNotFound})
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureDashboardsNotFound})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureDatasetsNotFound})
	server.OnPattern(http.MethodPut, datasetIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureDatasetsUpdateSuccess})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "would be created")
	assert.Contains(t, output, "Dry run: 3 documents checked by Dash0")
	for _, path := range []string{apiPathCheckRules, apiPathDashboards, apiPathDatasets} {
		put := findRequest(server.Requests(), http.MethodPut, path)
		require.NotNil(t, put, "expected the write to %s", path)
		assert.Contains(t, put.Query, "dryRun=true", path)
	}
}

func TestApply_ServerDryRun_ReportsWhatDash0Rejects(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunCheckRule)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureCheckRulesNotFound})
	server.OnPattern(http.MethodPut, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusBadRequest,
		Body:       map[string]any{"error": map[string]any{"code": 400, "message": `template: description:1: undefined variable "$annotations"`}},
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "Dash0 rejected 1 document")
	assert.Contains(t, cmdErr.Error(), `undefined variable "$annotations"`)
}

func TestApply_ServerDryRun_ValidatesKindsWithoutADryRunLocallyAndSendsNoWrite(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunCheckRule+"---\n"+automergeSettingsDoc("  name: acme/api\n", automergePathRules))

	server := newAutomergeServer(t)
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureCheckRulesNotFound})
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	var output string
	stderr := testutil.CaptureStderr(t, func() {
		output = testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run: 1 document checked by Dash0, 1 document validated locally only")
	assert.Contains(t, stderr, "validated locally only; Dash0 has no dry run for AutoMerge settings yet")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPut, automergeSettingsPath), "an AutoMerge settings write must not be sent")
}

func TestApply_BareDryRunSendsNothing(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunCheckRule)
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run: 1 document validated")
	assert.Empty(t, server.Requests())
}

func TestApply_ServerDryRun_ShowsTheDocumentOriginWhenDash0ReturnsNoID(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, `kind: Dash0TimeSeriesAggregation
metadata:
  name: request-duration
  labels:
    dash0.com/origin: tf-dry-aggregation
spec:
  enabled: true
  display:
    name: Request duration
  match:
    metricNameMatcher:
      operator: is
      value: http.server.request.duration
  sample:
    interval: 5m
`)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, timeSeriesAggOriginPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, Body: map[string]any{"error": map[string]any{"code": 404, "message": "not found"}}})
	server.OnPattern(http.MethodPut, timeSeriesAggOriginPattern, testutil.MockResponse{StatusCode: http.StatusOK, Body: map[string]any{
		"kind":     "Dash0TimeSeriesAggregation",
		"metadata": map[string]any{"name": "request-duration"},
		"spec": map[string]any{
			"enabled": true,
			"display": map[string]any{"name": "Request duration"},
			"match":   map[string]any{"metricNameMatcher": map[string]any{"operator": "is", "value": "http.server.request.duration"}},
			"sample":  map[string]any{"interval": "5m"},
		},
	}})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "would be created")
	assert.Contains(t, output, "tf-dry-aggregation")
}
