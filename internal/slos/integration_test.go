//go:build integration

package slos

import (
	"encoding/json"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	apiPathSLOs   = "/api/slos"
	testAuthToken = "auth_test_token"
	testSLOID     = "00000000-0000-0000-0000-000000000001"
	testSLOID2    = "00000000-0000-0000-0000-000000000002"
	// testSLOOrigin is the dash0.com/origin label carried by the first SLO in
	// slos/list_success.json and by slos/get_success.json.
	testSLOOrigin        = "checkout-origin"
	fixtureListSuccess   = "slos/list_success.json"
	fixtureListEmpty     = "slos/list_empty.json"
	fixtureGetSuccess    = "slos/get_success.json"
	fixtureCreateSuccess = "slos/create_success.json"
	fixtureUpdateSuccess = "slos/update_success.json"
	// Same spec as get_success.json, with only dash0.com/version and
	// dash0.com/updated-at bumped — what the server really returns for a PUT
	// whose body did not change anything.
	fixtureUpdateUnchanged = "slos/update_unchanged.json"
	fixtureNotFound        = "slos/error_not_found.json"
	fixtureUnauthorized    = "dashboards/error_unauthorized.json"
	fixtureGetDeleted      = "slos/get_deleted.json"
)

var sloIDPattern = regexp.MustCompile(`^/api/slos/[^/]+$`)

func TestListSLOs_JSONFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSLOs, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureListSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	// The fixture carries two SLOs; --limit 1 must truncate to the first.
	cmd.SetArgs([]string{"list", "--api-url", server.URL, "--auth-token", testAuthToken, "-o", "json", "--limit", "1"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, `"kind": "SLO"`)
	assert.Contains(t, output, `"apiVersion": "openslo.com/v1"`)
	assert.Contains(t, output, `"metadata"`)
	assert.Contains(t, output, `"spec"`)
	// --limit 1 truncates: only the first SLO is emitted, not the second.
	assert.Contains(t, output, testSLOID)
	assert.NotContains(t, output, testSLOID2)
}

func TestListSLOs_YAMLFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSLOs, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureListSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"list", "--api-url", server.URL, "--auth-token", testAuthToken, "-o", "yaml", "--limit", "2"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "kind: SLO")
	assert.Contains(t, output, "apiVersion: openslo.com/v1")
	assert.Contains(t, output, "metadata:")
	assert.Contains(t, output, "spec:")
}

func TestListSLOs_TableFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSLOs, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureListSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"list", "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "NAME")
	assert.Contains(t, output, "ID")
	assert.Contains(t, output, "Checkout availability")
	assert.Contains(t, output, testSLOID)
}

func TestListSLOs_CSVFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSLOs, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureListSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"list", "--api-url", server.URL, "--auth-token", testAuthToken, "-o", "csv"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	// CSV/wide output adds DATASET, ORIGIN, and URL columns — the shared
	// contract documented in docs/commands.md. Origin matters most here: it is
	// the SLO upsert key, so it is the field scripts need.
	assert.Contains(t, output, "dataset")
	assert.Contains(t, output, "origin")
	assert.Contains(t, output, "url")
	assert.Contains(t, output, testSLOOrigin)
	assert.Contains(t, output, "slo_id="+testSLOID)
	assert.Contains(t, output, "Checkout availability")
}

// TestListSLOs_WideFormat pins the shared wide-format contract: `-o wide` adds
// DATASET, ORIGIN, and URL. ORIGIN was missing, which mattered because origin
// is the SLO upsert key and therefore the column users script against.
func TestListSLOs_WideFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSLOs, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureListSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"list", "--api-url", server.URL, "--auth-token", testAuthToken, "-o", "wide"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "DATASET")
	assert.Contains(t, output, "ORIGIN")
	assert.Contains(t, output, "URL")
	assert.Contains(t, output, testSLOOrigin)
}

func TestListSLOs_Empty(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSLOs, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureListEmpty,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"list", "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "No SLOs found.")
}

func TestListSLOs_AuthError(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, apiPathSLOs, testutil.MockResponse{
		StatusCode: http.StatusUnauthorized,
		BodyFile:   fixtureUnauthorized,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"list", "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.Error(t, err)
	// Asserting the error's content, not just its presence, is what gives the
	// Validator above teeth: a failed validation is served as a plain 400, so
	// a bare require.Error would pass even with the auth header missing.
	assert.Contains(t, err.Error(), "authentication failed")
}

func TestGetSLO_JSONFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"get", testSLOID, "--api-url", server.URL, "--auth-token", testAuthToken, "-o", "json"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, `"kind": "SLO"`)
	assert.Contains(t, output, `"checkout"`)
}

func TestGetSLO_YAMLFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"get", testSLOID, "--api-url", server.URL, "--auth-token", testAuthToken, "-o", "yaml"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "kind: SLO")
	assert.Contains(t, output, "apiVersion: openslo.com/v1")
}

func TestGetSLO_BuiltInCheckRuleAnnotations(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body: map[string]any{
			"apiVersion": "openslo.com/v1",
			"kind":       "SLO",
			"metadata": map[string]any{
				"name":   "checkout-availability",
				"labels": map[string]any{"dash0.com/id": testSLOID, "dash0.com/origin": testSLOOrigin},
				"annotations": map[string]any{
					"dash0.com/enable-default-check-rules": "false",
					"dash0.com/built-in-alert-enabled":     "false",
				},
			},
			"spec": map[string]any{"service": "checkout", "budgetingMethod": "Occurrences"},
		},
		Validator: testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"get", testSLOOrigin, "--api-url", server.URL, "--auth-token", testAuthToken, "-o", "yaml"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, `dash0.com/enable-default-check-rules: "false"`)
	assert.Contains(t, output, `dash0.com/built-in-alert-enabled: "false"`)
}

func TestGetSLO_DefaultFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"get", testSLOID, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "Kind: SLO")
	assert.Contains(t, output, "Name: Checkout availability")
	assert.Contains(t, output, "Service: checkout")
	// Origin is the SLO upsert key, so the table has to show it.
	assert.Contains(t, output, "Origin: "+testSLOOrigin)
}

// TestGetSLO_ByOrigin_DeeplinkUsesResponseID pins that `slos get <origin>`
// builds the deep link from the id on the response, not from the argument.
// `GET /api/slos/{originOrId}` accepts either, so passing an origin used to
// produce a URL with the origin embedded — a link that does not resolve.
func TestGetSLO_ByOrigin_DeeplinkUsesResponseID(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"get", testSLOOrigin, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "slo_id="+testSLOID, "the deep link must use the id from the response")
	assert.NotContains(t, output, "slo_id="+testSLOOrigin, "a deep link built from an origin does not resolve")
	assert.Contains(t, output, "Origin: "+testSLOOrigin)
}

func TestGetSLO_NotFound(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   fixtureNotFound,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"get", testSLOID, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.Error(t, err)
	// Asserting the error's content, not just its presence, is what gives the
	// Validator above teeth: a failed validation is served as a plain 400, so
	// a bare require.Error would pass even with the auth header missing.
	assert.Contains(t, err.Error(), "not found")
}

func TestGetSLO_Deleted(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   string
	}{
		{name: "table", output: "table", want: "Deleted: 2026-10-13 12:50:57"},
		{name: "yaml", output: "yaml", want: "dash0.com/deleted-at: \"2026-10-13T12:50:57Z\""},
		{name: "json", output: "json", want: `"dash0.com/deleted-at": "2026-10-13T12:50:57Z"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, apiPathSLOs+"/"+testSLOOrigin, testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   fixtureGetDeleted,
				Validator:  testutil.RequireHeaders,
			})

			cmd := NewSlosCmd()
			cmd.SetArgs([]string{"get", testSLOOrigin, "--api-url", server.URL, "--auth-token", testAuthToken, "-o", tt.output})

			var err error
			output := testutil.CaptureStdout(t, func() {
				err = cmd.Execute()
			})

			require.NoError(t, err)
			assert.Contains(t, output, tt.want)
		})
	}
}

func TestCreateSLO_DatasetQueryParam(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := newInferredOriginSLOServer(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloCreateYAML), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--dataset", "my-dataset"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)
	assert.Contains(t, output, `SLO "Checkout availability" created`)

	req := server.LastRequest()
	require.NotNil(t, req)
	assert.Equal(t, http.MethodPut, req.Method)
	assert.Equal(t, apiPathSLOs+"/"+asset.InferKindOrigin("slo", "checkout-availability", strPtr("my-dataset")), req.Path)
	assertNoMethod(t, server.Requests(), http.MethodPost, "an SLO is never created by POST")
	assert.Contains(t, req.Query, "dataset=my-dataset")
	assert.True(t, strings.HasPrefix(req.Header.Get("Authorization"), "Bearer "))
}

func TestUpdateSLO_DatasetQueryParam(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloUpdateYAML), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"update", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--dataset", "my-dataset"})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	req := server.LastRequest()
	require.NotNil(t, req)
	assert.Equal(t, http.MethodPut, req.Method)
	assert.Contains(t, req.Query, "dataset=my-dataset")

	// The outbound body must be a valid OpenSLO v1 document.
	var sent dash0api.SloDefinition
	require.NoError(t, json.Unmarshal(req.Body, &sent))
	assert.Equal(t, "openslo.com/v1", string(sent.ApiVersion))
	assert.Equal(t, dash0api.SLO, sent.Kind)
}

// TestUpdateSLO_PositionalOriginMatchesFileCarryingBothLabels is a regression
// test for a consistency check that compared the positional argument against
// only the preferred identifier (the id, when present). An exported SLO
// (`dash0 slos get -o yaml`) carries both labels, so `update <origin> -f <file>`
// was rejected before any API call, even though `get <origin>` and
// `delete <origin>` both accept that origin.
func TestUpdateSLO_PositionalOriginMatchesFileCarryingBothLabels(t *testing.T) {
	testutil.SetupTestEnv(t)

	const origin = "my-slo-origin"
	const sloID = "slo_01k5vpx97efdnrkqan15b41k84"

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels(
		"    dash0.com/origin: "+origin+"\n    dash0.com/id: "+sloID+"\n")), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"update", origin, "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	assertPUTPath(t, server.Requests(), apiPathSLOs+"/"+origin,
		"the positional origin must address the SLO, not be rejected as mismatching the file's id")
}

func TestUpdateSLO_PositionalIDFailsWhenStoredOriginDiffers(t *testing.T) {
	testutil.SetupTestEnv(t)

	const sloID = "slo_01k5vpx97efdnrkqan15b41k84"

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})

	yamlFile := filepath.Join(t.TempDir(), "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels(
		"    dash0.com/origin: another-origin\n    dash0.com/id: "+sloID+"\n")), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"update", sloID, "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the CLI never changes a stored origin")
	for _, req := range server.Requests() {
		assert.NotEqual(t, http.MethodPut, req.Method)
	}
}

func TestDeleteSLO_Success(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodDelete, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"delete", testSLOID, "--api-url", server.URL, "--auth-token", testAuthToken, "--force"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "deleted")
}

// TestDeleteSLO_ForceIdempotentOn404 asserts that `delete --force` treats an
// already-deleted SLO as success (exit 0) and prints an "already deleted" line
// to stderr. Regression coverage matching CHANGELOG 1.16.2 / issue #217.
func TestDeleteSLO_ForceIdempotentOn404(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodDelete, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   fixtureNotFound,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"delete", testSLOID, "--force", "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	stderr := testutil.CaptureStderr(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err, "expected exit 0 with --force on 404")
	assert.Contains(t, stderr, "was already deleted")
	assert.Contains(t, stderr, testSLOID)
}

// TestUpdateSLO_StripsServerFields pins the strip contract: an input that
// still carries server-managed fields (as an exported `slos get -o yaml`
// would) must not send dash0.com/version, dash0.com/origin, or the
// created-at/updated-at timestamps back on the wire.
func TestUpdateSLO_StripsServerFields(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloUpdateWithServerFieldsYAML), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"update", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	req := server.LastRequest()
	require.NotNil(t, req)
	assert.Equal(t, http.MethodPut, req.Method)

	// Decode the wire body and assert the server-managed fields are absent.
	var sent dash0api.SloDefinition
	require.NoError(t, json.Unmarshal(req.Body, &sent))
	require.NotNil(t, sent.Metadata.Labels)
	assert.Nil(t, sent.Metadata.Labels.Dash0Comversion, "dash0.com/version must be stripped")
	assert.Nil(t, sent.Metadata.Labels.Dash0Comorigin, "dash0.com/origin must be stripped")
	if sent.Metadata.Annotations != nil {
		_, hasCreatedAt := sent.Metadata.Annotations.Get("dash0.com/created-at")
		assert.False(t, hasCreatedAt, "dash0.com/created-at must be stripped")
	}
	// Belt-and-suspenders: the raw body must not carry the stripped keys.
	body := string(req.Body)
	assert.NotContains(t, body, "dash0.com/version")
	assert.NotContains(t, body, "dash0.com/created-at")
	assert.NotContains(t, body, "dash0.com/origin")
}

// TestCreateSLO_DryRun asserts that `create --dry-run` validates without
// touching the API.
func TestCreateSLO_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloCreateYAML), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--dry-run"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "Dry run")
	// No API call must have been made.
	assert.Nil(t, server.LastRequest())
}

// TestUpdateSLO_DryRun asserts that `update --dry-run` fetches the current
// state for the diff but never issues the PUT.
func TestUpdateSLO_DryRun(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloUpdateYAML), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"update", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--dry-run"})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	// The only request must be the GET used to build the diff — never a PUT.
	req := server.LastRequest()
	require.NotNil(t, req)
	assert.Equal(t, http.MethodGet, req.Method)
}

// assertPUTPath finds a PUT request in the recorded stream that targets the
// given path. The upsert flow issues a preflight GET before the write, so
// LastRequest is not necessarily the PUT — scan server.Requests() instead.
func assertPUTPath(t *testing.T, requests []testutil.RecordedRequest, wantPath, msg string) {
	t.Helper()
	for _, req := range requests {
		if req.Method == http.MethodPut && req.Path == wantPath {
			return
		}
	}
	seen := make([]string, 0, len(requests))
	for _, req := range requests {
		seen = append(seen, req.Method+" "+req.Path)
	}
	t.Fatalf("%s\nwant: PUT %s\ngot requests: %v", msg, wantPath, seen)
}

// assertPOSTPath finds a POST request in the recorded stream that targets the
// given path. Mirrors assertPUTPath for the fall-through-to-create path.
func assertPOSTPath(t *testing.T, requests []testutil.RecordedRequest, wantPath, msg string) {
	t.Helper()
	for _, req := range requests {
		if req.Method == http.MethodPost && req.Path == wantPath {
			return
		}
	}
	seen := make([]string, 0, len(requests))
	for _, req := range requests {
		seen = append(seen, req.Method+" "+req.Path)
	}
	t.Fatalf("%s\nwant: POST %s\ngot requests: %v", msg, wantPath, seen)
}

// assertGETPath finds a GET request in the recorded stream that targets the
// given path.
//
// The upsert flow's preflight GET is what decides created-vs-updated and, on
// the id path, whether the POST fallback fires — but sloIDPattern is
// `^/api/slos/[^/]+$`, so the mock answers a preflight against *any* single
// segment with the same fixture. Without this, a regression that preflighted
// the wrong identifier would leave every other assertion green.
func assertGETPath(t *testing.T, requests []testutil.RecordedRequest, wantPath, msg string) {
	t.Helper()
	for _, req := range requests {
		if req.Method == http.MethodGet && req.Path == wantPath {
			return
		}
	}
	seen := make([]string, 0, len(requests))
	for _, req := range requests {
		seen = append(seen, req.Method+" "+req.Path)
	}
	t.Fatalf("%s\nwant: GET %s\ngot requests: %v", msg, wantPath, seen)
}

// assertNoMethod asserts that no request in the recorded stream used the given
// method — e.g. that an upsert-by-PUT never fell through to POST.
func assertNoMethod(t *testing.T, requests []testutil.RecordedRequest, method, msg string) {
	t.Helper()
	for _, req := range requests {
		assert.NotEqual(t, method, req.Method, msg)
	}
}

// sloWithLabels renders an OpenSLO v1 SLO document carrying the given
// dash0.com labels block, used to drive the upsert-routing tests through the
// real `dash0 slos create -f <file>` command path.
// sloWithService returns the standard document with spec.service replaced, and
// no identifier labels, so `create -f` takes the POST path.
const thresholdTimeslicesSLO = `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-p99-latency
  labels:
    dash0.com/origin: dash0-cli_checkout-p99-latency
  annotations:
    dash0.com/display-name: Checkout p99 latency
spec:
  description: The p99 latency of the checkout service stays at or under 500 ms in 99 percent of minutes over a rolling 28-day window.
  service: checkout
  budgetingMethod: Timeslices
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-p99-latency-ms
    spec:
      thresholdMetric:
        metricSource:
          type: Prometheus
          spec:
            query: 'histogram_quantile(0.99, sum(rate({otel_metric_name="http.server.request.duration",service_name="checkout"}[1m]))) * 1000'
  objectives:
    - displayName: p99 at most 500 ms
      target: 0.99
      op: lte
      value: 500
`

func sloWithService(service string) string {
	return strings.Replace(sloWithLabels(""), "service: checkout", "service: "+service, 1)
}

func sloWithLabels(labels string) string {
	return `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability
  labels:
` + labels + `  annotations:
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
}

// TestCreateSLOFromFile_UpsertByOrigin asserts that an SLO YAML carrying only a
// dash0.com/origin label (no id) routes to PUT /api/slos/{origin} rather than
// POST. Regression coverage for the "download an origin-only CR, reapply via
// CLI" idempotency loop — origin must upsert in place, never POST a duplicate.
// TestCreateSLOFromFile_ServiceIdentityIsSentVerbatim pins spec.service as an
// opaque passthrough. The value packs two resource attributes and the API is
// what unpacks them: it splits on the first `/`, so `payments/eu` resolves to
// service.namespace=payments and service.name=eu, a value with no slash is just
// a service name, and a leading `/` escapes a name that itself contains a slash
// (`/payments/eu` is the literal name `payments/eu`). None of that is the CLI's
// business, so the CLI must not split, normalize, or re-encode the value — a
// well-meaning "clean up the path" change here would silently retarget an SLO
// at a different service.
func TestCreateSLOFromFile_ServiceIdentityIsSentVerbatim(t *testing.T) {
	tests := []struct {
		name    string
		service string
	}{
		{"namespace and name", "payments/eu"},
		{"bare name, no namespace", "checkout"},
		{"leading slash escapes a name containing a slash", "/payments/eu"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			server := newInferredOriginSLOServer(t)

			tmpDir := t.TempDir()
			yamlFile := filepath.Join(tmpDir, "slo.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithService(tt.service)), 0644))

			cmd := NewSlosCmd()
			cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

			var err error
			testutil.CaptureStdout(t, func() {
				err = cmd.Execute()
			})
			require.NoError(t, err)

			putPath := apiPathSLOs + "/" + asset.InferKindOrigin("slo", "checkout-availability", nil)
			put := findRecordedRequest(server.Requests(), http.MethodPut, putPath)
			require.NotNil(t, put, "expected a recorded PUT to %s", putPath)

			var sent dash0api.SloDefinition
			require.NoError(t, json.Unmarshal(put.Body, &sent))
			require.NotNil(t, sent.Spec.Service, "spec.service must survive to the wire")
			assert.Equal(t, tt.service, *sent.Spec.Service,
				"spec.service must reach the API byte-for-byte; the namespace/name split is server-side")
		})
	}
}

func TestCreateSLOFromFile_ThresholdTimeslicesIsSentVerbatim(t *testing.T) {
	testutil.SetupTestEnv(t)

	const origin = "dash0-cli_checkout-p99-latency"
	const query = `histogram_quantile(0.99, sum(rate({otel_metric_name="http.server.request.duration",service_name="checkout"}[1m]))) * 1000`

	server := newInferredOriginSLOServer(t)

	yamlFile := filepath.Join(t.TempDir(), "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(thresholdTimeslicesSLO), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	put := findRecordedRequest(server.Requests(), http.MethodPut, apiPathSLOs+"/"+origin)
	require.NotNil(t, put, "expected a recorded PUT to %s/%s", apiPathSLOs, origin)

	var sent dash0api.SloDefinition
	require.NoError(t, json.Unmarshal(put.Body, &sent))
	assert.Equal(t, dash0api.Timeslices, sent.Spec.BudgetingMethod)
	require.NotNil(t, sent.Spec.Indicator)
	assert.Nil(t, sent.Spec.Indicator.Spec.RatioMetric)
	require.NotNil(t, sent.Spec.Indicator.Spec.ThresholdMetric)
	assert.Equal(t, query, sent.Spec.Indicator.Spec.ThresholdMetric.MetricSource.Spec["query"])

	require.Len(t, sent.Spec.Objectives, 1)
	objective := sent.Spec.Objectives[0]
	require.NotNil(t, objective.Op)
	assert.Equal(t, dash0api.SloComparisonOperatorLte, *objective.Op)
	require.NotNil(t, objective.Value)
	assert.Equal(t, float32(500), *objective.Value)
	require.NotNil(t, objective.Target)
	assert.Equal(t, float32(0.99), *objective.Target)
	assert.Nil(t, objective.TimeSliceWindow, "got timeSliceWindow %v, want it left to the server default", objective.TimeSliceWindow)
	assert.Nil(t, objective.TimeSliceTarget, "got timeSliceTarget %v, want it left to the server default", objective.TimeSliceTarget)
}

func TestCreateSLOFromFile_UpsertByOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)

	const origin = "my-slo-origin"

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels("    dash0.com/origin: "+origin+"\n")), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	assertGETPath(t, server.Requests(), apiPathSLOs+"/"+origin, "the preflight must be issued against the origin, not some other identifier")
	assertPUTPath(t, server.Requests(), apiPathSLOs+"/"+origin, "expected PUT to /api/slos/{origin}")
	assertNoMethod(t, server.Requests(), http.MethodPost, "origin-only input must upsert via PUT, never POST a duplicate")
}

// TestCreateSLOFromFile_UpsertByOrigin_SurfacesNon404PreflightError asserts
// that a preflight GET failing for any reason other than "not found" fails the
// import, rather than reporting a replace as a create with no diff.
func TestCreateSLOFromFile_UpsertByOrigin_SurfacesNon404PreflightError(t *testing.T) {
	testutil.SetupTestEnv(t)
	// The client retries 5xx with backoff, which this test need not wait out.
	t.Setenv("DASH0_MAX_RETRIES", "0")

	const origin = "my-slo-origin"

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusInternalServerError,
		Body:       map[string]any{"message": "internal error"},
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels("    dash0.com/origin: "+origin+"\n")), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.Error(t, err, "a 5xx preflight leaves the create-or-update outcome unknown and must not be swallowed")
	assertNoMethod(t, server.Requests(), http.MethodPut, "the write must not run on an inconclusive preflight")
}

// TestCreateSLOFromFile_UpsertByID asserts that an SLO YAML carrying only a
// dash0.com/id label (a server-style slo_… id, no origin) routes to PUT
// /api/slos/{id} when the preflight GET finds the SLO in the target env.
func TestCreateSLOFromFile_UpsertByID(t *testing.T) {
	testutil.SetupTestEnv(t)

	const sloID = "slo_01k5vpx97efdnrkqan15b41k84"

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels("    dash0.com/id: "+sloID+"\n")), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	assertGETPath(t, server.Requests(), apiPathSLOs+"/"+sloID, "the preflight must be issued against the id, not some other identifier")
	assertPUTPath(t, server.Requests(), apiPathSLOs+"/"+sloID, "expected PUT-by-id, got POST — the id label should route to upsert")
	assertNoMethod(t, server.Requests(), http.MethodPost, "id present with a 200 preflight must upsert via PUT, never POST")
}

// TestCreateSLOFromFile_UpsertByID_SurfacesNon404PreflightError is the id-path
// mirror of the origin-path test above, and guards the branch ImportSLO's own
// comment exists for: only a genuine 404 may take the POST fallback, because a
// 5xx or auth failure says nothing about whether the SLO exists, and POSTing on
// one creates the duplicate the preflight is there to prevent.
func TestCreateSLOFromFile_UpsertByID_SurfacesNon404PreflightError(t *testing.T) {
	testutil.SetupTestEnv(t)
	// The client retries 5xx with backoff, which this test need not wait out.
	t.Setenv("DASH0_MAX_RETRIES", "0")

	const sloID = "slo_01k5vpx97efdnrkqan15b41k84"

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusInternalServerError,
		Body:       map[string]any{"message": "internal error"},
		Validator:  testutil.RequireHeaders,
	})
	// Both writes are registered so the assertions below fail loudly on a
	// regression rather than on an unmatched route.
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.On(http.MethodPost, apiPathSLOs, testutil.MockResponse{
		StatusCode: http.StatusCreated,
		BodyFile:   fixtureCreateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels("    dash0.com/id: "+sloID+"\n")), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.Error(t, err, "a 5xx preflight says nothing about whether the SLO exists and must not be treated as a miss")
	assertGETPath(t, server.Requests(), apiPathSLOs+"/"+sloID, "the preflight must be issued against the document's own id")
	assertNoMethod(t, server.Requests(), http.MethodPost, "POSTing on an inconclusive preflight is exactly the duplicate this branch prevents")
	assertNoMethod(t, server.Requests(), http.MethodPut, "the write must not run on an inconclusive preflight")
}

// TestCreateSLOFromFile_UpsertByID_FallsBackToPOSTWhenNotFound asserts that
// when the id in the input YAML does not exist in the target environment
// (cross-environment apply — download from org A, apply to org B), the CLI
// falls back to POST instead of PUT-ing to an unknown id and getting a 404.
// Without this, `dash0 apply` is not idempotent across environments.
func TestCreateSLOFromFile_UpsertByID_UnknownIDCreatesByInferredOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)

	const sloID = "slo_01k5vpx97efdnrkqan15b41k84"
	inferredPath := apiPathSLOs + "/" + asset.InferKindOrigin("slo", "checkout-availability", nil)

	// Every read 404s: the id belongs to a different org, and nothing has the
	// inferred origin yet.
	server := newInferredOriginSLOServer(t)

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels("    dash0.com/id: "+sloID+"\n")), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err, "an id from a different org must not fail the create")

	assertGETPath(t, server.Requests(), apiPathSLOs+"/"+sloID, "the id is read first")
	assertPUTPath(t, server.Requests(), inferredPath, "an unknown id is created by the inferred origin, so the next apply updates the same SLO")
	assertNoMethod(t, server.Requests(), http.MethodPost, "an SLO is never created by POST")

	put := findRecordedRequest(server.Requests(), http.MethodPut, inferredPath)
	require.NotNil(t, put)
	var body struct {
		Metadata struct {
			Labels map[string]string `json:"labels"`
		} `json:"metadata"`
	}
	require.NoError(t, json.Unmarshal(put.Body, &body))
	assert.NotContains(t, body.Metadata.Labels, "dash0.com/id",
		"the PUT must not send the source organization's dash0.com/id")
}

// newInferredOriginSLOServer answers every SLO read with 404 and every PUT with
// the created SLO, which is what a create by inferred origin sees.
func newInferredOriginSLOServer(t *testing.T) *testutil.MockServer {
	t.Helper()
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   fixtureNotFound,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureCreateSuccess,
		Validator:  testutil.RequireHeaders,
	})
	return server
}

func strPtr(s string) *string { return &s }

// findRecordedRequest returns the first recorded request matching method and
// path, or nil when there is none.
func TestCreateAndUpdateSLO_Deleted(t *testing.T) {
	file := sloWithLabels("    dash0.com/origin: " + testSLOOrigin + "\n")
	exportedFile := strings.Replace(file, "  annotations:\n", "  annotations:\n    dash0.com/deleted-at: \"2026-10-13T12:50:57Z\"\n", 1)

	restored := `SLO "Checkout availability" restored`
	wouldBeRestored := `SLO "Checkout availability" would be restored`

	tests := []struct {
		name       string
		args       []string
		file       string
		putFixture string
		wantStatus string
		wantErr    string
	}{
		{name: "create", args: []string{"create"}, file: file, putFixture: fixtureUpdateSuccess, wantStatus: restored},
		{name: "update", args: []string{"update"}, file: file, putFixture: fixtureUpdateSuccess, wantStatus: restored},
		{name: "update of an exported file", args: []string{"update"}, file: exportedFile, putFixture: fixtureUpdateSuccess, wantStatus: restored},
		{name: "update dry run", args: []string{"update", "--dry-run"}, file: file, putFixture: fixtureUpdateSuccess, wantStatus: wouldBeRestored},
		{
			name:       "create that leaves the SLO deleted",
			args:       []string{"create"},
			file:       file,
			putFixture: fixtureGetDeleted,
			wantErr:    `SLO "Checkout availability" was saved, but the API still shows it as deleted`,
		},
		{
			name:       "update that leaves the SLO deleted",
			args:       []string{"update"},
			file:       file,
			putFixture: fixtureGetDeleted,
			wantErr:    `SLO "Checkout availability" was saved, but the API still shows it as deleted`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, apiPathSLOs+"/"+testSLOOrigin, testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   fixtureGetDeleted,
				Validator:  testutil.RequireHeaders,
			})
			server.On(http.MethodPut, apiPathSLOs+"/"+testSLOOrigin, testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   tt.putFixture,
				Validator:  testutil.RequireHeaders,
			})

			yamlFile := filepath.Join(t.TempDir(), "asset.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(tt.file), 0644))

			cmd := NewSlosCmd()
			cmd.SetArgs(append(tt.args, "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken))

			var cmdErr error
			output := testutil.CaptureStdout(t, func() {
				cmdErr = cmd.Execute()
			})

			if tt.wantErr != "" {
				require.EqualError(t, cmdErr, tt.wantErr)
			} else {
				require.NoError(t, cmdErr)
			}
			if tt.wantStatus == "" {
				assert.NotContains(t, output, "restored")
			} else {
				assert.Contains(t, output, tt.wantStatus)
			}
			puts := server.RequestBodies(t, http.MethodPut, apiPathSLOs+"/"+testSLOOrigin)
			assert.Equal(t, !slices.Contains(tt.args, "--dry-run"), len(puts) > 0, "PUT sent")
			for _, put := range puts {
				body, err := json.Marshal(put)
				require.NoError(t, err)
				assert.NotContains(t, string(body), "deleted-at", "PUT body")
			}
		})
	}
}

func findRecordedRequest(requests []testutil.RecordedRequest, method, path string) *testutil.RecordedRequest {
	for i := range requests {
		if requests[i].Method == method && requests[i].Path == path {
			return &requests[i]
		}
	}
	return nil
}

// TestCreateSLOFromFile_OriginWinsOverID asserts that when both origin and id
// labels are present, origin is the upsert key.
func TestCreateSLOFromFile_IDWinsOverOrigin(t *testing.T) {
	const sloID = "slo_01k5vpx97efdnrkqan15b41k84"

	tests := []struct {
		name    string
		origin  string
		wantErr string
	}{
		// get_success.json stores the origin checkout-origin.
		{name: "same origin updates at the id", origin: "checkout-origin"},
		{name: "other origin fails before the write", origin: "my-slo-origin", wantErr: "never changes a stored origin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   fixtureGetSuccess,
				Validator:  testutil.RequireHeaders,
			})
			server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   fixtureUpdateSuccess,
				Validator:  testutil.RequireHeaders,
			})

			tmpDir := t.TempDir()
			yamlFile := filepath.Join(tmpDir, "slo.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels(
				"    dash0.com/origin: "+tt.origin+"\n    dash0.com/id: "+sloID+"\n")), 0644))

			cmd := NewSlosCmd()
			cmd.SetArgs([]string{"create", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

			var err error
			testutil.CaptureStdout(t, func() {
				err = cmd.Execute()
			})

			assertGETPath(t, server.Requests(), apiPathSLOs+"/"+sloID, "the id is read before the origin")
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assertNoMethod(t, server.Requests(), http.MethodPut, "a mismatched origin must stop the write")
				return
			}
			require.NoError(t, err)
			assertPUTPath(t, server.Requests(), apiPathSLOs+"/"+sloID, "a found id is updated at the id")
		})
	}
}

const sloCreateYAML = `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability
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

const sloUpdateYAML = `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability
  labels:
    dash0.com/id: 00000000-0000-0000-0000-000000000001
  annotations:
    dash0.com/display-name: Checkout availability
    dash0.com/enabled: "true"
spec:
  description: 99.5 percent of checkout HTTP requests succeed over a rolling 28-day window.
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
    - displayName: 99.5% availability
      target: 0.995
`

// sloUpdateWithServerFieldsYAML mirrors the shape of an exported
// `slos get -o yaml`: it carries the server-managed dash0.com/version,
// dash0.com/dataset, and dash0.com/origin labels plus the created-at/updated-at
// annotations. The update path must strip all of these before the PUT.
const sloUpdateWithServerFieldsYAML = `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability
  labels:
    dash0.com/id: 00000000-0000-0000-0000-000000000001
    dash0.com/version: "1"
    dash0.com/dataset: default
    dash0.com/origin: checkout-origin
  annotations:
    dash0.com/display-name: Checkout availability
    dash0.com/enabled: "true"
    dash0.com/created-at: "2026-01-15T10:00:00Z"
    dash0.com/updated-at: "2026-01-15T10:00:00Z"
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

// TestUpdateSLO_DryRunNamesTheSLOTheSameWayTheRealRunDoes is a regression test
// for the dry run titling its output with metadata.name while the real run
// used the dash0.com/display-name annotation, so the same operation on the
// same document printed two different SLO names depending on --dry-run. The
// name is only rendered on the "no changes" line, hence the unchanged input.
func TestUpdateSLO_DryRunNamesTheSLOTheSameWayTheRealRunDoes(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloUpdateWithServerFieldsYAML), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"update", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--dry-run"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	// The exact line TestUpdateSLO_UnchangedDocumentReportsNoChanges asserts
	// for the real run, on the same document.
	assert.Contains(t, output, `SLO "Checkout availability": no changes`,
		"--dry-run must name the SLO exactly as the real run does")
}

// TestUpdateSLO_PositionalIDAgainstOriginOnlyFile asserts that the positional
// argument is accepted when the document pins only dash0.com/origin. SLO ids
// are server-assigned, so an origin-pinned document says nothing about the id,
// and `slos update <id> -f <file>` — the form the command's own Example shows
// — was rejected before any API call as a mismatch.
func TestUpdateSLO_PositionalIDAgainstOriginOnlyFile(t *testing.T) {
	testutil.SetupTestEnv(t)

	const sloID = "slo_01k5vpx97efdnrkqan15b41k84"

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateSuccess,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloWithLabels("    dash0.com/origin: my-slo-origin\n")), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"update", sloID, "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	assertPUTPath(t, server.Requests(), apiPathSLOs+"/"+sloID,
		"the positional id must address the SLO even though the file pins only an origin")
}

// TestUpdateSLO_UnchangedDocumentReportsNoChanges pins actual idempotency: a
// re-apply of an unchanged SLO document must be a no-op from the user's point
// of view, reported as "no changes" — not merely "no duplicate was created".
//
// The mock reproduces the server behavior that made this fail: the PUT response
// (update_unchanged.json) is byte-for-byte the GET response (get_success.json)
// except that the server bumped dash0.com/version 1 -> 2 and dash0.com/updated-at
// 10:00 -> 12:00. Because asset.marshalForDiff had no *dash0api.SloDefinition
// case, neither side of the diff was normalized and the CLI printed a spurious
// two-line version/updated-at diff on every re-apply. This test fails without
// the strip and needs no live API, which matters because the roundtrip scripts
// are gated on org entitlement in some environments.
func TestUpdateSLO_UnchangedDocumentReportsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureGetSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodPut, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureUpdateUnchanged,
		Validator:  testutil.RequireHeaders,
	})

	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "slo.yaml")
	// The same document an export produces — identical spec, server-managed
	// metadata still attached.
	require.NoError(t, os.WriteFile(yamlFile, []byte(sloUpdateWithServerFieldsYAML), 0644))

	cmd := NewSlosCmd()
	cmd.SetArgs([]string{"update", "-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	assert.Contains(t, output, `SLO "Checkout availability": no changes`,
		"re-applying an unchanged SLO must report no changes")
	// The whole point: no server-managed field may leak into the diff.
	assert.NotContains(t, output, "dash0.com/updated-at",
		"a server-bumped updated-at must not surface as a change")
	assert.NotContains(t, output, "dash0.com/version",
		"a server-bumped version must not surface as a change")
	assert.NotContains(t, output, "dash0.com/created-at")
	assert.NotContains(t, output, "(before)", "no unified diff header should be printed at all")
}
