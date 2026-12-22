//go:build integration

package metrics

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const apiPathQueryRange = "/api/prometheus/api/v1/query_range"

// The API returns the series out of label order and one series' samples out of
// time order, so the tests prove the CLI sorts both.
const rangeResponseBody = `{
  "status": "success",
  "data": {
    "resultType": "matrix",
    "result": [
      {"metric": {"service_name": "frontend"}, "values": [[1766400000, "3"], [1766403600, "4"]]},
      {"metric": {"service_name": "checkout"}, "values": [[1766403600, "2"], [1766400000, "1"]]}
    ]
  }
}`

const emptyRangeResponseBody = `{"status": "success", "data": {"resultType": "matrix", "result": []}}`

type rangeRun struct {
	server         *testutil.MockServer
	stdout, stderr string
	err            error
}

func runRangeCmd(t *testing.T, status int, body string, args ...string) rangeRun {
	t.Helper()
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodPost, apiPathQueryRange, testutil.MockResponse{
		StatusCode: status,
		Body:       json.RawMessage(body),
		Validator:  testutil.RequireHeaders,
	})
	t.Setenv("DASH0_API_URL", server.URL)
	t.Setenv("DASH0_AUTH_TOKEN", "auth_test_token")

	cmd := newRangeCmd()
	cmd.SetArgs(args)
	run := rangeRun{server: server}
	run.stderr = testutil.CaptureStderr(t, func() {
		run.stdout = testutil.CaptureStdout(t, func() {
			run.err = cmd.Execute()
		})
	})
	return run
}

func (r rangeRun) requestBody(t *testing.T) dash0api.PrometheusQueryRangeRequest {
	t.Helper()
	request := r.server.LastRequest()
	require.NotNil(t, request, "no request reached the API")
	var body dash0api.PrometheusQueryRangeRequest
	require.NoError(t, json.Unmarshal(request.Body, &body))
	return body
}

func TestRange_SendsOneRangeQuery(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, rangeResponseBody,
		"--promql", "sum by (service_name) (up)", "--from", "now-24h", "--step", "1h", "--dataset", "production")
	require.NoError(t, run.err)

	assert.Len(t, run.server.Requests(), 1)
	body := run.requestBody(t)
	assert.Equal(t, "sum by (service_name) (up)", body.Query)
	assert.Equal(t, "now-24h", *body.Start)
	assert.Equal(t, "now", *body.End)
	assert.Equal(t, "1h", body.Step)
	require.NotNil(t, body.Dataset)
	assert.Equal(t, "production", *body.Dataset)
}

func TestRange_DefaultStepAndRange(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, rangeResponseBody, "--promql", "up")
	require.NoError(t, run.err)

	body := run.requestBody(t)
	assert.Equal(t, "now-1h", *body.Start)
	assert.Equal(t, "now", *body.End)
	assert.Equal(t, "60s", body.Step)
	assert.Nil(t, body.Dataset)
}

func TestRange_TableOutput(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, rangeResponseBody, "--promql", "up", "--step", "1h")
	require.NoError(t, run.err)

	lines := strings.Split(strings.TrimSpace(run.stdout), "\n")
	require.Len(t, lines, 5)
	assert.Equal(t, []string{"TIMESTAMP", "service_name", "VALUE"}, strings.Fields(lines[0]))
	assert.Equal(t, []string{"2025-12-22T10:40:00.000Z", "checkout", "1"}, strings.Fields(lines[1]))
	assert.Equal(t, []string{"2025-12-22T11:40:00.000Z", "checkout", "2"}, strings.Fields(lines[2]))
	assert.Equal(t, []string{"2025-12-22T10:40:00.000Z", "frontend", "3"}, strings.Fields(lines[3]))
	assert.Equal(t, []string{"2025-12-22T11:40:00.000Z", "frontend", "4"}, strings.Fields(lines[4]))
	assert.Contains(t, run.stderr, "Open this query in Dash0:")
}

func TestRange_TableSkipHeader(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, rangeResponseBody, "--promql", "up", "--skip-header")
	require.NoError(t, run.err)
	assert.NotContains(t, run.stdout, "TIMESTAMP")
	assert.Len(t, strings.Split(strings.TrimSpace(run.stdout), "\n"), 4)
}

func TestRange_CSVOutputWithColumn(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, rangeResponseBody, "--promql", "up", "-o", "csv", "--column", "service_name")
	require.NoError(t, run.err)

	assert.Equal(t, strings.Join([]string{
		"timestamp,service_name,value",
		"2025-12-22T10:40:00.000Z,checkout,1",
		"2025-12-22T11:40:00.000Z,checkout,2",
		"2025-12-22T10:40:00.000Z,frontend,3",
		"2025-12-22T11:40:00.000Z,frontend,4",
	}, "\n")+"\n", run.stdout)
}

func TestRange_JSONOutput(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, rangeResponseBody, "--promql", "up", "-o", "json", "--from", "now-24h")
	require.NoError(t, run.err)

	var response QueryRangeResponse
	require.NoError(t, json.Unmarshal([]byte(run.stdout), &response))
	assert.Equal(t, "matrix", response.Data.ResultType)
	assert.Len(t, response.Data.Result, 2)
	explorerURL, err := url.Parse(response.Dash0ExplorerURL)
	require.NoError(t, err)
	assert.Equal(t, "up", explorerURL.Query().Get("query"))
	assert.Equal(t, "now-24h", explorerURL.Query().Get("from"))
	assert.Equal(t, "now", explorerURL.Query().Get("to"))
	assert.NotContains(t, run.stderr, "Open this query in Dash0:")
}

func TestRange_JSONKeepsWarningsAndInfos(t *testing.T) {
	body := `{"status":"success","data":{"resultType":"matrix","result":[]},"warnings":["partial result"],"infos":["slow query"]}`
	run := runRangeCmd(t, http.StatusOK, body, "--promql", "up", "-o", "json")
	require.NoError(t, run.err)

	var response map[string]any
	require.NoError(t, json.Unmarshal([]byte(run.stdout), &response))
	assert.Equal(t, []any{"partial result"}, response["warnings"])
	assert.Equal(t, []any{"slow query"}, response["infos"])
}

func TestRange_LabelsNamedTimestampOrValueKeepTheirValues(t *testing.T) {
	body := `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"timestamp":"label-ts","value":"label-value"},"values":[[1766400000,"7"]]}]}}`
	run := runRangeCmd(t, http.StatusOK, body, "--promql", "up", "-o", "csv")
	require.NoError(t, run.err)

	records, err := csv.NewReader(strings.NewReader(run.stdout)).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2)
	assert.Equal(t, []string{"timestamp", "label:timestamp", "label:value", "value"}, records[0])
	assert.Equal(t, []string{"2025-12-22T10:40:00.000Z", "label-ts", "label-value", "7"}, records[1])
}

func TestRange_FailedQueryStatus(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, `{"status":"error","error":"boom"}`, "--promql", "up")
	require.Error(t, run.err)
	assert.Contains(t, run.err.Error(), "query failed: boom")
}

func TestRange_UnparseableResponse(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, `{"status":1}`, "--promql", "up")
	require.Error(t, run.err)
	assert.Contains(t, run.err.Error(), "cannot unmarshal")
	assert.Empty(t, run.stdout)
}

func TestRange_AgentModeDefaultsToJSON(t *testing.T) {
	previous := agentmode.Enabled
	agentmode.Enabled = true
	t.Cleanup(func() { agentmode.Enabled = previous })

	run := runRangeCmd(t, http.StatusOK, rangeResponseBody, "--promql", "up")
	require.NoError(t, run.err)
	assert.True(t, json.Valid([]byte(run.stdout)), run.stdout)
}

func TestRange_ColumnRejectedWithJSON(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, rangeResponseBody, "--promql", "up", "-o", "json", "--column", "service_name")
	require.Error(t, run.err)
	assert.Empty(t, run.server.Requests())
}

func TestRange_EmptyResult(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, emptyRangeResponseBody, "--promql", "up")
	require.NoError(t, run.err)
	assert.Equal(t, "No results found.\n", run.stdout)

	csvRun := runRangeCmd(t, http.StatusOK, emptyRangeResponseBody, "--promql", "up", "-o", "csv")
	require.NoError(t, csvRun.err)
	assert.Equal(t, "timestamp,value\n", csvRun.stdout)
}

func TestRange_FilterTranslatesToPromQL(t *testing.T) {
	run := runRangeCmd(t, http.StatusOK, rangeResponseBody, "--filter", "service.name is checkout")
	require.NoError(t, run.err)
	assert.Equal(t, `{service_name="checkout"}`, run.requestBody(t).Query)
}

func TestRange_Unauthorized(t *testing.T) {
	run := runRangeCmd(t, http.StatusUnauthorized, `{"status":"error","errorType":"unauthorized","error":"invalid token"}`, "--promql", "up")
	require.Error(t, run.err)
	assert.Contains(t, run.err.Error(), "401")
}

func TestRange_BadRequest(t *testing.T) {
	run := runRangeCmd(t, http.StatusBadRequest, `{"status":"error","errorType":"bad_data","error":"parse error: unexpected end of input"}`, "--promql", "sum(")
	require.Error(t, run.err)
	assert.Contains(t, run.err.Error(), "400")
	assert.Len(t, run.server.Requests(), 1)
}

func TestRange_RejectsBeforeAnyAPICall(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"invalid step", []string{"--promql", "up", "--step", "hourly"}, `invalid --step "hourly"`},
		{"zero step", []string{"--promql", "up", "--step", "0"}, "greater than zero"},
		{"from after to", []string{"--promql", "up", "--from", "now", "--to", "now-1h"}, "must be before --to"},
		{"promql and filter", []string{"--promql", "up", "--filter", "job is api"}, "mutually exclusive"},
		{"neither promql nor filter", nil, "either --promql or --filter must be specified"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			run := runRangeCmd(t, http.StatusOK, rangeResponseBody, tc.args...)
			require.Error(t, run.err)
			assert.Contains(t, run.err.Error(), tc.wantErr)
			assert.Empty(t, run.server.Requests())
		})
	}
}
