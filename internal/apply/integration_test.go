//go:build integration

package apply

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testAuthToken = "auth_test_token"

	// Standard CRUD API paths
	apiPathDashboards           = "/api/dashboards"
	apiPathCheckRules           = "/api/alerting/check-rules"
	apiPathViews                = "/api/views"
	apiPathSyntheticChecks      = "/api/synthetic-checks"
	apiPathRecordingRules       = "/api/recording-rules"
	apiPathNotificationChannels = "/api/notification-channels"
	apiPathSLOs                 = "/api/slos"
	apiPathTimeSeriesAggs       = "/api/time-series-aggregations"
	apiPathDatasets             = "/api/datasets"

	fixtureSLOsGetSuccess    = "slos/get_success.json"
	fixtureSLOsCreateSuccess = "slos/create_success.json"
	fixtureSLOsNotFound      = "slos/error_not_found.json"
	// Same spec as slos/get_success.json with only dash0.com/version and
	// dash0.com/updated-at bumped — what the server really returns for a PUT
	// whose body changed nothing.
	fixtureSLOsUpdateUnchanged = "slos/update_unchanged.json"
)

var (
	dashboardIDPattern           = regexp.MustCompile(`^/api/dashboards/[^/]+$`)
	checkRuleIDPattern           = regexp.MustCompile(`^/api/alerting/check-rules/[^/]+$`)
	viewIDPattern                = regexp.MustCompile(`^/api/views/[^/]+$`)
	syntheticCheckIDPattern      = regexp.MustCompile(`^/api/synthetic-checks/[^/]+$`)
	recordingRuleIDPattern       = regexp.MustCompile(`^/api/recording-rules/[^/]+$`)
	notificationChannelIDPattern = regexp.MustCompile(`^/api/notification-channels/[^/]+$`)
	sloIDPattern                 = regexp.MustCompile(`^/api/slos/[^/]+$`)
	teamIDPattern                = regexp.MustCompile(`^/api/teams/[^/]+$`)
	datasetIDPattern             = regexp.MustCompile(`^/api/datasets/[^/]+$`)
	timeSeriesAggOriginPattern   = regexp.MustCompile(`^/api/time-series-aggregations/[^/]+$`)
)

func TestApply_CheckRule_Created(t *testing.T) {
	testutil.SetupTestEnv(t)

	// Create a temp file with a check rule
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "checkrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: CheckRule
name: test-check-rule
expression: up == 0
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// No existing check rule (return 404 on get)
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	// Import succeeds
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Check rule")
	assert.Contains(t, output, "created")
}

func TestApply_CheckRule_Updated(t *testing.T) {
	testutil.SetupTestEnv(t)

	// Create a temp file with a check rule that has an ID
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "checkrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: CheckRule
id: 47b6ccbe-82ab-47c6-a613-ce0d7f34353e
name: test-check-rule
expression: up == 0
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// Check rule exists (return 200 on get)
	server.On(http.MethodGet, "/api/alerting/check-rules/47b6ccbe-82ab-47c6-a613-ce0d7f34353e", testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureCheckRulesImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	// Update succeeds
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	// Output is a diff; since GET and Update return the same fixture, expect "no changes"
	assert.Contains(t, output, "Check rule")
	assert.Contains(t, output, "no changes")

	// Verify the update request body
	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathCheckRules)
	require.NotNil(t, updateReq, "expected an update request for check rule")
	var rule dash0api.PrometheusAlertRule
	require.NoError(t, json.Unmarshal(updateReq.Body, &rule))
	if rule.Labels != nil {
		_, hasOrigin := (*rule.Labels)["dash0.com/origin"]
		assert.False(t, hasOrigin, "origin label should be stripped")
	}
	require.NotNil(t, rule.Id)
	assert.Equal(t, "47b6ccbe-82ab-47c6-a613-ce0d7f34353e", *rule.Id)
}

func TestApply_CheckRule_Restored(t *testing.T) {
	tests := []struct {
		name        string
		expression  string
		putResponse string
		wantOutput  []string
		wantErr     string
		wantDiff    bool
	}{
		{
			name:        "unchanged",
			expression:  "up == 0",
			putResponse: testutil.FixtureCheckRulesRestoreSuccess,
			wantOutput:  []string{`"test-check-rule" (47b6ccbe-82ab-47c6-a613-ce0d7f34353e) restored`},
		},
		{
			name:        "changed field",
			expression:  "up == 1",
			putResponse: testutil.FixtureCheckRulesRestoreChanged,
			wantOutput:  []string{`"test-check-rule" (47b6ccbe-82ab-47c6-a613-ce0d7f34353e) restored`, "-expression: up == 0", "+expression: up == 1"},
			wantDiff:    true,
		},
		{
			name:        "still deleted",
			expression:  "up == 0",
			putResponse: testutil.FixtureCheckRulesGetDeleted,
			wantOutput:  []string{"Applied before error:\n  - Check rule \"test-check-rule\" (47b6ccbe-82ab-47c6-a613-ce0d7f34353e)\n"},
			wantErr:     `Check rule "test-check-rule" was saved, but the API still shows it as deleted`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			yamlFile := filepath.Join(t.TempDir(), "checkrule.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: CheckRule
id: 47b6ccbe-82ab-47c6-a613-ce0d7f34353e
name: test-check-rule
expression: `+tt.expression+`
`), 0644))

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, "/api/alerting/check-rules/47b6ccbe-82ab-47c6-a613-ce0d7f34353e", testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   testutil.FixtureCheckRulesGetDeleted,
				Validator:  testutil.RequireHeaders,
			})
			server.WithCheckRulesUpdate(tt.putResponse)

			cmd := NewApplyCmd()
			cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

			var cmdErr error
			output := testutil.CaptureStdout(t, func() {
				cmdErr = cmd.Execute()
			})

			if tt.wantErr != "" {
				require.ErrorContains(t, cmdErr, tt.wantErr)
			} else {
				require.NoError(t, cmdErr)
			}
			for _, want := range tt.wantOutput {
				assert.Contains(t, output, want)
			}
			assert.NotContains(t, output, "no changes")
			assert.Equal(t, tt.wantDiff, strings.Contains(output, "--- Check rule (before)"), "diff in output:\n%s", output)
		})
	}
}

func TestApply_CheckRule_PreservesAnnotations(t *testing.T) {
	testutil.SetupTestEnv(t)

	ruleID := "47b6ccbe-82ab-47c6-a613-ce0d7f34353e"
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "checkrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: CheckRule
id: 47b6ccbe-82ab-47c6-a613-ce0d7f34353e
name: test-check-rule
expression: up == 0
annotations:
  summary: Test summary
  description: Test description
  sharing: team:team_01abc
labels:
  team: platform
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/alerting/check-rules/"+ruleID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureCheckRulesImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)

	// Verify user-settable annotations reach the server on PUT. The `sharing`
	// annotation in particular is the payload the CLI ships and the backend is
	// expected to honor on API-managed check rules — see INS-508 for the
	// server-side silent-drop bug on UI/Terraform/operator-managed rules.
	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathCheckRules)
	require.NotNil(t, updateReq, "expected an update request for check rule")

	var rule dash0api.PrometheusAlertRule
	require.NoError(t, json.Unmarshal(updateReq.Body, &rule))

	require.NotNil(t, rule.Annotations)
	require.NotNil(t, rule.Annotations.Sharing)
	assert.Equal(t, "team:team_01abc", *rule.Annotations.Sharing)
	require.NotNil(t, rule.Annotations.Summary)
	assert.Equal(t, "Test summary", *rule.Annotations.Summary)
	require.NotNil(t, rule.Annotations.Description)
	assert.Equal(t, "Test description", *rule.Annotations.Description)

	// Server-managed origin label is stripped; user-set labels survive.
	require.NotNil(t, rule.Labels)
	_, hasOrigin := (*rule.Labels)["dash0.com/origin"]
	assert.False(t, hasOrigin, "dash0.com/origin label should be stripped")
	assert.Equal(t, "platform", (*rule.Labels)["team"], "user-set labels should be preserved")

	require.NotNil(t, rule.Id)
	assert.Equal(t, ruleID, *rule.Id)
}

func TestApply_Dashboard_Created(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "dashboard.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dashboard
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
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// No existing dashboard (return 404 on get)
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "created")

	// Without an identifier, the dashboard is created by its inferred origin,
	// so a second apply updates it instead of creating another.
	origin := asset.InferOrigin("Dashboard", "test-dashboard", "default")
	createReq := findRequest(server.Requests(), http.MethodPut, apiPathDashboards+"/"+origin)
	require.NotNil(t, createReq, "expected a PUT by the inferred origin")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathDashboards), "apply never creates by POST")
	var dashboard dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(createReq.Body, &dashboard))
	assert.Equal(t, origin, dashboard.GetOrigin(), "a create sends the origin")
}

func TestApply_Dashboard_Updated(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "dashboard.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  dash0extensions:
    id: existing-dashboard-id
  name: Test Dashboard
spec:
  display:
    name: Test Dashboard
  layouts:
    - kind: Grid
      spec:
        items: []
  panels: {}
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// Dashboard exists — GET by dash0Extensions.id returns 200
	server.On(http.MethodGet, "/api/dashboards/existing-dashboard-id", testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDashboardsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	// Update succeeds
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	// Output is a diff; since GET and Update return the same fixture, expect "no changes"
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "no changes")

	// Verify the update request body has server-generated fields stripped
	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathDashboards)
	require.NotNil(t, updateReq, "expected an update request for dashboard")

	var dashboard dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(updateReq.Body, &dashboard))

	assert.Nil(t, dashboard.Metadata.CreatedAt)
	assert.Nil(t, dashboard.Metadata.UpdatedAt)
	assert.Nil(t, dashboard.Metadata.Version)
	assert.Nil(t, dashboard.Metadata.Dash0Extensions.Id, "ID should be cleared from the body; it is passed as the URL path parameter")
}

func TestApply_EphemeralDashboard_KeepsKindAndTTL(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "preview.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: EphemeralDashboard
metadata:
  dash0extensions:
    id: orders-preview
  name: orders
spec:
  ttl: 12h
  display:
    name: Orders
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/orders-preview", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.On(http.MethodPut, "/api/dashboards/orders-preview", testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body: map[string]any{
			"kind":     "EphemeralDashboard",
			"metadata": map[string]any{"name": "orders"},
			"spec":     map[string]any{"ttl": "12h", "display": map[string]any{"name": "Orders"}},
		},
		Validator: testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, `Ephemeral dashboard "Orders" (orders-preview) created`)
	bodies := server.RequestBodies(t, http.MethodPut, "/api/dashboards/orders-preview")
	require.Len(t, bodies, 1)
	assert.Equal(t, "EphemeralDashboard", bodies[0]["kind"])
	assert.Equal(t, "12h", bodies[0]["spec"].(map[string]any)["ttl"])
}

func TestApply_EphemeralDashboard_WithoutTTLFailsBeforeAnyRequest(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "assets.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  name: orders
spec:
  display:
    name: Orders
---
kind: EphemeralDashboard
metadata:
  name: orders-preview
spec:
  display:
    name: Orders preview
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "an EphemeralDashboard requires spec.ttl")
	assert.Empty(t, server.Requests())
}

func TestApply_EphemeralDashboard_OverPermanentDashboardFailsBeforeTheWrite(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "orders.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: EphemeralDashboard
metadata:
  dash0extensions:
    id: orders
  name: orders
spec:
  ttl: 12h
  display:
    name: Orders
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/orders", testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body: map[string]any{
			"kind":     "Dashboard",
			"metadata": map[string]any{"name": "orders"},
			"spec":     map[string]any{"display": map[string]any{"name": "Orders"}},
		},
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), `dashboard "orders" is stored as dashboard`)
	assert.Empty(t, server.RequestBodies(t, http.MethodPut, "/api/dashboards/orders"))
}

func TestApply_Dashboard_PreservesAnnotations(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "dashboard.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  annotations:
    dash0.com/folder-path: /test/foo/bar
    dash0.com/sharing: team-123
  labels:
    dash0.com/source: ui
  dash0extensions:
    id: existing-dashboard-id
  name: Test Dashboard
spec:
  display:
    name: Test Dashboard
  layouts:
    - kind: Grid
      spec:
        items: []
  panels: {}
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/existing-dashboard-id", testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDashboardsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)

	// Verify user-settable annotations are preserved in the update request
	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathDashboards)
	require.NotNil(t, updateReq, "expected an update request for dashboard")

	var dashboard dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(updateReq.Body, &dashboard))

	require.NotNil(t, dashboard.Metadata.Annotations)
	assert.Equal(t, "/test/foo/bar", *dashboard.Metadata.Annotations.Dash0ComfolderPath)
	assert.Equal(t, "team-123", *dashboard.Metadata.Annotations.Dash0Comsharing)
	require.NotNil(t, dashboard.Metadata.Labels)
	assert.Equal(t, dash0api.Ui, *dashboard.Metadata.Labels.Dash0Comsource)
	// Server-generated fields are stripped
	assert.Nil(t, dashboard.Metadata.Annotations.Dash0ComdeletedAt)
	assert.Nil(t, dashboard.Metadata.CreatedAt)
	assert.Nil(t, dashboard.Metadata.UpdatedAt)
	assert.Nil(t, dashboard.Metadata.Version)
}

func TestApply_Dashboard_UnquotedYGridKey(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "dashboard.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  name: Test Dashboard
  dash0Extensions:
    id: existing-dashboard-id
spec:
  display:
    name: Test Dashboard
  layouts:
    - kind: Grid
      spec:
        items:
          - content:
              $ref: '#/spec/panels/p1'
            x: 0
            y: 3
            width: 4
            height: 4
  panels: {}
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/existing-dashboard-id", testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDashboardsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	require.NoError(t, cmdErr)

	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathDashboards)
	require.NotNil(t, updateReq, "expected an update request for dashboard")

	var body struct {
		Spec struct {
			Layouts []struct {
				Spec struct {
					Items []map[string]interface{} `json:"items"`
				} `json:"spec"`
			} `json:"layouts"`
		} `json:"spec"`
	}
	require.NoError(t, json.Unmarshal(updateReq.Body, &body))
	require.Len(t, body.Spec.Layouts, 1)
	require.Len(t, body.Spec.Layouts[0].Spec.Items, 1)
	item := body.Spec.Layouts[0].Spec.Items[0]
	assert.Equal(t, float64(3), item["y"])
	assert.NotContains(t, item, "true")
}

func TestApply_SyntheticCheck_UnquotedYLabelKey(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "syntheticcheck.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: SyntheticCheck
metadata:
  name: test-synthetic-check
spec:
  display:
    name: Test Synthetic Check
  labels:
    y: a
  http:
    url: https://example.com/health
    method: GET
  scheduling:
    interval: 1m
    timeout: 30s
  locations:
    - eu-west-1
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, syntheticCheckIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureSyntheticChecksNotFound,
	})
	server.WithSyntheticChecksCreate(testutil.FixtureSyntheticChecksImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	require.NoError(t, cmdErr)

	createReq := findRequest(server.Requests(), http.MethodPut, apiPathSyntheticChecks)
	require.NotNil(t, createReq, "expected a create request for synthetic check")

	var check dash0api.SyntheticCheckDefinition
	require.NoError(t, json.Unmarshal(createReq.Body, &check))
	require.NotNil(t, check.Spec.Labels)
	assert.Equal(t, map[string]string{"y": "a"}, *check.Spec.Labels)
}

func TestApply_MultipleDocuments(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "assets.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: CheckRule
name: check-rule-1
expression: up == 0
---
kind: CheckRule
name: check-rule-2
expression: down == 1
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// No existing check rules
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	// Import succeeds
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	// Should have two "created" outputs
	assert.Equal(t, 2, countOccurrences(output, "created"))
}

func TestApply_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "assets.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  name: test-dashboard
---
kind: CheckRule
name: test-rule
expression: up == 0
---
kind: View
metadata:
  name: test-view
`), 0644)
	require.NoError(t, err)

	// No mock server needed for dry run
	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run: 3 documents validated")
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "Check rule")
	assert.Contains(t, output, "View")
}

func TestApply_InvalidKind(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "invalid.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Pod
metadata:
  name: test-pod
`), 0644)
	require.NoError(t, err)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "unsupported kind")
}

func TestApply_MissingKind(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "missing-kind.yaml")
	err := os.WriteFile(yamlFile, []byte(`metadata:
  name: test-asset
`), 0644)
	require.NoError(t, err)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "missing 'kind' field")
}

func TestApply_FromStdin(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)

	// Create a temp file to simulate stdin
	tmpDir := t.TempDir()
	stdinFile := filepath.Join(tmpDir, "stdin.yaml")
	err := os.WriteFile(stdinFile, []byte(`kind: CheckRule
name: stdin-check-rule
expression: up == 0
`), 0644)
	require.NoError(t, err)

	// Read the file to simulate stdin
	stdinData, err := os.ReadFile(stdinFile)
	require.NoError(t, err)

	// Redirect stdin
	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	go func() {
		w.Write(stdinData)
		w.Close()
	}()

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", "-", "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "created")
}

func TestApply_View_Created(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "view.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: View
metadata:
  name: test-view
spec:
  display:
    name: Test View
  type: logs
  filter: []
  table:
    columns: []
    sort: []
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsCreate(testutil.FixtureViewsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "View")
	assert.Contains(t, output, "created")
}

func TestApply_SyntheticCheck_Created(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "syntheticcheck.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: SyntheticCheck
metadata:
  name: test-synthetic-check
spec:
  display:
    name: Test Synthetic Check
  http:
    url: https://example.com/health
    method: GET
  scheduling:
    interval: 1m
    timeout: 30s
  locations:
    - eu-west-1
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, syntheticCheckIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureSyntheticChecksNotFound,
	})
	server.WithSyntheticChecksCreate(testutil.FixtureSyntheticChecksImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Synthetic check")
	assert.Contains(t, output, "created")
}

func TestApply_MissingFile(t *testing.T) {
	testutil.SetupTestEnv(t)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", "/nonexistent/file.yaml"})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "failed to read input")
}

func TestApply_MissingFileFlag(t *testing.T) {
	testutil.SetupTestEnv(t)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "file is required")
}

func TestApply_PrometheusRule(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "prometheusrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
spec:
  groups:
    - name: test-group
      interval: 1m
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
          for: 5m
          labels:
            severity: critical
          annotations:
            summary: High error rate detected
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Check rule")
	assert.Contains(t, output, "created")

	// The check-rule name sent to the API must be "<group name> - <alert name>",
	// matching the Dash0 operator and Terraform provider (not the alert name alone).
	postReq := findRequest(server.Requests(), http.MethodPut, "/api/alerting/check-rules")
	require.NotNil(t, postReq, "expected a PUT request for check rule")
	var rule dash0api.PrometheusAlertRule
	require.NoError(t, json.Unmarshal(postReq.Body, &rule))
	assert.Equal(t, "test-group - HighErrorRate", rule.Name)
}

// TestApply_PrometheusRule_MultiAlertWithSharedID_CreatesDistinctCheckRules
// is a regression test for a bug where every alert in a multi-alert
// PrometheusRule CRD got the CRD's own shared dash0.com/id as its
// check-rule id, so each alert's upsert (PUT, create-or-*replace*) silently
// overwrote whatever the previous alert in the same apply run had just
// written -- only the last alert in document order ended up with a real
// check rule server-side, even though apply reported success for both.
// Each alert must now PUT to its own distinct, derived id.
func TestApply_PrometheusRule_MultiAlertWithSharedID_CreatesDistinctCheckRules(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "prometheusrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: shared-id
spec:
  groups:
    - name: test-group
      interval: 1m
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
        - alert: DiskFull
          expr: disk > 0.9
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Check rule")

	// Each alert reads its own derived id, and on 404 is created at that id.
	highErrorRateID := "/api/alerting/check-rules/shared-id--test-group-higherrorrate"
	diskFullID := "/api/alerting/check-rules/shared-id--test-group-diskfull"
	require.NotNil(t, findRequest(server.Requests(), http.MethodGet, highErrorRateID))
	require.NotNil(t, findRequest(server.Requests(), http.MethodGet, diskFullID))
	highErrorRateReq := findRequest(server.Requests(), http.MethodPut, highErrorRateID)
	diskFullReq := findRequest(server.Requests(), http.MethodPut, diskFullID)
	require.NotNil(t, highErrorRateReq, "expected a PUT to the HighErrorRate alert's own derived id")
	require.NotNil(t, diskFullReq, "expected a PUT to the DiskFull alert's own derived id, not a second write to the same key as HighErrorRate")

	var highErrorRateRule, diskFullRule dash0api.PrometheusAlertRule
	require.NoError(t, json.Unmarshal(highErrorRateReq.Body, &highErrorRateRule))
	require.NoError(t, json.Unmarshal(diskFullReq.Body, &diskFullRule))
	assert.Equal(t, "test-group - HighErrorRate", highErrorRateRule.Name)
	assert.Equal(t, "test-group - DiskFull", diskFullRule.Name)

	for _, req := range server.Requests() {
		if req.Method == http.MethodPut {
			assert.NotEqual(t, "/api/alerting/check-rules/shared-id", req.Path, "must never PUT directly to the CRD's shared id")
		}
	}
}

// TestApply_PrometheusRule_MultiAlertCollidingDerivedIDsFailValidation is a
// regression test for a bug where two alerts in the same multi-alert CRD
// whose composed names collide once slugified (e.g. "High CPU" and
// "High_CPU" both fold to "high-cpu") would derive the identical
// check-rule id, silently reopening the exact overwrite bug id derivation
// exists to prevent. This must fail validation before any API call, not
// silently apply and clobber one alert with the other.
func TestApply_PrometheusRule_MultiAlertCollidingDerivedIDsFailValidation(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "prometheusrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: shared-id
spec:
  groups:
    - name: g
      rules:
        - alert: High CPU
          expr: cpu > 0.9
        - alert: High_CPU
          expr: cpu > 0.8
`), 0644)
	require.NoError(t, err)

	// No mock server routes registered at all: validation must fail before
	// any API call is attempted.
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	cmdErr := cmd.Execute()
	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "g - High CPU")
	assert.Contains(t, cmdErr.Error(), "g - High_CPU")
	assert.Empty(t, server.Requests(), "validation must fail before any API call")
}

func TestApply_PersesDashboard_Created(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "persesdashboard.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: perses.dev/v1alpha1
kind: PersesDashboard
metadata:
  name: test-perses-dashboard
spec:
  display:
    name: Test Perses Dashboard
  duration: 5m
  panels: {}
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	// PersesDashboard is converted to a Dashboard
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "created")

	// Verify the create request contains the Perses spec fields
	createReq := findRequest(server.Requests(), http.MethodPut, apiPathDashboards+"/"+asset.InferOrigin("Dashboard", "test-perses-dashboard", "default"))
	require.NotNil(t, createReq, "expected a create request for dashboard")
	var dashboard dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(createReq.Body, &dashboard))
	display, ok := dashboard.Spec["display"].(map[string]any)
	require.True(t, ok, "spec.display should be a map")
	assert.Equal(t, "Test Perses Dashboard", display["name"])
	assert.Equal(t, "5m", dashboard.Spec["duration"])
}

func TestApply_PersesDashboard_V1Alpha2(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "persesdashboard-v1alpha2.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: perses.dev/v1alpha2
kind: PersesDashboard
metadata:
  name: v1alpha2-dashboard
spec:
  config:
    display:
      name: V1Alpha2 Dashboard
    duration: 10m
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "created")

	// Verify the spec.config wrapper was unwrapped
	createReq := findRequest(server.Requests(), http.MethodPut, apiPathDashboards+"/"+asset.InferOrigin("Dashboard", "v1alpha2-dashboard", "default"))
	require.NotNil(t, createReq, "expected a create request for dashboard")
	var dashboard dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(createReq.Body, &dashboard))
	display, ok := dashboard.Spec["display"].(map[string]any)
	require.True(t, ok, "spec.display should be a map")
	assert.Equal(t, "V1Alpha2 Dashboard", display["name"])
	assert.Equal(t, "10m", dashboard.Spec["duration"])
}

func TestApply_Directory_MultipleFiles(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "checkrule.yaml"), []byte(`kind: CheckRule
name: test-check-rule
expression: up == 0
`), 0644)
	os.WriteFile(filepath.Join(dir, "view.yaml"), []byte(`kind: View
metadata:
  name: test-view
spec:
  display:
    name: Test View
  type: logs
  filter: []
  table:
    columns: []
    sort: []
`), 0644)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsCreate(testutil.FixtureViewsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", dir, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "checkrule.yaml: Check rule")
	assert.Contains(t, output, "view.yaml: View")
	assert.Contains(t, output, "created")
}

func TestApply_Directory_NestedSubdirectories(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub"), 0755)
	os.WriteFile(filepath.Join(dir, "root.yaml"), []byte(`kind: CheckRule
name: root-rule
expression: up == 0
`), 0644)
	os.WriteFile(filepath.Join(dir, "sub", "nested.yaml"), []byte(`kind: CheckRule
name: nested-rule
expression: down == 1
`), 0644)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", dir, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "root.yaml: Check rule")
	assert.Contains(t, output, filepath.Join("sub", "nested.yaml")+": Check rule")
	assert.Equal(t, 2, countOccurrences(output, "created"))
}

func TestApply_Directory_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "dashboard.yaml"), []byte(`kind: Dashboard
metadata:
  name: test-dashboard
`), 0644)
	os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(`kind: CheckRule
name: rule-1
expression: up == 0
---
kind: CheckRule
name: rule-2
expression: down == 1
`), 0644)
	os.WriteFile(filepath.Join(dir, "view.yaml"), []byte(`kind: View
metadata:
  name: test-view
`), 0644)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", dir, "--dry-run"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run: 4 documents from 3 files validated")
	assert.Contains(t, output, "dashboard.yaml")
	assert.Contains(t, output, "rules.yaml")
	assert.Contains(t, output, "view.yaml")
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "Check rule")
	assert.Contains(t, output, "View")
}

func TestApply_Directory_ValidationError_BlocksAll(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "good.yaml"), []byte(`kind: Dashboard
metadata:
  name: good-dashboard
`), 0644)
	os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte(`metadata:
  name: missing-kind
`), 0644)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", dir, "--dry-run"})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "validation failed")
	assert.Contains(t, cmdErr.Error(), "bad.yaml")
	assert.Contains(t, cmdErr.Error(), "missing 'kind' field")
}

func TestApply_Directory_MultipleValidationErrors(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a_broken.yaml"), []byte(`metadata:
  name: no-kind
`), 0644)
	os.WriteFile(filepath.Join(dir, "b_invalid.yaml"), []byte(`kind: Pod
metadata:
  name: wrong-kind
`), 0644)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", dir, "--dry-run"})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "validation failed with 2 errors")
	assert.Contains(t, cmdErr.Error(), "missing 'kind' field")
	assert.Contains(t, cmdErr.Error(), "unsupported kind")
}

func TestApply_Directory_CheckRuleIDCollision(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(`kind: CheckRule
id: shared-id
name: Rule A
expression: up == 0
`), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.yaml"), []byte(`kind: CheckRule
id: shared-id
name: Rule B
expression: up == 1
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", dir, "--api-url", server.URL, "--auth-token", testAuthToken})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), `check rule id "shared-id" is used more than once`)
	assert.Empty(t, server.Requests(), "apply must not call the API when check rule ids collide")
}

func TestApply_Directory_EmptyDirectory(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", dir, "--dry-run"})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "no .yaml or .yml files found")
}

func TestApply_Directory_NonExistent(t *testing.T) {
	testutil.SetupTestEnv(t)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", "/nonexistent/directory"})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "failed to read input")
}

func TestApply_Dashboard_Created_PreservesId(t *testing.T) {
	testutil.SetupTestEnv(t)

	// Dashboard has a dash0Extensions.id but the asset doesn't exist yet (404).
	// When an ID is present, apply always uses PUT (create-or-replace), so the
	// dashboard is created with the user-defined ID.
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "dashboard.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  dash0extensions:
    id: new-dashboard-uuid
  name: Re-imported Dashboard
spec:
  display:
    name: Re-imported Dashboard
  layouts:
    - kind: Grid
      spec:
        items: []
  panels: {}
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// GET returns 404 — the dashboard doesn't exist yet
	server.On(http.MethodGet, "/api/dashboards/new-dashboard-uuid", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
		Validator:  testutil.RequireHeaders,
	})
	// PUT (create-or-replace) succeeds
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "created")

	// The ID is passed as the URL path parameter; verify it is cleared from the body.
	putReq := findRequest(server.Requests(), http.MethodPut, "/api/dashboards/new-dashboard-uuid")
	require.NotNil(t, putReq, "expected a PUT request for dashboard")
	var dashboard dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(putReq.Body, &dashboard))
	if dashboard.Metadata.Dash0Extensions != nil {
		assert.Nil(t, dashboard.Metadata.Dash0Extensions.Id, "ID should be cleared from the body; it is passed as the URL path parameter")
	}
}

func TestApply_Dashboard_OriginOnly_UpdatesTheSameDashboardOnEveryApply(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "dashboard.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  name: checkout
  labels:
    dash0.com/origin: dash0-cli_checkout
spec:
  display:
    name: Checkout
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/dash0-cli_checkout", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
		Validator:  testutil.RequireHeaders,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	for range 2 {
		cmd := NewApplyCmd()
		cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
		var cmdErr error
		testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
		require.NoError(t, cmdErr)
	}

	var puts int
	for _, req := range server.Requests() {
		assert.NotEqual(t, http.MethodPost, req.Method, "an origin-only dashboard must never be created with POST")
		if req.Method == http.MethodPut {
			assert.Equal(t, "/api/dashboards/dash0-cli_checkout", req.Path)
			puts++
		}
	}
	assert.Equal(t, 2, puts)
}

// The second apply of an origin-only dashboard finds it at the origin and
// reports no changes, instead of creating it again.
func TestApply_Dashboard_OriginOnly_SecondApplyReportsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)

	const originPath = "/api/dashboards/dash0-cli_checkout"
	yamlFile := filepath.Join(t.TempDir(), "dashboard.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  name: test-dashboard
  labels:
    dash0.com/origin: dash0-cli_checkout
spec:
  display:
    name: Test Dashboard
    description: Test dashboard for apply command
  layouts:
    - kind: Grid
      spec:
        items: []
  panels: {}
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, originPath, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDashboardsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "no changes")
	assert.NotContains(t, output, "created")
	assert.Equal(t, []string{"GET " + originPath, "PUT " + originPath}, methodsAndPaths(server.Requests()))
}

func TestApply_Dashboard_ServerIDLabelOnly_UpdatesThatDashboard(t *testing.T) {
	testutil.SetupTestEnv(t)

	const serverID = "0b7e5d2a-1c3f-4e8a-9b6d-2f4a8c1e7d90"
	yamlFile := filepath.Join(t.TempDir(), "dashboard.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  name: checkout
  labels:
    dash0.com/id: `+serverID+`
spec:
  display:
    name: Checkout
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/"+serverID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDashboardsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
	require.NoError(t, cmdErr)

	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathDashboards), "an exported dashboard must not be created a second time")
	putReq := findRequest(server.Requests(), http.MethodPut, apiPathDashboards)
	require.NotNil(t, putReq)
	assert.Equal(t, "/api/dashboards/"+serverID, putReq.Path)
}

func TestApply_Dashboard_OriginAndExtensionsIDDiffer_FailsBeforeAnyWrite(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "dashboard.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  name: checkout
  labels:
    dash0.com/origin: dash0-cli_checkout
  dash0Extensions:
    id: other-id
spec:
  display:
    name: Checkout
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), `metadata.labels["dash0.com/origin"] ("dash0-cli_checkout") and metadata.dash0Extensions.id ("other-id") must be equal; set only metadata.labels["dash0.com/origin"], and move "other-id" to metadata.labels["dash0.com/id"] if it is the id of an existing dashboard`)
	assert.Empty(t, server.Requests())
}

const (
	exportedDashboardID     = "0b7e5d2a-1c3f-4e8a-9b6d-2f4a8c1e7d90"
	exportedDashboardOrigin = "dash0-cli_checkout"
)

// applyExportedDashboardWithNewOrigin applies an exported dashboard that has
// gained an origin. The origin is unknown; storedStatus is the answer for the
// exported id.
func applyExportedDashboardWithNewOrigin(t *testing.T, storedStatus int) []testutil.RecordedRequest {
	t.Helper()
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "dashboard.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  name: checkout
  labels:
    dash0.com/id: `+exportedDashboardID+`
    dash0.com/origin: `+exportedDashboardOrigin+`
spec:
  display:
    name: Checkout
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/"+exportedDashboardOrigin, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
		Validator:  testutil.RequireHeaders,
	})
	stored := testutil.MockResponse{StatusCode: storedStatus, BodyFile: testutil.FixtureDashboardsImportSuccess, Validator: testutil.RequireHeaders}
	if storedStatus == http.StatusNotFound {
		stored.BodyFile = testutil.FixtureDashboardsNotFound
	}
	server.On(http.MethodGet, "/api/dashboards/"+exportedDashboardID, stored)
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
	require.NoError(t, cmdErr)
	return server.Requests()
}

// Adding an origin to an exported dashboard must update that dashboard, not
// create a second one at the origin. The id is read first, and the update does
// not send the origin, so the stored origin stays as it was created.
func TestApply_Dashboard_IDFoundUpdatesAtIDWithoutOrigin(t *testing.T) {
	requests := applyExportedDashboardWithNewOrigin(t, http.StatusOK)

	assert.Equal(t, []string{
		"GET /api/dashboards/" + exportedDashboardID,
		"PUT /api/dashboards/" + exportedDashboardID,
	}, methodsAndPaths(requests))

	var body dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(requests[1].Body, &body))
	assert.Empty(t, body.GetOrigin(), "an update never sends the origin")
}

func TestApply_Dashboard_IDNotFoundCreatesAtOrigin(t *testing.T) {
	requests := applyExportedDashboardWithNewOrigin(t, http.StatusNotFound)

	assert.Equal(t, []string{
		"GET /api/dashboards/" + exportedDashboardID,
		"GET /api/dashboards/" + exportedDashboardOrigin,
		"PUT /api/dashboards/" + exportedDashboardOrigin,
	}, methodsAndPaths(requests))

	var body dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(requests[2].Body, &body))
	assert.Equal(t, exportedDashboardOrigin, body.GetOrigin(), "a create sends the origin")
}

func TestApply_Dashboard_RoundTrip(t *testing.T) {
	testutil.SetupTestEnv(t)

	const dashboardID = "test-dashboard-id"
	const getPath = "/api/dashboards/" + dashboardID

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "dashboard.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dashboard
metadata:
  dash0extensions:
    id: test-dashboard-id
  name: Test Dashboard
spec:
  display:
    name: Test Dashboard
  layouts:
    - kind: Grid
      spec:
        items: []
  panels: {}
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	// --- First apply: dashboard does not exist yet ---
	server.On(http.MethodGet, getPath, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	// The id is not found, so the first apply PUTs by the inferred origin.
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd1 := NewApplyCmd()
	cmd1.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err1 error
	output1 := testutil.CaptureStdout(t, func() {
		err1 = cmd1.Execute()
	})
	require.NoError(t, err1)
	assert.Contains(t, output1, "created")

	putReq := findRequest(server.Requests(), http.MethodPut, getPath)
	require.NotNil(t, putReq, "expected a PUT request on first apply")
	var dashboardBody dash0api.DashboardDefinition
	require.NoError(t, json.Unmarshal(putReq.Body, &dashboardBody))
	if dashboardBody.Metadata.Dash0Extensions != nil {
		assert.Nil(t, dashboardBody.Metadata.Dash0Extensions.Id, "ID should be cleared from the body; it is passed as the URL path parameter")
	}

	// --- Second apply: dashboard now exists under the same ID ---
	server.Reset()
	server.On(http.MethodGet, getPath, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDashboardsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd2 := NewApplyCmd()
	cmd2.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err2 error
	output2 := testutil.CaptureStdout(t, func() {
		err2 = cmd2.Execute()
	})
	require.NoError(t, err2)
	assert.NotContains(t, output2, "created")
	assert.Contains(t, output2, "no changes")
}

func TestApply_CheckRule_IDNotFoundCreatesAtTheID(t *testing.T) {
	testutil.SetupTestEnv(t)

	// A check rule whose id is not found is created at that id, so the file
	// keeps its id.
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "checkrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: CheckRule
id: new-rule-uuid
name: test-check-rule
expression: up == 0
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// GET returns 404 — the check rule doesn't exist yet
	server.On(http.MethodGet, "/api/alerting/check-rules/new-rule-uuid", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
		Validator:  testutil.RequireHeaders,
	})
	// PUT (create-or-replace) succeeds
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Check rule")
	assert.Contains(t, output, "created")

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, "/api/alerting/check-rules/new-rule-uuid"), "expected a PUT at the id")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPut, "/api/alerting/check-rules/"+asset.InferOrigin("checkrule", "test-check-rule", "default")))
}

func TestApply_CheckRule_RoundTrip(t *testing.T) {
	// Applying the same check rule twice must be idempotent: the first apply
	// creates the rule (GET returns 404), and the second apply updates it
	// (GET returns 200).
	const ruleID = "47b6ccbe-82ab-47c6-a613-ce0d7f34353e"
	const getPath = "/api/alerting/check-rules/" + ruleID
	documents := map[string]string{
		"id only": `kind: CheckRule
id: 47b6ccbe-82ab-47c6-a613-ce0d7f34353e
name: test-check-rule
expression: up == 0
`,
		"id and the same origin": `kind: CheckRule
id: 47b6ccbe-82ab-47c6-a613-ce0d7f34353e
name: test-check-rule
expression: up == 0
labels:
  dash0.com/origin: 47b6ccbe-82ab-47c6-a613-ce0d7f34353e
`,
	}
	for name, document := range documents {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			tmpDir := t.TempDir()
			yamlFile := filepath.Join(tmpDir, "checkrule.yaml")
			err := os.WriteFile(yamlFile, []byte(document), 0644)
			require.NoError(t, err)

			server := testutil.NewMockServer(t, testutil.FixturesDir())

			// --- First apply: rule does not exist yet ---
			server.On(http.MethodGet, getPath, testutil.MockResponse{
				StatusCode: http.StatusNotFound,
				BodyFile:   testutil.FixtureCheckRulesNotFound,
			})
			// The id is not found, so the first apply creates the rule at the id.
			server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)

			cmd1 := NewApplyCmd()
			cmd1.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

			var err1 error
			output1 := testutil.CaptureStdout(t, func() {
				err1 = cmd1.Execute()
			})
			require.NoError(t, err1)
			assert.Contains(t, output1, "created")

			require.NotNil(t, findRequest(server.Requests(), http.MethodPut, getPath), "expected a PUT at the id on first apply")

			// --- Second apply: rule now exists under the same user-defined ID ---
			server.Reset()
			server.On(http.MethodGet, getPath, testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   testutil.FixtureCheckRulesImportSuccess,
				Validator:  testutil.RequireHeaders,
			})
			server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)

			cmd2 := NewApplyCmd()
			cmd2.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

			var err2 error
			output2 := testutil.CaptureStdout(t, func() {
				err2 = cmd2.Execute()
			})
			require.NoError(t, err2)
			// Must update, not create again
			assert.NotContains(t, output2, "created")
			// GET and Update return the same fixture, so no diff → "no changes"
			assert.Contains(t, output2, "no changes")
		})
	}
}

func TestApply_CheckRule_IDAndAnotherOriginFailsValidation(t *testing.T) {
	// Each apply of these documents would fail, so validation rejects them
	// before any request, on the first apply as on every later one.
	documents := map[string]string{
		"check rule": `kind: CheckRule
id: rule-id
name: test-check-rule
expression: up == 0
labels:
  dash0.com/origin: rule-origin
`,
		"multi-alert PrometheusRule": `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: app-rules
  labels:
    dash0.com/id: rules-id
    dash0.com/origin: rules-origin
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: up == 0
        - alert: DiskFull
          expr: up == 0
`,
	}
	for name, document := range documents {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(document), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())

			for range 2 {
				cmd := NewApplyCmd()
				cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
				var err error
				testutil.CaptureStdout(t, func() { err = cmd.Execute() })
				require.Error(t, err)
				assert.Contains(t, err.Error(), "validation failed")
				assert.Contains(t, err.Error(), "remove dash0.com/origin or the id")
			}
			assert.Empty(t, server.Requests())
		})
	}
}

func TestApply_View_Updated(t *testing.T) {
	testutil.SetupTestEnv(t)

	viewID := "existing-view-uuid"
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "view.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: View
metadata:
  name: test-view
  labels:
    dash0.com/id: existing-view-uuid
spec:
  display:
    name: Test View
  type: logs
  filter: []
  table:
    columns: []
    sort: []
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// View exists — GET by Dash0Comid returns 200
	server.On(http.MethodGet, "/api/views/"+viewID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureViewsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	// Update succeeds
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	// Output is a diff; since GET and Update return the same fixture, expect "no changes"
	assert.Contains(t, output, "View")
	assert.Contains(t, output, "no changes")

	// Verify the update request body has server-generated fields stripped
	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathViews)
	require.NotNil(t, updateReq, "expected an update request for view")

	var view dash0api.ViewDefinition
	require.NoError(t, json.Unmarshal(updateReq.Body, &view))

	assert.Nil(t, view.Metadata.Labels.Dash0Comorigin)
	assert.Nil(t, view.Metadata.Labels.Dash0Comversion)
	assert.Nil(t, view.Metadata.Labels.Dash0Comsource)
	assert.Nil(t, view.Metadata.Labels.Dash0Comdataset)
	assert.Equal(t, "existing-view-uuid", *view.Metadata.Labels.Dash0Comid)
}

func TestApply_View_PreservesAnnotationsAndPermissions(t *testing.T) {
	testutil.SetupTestEnv(t)

	viewID := "existing-view-uuid"
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "view.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: View
metadata:
  name: test-view
  annotations:
    dash0.com/folder-path: /views/errors
    dash0.com/sharing: team-456
  labels:
    dash0.com/id: existing-view-uuid
spec:
  display:
    name: Test View
  type: logs
  filter: []
  permissions:
    - actions:
        - "views:read"
        - "views:write"
      userId: user-abc-123
  table:
    columns: []
    sort: []
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/views/"+viewID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureViewsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)

	// Verify user-settable annotations and permissions are preserved
	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathViews)
	require.NotNil(t, updateReq, "expected an update request for view")

	var view dash0api.ViewDefinition
	require.NoError(t, json.Unmarshal(updateReq.Body, &view))

	require.NotNil(t, view.Metadata.Annotations)
	assert.Equal(t, "/views/errors", *view.Metadata.Annotations.Dash0ComfolderPath)
	assert.Equal(t, "team-456", *view.Metadata.Annotations.Dash0Comsharing)
	assert.Nil(t, view.Metadata.Annotations.Dash0ComdeletedAt)
	// Permissions are preserved
	require.NotNil(t, view.Spec.Permissions)
	require.Len(t, *view.Spec.Permissions, 1)
	assert.Equal(t, "user-abc-123", *(*view.Spec.Permissions)[0].UserId)
	// Server-generated label fields are stripped
	assert.Nil(t, view.Metadata.Labels.Dash0Comorigin)
	assert.Nil(t, view.Metadata.Labels.Dash0Comversion)
	assert.Nil(t, view.Metadata.Labels.Dash0Comdataset)
}

func TestApply_SyntheticCheck_Updated(t *testing.T) {
	testutil.SetupTestEnv(t)

	checkID := "existing-check-uuid"
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "syntheticcheck.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: SyntheticCheck
metadata:
  name: test-synthetic-check
  labels:
    dash0.com/id: existing-check-uuid
spec:
  display:
    name: Test Synthetic Check
  http:
    url: https://example.com/health
    method: GET
  scheduling:
    interval: 1m
    timeout: 30s
  locations:
    - eu-west-1
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// Synthetic check exists — GET by Dash0Comid returns 200
	server.On(http.MethodGet, "/api/synthetic-checks/"+checkID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureSyntheticChecksImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	// Update succeeds
	server.WithSyntheticChecksUpdate(testutil.FixtureSyntheticChecksImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	// Output is a diff; since GET and Update return the same fixture, expect "no changes"
	assert.Contains(t, output, "Synthetic check")
	assert.Contains(t, output, "no changes")

	// Verify the update request body has server-generated fields stripped
	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathSyntheticChecks)
	require.NotNil(t, updateReq, "expected an update request for synthetic check")

	var check dash0api.SyntheticCheckDefinition
	require.NoError(t, json.Unmarshal(updateReq.Body, &check))

	assert.Nil(t, check.Metadata.Labels.Dash0Comorigin)
	assert.Nil(t, check.Metadata.Labels.Dash0Comversion)
	assert.Nil(t, check.Metadata.Labels.Dash0Comdataset)
	assert.Equal(t, "existing-check-uuid", *check.Metadata.Labels.Dash0Comid)
}

func TestApply_SyntheticCheck_PreservesAnnotationsAndPermissions(t *testing.T) {
	testutil.SetupTestEnv(t)

	checkID := "existing-check-uuid"
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "syntheticcheck.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: SyntheticCheck
metadata:
  name: test-synthetic-check
  annotations:
    dash0.com/folder-path: /checks/health
    dash0.com/sharing: team-789
  labels:
    dash0.com/id: existing-check-uuid
spec:
  display:
    name: Test Synthetic Check
  permissions:
    - actions:
        - "synthetic_check:read"
        - "synthetic_check:write"
      role: admin
  http:
    url: https://example.com/health
    method: GET
  scheduling:
    interval: 1m
    timeout: 30s
  locations:
    - eu-west-1
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/synthetic-checks/"+checkID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureSyntheticChecksImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithSyntheticChecksUpdate(testutil.FixtureSyntheticChecksImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)

	// Verify user-settable annotations and permissions are preserved
	updateReq := findRequest(server.Requests(), http.MethodPut, apiPathSyntheticChecks)
	require.NotNil(t, updateReq, "expected an update request for synthetic check")

	var check dash0api.SyntheticCheckDefinition
	require.NoError(t, json.Unmarshal(updateReq.Body, &check))

	require.NotNil(t, check.Metadata.Annotations)
	assert.Equal(t, "/checks/health", *check.Metadata.Annotations.Dash0ComfolderPath)
	assert.Equal(t, "team-789", *check.Metadata.Annotations.Dash0Comsharing)
	assert.Nil(t, check.Metadata.Annotations.Dash0ComdeletedAt)
	// Permissions are preserved
	require.NotNil(t, check.Spec.Permissions)
	require.Len(t, *check.Spec.Permissions, 1)
	assert.Equal(t, "admin", *(*check.Spec.Permissions)[0].Role)
	// Server-generated label fields are stripped
	assert.Nil(t, check.Metadata.Labels.Dash0Comorigin)
	assert.Nil(t, check.Metadata.Labels.Dash0Comversion)
	assert.Nil(t, check.Metadata.Labels.Dash0Comdataset)
}

// countOccurrences counts the number of times substr appears in s
func countOccurrences(s, substr string) int {
	count := 0
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			count++
		}
	}
	return count
}

// findRequest finds the first request matching the given method whose path starts with pathPrefix.
func findRequest(requests []testutil.RecordedRequest, method string, pathPrefix string) *testutil.RecordedRequest {
	for _, req := range requests {
		if req.Method == method && strings.HasPrefix(req.Path, pathPrefix) {
			return &req
		}
	}
	return nil
}

func TestApply_View_Created_PreservesFilterValues(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "view.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: View
metadata:
  name: test-view-with-filter
spec:
  display:
    name: Test View With Filter
  type: logs
  filter:
    - key: otel.log.severity.range
      operator: is_one_of
      values:
        - "ERROR"
        - "FATAL"
    - key: service.name
      operator: is
      value: "my-service"
  table:
    columns: []
    sort: []
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsCreate(testutil.FixtureViewsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "View")
	assert.Contains(t, output, "created")

	// Verify filter values survive the YAML parse → JSON serialize round-trip
	createReq := findRequest(server.Requests(), http.MethodPut, apiPathViews)
	require.NotNil(t, createReq, "expected a create request for view")
	var view dash0api.ViewDefinition
	require.NoError(t, json.Unmarshal(createReq.Body, &view))
	require.NotNil(t, view.Spec.Filter)
	filters := *view.Spec.Filter
	require.Len(t, filters, 2)
	assert.Equal(t, "otel.log.severity.range", string(filters[0].Key))
	assert.Equal(t, dash0api.AttributeFilterOperator("is_one_of"), filters[0].Operator)
	require.NotNil(t, filters[0].Values)
	assert.Len(t, *filters[0].Values, 2)
	assert.Equal(t, "service.name", string(filters[1].Key))
	assert.Equal(t, dash0api.AttributeFilterOperator("is"), filters[1].Operator)
}

func TestApply_View_IDNotFoundCreatesByInferredOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)

	// An id that is not found is never written to: the view is created by
	// its inferred origin, without the id.
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "view.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: View
metadata:
  name: test-view
  labels:
    dash0.com/id: new-view-uuid
spec:
  display:
    name: Test View
  type: logs
  filter: []
  table:
    columns: []
    sort: []
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// GET returns 404 — the view doesn't exist yet
	server.On(http.MethodGet, "/api/views/new-view-uuid", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
		Validator:  testutil.RequireHeaders,
	})
	// PUT (create-or-replace) succeeds
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "View")
	assert.Contains(t, output, "created")

	putReq := findRequest(server.Requests(), http.MethodPut, "/api/views/"+asset.InferOrigin("view", "test-view", "default"))
	require.NotNil(t, putReq, "expected a PUT request for view")
	var view dash0api.ViewDefinition
	require.NoError(t, json.Unmarshal(putReq.Body, &view))
	require.NotNil(t, view.Metadata.Labels)
	assert.Nil(t, view.Metadata.Labels.Dash0Comid)
}

func TestApply_View_RoundTrip(t *testing.T) {
	testutil.SetupTestEnv(t)

	const viewID = "test-view-id"
	const getPath = "/api/views/" + viewID

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "view.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: View
metadata:
  name: test-view
  labels:
    dash0.com/id: test-view-id
spec:
  display:
    name: Test View
  type: logs
  filter: []
  table:
    columns: []
    sort: []
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	// --- First apply: view does not exist yet ---
	server.On(http.MethodGet, getPath, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	// The id is not found, so the first apply PUTs by the inferred origin.
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)

	cmd1 := NewApplyCmd()
	cmd1.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err1 error
	output1 := testutil.CaptureStdout(t, func() {
		err1 = cmd1.Execute()
	})
	require.NoError(t, err1)
	assert.Contains(t, output1, "created")

	putReq := findRequest(server.Requests(), http.MethodPut, "/api/views/"+asset.InferOrigin("view", "test-view", "default"))
	require.NotNil(t, putReq, "expected a PUT to the inferred origin on first apply")
	var viewBody dash0api.ViewDefinition
	require.NoError(t, json.Unmarshal(putReq.Body, &viewBody))
	require.NotNil(t, viewBody.Metadata.Labels)
	assert.Nil(t, viewBody.Metadata.Labels.Dash0Comid)

	// --- Second apply: view now exists under the same ID ---
	server.Reset()
	server.On(http.MethodGet, getPath, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureViewsImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)

	cmd2 := NewApplyCmd()
	cmd2.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err2 error
	output2 := testutil.CaptureStdout(t, func() {
		err2 = cmd2.Execute()
	})
	require.NoError(t, err2)
	assert.NotContains(t, output2, "created")
	assert.Contains(t, output2, "no changes")
}

func TestApply_SyntheticCheck_IDNotFoundCreatesByInferredOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)

	// An id that is not found is never written to: the synthetic check is created by
	// its inferred origin, without the id.
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "syntheticcheck.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: SyntheticCheck
metadata:
  name: test-synthetic-check
  labels:
    dash0.com/id: new-check-uuid
spec:
  display:
    name: Test Synthetic Check
  http:
    url: https://example.com/health
    method: GET
  scheduling:
    interval: 1m
    timeout: 30s
  locations:
    - eu-west-1
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// GET returns 404 — the synthetic check doesn't exist yet
	server.On(http.MethodGet, "/api/synthetic-checks/new-check-uuid", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureSyntheticChecksNotFound,
		Validator:  testutil.RequireHeaders,
	})
	// PUT (create-or-replace) succeeds
	server.WithSyntheticChecksUpdate(testutil.FixtureSyntheticChecksImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Synthetic check")
	assert.Contains(t, output, "created")

	putReq := findRequest(server.Requests(), http.MethodPut, "/api/synthetic-checks/"+asset.InferOrigin("syntheticcheck", "test-synthetic-check", "default"))
	require.NotNil(t, putReq, "expected a PUT request for synthetic check")
	var check dash0api.SyntheticCheckDefinition
	require.NoError(t, json.Unmarshal(putReq.Body, &check))
	require.NotNil(t, check.Metadata.Labels)
	assert.Nil(t, check.Metadata.Labels.Dash0Comid)
}

func TestApply_SyntheticCheck_RoundTrip(t *testing.T) {
	testutil.SetupTestEnv(t)

	const checkID = "test-synthetic-check-id"
	const getPath = "/api/synthetic-checks/" + checkID

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "syntheticcheck.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: SyntheticCheck
metadata:
  name: test-synthetic-check
  labels:
    dash0.com/id: test-synthetic-check-id
spec:
  display:
    name: Test Synthetic Check
  http:
    url: https://example.com/health
    method: GET
  scheduling:
    interval: 1m
    timeout: 30s
  locations:
    - eu-west-1
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	// --- First apply: synthetic check does not exist yet ---
	server.On(http.MethodGet, getPath, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureSyntheticChecksNotFound,
	})
	// The id is not found, so the first apply PUTs by the inferred origin.
	server.WithSyntheticChecksUpdate(testutil.FixtureSyntheticChecksImportSuccess)

	cmd1 := NewApplyCmd()
	cmd1.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err1 error
	output1 := testutil.CaptureStdout(t, func() {
		err1 = cmd1.Execute()
	})
	require.NoError(t, err1)
	assert.Contains(t, output1, "created")

	putReq := findRequest(server.Requests(), http.MethodPut, "/api/synthetic-checks/"+asset.InferOrigin("syntheticcheck", "test-synthetic-check", "default"))
	require.NotNil(t, putReq, "expected a PUT to the inferred origin on first apply")
	var checkBody dash0api.SyntheticCheckDefinition
	require.NoError(t, json.Unmarshal(putReq.Body, &checkBody))
	require.NotNil(t, checkBody.Metadata.Labels)
	assert.Nil(t, checkBody.Metadata.Labels.Dash0Comid)

	// --- Second apply: synthetic check now exists under the same ID ---
	server.Reset()
	server.On(http.MethodGet, getPath, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureSyntheticChecksImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithSyntheticChecksUpdate(testutil.FixtureSyntheticChecksImportSuccess)

	cmd2 := NewApplyCmd()
	cmd2.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err2 error
	output2 := testutil.CaptureStdout(t, func() {
		err2 = cmd2.Execute()
	})
	require.NoError(t, err2)
	assert.NotContains(t, output2, "created")
	assert.Contains(t, output2, "no changes")
}

func TestApply_PrometheusRule_RecordingOnly(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "recordingrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: cpu-recording
spec:
  groups:
    - name: cpu-averages
      interval: 1m
      rules:
        - record: instance:cpu_usage:avg5m
          expr: avg without(cpu) (rate(node_cpu_seconds_total{mode!="idle"}[5m]))
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.WithRecordingRulesCreate(testutil.FixtureRecordingRulesCreateSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Recording rule")
	assert.Contains(t, output, "created")

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathRecordingRules), "expected PUT to recording-rules")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPut, apiPathCheckRules), "did not expect PUT to check-rules")

	createReq := findRequest(server.Requests(), http.MethodPut, apiPathRecordingRules)
	var rule dash0api.RecordingRule
	require.NoError(t, json.Unmarshal(createReq.Body, &rule))
	require.Len(t, rule.Spec.Groups, 1)
	require.Len(t, rule.Spec.Groups[0].Rules, 1)
	require.NotNil(t, rule.Spec.Groups[0].Rules[0].Record)
	assert.Equal(t, "instance:cpu_usage:avg5m", *rule.Spec.Groups[0].Rules[0].Record)
}

func TestApply_PrometheusRule_Mixed(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "mixed.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: mixed-rules
spec:
  groups:
    - name: combined-group
      interval: 1m
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
          for: 5m
          labels:
            severity: critical
        - record: instance:cpu_usage:avg5m
          expr: avg without(cpu) (rate(node_cpu_seconds_total{mode!="idle"}[5m]))
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesCreate(testutil.FixtureCheckRulesImportSuccess)
	server.WithRecordingRulesCreate(testutil.FixtureRecordingRulesCreateSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Check rule")
	assert.Contains(t, output, "Recording rule")
	assert.Equal(t, 2, countOccurrences(output, "created"))

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathCheckRules), "expected PUT to check-rules")
	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathRecordingRules), "expected PUT to recording-rules")

	createReq := findRequest(server.Requests(), http.MethodPut, apiPathRecordingRules)
	var rule dash0api.RecordingRule
	require.NoError(t, json.Unmarshal(createReq.Body, &rule))
	require.Len(t, rule.Spec.Groups, 1)
	require.Len(t, rule.Spec.Groups[0].Rules, 1, "recording-rules body should contain only the record rule, not the alert")
	require.NotNil(t, rule.Spec.Groups[0].Rules[0].Record)
	assert.Equal(t, "instance:cpu_usage:avg5m", *rule.Spec.Groups[0].Rules[0].Record)
	assert.Nil(t, rule.Spec.Groups[0].Rules[0].Alert)
}

func TestApply_PrometheusRule_EmptyRules(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "empty.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: empty-rules
spec:
  groups:
    - name: empty-group
      rules: []
`), 0644)
	require.NoError(t, err)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})

	cmdErr := cmd.Execute()

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "no alerting or recording rules")
}

func TestApply_PrometheusRule_RecordingOnly_UpdatesWhenIDSet(t *testing.T) {
	testutil.SetupTestEnv(t)

	const ruleID = "f47ac10b-58cc-4372-a567-0e02b2c3d479"

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "recordingrule.yaml")
	err := os.WriteFile(yamlFile, []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: CPU Usage Average
  labels:
    dash0.com/id: f47ac10b-58cc-4372-a567-0e02b2c3d479
spec:
  groups:
    - name: cpu-averages
      interval: 1m
      rules:
        - record: instance:cpu_usage:avg5m
          expr: avg without(cpu) (rate(node_cpu_seconds_total{mode!="idle"}[5m]))
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathRecordingRules+"/"+ruleID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureRecordingRulesGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.WithRecordingRulesUpdate(testutil.FixtureRecordingRulesGetSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Recording rule")
	assert.Contains(t, output, "no changes")

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathRecordingRules+"/"+ruleID), "expected PUT to recording-rules/<id>")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathRecordingRules), "did not expect POST")
}

func TestApply_NotificationChannel_Created(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "channel.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dash0NotificationChannel
metadata:
  name: Slack Alerts
spec:
  type: slack
  config:
    url: https://hooks.slack.com/services/T00/B00/XXX
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	origin := asset.InferOrigin("notificationchannel", "Slack Alerts", "")
	server.On(http.MethodPut, apiPathNotificationChannels+"/"+origin, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureNotificationChannelsCreateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Notification channel")
	assert.Contains(t, output, "created")

	createReq := findRequest(server.Requests(), http.MethodPut, apiPathNotificationChannels+"/"+origin)
	require.NotNil(t, createReq, "expected a PUT by the inferred origin")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathNotificationChannels), "apply never creates by POST")
	var channel dash0api.NotificationChannelDefinition
	require.NoError(t, json.Unmarshal(createReq.Body, &channel))
	assert.Equal(t, origin, dash0api.GetNotificationChannelOrigin(&channel), "a create sends the origin")
	assert.NotContains(t, createReq.Query, "dataset=", "notification channels are org-level and must not carry a dataset query parameter")
}

func TestApply_NotificationChannel_UpdatedByOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "channel.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dash0NotificationChannel
metadata:
  name: Slack Alerts
  labels:
    dash0.com/origin: my-origin
spec:
  type: slack
  config:
    url: https://hooks.slack.com/services/T00/B00/XXX
`), 0644)
	require.NoError(t, err)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, notificationChannelIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureNotificationChannelsGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, notificationChannelIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureNotificationChannelsGetSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Notification channel")

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathNotificationChannels+"/my-origin"), "expected PUT to notification-channels/my-origin")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathNotificationChannels), "did not expect POST")
}

func TestApply_NotificationChannel_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "channel.yaml")
	err := os.WriteFile(yamlFile, []byte(`kind: Dash0NotificationChannel
metadata:
  name: Slack Alerts
  labels:
    dash0.com/id: abc-123
spec:
  type: slack
  config:
    url: https://hooks.slack.com/services/T00/B00/XXX
`), 0644)
	require.NoError(t, err)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run")
	assert.Contains(t, output, "Notification channel")
	assert.Contains(t, output, "Slack Alerts")
	assert.Contains(t, output, "abc-123")
}

// sloYAMLWithOrigin is an SLO document carrying only dash0.com/origin (the
// client-settable upsert key). Its spec is identical to slos/get_success.json so
// that a re-apply is a genuine no-op.
const sloYAMLWithOrigin = `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability
  labels:
    dash0.com/origin: cli-roundtrip-origin
  annotations:
    dash0.com/display-name: Checkout availability
    dash0.com/enabled: "true"
spec:
  description: 99 percent of checkout HTTP requests succeed over a rolling 28-day window.
  service: checkout
  budgetingMethod: Occurrences
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-success-ratio
    spec:
      ratioMetric:
        counter: true
        good:
          metricSource:
            type: Prometheus
            spec:
              query: 'http_server_request_duration_seconds_count{service_name="checkout",http_response_status_code!~"5.."}'
        total:
          metricSource:
            type: Prometheus
            spec:
              query: 'http_server_request_duration_seconds_count{service_name="checkout"}'
  objectives:
    - displayName: 99% availability
      target: 0.99
`

// TestApply_SLO_DryRunShowsOriginAsIdentifier pins that the dry-run listing
// shows an identifier for the recommended SLO document form. SLO ids are
// server-assigned, so an origin-only document is the form users write — and
// without an origin fallback the dry run printed the name with no identifier at
// all. Mirrors the notification-channel and team fallbacks.
func TestApply_SLO_DryRunShowsOriginAsIdentifier(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloYAMLWithOrigin), 0644))

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run")
	assert.Contains(t, output, "Checkout availability")
	assert.Contains(t, output, "cli-roundtrip-origin",
		"an origin-only SLO must show its origin as the identifier — origin is the upsert key")
}

// TestApply_SLO_SecondApplyReportsNoChanges pins actual idempotency for SLOs,
// matching the contract every sibling asset already meets (see
// TestApply_Dashboard_* above): re-applying an unchanged document must report
// "no changes", not merely avoid creating a duplicate.
//
// The second apply reproduces the exact server behavior observed in CI: the PUT
// response is the GET response with dash0.com/updated-at and dash0.com/version
// bumped, and nothing else changed. SLO was the only asset missing a case in
// asset.marshalForDiff, so neither side of the diff was normalized and apply
// printed a spurious two-line version/updated-at diff on every re-apply. This
// test needs no live API, which matters because the roundtrip scripts only run
// on the `static` CI shard.
func TestApply_SLO_SecondApplyReportsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)

	const origin = "cli-roundtrip-origin"
	getPath := apiPathSLOs + "/" + origin

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloYAMLWithOrigin), 0644))

	// --- First apply: the SLO does not exist yet. Origin PUT is
	// create-or-replace, so apply PUTs and reports "created". ---
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   fixtureSLOsNotFound,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureSLOsCreateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd1 := NewApplyCmd()
	cmd1.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err1 error
	output1 := testutil.CaptureStdout(t, func() {
		err1 = cmd1.Execute()
	})
	require.NoError(t, err1)
	assert.Contains(t, output1, "created")

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, getPath),
		"origin-only input must upsert via PUT /api/slos/{origin}")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathSLOs),
		"origin-only input must never POST a duplicate")

	// --- Second apply: the SLO now exists under the same origin, and the
	// server bumps updated-at/version on the PUT even though the body is
	// unchanged. A fresh mock server is used rather than Reset(), because
	// Reset() only clears recorded requests: OnPattern appends and the first
	// matching route wins, so the 404 GET above would otherwise still answer. ---
	server = testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureSLOsGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureSLOsUpdateUnchanged,
		Validator:  testutil.RequireHeaders,
	})

	cmd2 := NewApplyCmd()
	cmd2.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err2 error
	output2 := testutil.CaptureStdout(t, func() {
		err2 = cmd2.Execute()
	})
	require.NoError(t, err2)

	assert.NotContains(t, output2, "created", "a second apply must not create a duplicate")
	assert.Contains(t, output2, "no changes", "re-applying an unchanged SLO must report no changes")
	// The regression itself: server-managed fields must not surface as a diff.
	assert.NotContains(t, output2, "dash0.com/updated-at",
		"a server-bumped updated-at must not render as a change")
	assert.NotContains(t, output2, "dash0.com/version",
		"a server-bumped version must not render as a change")
	assert.NotContains(t, output2, "SLO (before)", "no unified diff should be printed at all")

	// Idempotency is an upsert, not a create: the second apply still PUTs by origin.
	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, getPath),
		"second apply must upsert by origin")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathSLOs),
		"second apply must never POST")
}

const tsaDoc = `apiVersion: dash0.com/v1alpha1
kind: Dash0TimeSeriesAggregation
metadata:
  name: http-server-request-duration
  labels:
    dash0.com/origin: http-server-request-duration
spec:
  enabled: true
  display:
    name: HTTP server request duration
  match:
    metricNameMatcher:
      operator: is
      value: http.server.request.duration
  sample:
    interval: 5m
`

// apply must route this kind through the same PUT-by-origin path that create
// uses. POST is unreachable, because the API rejects an origin that already
// exists, so a second apply of the same document would fail.
func TestApply_TimeSeriesAggregation_UpsertByOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "aggregation.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(tsaDoc), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, timeSeriesAggOriginPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   "timeseriesaggregations/error_not_found.json",
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, timeSeriesAggOriginPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   "timeseriesaggregations/create_response.json",
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Time series aggregation")
	assert.Contains(t, output, "created")

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathTimeSeriesAggs+"/http-server-request-duration"), "expected PUT by origin")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathTimeSeriesAggs), "did not expect POST")
}

// Without an origin, the aggregation is created by its inferred origin instead
// of failing validation.
func TestApply_TimeSeriesAggregation_WithoutOriginUpsertsByInferredOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "aggregation.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`apiVersion: dash0.com/v1alpha1
kind: Dash0TimeSeriesAggregation
metadata:
  name: no-origin
spec:
  enabled: true
  display:
    name: No origin
  match:
    metricNameMatcher:
      operator: is
      value: http.server.request.duration
  sample:
    interval: 5m
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	path := apiPathTimeSeriesAggs + "/" + asset.InferOrigin("timeseriesaggregation", "no-origin", "default")
	server.On(http.MethodPut, path, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   "timeseriesaggregations/create_response.json",
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.NoError(t, cmdErr)
	assert.Equal(t, []string{"GET " + path, "PUT " + path}, methodsAndPaths(server.Requests()))
}

// Two documents without an identifier and with the same kind, name, and
// dataset would get the same origin, so the run fails before any write.
func TestApply_InferredOriginCollisionFailsValidation(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := t.TempDir()
	dashboard := []byte("kind: Dashboard\nmetadata:\n  name: checkout\nspec:\n  display:\n    name: Checkout\n")
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "a.yaml"), dashboard, 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "b.yaml"), dashboard, 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", tmpDir, "--api-url", server.URL, "--auth-token", testAuthToken})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), asset.InferOrigin("Dashboard", "checkout", "default"))
	assert.Contains(t, err.Error(), "a.yaml")
	assert.Contains(t, err.Error(), "b.yaml")
	assert.Empty(t, server.Requests(), "validation must fail before anything is written")
}

// Two documents with the same name and different ids write at their ids when
// both ids exist, so validation must not fail them.
func TestApply_DocumentsWithIDsAndTheSameNameWriteAtTheirIDs(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := writeIDOnlyCheckoutDashboards(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	for _, id := range []string{"id-a", "id-b"} {
		server.On(http.MethodGet, apiPathDashboards+"/"+id, testutil.MockResponse{
			StatusCode: http.StatusOK,
			BodyFile:   testutil.FixtureDashboardsImportSuccess,
			Validator:  testutil.RequireHeaders,
		})
	}
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", tmpDir, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() { err = cmd.Execute() })

	require.NoError(t, err)
	assert.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathDashboards+"/id-a"))
	assert.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathDashboards+"/id-b"))
}

// When neither id exists, both documents fall back to the same inferred
// origin, and the second must fail instead of replacing the first.
func TestApply_DocumentsWithIDsThatFallBackToTheSameInferredOriginFail(t *testing.T) {
	testutil.SetupTestEnv(t)

	tmpDir := writeIDOnlyCheckoutDashboards(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", tmpDir, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() { err = cmd.Execute() })

	origin := asset.InferOrigin("Dashboard", "checkout", "default")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "a.yaml")
	assert.Contains(t, err.Error(), "b.yaml")
	assert.Contains(t, err.Error(), origin)
	var puts int
	for _, r := range server.Requests() {
		if r.Method == http.MethodPut {
			puts++
		}
	}
	assert.Equal(t, 1, puts, "the second document must not write")
}

func writeIDOnlyCheckoutDashboards(t *testing.T) string {
	t.Helper()
	tmpDir := t.TempDir()
	for name, id := range map[string]string{"a.yaml": "id-a", "b.yaml": "id-b"} {
		doc := "kind: Dashboard\nmetadata:\n  name: checkout\n  labels:\n    dash0.com/id: " + id + "\nspec:\n  display:\n    name: Checkout\n"
		require.NoError(t, os.WriteFile(filepath.Join(tmpDir, name), []byte(doc), 0644))
	}
	return tmpDir
}

// The cross-dataset 400 must keep its explanation instead of being flattened
// into "invalid request" by HandleAPIError.
func TestApply_TimeSeriesAggregation_WrongDatasetHint(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "aggregation.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(tsaDoc), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, timeSeriesAggOriginPattern, testutil.MockResponse{
		StatusCode: http.StatusBadRequest,
		BodyFile:   "timeseriesaggregations/error_wrong_dataset.json",
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unique per organization")
}

// The dry-run listing must name the origin, which is the key apply upserts by,
// not a server-assigned id the document may not carry.
func TestApply_TimeSeriesAggregation_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "aggregation.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(tsaDoc), 0644))

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run")
	assert.Contains(t, output, "Time series aggregation")
	assert.Contains(t, output, "http-server-request-duration")
}

func TestApply_Restored(t *testing.T) {
	tests := []struct {
		name           string
		yaml           string
		path           string
		deletedFixture string
		putFixture     string
		want           string
		wantDiff       bool
		wantErr        string
	}{
		{
			name: "dashboard",
			yaml: `kind: Dashboard
metadata:
  name: test-dashboard
  dash0Extensions:
    id: test-dashboard-id
spec:
  display:
    name: Test Dashboard
`,
			path:           apiPathDashboards + "/test-dashboard-id",
			deletedFixture: testutil.FixtureDashboardsGetDeleted,
			putFixture:     testutil.FixtureDashboardsImportSuccess,
			want:           `Dashboard "Test Dashboard" (test-dashboard-id) restored`,
			wantErr:        `Dashboard "Test Dashboard" was saved, but the API still shows it as deleted`,
		},
		{
			name: "dashboard by origin",
			yaml: `kind: Dashboard
metadata:
  name: test-dashboard
  labels:
    dash0.com/origin: dash0-cli_checkout
spec:
  display:
    name: Test Dashboard
`,
			path:           apiPathDashboards + "/dash0-cli_checkout",
			deletedFixture: testutil.FixtureDashboardsGetDeleted,
			putFixture:     testutil.FixtureDashboardsImportSuccess,
			want:           `Dashboard "Test Dashboard" (test-dashboard-id) restored`,
			wantErr:        `Dashboard "Test Dashboard" was saved, but the API still shows it as deleted`,
		},
		{
			name: "view",
			yaml: `kind: Dash0View
metadata:
  name: test-view
  labels:
    dash0.com/id: test-view-id
spec:
  display:
    name: Test View
  type: logs
`,
			path:           apiPathViews + "/test-view-id",
			deletedFixture: testutil.FixtureViewsGetDeleted,
			putFixture:     testutil.FixtureViewsImportSuccess,
			want:           `View "Test View" (test-view-id) restored`,
			wantErr:        `View "Test View" was saved, but the API still shows it as deleted`,
		},
		{
			name: "synthetic check",
			yaml: `kind: Dash0SyntheticCheck
metadata:
  name: test-synthetic-check
  labels:
    dash0.com/id: test-synthetic-check-id
spec:
  display:
    name: Test Synthetic Check
`,
			path:           apiPathSyntheticChecks + "/test-synthetic-check-id",
			deletedFixture: testutil.FixtureSyntheticChecksGetDeleted,
			putFixture:     testutil.FixtureSyntheticChecksImportSuccess,
			want:           `Synthetic check "Test Synthetic Check" (test-synthetic-check-id) restored`,
			wantErr:        `Synthetic check "Test Synthetic Check" was saved, but the API still shows it as deleted`,
		},
		{
			name:           "SLO",
			yaml:           sloYAMLWithOrigin,
			path:           apiPathSLOs + "/cli-roundtrip-origin",
			deletedFixture: "slos/get_deleted.json",
			putFixture:     "slos/update_success.json",
			want:           `SLO "Checkout availability" (00000000-0000-0000-0000-000000000001) restored`,
			wantDiff:       true,
			wantErr:        `SLO "Checkout availability" was saved, but the API still shows it as deleted`,
		},
		{
			name: "recording rule",
			yaml: `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: CPU Usage Average
  labels:
    dash0.com/id: f47ac10b-58cc-4372-a567-0e02b2c3d479
spec:
  groups:
    - name: cpu-averages
      rules:
        - record: instance:cpu_usage:avg5m
          expr: avg without(cpu) (rate(node_cpu_seconds_total{mode!="idle"}[5m]))
`,
			path:           apiPathRecordingRules + "/f47ac10b-58cc-4372-a567-0e02b2c3d479",
			deletedFixture: testutil.FixtureRecordingRulesGetDeleted,
			putFixture:     testutil.FixtureRecordingRulesCreateSuccess,
			want:           `Recording rule "CPU Usage Average" (f47ac10b-58cc-4372-a567-0e02b2c3d479) restored`,
			wantDiff:       true,
			wantErr:        `Recording rule "CPU Usage Average" was saved, but the API still shows it as deleted`,
		},
		{
			name:           "time series aggregation",
			yaml:           tsaDoc,
			path:           apiPathTimeSeriesAggs + "/http-server-request-duration",
			deletedFixture: "timeseriesaggregations/get_deleted.json",
			putFixture:     "timeseriesaggregations/update_response.json",
			want:           `Time series aggregation "HTTP server request duration" (d54caa75-e94b-43c7-8470-23e4ab852ab6) restored`,
			wantDiff:       true,
			wantErr:        `Time series aggregation "HTTP server request duration" was saved, but the API still shows it as deleted`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("restored", func(t *testing.T) {
				output, server, err := applyToDeletedAsset(t, tt.yaml, tt.path, tt.deletedFixture, tt.putFixture)

				require.NoError(t, err)
				assert.Contains(t, output, tt.want)
				assert.NotContains(t, output, "no changes")
				assert.Equal(t, tt.wantDiff, strings.Contains(output, " (before)\n"), "diff in output:\n%s", output)
				assert.NotNil(t, findRequest(server.Requests(), http.MethodPut, tt.path), "expected a PUT to %s", tt.path)
			})
			t.Run("still deleted", func(t *testing.T) {
				output, _, err := applyToDeletedAsset(t, tt.yaml, tt.path, tt.deletedFixture, tt.deletedFixture)

				require.ErrorContains(t, err, tt.wantErr)
				assert.NotContains(t, output, "restored")
				assert.Contains(t, output, "Applied before error:\n  - "+strings.TrimSuffix(tt.want, " restored")+"\n")
			})
		})
	}
}

func applyToDeletedAsset(t *testing.T, yaml, path, deletedFixture, putFixture string) (string, *testutil.MockServer, error) {
	t.Helper()
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "asset.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(yaml), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, path, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   deletedFixture,
		Validator:  testutil.RequireHeaders,
	})
	server.On(http.MethodPut, path, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   putFixture,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	return output, server, cmdErr
}

const datasetDoc = `apiVersion: dash0.com/v1alpha1
kind: Dash0Dataset
metadata:
  name: Production
  labels:
    dash0.com/id: production
spec:
  retention:
    traces: 60d
    logs: 90d
  privacy:
    ipAddresses:
      endUser:
        storage: anonymize
    geoLocation:
      endUser:
        storage: up_to_country
  processing:
    spanEventsToLogs: true
`

func writeDatasetDoc(t *testing.T) string {
	t.Helper()
	yamlFile := filepath.Join(t.TempDir(), "dataset.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(datasetDoc), 0644))
	return yamlFile
}

func TestApply_Dataset_Created(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := writeDatasetDoc(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDatasetsNotFound,
	})
	server.OnPattern(http.MethodPut, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDatasetsCreateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, `Dataset "Production" (production) created`)

	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathDatasets), "a dataset is never created by POST")
	inferred := asset.InferOrigin("dataset", "production", "")
	createReq := findRequest(server.Requests(), http.MethodPut, apiPathDatasets+"/"+inferred)
	require.NotNil(t, createReq, "a dataset that does not exist is created by its inferred origin")
	assert.NotContains(t, createReq.Query, "dataset=", "datasets are org-level and must not carry a dataset query parameter")
	var body dash0api.DatasetDefinition
	require.NoError(t, json.Unmarshal([]byte(createReq.Body), &body))
	assert.Equal(t, "production", dash0api.GetDatasetID(&body))
	assert.Equal(t, inferred, dash0api.GetDatasetOrigin(&body), "a create sends its origin")
	assert.Equal(t, "dash0.com/v1alpha1", body.ApiVersion)
	require.NotNil(t, body.Spec.Retention)
	require.NotNil(t, body.Spec.Retention.Traces)
	assert.Equal(t, dash0api.RetentionClassN60d, *body.Spec.Retention.Traces)
	require.NotNil(t, body.Spec.Retention.Logs)
	assert.Equal(t, dash0api.RetentionClassN90d, *body.Spec.Retention.Logs)
	require.NotNil(t, body.Spec.Privacy)
	require.NotNil(t, body.Spec.Privacy.IpAddresses.EndUser.Storage)
	assert.Equal(t, dash0api.IpAddressStorageStrategyAnonymize, *body.Spec.Privacy.IpAddresses.EndUser.Storage)
	require.NotNil(t, body.Spec.Privacy.GeoLocation.EndUser.Storage)
	assert.Equal(t, dash0api.GeoLocationStorageStrategyUpToCountry, *body.Spec.Privacy.GeoLocation.EndUser.Storage)
	require.NotNil(t, body.Spec.Processing.SpanEventsToLogs)
	assert.True(t, *body.Spec.Processing.SpanEventsToLogs)
}

func TestApply_Dataset_UpdatedShowsDiff(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := writeDatasetDoc(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDatasetsGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDatasetsUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "--- Dataset (before)")
	assert.Contains(t, output, "+++ Dataset (after)")
	assert.Contains(t, output, "Production (renamed)")
	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathDatasets+"/production"), "expected PUT to datasets/production")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathDatasets), "did not expect POST")
}

func TestApply_Dataset_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := writeDatasetDoc(t)

	// No mock server: --dry-run must not call the API.
	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dry run")
	assert.Contains(t, output, `Apply Dataset "Production" (production)`)
}

func TestApply_Dataset_MissingSlugFailsValidation(t *testing.T) {
	testutil.SetupTestEnv(t)

	yamlFile := filepath.Join(t.TempDir(), "dataset.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte("apiVersion: dash0.com/v1alpha1\nkind: Dash0Dataset\nmetadata:\n  name: Production\nspec: {}\n"), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "validation failed")
	assert.Contains(t, cmdErr.Error(), "dash0.com/id")
	assert.Empty(t, server.Requests(), "validation must fail before any API call")
}

func TestApply_Dataset_APIVersionFailsValidation(t *testing.T) {
	cases := map[string]struct {
		apiVersionLine string
		wantErr        string
	}{
		"missing": {"", "dataset definition requires apiVersion: dash0.com/v1alpha1"},
		"unknown": {"apiVersion: dash0.com/v2\n", `unsupported dataset apiVersion "dash0.com/v2" (supported: dash0.com/v1alpha1)`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			yamlFile := filepath.Join(t.TempDir(), "dataset.yaml")
			doc := c.apiVersionLine + "kind: Dash0Dataset\nmetadata:\n  name: Production\n  labels:\n    dash0.com/id: production\nspec: {}\n"
			require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))

			server := testutil.NewMockServer(t, testutil.FixturesDir())

			cmd := NewApplyCmd()
			cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

			var cmdErr error
			testutil.CaptureStdout(t, func() {
				cmdErr = cmd.Execute()
			})

			require.Error(t, cmdErr)
			assert.Contains(t, cmdErr.Error(), "validation failed")
			assert.Contains(t, cmdErr.Error(), c.wantErr)
			assert.Empty(t, server.Requests(), "validation must fail before any API call")
		})
	}
}

// The dataset file sorts after the view file, yet the dataset must be created first:
// the API answers 403 for an asset whose dataset does not exist yet.
func TestApply_Dataset_AppliedBeforeAssetsThatSortFirst(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := t.TempDir()
	writeFileFixture(t, dir, "a-view.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: v\n  labels:\n    dash0.com/id: view-id\nspec:\n  query: \"true\"\n")
	writeFileFixture(t, dir, "z-dataset.yaml", datasetDoc)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDatasetsNotFound,
	})
	server.OnPattern(http.MethodPut, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureDatasetsCreateSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", dir, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	datasetAt, viewAt := -1, -1
	for i, req := range server.Requests() {
		if req.Method == http.MethodPut && strings.HasPrefix(req.Path, apiPathDatasets+"/") && datasetAt < 0 {
			datasetAt = i
		}
		if strings.HasPrefix(req.Path, "/api/views") && viewAt < 0 {
			viewAt = i
		}
	}
	require.GreaterOrEqual(t, datasetAt, 0, "expected a dataset create request")
	require.GreaterOrEqual(t, viewAt, 0, "expected a view request")
	assert.Less(t, datasetAt, viewAt, "the dataset must be created before the view")
}

const (
	apiPathSkills   = "/api/agent0/custom-skills"
	skillOriginPath = apiPathSkills + "/dash0-cli_incident-triage"

	skillDoc = `kind: Dash0Skill
metadata:
  labels:
    dash0.com/origin: dash0-cli_incident-triage
spec:
  files:
    - relativePath: SKILL.md
      content: |
        ---
        name: incident-triage
        description: Triage a production incident from its failed checks.
        ---

        Start from the failed check, then follow the trace to the failing service.
    - relativePath: references/runbook.md
      content: |
        # Runbook

        Check the deploy log first.
  permissions:
    - role: basic_member
      actions:
        - custom_skill:read
      defaultEnabled: false
`
)

func runApplyDoc(t *testing.T, serverURL, doc string, extraArgs ...string) (string, error) {
	t.Helper()
	yamlFile := filepath.Join(t.TempDir(), "skill.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))
	cmd := NewApplyCmd()
	cmd.SetArgs(append([]string{"-f", yamlFile, "--api-url", serverURL, "--auth-token", testAuthToken}, extraArgs...))
	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	return output, cmdErr
}

func TestApply_Skill_CreatedByOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureAgent0SkillsNotFound})
	server.On(http.MethodPut, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsCreateSuccess, Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, skillDoc)

	require.NoError(t, err)
	assert.Contains(t, output, `Agent0 skill "incident-triage" (dash0-cli_incident-triage) created`)
	put := findRequest(server.Requests(), http.MethodPut, skillOriginPath)
	require.NotNil(t, put)
	assert.NotContains(t, put.Query, "dataset=", "skills are org-level and must not carry a dataset query parameter")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathSkills), "PUT by origin is an upsert, so no POST")
	var body map[string]any
	require.NoError(t, json.Unmarshal(put.Body, &body))
	spec := body["spec"].(map[string]any)
	assert.Equal(t, []any{
		map[string]any{"role": "basic_member", "actions": []any{"custom_skill:read"}, "defaultEnabled": false},
	}, spec["permissions"])
}

// The fixture is what the server returns for skillDoc, so a re-apply must report no changes even though the
// server adds a version, timestamps, the per-user enabled state and the admin grant.
func TestApply_Skill_UnchangedReportsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsGetSuccess, Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsGetSuccess, Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, skillDoc)

	require.NoError(t, err)
	assert.Contains(t, output, "no changes")
}

func TestApply_Skill_UpdatedShowsDiff(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsGetSuccess, Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsUpdateSuccess, Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, skillDoc)

	require.NoError(t, err)
	assert.Contains(t, output, "--- Agent0 skill (before)")
	assert.Contains(t, output, "+      Check the deploy log, then the feature flags.")
	assert.NotContains(t, output, "dash0.com/version")
}

func TestApply_Skill_IDFallbackUpdatesOnly(t *testing.T) {
	testutil.SetupTestEnv(t)
	const idPath = apiPathSkills + "/cskl_01jb8k3m4n5p6q7r8s9t0v1w2x"
	doc := strings.Replace(skillDoc, "dash0.com/origin: dash0-cli_incident-triage", "dash0.com/id: cskl_01jb8k3m4n5p6q7r8s9t0v1w2x", 1)

	t.Run("existing skill is updated by id", func(t *testing.T) {
		server := testutil.NewMockServer(t, testutil.FixturesDir())
		server.On(http.MethodGet, idPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsGetSuccess, Validator: testutil.RequireHeaders})
		server.On(http.MethodPut, idPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsUpdateSuccess, Validator: testutil.RequireHeaders})

		_, err := runApplyDoc(t, server.URL, doc)

		require.NoError(t, err)
		assert.NotNil(t, findRequest(server.Requests(), http.MethodPut, idPath))
	})

	t.Run("unknown id is created by the inferred origin", func(t *testing.T) {
		inferredPath := apiPathSkills + "/" + asset.InferKindOrigin("skill", "incident-triage", nil)
		server := testutil.NewMockServer(t, testutil.FixturesDir())
		server.On(http.MethodGet, idPath, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureAgent0SkillsNotFound, Validator: testutil.RequireHeaders})
		server.On(http.MethodGet, inferredPath, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureAgent0SkillsNotFound, Validator: testutil.RequireHeaders})
		server.On(http.MethodPut, inferredPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsUpdateSuccess, Validator: testutil.RequireHeaders})

		_, err := runApplyDoc(t, server.URL, doc)

		require.NoError(t, err)
		put := findRequest(server.Requests(), http.MethodPut, inferredPath)
		require.NotNil(t, put)
		var body dash0api.SkillDefinition
		require.NoError(t, json.Unmarshal(put.Body, &body))
		assert.Empty(t, dash0api.GetCustomSkillID(&body), "the path selects the skill, so the body carries no foreign id")
		assert.Nil(t, findRequest(server.Requests(), http.MethodPut, idPath))
		assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathSkills))
	})
}

func TestApply_Skill_DuplicateNameExplained(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureAgent0SkillsNotFound})
	server.On(http.MethodPut, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusBadRequest, BodyFile: testutil.FixtureAgent0SkillsDuplicateName})

	_, err := runApplyDoc(t, server.URL, skillDoc)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `already named "incident-triage"`)
	assert.Contains(t, err.Error(), "\nHint:")
}

func TestApply_Skill_DefaultEnabledForbiddenExplained(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsGetSuccess})
	server.On(http.MethodPut, skillOriginPath, testutil.MockResponse{StatusCode: http.StatusForbidden, BodyFile: testutil.FixtureAgent0SkillsDefaultEnabledDenied})

	_, err := runApplyDoc(t, server.URL, skillDoc)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to set defaultEnabled")
	assert.Contains(t, err.Error(), "\nHint: admins may set defaultEnabled on any grant")
}

func TestApply_Skill_DryRunMakesNoAPICall(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	output, err := runApplyDoc(t, server.URL, skillDoc, "--dry-run")

	require.NoError(t, err)
	assert.Contains(t, output, "incident-triage")
	assert.Empty(t, server.Requests())
}

const (
	awsScrapeIntegrationID = "27755ed0-0009-422d-8c11-19c6dd72df98"
	apiPathAwsScrapeConfig = "/api/aws-metric-scrape-configs/" + awsScrapeIntegrationID

	awsScrapeConfigDoc = `apiVersion: dash0.com/v1alpha1
kind: Dash0AwsMetricScrapeConfig
metadata:
  name: production-account
  labels:
    dash0.com/id: ` + awsScrapeIntegrationID + `
spec:
  namespaces:
    - namespace: AWS/S3
      metrics:
        - BucketSizeBytes
`
)

func runApplyFile(t *testing.T, serverURL, path string, extra ...string) (string, string, error) {
	t.Helper()
	cmd := NewApplyCmd()
	cmd.SetArgs(append([]string{"-f", path, "--api-url", serverURL, "--auth-token", testAuthToken}, extra...))
	var cmdErr error
	var stdout string
	stderr := testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})
	return stdout, stderr, cmdErr
}

func TestApply_AwsMetricScrapeConfig_PutsByIntegrationID(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "scrape-config.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(awsScrapeConfigDoc), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathAwsScrapeConfig, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "awsmetricscrapeconfigs/get_unconfigured.json", Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, apiPathAwsScrapeConfig, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "awsmetricscrapeconfigs/get_configured.json", Validator: testutil.RequireHeaders})

	output, _, err := runApplyFile(t, server.URL, yamlFile, "--dataset", "ignored")

	require.NoError(t, err)
	assert.Contains(t, output, `AWS metric scrape config "production-account" (`+awsScrapeIntegrationID+`) created`)
	put := findRequest(server.Requests(), http.MethodPut, apiPathAwsScrapeConfig)
	require.NotNil(t, put)
	assert.Empty(t, put.Query, "the config is organization-level, so no dataset is sent")
	var sent dash0api.AwsMetricScrapeConfigDefinition
	require.NoError(t, json.Unmarshal(put.Body, &sent))
	require.NotNil(t, sent.Metadata.Labels)
	assert.Equal(t, asset.InferOrigin("awsmetricscrapeconfig", awsScrapeIntegrationID, ""), dash0api.GetAwsMetricScrapeConfigOrigin(&sent),
		"the first config sends the origin it is created by")
	assert.Nil(t, sent.Metadata.Labels.Dash0Comid, "only the origin is sent")
	require.Len(t, sent.Spec.Namespaces, 1)
	assert.Equal(t, "AWS/S3", sent.Spec.Namespaces[0].Namespace)
}

func TestApply_AwsMetricScrapeConfig_ReapplyShowsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)
	exported, err := os.ReadFile(filepath.Join(testutil.FixturesDir(), "awsmetricscrapeconfigs", "get_configured.json"))
	require.NoError(t, err)
	// apply only discovers .yaml files; JSON is valid YAML.
	yamlFile := filepath.Join(t.TempDir(), "scrape-config.yaml")
	require.NoError(t, os.WriteFile(yamlFile, exported, 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathAwsScrapeConfig, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "awsmetricscrapeconfigs/get_configured.json"})
	server.On(http.MethodPut, apiPathAwsScrapeConfig, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "awsmetricscrapeconfigs/get_configured.json"})

	output, stderr, err := runApplyFile(t, server.URL, yamlFile)

	require.NoError(t, err)
	assert.Contains(t, output, `AWS metric scrape config "production-account": no changes`)
	assert.Empty(t, stderr)
}

// A missing id, or a spec that would silently stop all scraping, must fail
// during validation, before the dashboard next to it is written.
func TestApply_AwsMetricScrapeConfig_InvalidDocumentsFailValidation(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		wantErr string
	}{
		{
			name:    "missing integration id",
			doc:     "apiVersion: dash0.com/v1alpha1\nkind: Dash0AwsMetricScrapeConfig\nmetadata:\n  name: production-account\nspec:\n  namespaces: []\n",
			wantErr: `requires metadata.labels["dash0.com/id"]`,
		},
		{
			name:    "integration id is not a UUID",
			doc:     "apiVersion: dash0.com/v1alpha1\nkind: Dash0AwsMetricScrapeConfig\nmetadata:\n  labels:\n    dash0.com/id: prod-account\nspec:\n  namespaces: []\n",
			wantErr: `dash0.com/id "prod-account" is not a valid AWS integration id`,
		},
		{
			name:    "missing namespaces",
			doc:     "apiVersion: dash0.com/v1alpha1\nkind: Dash0AwsMetricScrapeConfig\nmetadata:\n  labels:\n    dash0.com/id: " + awsScrapeIntegrationID + "\nspec:\n  namespace: []\n",
			wantErr: "spec.namespaces is required",
		},
		{
			name:    "unknown spec field",
			doc:     "apiVersion: dash0.com/v1alpha1\nkind: Dash0AwsMetricScrapeConfig\nmetadata:\n  labels:\n    dash0.com/id: " + awsScrapeIntegrationID + "\nspec:\n  namespaces: []\n  filter: []\n",
			wantErr: `unknown field "filter"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "a-dashboard.yaml"), []byte("kind: Dashboard\nmetadata:\n  name: d\n  dash0Extensions:\n    id: dash-1\nspec:\n  display:\n    name: d\n"), 0644))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "scrape-config.yaml"), []byte(tt.doc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())

			_, _, err := runApplyFile(t, server.URL, dir)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assert.Empty(t, server.Requests())
		})
	}
}

func TestApply_AwsMetricScrapeConfig_IntegrationNotFound(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "scrape-config.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(awsScrapeConfigDoc), 0644))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathAwsScrapeConfig, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "awsmetricscrapeconfigs/error_not_found.json"})

	_, _, err := runApplyFile(t, server.URL, yamlFile)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `AWS integration "`+awsScrapeIntegrationID+`" not found`)
	assert.Nil(t, findRequest(server.Requests(), http.MethodPut, apiPathAwsScrapeConfig))
}

func TestApply_AwsMetricScrapeConfig_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "scrape-config.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(awsScrapeConfigDoc), 0644))

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--dry-run"})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, `Apply AWS metric scrape config "production-account" (`+awsScrapeIntegrationID+`)`)
}

// apply resolves member ids to emails only for the stored and the returned
// team, which the diff prints. It must not also resolve the document it sends.
func TestApply_Team_ResolvesMembersOnlyForTheDiff(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "team.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`apiVersion: dash0.com/v1alpha1
kind: Dash0Team
metadata:
  name: backend-team
  labels:
    dash0.com/origin: backend-team
spec:
  display:
    name: Backend Team
  members:
    - alice@example.com
`), 0644))
	stored := dash0api.TeamDefinitionV1Alpha1{}
	stored.Metadata.Name = "backend-team"
	stored.Spec.Display.Name = "Backend Team"
	stored.Spec.Members = []string{"user-1"}

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/teams/backend-team", testutil.MockResponse{StatusCode: http.StatusOK, Body: map[string]any{"team": &stored}, Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, "/api/teams/backend-team", testutil.MockResponse{StatusCode: http.StatusOK, Body: &stored, Validator: testutil.RequireHeaders})
	server.On(http.MethodGet, "/api/members", testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureMembersListSuccess, Validator: testutil.RequireHeaders})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	require.NoError(t, cmdErr, output)

	listMembersCalls := 0
	for _, request := range server.Requests() {
		if request.Method == http.MethodGet && request.Path == "/api/members" {
			listMembersCalls++
		}
	}
	assert.Equal(t, 2, listMembersCalls, "one lookup for the stored team and one for the returned team")
}

const (
	unresolvableTeamOrigin = "saml://samlc_abc/scim_grp_def"
	unresolvableTeamID     = "team_01m6dypvgbex58dp137ngtrhhp"
)

// applyTeamWithUnresolvableOrigin applies a team that carries both labels,
// where the origin read is answered 404 and the id read with idGetStatus, and
// returns the output and the requests sent.
func applyTeamWithUnresolvableOrigin(t *testing.T, idGetStatus int) (string, []testutil.RecordedRequest) {
	t.Helper()
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "team.yaml")
	require.NoError(t, os.WriteFile(yamlFile, fmt.Appendf(nil, `apiVersion: dash0.com/v1alpha1
kind: Dash0Team
metadata:
  name: Dash0PushGroup
  labels:
    dash0.com/id: %s
    dash0.com/origin: %s
spec:
  display:
    name: Dash0PushGroup
  members: []
`, unresolvableTeamID, unresolvableTeamOrigin), 0644))
	stored := dash0api.TeamDefinitionV1Alpha1{}
	stored.Metadata.Name = "Dash0PushGroup"
	stored.Spec.Display.Name = "Dash0PushGroup"

	notFound := testutil.MockResponse{StatusCode: http.StatusNotFound, Body: map[string]any{"error": map[string]any{"code": 404, "message": "not found"}}, Validator: testutil.RequireHeaders}
	idGet := notFound
	if idGetStatus == http.StatusOK {
		idGet = testutil.MockResponse{StatusCode: http.StatusOK, Body: map[string]any{"team": &stored}, Validator: testutil.RequireHeaders}
	}
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/teams/"+unresolvableTeamOrigin, notFound)
	server.On(http.MethodGet, "/api/teams/"+unresolvableTeamID, idGet)
	server.On(http.MethodPut, "/api/teams/"+unresolvableTeamOrigin, testutil.MockResponse{StatusCode: http.StatusOK, Body: &stored, Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, "/api/teams/"+unresolvableTeamID, testutil.MockResponse{StatusCode: http.StatusOK, Body: &stored, Validator: testutil.RequireHeaders})

	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
	require.NoError(t, cmdErr, output)

	var requests []testutil.RecordedRequest
	for _, request := range server.Requests() {
		if strings.HasPrefix(request.Path, "/api/teams/") {
			requests = append(requests, request)
		}
	}
	return output, requests
}

func methodsAndPaths(requests []testutil.RecordedRequest) []string {
	out := make([]string, 0, len(requests))
	for _, request := range requests {
		out = append(out, request.Method+" "+request.Path)
	}
	return out
}

// An exported SSO/SCIM team carries an origin the teams endpoint cannot
// resolve, and an id it can. Writing at the origin would create a second team.
func TestApply_Team_IDFoundUpdatesAtID(t *testing.T) {
	output, requests := applyTeamWithUnresolvableOrigin(t, http.StatusOK)

	assert.Equal(t, []string{
		"GET /api/teams/" + unresolvableTeamID,
		"PUT /api/teams/" + unresolvableTeamID,
	}, methodsAndPaths(requests))
	assert.Contains(t, output, `Team "Dash0PushGroup"`)
	assert.NotContains(t, output, "created")
}

// When the id names no stored team, the origin is the write key.
func TestApply_Team_OriginAndIDNotFoundCreatesAtOrigin(t *testing.T) {
	output, requests := applyTeamWithUnresolvableOrigin(t, http.StatusNotFound)

	assert.Equal(t, []string{
		"GET /api/teams/" + unresolvableTeamID,
		"GET /api/teams/" + unresolvableTeamOrigin,
		"PUT /api/teams/" + unresolvableTeamOrigin,
	}, methodsAndPaths(requests))
	assert.Contains(t, output, `Team "Dash0PushGroup" created`)
}

const (
	apiPathEvals   = "/api/generative-ai-evaluations"
	evalOriginPath = apiPathEvals + "/dash0-cli_answer-relevance"

	// evalDoc is the hand-authored form of evals/get_success.json.
	evalDoc = `kind: Dash0GenerativeAiEvaluation
metadata:
  name: answer-relevance
  labels:
    dash0.com/origin: dash0-cli_answer-relevance
  annotations:
    dash0.com/folder-path: /checkout
spec:
  display:
    name: Answer relevance
    description: Judges whether the answer addresses the question.
  enabled: true
  judge:
    model: standard
    output:
      kind: boolean
    systemPrompt: You judge whether an answer is relevant to the question.
    userPrompt: "Question: {{ gen_ai.input.messages }}\nAnswer: {{ gen_ai.output.messages }}"
  match:
    filters:
      - key: gen_ai.operation.name
        operator: is_set
  sample:
    rate: 0.25
`
)

func TestApply_Eval_CreatedByOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, evalOriginPath, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureEvalsNotFound})
	server.On(http.MethodPut, evalOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureEvalsCreateSuccess, Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, evalDoc, "--dataset", "staging")

	require.NoError(t, err)
	assert.Contains(t, output, `Eval "Answer relevance" (eval_01k9z3d4q5r6s7t8u9v0w1x2y3) created`)
	put := findRequest(server.Requests(), http.MethodPut, evalOriginPath)
	require.NotNil(t, put)
	assert.Contains(t, put.Query, "dataset=staging")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathEvals), "PUT by origin is an upsert, so no POST")
	var body dash0api.GenerativeAiEvaluationDefinition
	require.NoError(t, json.Unmarshal(put.Body, &body))
	require.NotNil(t, body.Metadata.Labels)
	assert.Nil(t, body.Metadata.Labels.Dash0Comversion, "dash0.com/version must never be sent")
	assert.Equal(t, "answer-relevance", body.Metadata.Name)
}

// The fixture differs from get_success.json only in the server-bumped version and updated-at,
// so a re-apply of unchanged content must report no changes.
func TestApply_Eval_UnchangedReportsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, evalOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureEvalsGetSuccess, Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, evalOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureEvalsUpdateUnchanged, Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, evalDoc)

	require.NoError(t, err)
	assert.Contains(t, output, "no changes")
	assert.NotContains(t, output, "dash0.com/version")
}

func TestApply_Eval_UpdatedShowsDiff(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, evalOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureEvalsGetSuccess, Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, evalOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureEvalsUpdateSuccess, Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, evalDoc)

	require.NoError(t, err)
	assert.Contains(t, output, "--- Eval (before)")
	assert.Contains(t, output, "+    rate: 0.5")
}

func TestApply_Eval_OutputKindChangeIsExplained(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, evalOriginPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureEvalsGetSuccess, Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, evalOriginPath, testutil.MockResponse{StatusCode: http.StatusBadRequest, BodyFile: testutil.FixtureEvalsOutputKindImmutable, Validator: testutil.RequireHeaders})

	_, err := runApplyDoc(t, server.URL, evalDoc)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `eval "Answer relevance": spec.judge.output.kind cannot change after the eval is created`)
	assert.Contains(t, err.Error(), "\nHint: ")
}

// An eval without the required gen_ai.operation.name filter fails validation, so the valid
// document before it is not written either.
func TestApply_Eval_MissingRequiredFilterWritesNothing(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	invalid := strings.Replace(evalDoc, "      - key: gen_ai.operation.name\n        operator: is_set\n", "      - key: service.name\n        operator: is_set\n", 1)
	require.NotEqual(t, evalDoc, invalid)

	_, err := runApplyDoc(t, server.URL, evalDoc+"---\n"+invalid)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "validation failed with 1 error")
	assert.Contains(t, err.Error(), "requires the filter {key: gen_ai.operation.name, operator: is_set}")
	assert.Empty(t, server.Requests())
}

func TestApply_Eval_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	output, err := runApplyDoc(t, server.URL, evalDoc, "--dry-run")

	require.NoError(t, err)
	assert.Contains(t, output, `Apply Eval "Answer relevance" (dash0-cli_answer-relevance)`)
	assert.Empty(t, server.Requests())
}

const (
	apiPathSignalToMetrics = "/api/signal-to-metrics"

	signalToMetricsRuleDoc = `kind: Dash0SignalToMetrics
metadata:
  name: checkout-errors
  labels:
    dash0.com/origin: dash0-cli_checkout-errors
spec:
  display:
    name: Checkout error logs
  enabled: true
  match:
    signal: logs
    filters:
      - key: service.name
        operator: is
        value: checkout
      - key: otel.log.severity.range
        operator: is
        value: ERROR
  output:
    name: checkout.error_logs
    description: Error log records emitted by the checkout service
    interval: 1m
    keepResourceAttributes:
      - operator: is
        value: service.name
`
)

var signalToMetricsOriginOrIDPattern = regexp.MustCompile(`^/api/signal-to-metrics/[^/]+$`)

func TestApply_SignalToMetricsRule_CreatedByOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, signalToMetricsOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "signaltometricsrules/error_not_found.json", Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodPut, signalToMetricsOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/get_success.json", Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, signalToMetricsRuleDoc, "--dataset", "staging")

	require.NoError(t, err)
	assert.Contains(t, output, `Signal-to-metrics rule "Checkout error logs" (signal_to_metrics_01kq3m8x2v7d9f4h6j1n5p0r2t) created`)
	put := findRequest(server.Requests(), http.MethodPut, apiPathSignalToMetrics+"/dash0-cli_checkout-errors")
	require.NotNil(t, put, "an origin document upserts by PUT to its origin")
	assert.Contains(t, put.Query, "dataset=staging", "signal-to-metrics rules are dataset-scoped")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathSignalToMetrics), "PUT by origin is an upsert, so no POST")
}

// The fixture is what the server returns for signalToMetricsRuleDoc, so a
// re-apply must report no changes despite the server-managed fields.
func TestApply_SignalToMetricsRule_UnchangedReportsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, signalToMetricsOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/get_success.json", Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodPut, signalToMetricsOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/update_response.json", Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, signalToMetricsRuleDoc)

	require.NoError(t, err)
	assert.Contains(t, output, "no changes")
}

func TestApply_SignalToMetricsRule_RestoresDeletedRule(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, signalToMetricsOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/get_deleted.json", Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodPut, signalToMetricsOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/update_response.json", Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, signalToMetricsRuleDoc)

	require.NoError(t, err)
	assert.Contains(t, output, "restored")
}

func TestApply_SignalToMetricsRule_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	output, err := runApplyDoc(t, server.URL, signalToMetricsRuleDoc, "--dry-run")

	require.NoError(t, err)
	assert.Contains(t, output, `Signal-to-metrics rule "Checkout error logs" (dash0-cli_checkout-errors)`)
	assert.Empty(t, server.Requests())
}

var spamFilterOriginOrIDPattern = regexp.MustCompile(`^/api/spam-filters/[^/]+$`)

// A disabled spam filter must stay disabled after apply: the API reads a write
// without the dash0.com/enabled annotation as enabled.
func TestApply_SpamFilter_KeepsDisabledAnnotation(t *testing.T) {
	for _, tc := range []struct {
		name, doc, response string
	}{
		{"v1alpha1", `apiVersion: v1alpha1
kind: Dash0SpamFilter
metadata:
  name: Drop noisy health checks
  labels:
    dash0.com/origin: dash0-cli_drop-noisy-health-checks
  annotations:
    dash0.com/enabled: "false"
spec:
  contexts:
    - log
  filter:
    - key: k8s.namespace.name
      operator: is
      value: kube-system
`, "spamfilters/get_disabled.json"},
		{"v1alpha2", `apiVersion: v1alpha2
kind: Dash0SpamFilter
metadata:
  name: Drop debug logs
  labels:
    dash0.com/origin: dash0-cli_drop-noisy-health-checks
  annotations:
    dash0.com/enabled: "false"
spec:
  context: log
  filter:
    - key: otel.log.severity.range
      operator: is
      value: DEBUG
`, "spamfilters/get_success_v1alpha2.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.OnPattern(http.MethodGet, spamFilterOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "spamfilters/error_not_found.json", Validator: testutil.RequireHeaders})
			server.OnPattern(http.MethodPut, spamFilterOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: tc.response, Validator: testutil.RequireHeaders})

			_, err := runApplyDoc(t, server.URL, tc.doc)

			require.NoError(t, err)
			put := findRequest(server.Requests(), http.MethodPut, "/api/spam-filters/dash0-cli_drop-noisy-health-checks")
			require.NotNil(t, put, "an origin document upserts by PUT to its origin")
			// Both apiVersions share the metadata shape, so v1alpha1 decodes either body.
			var sent dash0api.SpamFilter
			require.NoError(t, json.Unmarshal(put.Body, &sent))
			require.NotNil(t, sent.Metadata.Annotations)
			require.NotNil(t, sent.Metadata.Annotations.Dash0Comenabled, "the request must carry dash0.com/enabled")
			assert.Equal(t, dash0api.False, *sent.Metadata.Annotations.Dash0Comenabled)
		})
	}
}

const (
	apiPathSampling = "/api/sampling-rules"

	samplingRuleDoc = `kind: Dash0Sampling
metadata:
  name: checkout-errors
  labels:
    dash0.com/origin: dash0-cli_checkout-errors
spec:
  display:
    name: Keep checkout errors
  enabled: true
  conditions:
    kind: and
    spec:
      conditions:
        - kind: ottl
          spec:
            ottl: resource.attributes["service.name"] == "checkout"
        - kind: error
          spec: {}
  rateLimit:
    rate: 100
`
)

var samplingOriginOrIDPattern = regexp.MustCompile(`^/api/sampling-rules/[^/]+$`)

func TestApply_SamplingRule_CreatedByOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSampling, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/list_success.json", Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodGet, samplingOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "samplingrules/error_not_found.json", Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodPut, samplingOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/get_success.json", Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, samplingRuleDoc, "--dataset", "staging")

	require.NoError(t, err)
	assert.Contains(t, output, `Sampling rule "Keep checkout errors" (4b7e2d91-3c5a-4f08-9e61-2a8d7c4f1b35) created`)
	put := findRequest(server.Requests(), http.MethodPut, apiPathSampling+"/dash0-cli_checkout-errors")
	require.NotNil(t, put, "an origin document upserts by PUT to its origin")
	assert.Contains(t, put.Query, "dataset=staging", "sampling rules are dataset-scoped")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathSampling), "PUT by origin is an upsert, so no POST")

	var body dash0api.SamplingDefinition
	require.NoError(t, json.Unmarshal(put.Body, &body))
	require.NotNil(t, body.Metadata.Labels)
	assert.Nil(t, body.Metadata.Labels.Dash0Comorigin, "the origin is in the path")
	assert.Nil(t, body.Metadata.Labels.Dash0Comdataset, "a dataset label would win over --dataset")
}

// The fixture is what the server returns for samplingRuleDoc, so a re-apply
// must report no changes despite the server-managed fields.
func TestApply_SamplingRule_UnchangedReportsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, samplingOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/get_success.json", Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodPut, samplingOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/update_response.json", Validator: testutil.RequireHeaders})

	output, err := runApplyDoc(t, server.URL, samplingRuleDoc)

	require.NoError(t, err)
	assert.Contains(t, output, "no changes")
}

func TestApply_SamplingRule_FirstEnabledRuleWarns(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSampling, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/list_empty.json", Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodGet, samplingOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "samplingrules/error_not_found.json", Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodPut, samplingOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/get_success.json", Validator: testutil.RequireHeaders})

	var output string
	var err error
	stderr := testutil.CaptureStderr(t, func() {
		output, err = runApplyDoc(t, server.URL, samplingRuleDoc, "--dataset", "staging")
	})

	require.NoError(t, err)
	assert.Contains(t, output, "created")
	assert.Contains(t, stderr, `warning: sampling rule "Keep checkout errors" is the first enabled sampling rule in dataset "staging", so it turns sampling on`)
}

// The GET honors --dataset, so a rule stored in another dataset fails the
// preflight, and the write is never sent.
func TestApply_SamplingRule_InAnotherDatasetFailsBeforeTheWrite(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, samplingOriginOrIDPattern, testutil.MockResponse{StatusCode: http.StatusBadRequest, BodyFile: "samplingrules/error_wrong_dataset.json", Validator: testutil.RequireHeaders})

	_, err := runApplyDoc(t, server.URL, samplingRuleDoc, "--dataset", "staging")

	require.Error(t, err)
	assert.Contains(t, err.Error(), `sampling rule "dash0-cli_checkout-errors" already exists in another dataset`)
	assert.Contains(t, err.Error(), "Hint: origins and IDs are unique per organization")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPut, apiPathSampling))
	assert.Nil(t, findRequest(server.Requests(), http.MethodPost, apiPathSampling))
}

func TestApply_SamplingRule_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	output, err := runApplyDoc(t, server.URL, samplingRuleDoc, "--dry-run")

	require.NoError(t, err)
	assert.Contains(t, output, `Sampling rule "Keep checkout errors" (dash0-cli_checkout-errors)`)
	assert.Empty(t, server.Requests())
}

// A sampling rule that the CLI can tell is broken fails validation, so apply
// writes nothing, not even the valid document before it.
func TestApply_SamplingRule_InvalidDocumentFailsValidationBeforeAnyWrite(t *testing.T) {
	cases := map[string]struct {
		doc     string
		wantErr string
	}{
		"missing spec.enabled": {strings.Replace(samplingRuleDoc, "  enabled: true\n", "", 1), "requires spec.enabled"},
		"too many conditions": {
			"kind: Dash0Sampling\nmetadata:\n  name: noisy\nspec:\n  enabled: false\n  conditions:\n    kind: and\n    spec:\n      conditions:\n" +
				strings.Repeat("        - kind: error\n          spec: {}\n", 33),
			"more than the limit of 32",
		},
		"rate limit on a probabilistic-only rule": {
			"kind: Dash0Sampling\nmetadata:\n  name: baseline\nspec:\n  enabled: false\n  conditions:\n    kind: probabilistic\n    spec:\n      rate: 0.1\n  rateLimit:\n    rate: 100\n",
			"spec.rateLimit is not supported on a rule with only probabilistic conditions",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			valid := "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n"

			_, err := runApplyDoc(t, server.URL, valid+"---\n"+c.doc)

			require.Error(t, err)
			assert.Contains(t, err.Error(), c.wantErr)
			assert.Empty(t, server.Requests(), "validation runs before the first write")
		})
	}
}

const (
	apiPathAwsLogGroupPolicy = "/api/aws-log-group-instrumentation-policies/" + awsScrapeIntegrationID
	awsLogGroupPolicyDoc     = "apiVersion: dash0.com/v1alpha1\nkind: Dash0AwsLogGroupInstrumentationPolicy\nmetadata:\n  labels:\n    dash0.com/id: " + awsScrapeIntegrationID + "\nspec:\n  rules:\n    - conditions:\n        - key: dash0.cloud.tags.team\n          operator: is\n          value: checkout\n"
)

func TestApply_AwsLogGroupPolicy_CreatesByIntegrationIDWithOriginAndRevisionZero(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "policy.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(awsLogGroupPolicyDoc), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathAwsLogGroupPolicy, testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "awsloggrouppolicies/error_not_found.json", Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, apiPathAwsLogGroupPolicy, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "awsloggrouppolicies/get_active.json", Validator: testutil.RequireHeaders})

	output, _, err := runApplyFile(t, server.URL, yamlFile, "--dataset", "ignored")

	require.NoError(t, err)
	assert.Contains(t, output, "created")
	put := findRequest(server.Requests(), http.MethodPut, apiPathAwsLogGroupPolicy)
	require.NotNil(t, put)
	assert.Empty(t, put.Query, "the policy is organization-level, so no dataset is sent")
	var sent dash0api.AwsLogGroupInstrumentationPolicy
	require.NoError(t, json.Unmarshal(put.Body, &sent))
	require.NotNil(t, sent.Metadata.Labels)
	assert.Equal(t, asset.AwsLogGroupPolicyIdentity(&sent, awsScrapeIntegrationID).Inferred, dash0api.GetAwsLogGroupInstrumentationPolicyOrigin(&sent))
	revision, ok := dash0api.GetAwsLogGroupInstrumentationPolicyRevision(&sent)
	require.True(t, ok)
	assert.Zero(t, revision, "a create expects no policy")
	require.Len(t, sent.Spec.Rules, 1)
}

func TestApply_AwsLogGroupPolicy_InvalidDocumentFailsValidation(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a-dashboard.yaml"), []byte("kind: Dashboard\nmetadata:\n  name: d\n  dash0Extensions:\n    id: dash-1\nspec:\n  display:\n    name: d\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "policy.yaml"), []byte(strings.Replace(awsLogGroupPolicyDoc, "rules:", "rule:", 1)), 0644))
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	_, _, err := runApplyFile(t, server.URL, dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.rules is required")
	assert.Empty(t, server.Requests())
}

// storedDatasetWithGrant returns the stored dataset fixture with one role grant holding the given actions.
func storedDatasetWithGrant(t *testing.T, actions ...string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(testutil.FixturesDir(), testutil.FixtureDatasetsGetSuccess))
	require.NoError(t, err)
	var stored map[string]any
	require.NoError(t, json.Unmarshal(raw, &stored))
	stored["spec"].(map[string]any)["permissions"] = []any{map[string]any{"role": "basic_member", "actions": actions}}
	return stored
}

var datasetEditBundle = []string{
	"dataset:read", "dataset:createSyntheticCheck", "dataset:createCheckRule",
	"dataset:createRecordingRuleGroup", "dataset:createSLO", "dataset:managePlatformVariablesAndSecrets",
}

// applyDatasetWithGrant applies a dataset whose role grant holds actions, against a server that
// stores the grant as stored before the write and as written after it.
func applyDatasetWithGrant(t *testing.T, stored, written map[string]any, actions string) string {
	t.Helper()
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, Body: stored, Validator: testutil.RequireHeaders})
	server.OnPattern(http.MethodPut, datasetIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, Body: written, Validator: testutil.RequireHeaders})
	doc := datasetDoc + "  permissions:\n    - role: basic_member\n      actions: " + actions + "\n"
	output, err := runApplyDoc(t, server.URL, doc)
	require.NoError(t, err)
	return output
}

// The plan aligns the stored grant to the level, so the PUT response must be aligned too,
// or apply reports the bundle the server already held as a change.
func TestApply_Dataset_PermissionLevelMatchingStoredBundleIsNoChange(t *testing.T) {
	testutil.SetupTestEnv(t)

	output := applyDatasetWithGrant(t, storedDatasetWithGrant(t, datasetEditBundle...), storedDatasetWithGrant(t, datasetEditBundle...), "[dataset:read, dataset:write]")

	assert.Contains(t, output, "no changes")
	assert.NotContains(t, output, "dataset:createCheckRule")
}

// apply sends a threshold of 0 to the API, and shows a stored 0 that the file
// leaves out as a change, because $__threshold reads it.
func TestApply_CheckRuleZeroThreshold(t *testing.T) {
	const ruleID = "zero-threshold-rule"
	const base = "kind: CheckRule\nid: " + ruleID + "\nname: g - zero\nexpression: up > $__threshold\n"
	const crd = "apiVersion: monitoring.coreos.com/v1\nkind: PrometheusRule\nmetadata:\n  name: zero\n  labels:\n    dash0.com/id: " + ruleID + "\nspec:\n  groups:\n    - name: g\n      rules:\n        - alert: zero\n          expr: up > $__threshold\n"
	zero := 0.0
	id := ruleID
	enabled := true
	stored := dash0api.PrometheusAlertRule{
		Id:         &id,
		Name:       "g - zero",
		Enabled:    &enabled,
		Expression: "up > $__threshold",
		Thresholds: &dash0api.CheckThresholds{Failed: &zero},
	}
	withoutThresholds := stored
	withoutThresholds.Thresholds = nil
	cases := map[string]struct {
		doc        string
		wantOut    string
		wantInBody bool
		written    dash0api.PrometheusAlertRule
		rejected   bool
	}{
		"0 in the file is sent": {doc: base + "thresholds:\n  failed: 0\n", wantOut: "no changes", wantInBody: true, written: stored},
		// The API rejects a $__threshold expression without a threshold, see
		// https://github.com/dash0hq/dash0-api-client-go/pull/107. apply prints
		// no diff for a failed write; TestDiff_CheckRuleZeroThreshold shows
		// the stored 0 as removed for the same file.
		"stored 0 left out is rejected": {doc: base, written: withoutThresholds, rejected: true},
		"PrometheusRule 0 annotation is sent": {
			doc:        crd + "          annotations:\n            dash0-threshold-critical: \"0\"\n",
			wantOut:    "no changes",
			wantInBody: true,
			written:    stored,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, apiPathCheckRules+"/"+ruleID, testutil.MockResponse{StatusCode: http.StatusOK, Body: stored, Validator: testutil.RequireHeaders})
			put := testutil.MockResponse{StatusCode: http.StatusOK, Body: c.written, Validator: testutil.RequireHeaders}
			if c.rejected {
				put = testutil.MockResponse{
					StatusCode: http.StatusBadRequest,
					Body:       map[string]any{"error": map[string]any{"code": 400, "message": "The submitted check rule uses $__threshold in its expression but defines no thresholds."}},
					Validator:  testutil.RequireHeaders,
				}
			}
			server.OnPattern(http.MethodPut, checkRuleIDPattern, put)

			output, err := runApplyDoc(t, server.URL, c.doc)

			if c.rejected {
				require.Error(t, err, output)
				assert.Contains(t, err.Error(), "uses $__threshold in its expression but defines no thresholds")
			} else {
				require.NoError(t, err, output)
				assert.Contains(t, output, c.wantOut)
			}
			sentPut := findRequest(server.Requests(), http.MethodPut, apiPathCheckRules)
			require.NotNil(t, sentPut, "expected a PUT for the check rule")
			var sent dash0api.PrometheusAlertRule
			require.NoError(t, json.Unmarshal(sentPut.Body, &sent))
			if c.wantInBody {
				require.NotNil(t, sent.Thresholds, "the 0 threshold must reach the API")
				require.NotNil(t, sent.Thresholds.Failed)
				assert.Zero(t, *sent.Thresholds.Failed)
			} else if sent.Thresholds != nil {
				assert.Nil(t, sent.Thresholds.Failed, "a threshold the file leaves out must not be sent")
			}
		})
	}
}
