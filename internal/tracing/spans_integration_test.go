//go:build integration

package tracing

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	apiPathSpans             = "/api/spans"
	fixtureQuerySuccess      = "spans/query_success.json"
	fixtureQueryEmpty        = "spans/query_empty.json"
	fixtureSpansUnauthorized = "dashboards/error_unauthorized.json"
	testSpansAuthToken       = "auth_test_token"
)

// newExperimentalSpansCmd creates a root command with the --experimental persistent
// flag and the spans subcommand attached, mirroring the real command tree.
func newExperimentalSpansCmd() *cobra.Command {
	root := &cobra.Command{Use: "dash0", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().BoolP("experimental", "X", false, "Enable experimental features")
	root.AddCommand(NewSpansCmd())
	return root
}

func TestQuerySpans_Success(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQuerySuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "TIMESTAMP")
	assert.Contains(t, output, "DURATION")
	assert.Contains(t, output, "SPAN NAME")
	assert.Contains(t, output, "STATUS")
	assert.Contains(t, output, "SERVICE NAME")
	assert.Contains(t, output, "PARENT ID")
	assert.Contains(t, output, "TRACE ID")
	assert.Contains(t, output, "GET /api/users")
	assert.Contains(t, output, "SELECT * FROM users")
	assert.Contains(t, output, "POST /api/orders")
}

func TestQuerySpans_Empty(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQueryEmpty,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "No spans found.")
}

func TestQuerySpans_EmptyResultHintNamesDataset(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQueryEmpty,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken, "--dataset", "staging", "-o", "csv"})

	var err error
	var stdout string
	stderr := testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() {
			err = cmd.Execute()
		})
	})

	require.NoError(t, err)
	assert.NotContains(t, stdout, "Hint:")
	assert.Contains(t, stderr, `Hint: this query ran against dataset "staging".`)
	assert.Contains(t, stderr, "dash0 -X datasets list")
}

func TestQuerySpans_EmptyResultHintNamesDefaultDatasetInTable(t *testing.T) {
	testutil.SetupTestEnv(t)
	t.Setenv("DASH0_DATASET", "")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQueryEmpty,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken})

	var err error
	var stdout string
	stderr := testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() {
			err = cmd.Execute()
		})
	})

	require.NoError(t, err)
	assert.NotContains(t, stdout, "Hint:")
	assert.Contains(t, stderr, `Hint: this query ran against dataset "default".`)
}

func TestQuerySpans_EmptyResultHintKeepsJSONValid(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQueryEmpty,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken, "--dataset", "staging", "-o", "json"})

	var err error
	var stdout string
	stderr := testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() {
			err = cmd.Execute()
		})
	})

	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &doc), "stdout must stay valid JSON")
	assert.Contains(t, stderr, `Hint: this query ran against dataset "staging".`)
}

func TestQuerySpans_NoEmptyResultHintWhenSpansFound(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQuerySuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken, "--limit", "0", "-o", "json"})

	var err error
	stderr := testutil.CaptureStderr(t, func() {
		_ = testutil.CaptureStdout(t, func() {
			err = cmd.Execute()
		})
	})

	require.NoError(t, err)
	assert.NotContains(t, stderr, "Hint:")
}

func TestQuerySpans_OtlpJsonFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQuerySuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken, "-o", "json"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, `"resourceSpans"`)
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(output), &parsed))
	assert.Contains(t, parsed, "resourceSpans")
}

func TestQuerySpans_CsvFormat(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQuerySuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken, "-o", "csv"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(output), "\n")
	require.GreaterOrEqual(t, len(lines), 4) // header + 3 spans
	assert.Equal(t, "otel.span.start_time,otel.span.duration,otel.span.name,otel.span.status.code,service.name,otel.parent.id,otel.trace.id,otel.span.id,otel.span.links", lines[0])
	assert.Contains(t, lines[1], "GET /api/users")
}

func TestQuerySpans_WithFilter(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQuerySuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{
		"spans", "query",
		"--api-url", server.URL,
		"--auth-token", testSpansAuthToken,
		"--filter", "service.name is my-service",
	})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	req := server.LastRequest()
	require.NotNil(t, req)
	assert.Equal(t, http.MethodPost, req.Method)

	var body map[string]interface{}
	require.NoError(t, json.Unmarshal(req.Body, &body))
	filters, ok := body["filter"].([]interface{})
	require.True(t, ok, "expected filter array in request body")
	require.Len(t, filters, 1)
	filter := filters[0].(map[string]interface{})
	assert.Equal(t, "service.name", filter["key"])
	assert.Equal(t, "is", filter["operator"])
}

func TestQuerySpans_Unauthorized(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusUnauthorized,
		BodyFile:   fixtureSpansUnauthorized,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", "auth_invalid_token"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "authentication failed")
}

func TestQuerySpans_JsonPaginatesPastOneHundredSpans(t *testing.T) {
	testutil.SetupTestEnv(t)

	spanPage := func(page int) map[string]any {
		spans := make([]map[string]any, 100)
		for i := range spans {
			spans[i] = map[string]any{
				"traceId":           "0af7651916cd43dd8448eb211c80319c",
				"spanId":            fmt.Sprintf("%016x", page*100+i),
				"name":              "GET /api/users",
				"kind":              2,
				"startTimeUnixNano": "1706198400000000000",
				"endTimeUnixNano":   "1706198400100000000",
				"status":            map[string]any{},
			}
		}
		return map[string]any{"resourceSpans": []any{map[string]any{
			"resource":   map[string]any{},
			"scopeSpans": []any{map[string]any{"spans": spans}},
		}}}
	}
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnDefault(testutil.CursorPages(t, []map[string]any{spanPage(0), spanPage(1), spanPage(2)}))

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken, "-o", "json", "--limit", "250"})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	var result dash0api.GetSpansResponse
	require.NoError(t, json.Unmarshal([]byte(output), &result))
	var spans int
	for _, resourceSpans := range result.ResourceSpans {
		for _, scopeSpans := range resourceSpans.ScopeSpans {
			spans += len(scopeSpans.Spans)
		}
	}
	assert.Equal(t, 250, spans)
	assert.Len(t, server.Requests(), 3)
	assert.Contains(t, output, `"dash0ExplorerUrl"`)
}

func TestQuerySpans_RequestParams(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQueryEmpty,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{
		"spans", "query",
		"--api-url", server.URL,
		"--auth-token", testSpansAuthToken,
		"--from", "now-2h",
		"--to", "now-1h",
		"--dataset", "my-dataset",
		"--limit", "10",
	})

	var err error
	testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})
	require.NoError(t, err)

	req := server.LastRequest()
	require.NotNil(t, req)

	var body map[string]interface{}
	require.NoError(t, json.Unmarshal(req.Body, &body))

	timeRange, ok := body["timeRange"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "now-2h", timeRange["from"])
	assert.Equal(t, "now-1h", timeRange["to"])
	assert.Equal(t, "my-dataset", body["dataset"])

	pagination, ok := body["pagination"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, float64(10), pagination["limit"])
}

func TestQuerySpans_BackwardCompatWithExperimentalFlag(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQuerySuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"-X", "spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)
	assert.Contains(t, output, "GET /api/users")
}

func TestQuerySpans_ExplorerURLGoesToStderrInTableOutput(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQuerySuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken})

	var err error
	var stdout string
	stderr := testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() {
			err = cmd.Execute()
		})
	})

	require.NoError(t, err)
	assert.Contains(t, stderr, "Open this query in Dash0:")
	assert.NotContains(t, stdout, "Open this query in Dash0:")
}

func TestQuerySpans_ExplorerURLIsEmbeddedInJSONOutput(t *testing.T) {
	testutil.SetupTestEnv(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixtureQuerySuccess,
		Validator:  testutil.RequireHeaders,
	})

	cmd := newExperimentalSpansCmd()
	cmd.SetArgs([]string{"spans", "query", "-o", "json", "--api-url", server.URL, "--auth-token", testSpansAuthToken})

	var err error
	output := testutil.CaptureStdout(t, func() {
		err = cmd.Execute()
	})

	require.NoError(t, err)

	var payload map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(output), &payload))
	assert.Contains(t, payload, "dash0ExplorerUrl")
	assert.Contains(t, payload, "resourceSpans")
}

func TestQuerySpans_PageSize(t *testing.T) {
	for _, tc := range []struct {
		limit        string
		wantPageSize int64
	}{
		{"150", 150},
		{"500", 200},
	} {
		t.Run("limit "+tc.limit, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodPost, apiPathSpans, testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   fixtureQueryEmpty,
				Validator:  testutil.RequireHeaders,
			})

			cmd := newExperimentalSpansCmd()
			cmd.SetArgs([]string{"spans", "query", "--api-url", server.URL, "--auth-token", testSpansAuthToken, "--limit", tc.limit})

			var err error
			testutil.CaptureStdout(t, func() {
				err = cmd.Execute()
			})
			require.NoError(t, err)

			req := server.LastRequest()
			require.NotNil(t, req)
			var body dash0api.GetSpansRequest
			require.NoError(t, json.Unmarshal(req.Body, &body))
			require.NotNil(t, body.Pagination)
			require.NotNil(t, body.Pagination.Limit)
			assert.Equal(t, tc.wantPageSize, *body.Pagination.Limit)
		})
	}
}
