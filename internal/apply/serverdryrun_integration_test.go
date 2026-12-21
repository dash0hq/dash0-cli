//go:build integration

package apply

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/dash0hq/dash0-cli/internal/asset"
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

const serverDryRunSecondCheckRule = `kind: CheckRule
name: second-check-rule
expression: up == 1
`

func countRequests(requests []testutil.RecordedRequest, method, path string) int {
	count := 0
	for _, r := range requests {
		if r.Method == method && strings.HasPrefix(r.Path, path) {
			count++
		}
	}
	return count
}

func TestApply_ServerDryRun_ReportsEveryRejectedDocument(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunCheckRule+"---\n"+serverDryRunSecondCheckRule)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureCheckRulesNotFound})
	server.OnPattern(http.MethodPut, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusBadRequest,
		Body:       map[string]any{"error": map[string]any{"code": 400, "message": "the expression is invalid"}},
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "Dash0 rejected 2 documents")
	assert.Equal(t, 2, countRequests(server.Requests(), http.MethodPut, apiPathCheckRules))
}

func TestApply_ServerDryRun_StopsAtAnErrorThatIsNotAboutTheDocument(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunCheckRule+"---\n"+serverDryRunSecondCheckRule)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	unauthorized := testutil.MockResponse{
		StatusCode: http.StatusUnauthorized,
		Body:       map[string]any{"error": map[string]any{"code": 401, "message": "The provided auth token is not known."}},
	}
	server.OnPattern(http.MethodGet, checkRuleIDPattern, unauthorized)
	server.OnPattern(http.MethodPut, checkRuleIDPattern, unauthorized)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "dry run stopped at")
	assert.NotContains(t, cmdErr.Error(), "rejected")
	assert.NotContains(t, cmdErr.Error(), "second-check-rule", "the second document must not be sent")
	assert.Equal(t, 1, countRequests(server.Requests(), http.MethodPut, apiPathCheckRules), "the second document must not be sent")
}

func TestApply_ServerDryRunCannotBeUsedWithSince(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunCheckRule)
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--since", "HEAD", "--experimental", "--api-url", server.URL, "--auth-token", testAuthToken})
	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--dry-run=server cannot be used with --since")
	assert.Empty(t, server.Requests())
}

func TestApply_ServerDryRun_ValidatesAssetsOfADatasetItCreatesLocally(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunDashboard+"---\n"+serverDryRunDataset)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureDatasetsNotFound})
	server.OnPattern(http.MethodPut, datasetIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureDatasetsUpdateSuccess})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--dataset", "test-dataset", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	var output string
	stderr := testutil.CaptureStderr(t, func() {
		output = testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run: 1 document checked by Dash0, 1 document validated locally only")
	assert.Contains(t, stderr, `Dash0 can check it once dataset "test-dataset" exists`)
	assert.Zero(t, countRequests(server.Requests(), http.MethodGet, apiPathDashboards))
	assert.Zero(t, countRequests(server.Requests(), http.MethodPut, apiPathDashboards))
}

func TestApply_ServerDryRun_ValidatesAssetsOfADatasetItRejectsLocally(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, serverDryRunDashboard+"---\n"+serverDryRunDataset)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureDatasetsNotFound})
	server.OnPattern(http.MethodPut, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusBadRequest,
		Body:       map[string]any{"error": map[string]any{"code": 400, "message": "dataset limit reached"}},
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--dataset", "test-dataset", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	stderr := testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
	})

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "Dash0 rejected 1 document")
	assert.Contains(t, cmdErr.Error(), "dataset limit reached")
	assert.Contains(t, stderr, `Dash0 rejected dataset "test-dataset"`)
	assert.Zero(t, countRequests(server.Requests(), http.MethodGet, apiPathDashboards))
	assert.Zero(t, countRequests(server.Requests(), http.MethodPut, apiPathDashboards))
}

func TestApply_ServerDryRun_AgentModeWritesThePlanWithRejections(t *testing.T) {
	testutil.SetupTestEnv(t)
	prev := agentmode.Enabled
	agentmode.Enabled = true
	t.Cleanup(func() { agentmode.Enabled = prev })
	file := writeServerDryRunFile(t, serverDryRunCheckRule+"---\n"+automergeSettingsDoc("  name: acme/api\n", automergePathRules))

	server := newAutomergeServer(t)
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureCheckRulesNotFound})
	server.OnPattern(http.MethodPut, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusBadRequest,
		Body:       map[string]any{"error": map[string]any{"code": 400, "message": "the expression is invalid"}},
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	var output string
	testutil.CaptureStderr(t, func() {
		output = testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
	})

	require.Error(t, cmdErr)
	var plan []struct {
		Changes []struct {
			Kind    string `json:"kind"`
			Error   string `json:"error"`
			Warning string `json:"warning"`
		} `json:"changes"`
	}
	require.NoError(t, json.Unmarshal([]byte(output), &plan), output)
	require.Len(t, plan, 1)
	require.Len(t, plan[0].Changes, 2)
	byKind := map[string]struct{ err, warning string }{}
	for _, c := range plan[0].Changes {
		byKind[c.Kind] = struct{ err, warning string }{c.Error, c.Warning}
	}
	assert.Contains(t, byKind["Check rule"].err, "the expression is invalid")
	assert.Contains(t, byKind["AutoMerge settings"].warning, "Dash0 has no dry run for AutoMerge settings yet")
}

func TestApply_ServerDryRun_ShowsTheChangesOfARestore(t *testing.T) {
	testutil.SetupTestEnv(t)
	file := writeServerDryRunFile(t, `kind: CheckRule
id: 47b6ccbe-82ab-47c6-a613-ce0d7f34353e
name: test-check-rule
expression: up == 1
`)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/alerting/check-rules/47b6ccbe-82ab-47c6-a613-ce0d7f34353e", testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureCheckRulesGetDeleted})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesRestoreChanged)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "would be restored")
	assert.Contains(t, output, "-expression: up == 0")
	assert.Contains(t, output, "+expression: up == 1")
}

func TestApply_ServerDryRun_ShowsTheInferredOriginOfACreate(t *testing.T) {
	testutil.SetupTestEnv(t)
	doc := `kind: Dash0TimeSeriesAggregation
metadata:
  name: request-duration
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
`
	file := writeServerDryRunFile(t, doc)
	documents, err := asset.ParseMultiDocumentYAML([]byte(doc))
	require.NoError(t, err)
	inferredOrigin := asset.DocumentCreateOrigin(documents[0], nil)
	require.NotEmpty(t, inferredOrigin)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, timeSeriesAggOriginPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, Body: map[string]any{"error": map[string]any{"code": 404, "message": "not found"}}})
	server.OnPattern(http.MethodPut, timeSeriesAggOriginPattern, testutil.MockResponse{StatusCode: http.StatusOK, Body: map[string]any{
		"kind":     "Dash0TimeSeriesAggregation",
		"metadata": map[string]any{"name": "request-duration"},
		"spec":     map[string]any{"enabled": true, "display": map[string]any{"name": "Request duration"}},
	}})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", file, "--dry-run=server", "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "("+inferredOrigin+") would be created")
}
