//go:build integration

package awsloggrouppolicies

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/dash0hq/dash0-cli/internal/confirmation"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sigsyaml "sigs.k8s.io/yaml"
)

const (
	testAuthToken = "auth_test_token"
	integrationID = "27755ed0-0009-422d-8c11-19c6dd72df98"
	apiPath       = "/api/aws-log-group-instrumentation-policies/" + integrationID

	fixtureActive       = "awsloggrouppolicies/get_active.json"
	fixtureDeleted      = "awsloggrouppolicies/get_deleted.json"
	fixtureDeletedRm    = "awsloggrouppolicies/get_deleted_remove.json"
	fixtureNotFound     = "awsloggrouppolicies/error_not_found.json"
	fixtureUnauthorized = "awsloggrouppolicies/error_unauthorized.json"
	fixtureSuperseded   = "awsloggrouppolicies/error_superseded.json"

	policyYAML = `apiVersion: dash0.com/v1alpha1
kind: Dash0AwsLogGroupInstrumentationPolicy
metadata:
  labels:
    dash0.com/id: ` + integrationID + `
spec:
  rules:
    - conditions:
        - key: dash0.cloud.tags.team
          operator: is_one_of
          values: [checkout, payments]
        - key: dash0.cloud.tags.env
          operator: is
          value: production
    - conditions:
        - key: dash0.cloud.tags.dash0-forward
          operator: is_set
`
)

func newRootCmd() *cobra.Command {
	root := &cobra.Command{Use: "dash0", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().BoolP("experimental", "X", false, "Enable experimental features")
	root.AddCommand(NewAwsLogGroupPoliciesCmd())
	return root
}

func runCmd(t *testing.T, serverURL string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := newRootCmd()
	cmd.SetArgs(append(append([]string{"-X", "aws-log-group-policies"}, args...), "--api-url", serverURL, "--auth-token", testAuthToken))
	stderr = testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() {
			err = cmd.Execute()
		})
	})
	return stdout, stderr, err
}

func writeYAML(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "policy.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
	return path
}

func newServer(t *testing.T) *testutil.MockServer {
	t.Helper()
	return testutil.NewMockServer(t, testutil.FixturesDir())
}

func respond(status int, fixture string) testutil.MockResponse {
	return testutil.MockResponse{StatusCode: status, BodyFile: fixture, Validator: testutil.RequireHeaders}
}

func requestsFor(server *testutil.MockServer, method string) []testutil.RecordedRequest {
	var out []testutil.RecordedRequest
	for _, r := range server.Requests() {
		if r.Method == method && r.Path == apiPath {
			out = append(out, r)
		}
	}
	return out
}

func TestAwsLogGroupPolicies_RequireExperimental(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)

	cmd := newRootCmd()
	cmd.SetArgs([]string{"aws-log-group-policies", "get", integrationID, "--api-url", server.URL, "--auth-token", testAuthToken})
	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "experimental")
	assert.Empty(t, server.Requests())
}

func TestGet_Table(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))

	stdout, _, err := runCmd(t, server.URL, "get", integrationID)

	require.NoError(t, err)
	assert.Contains(t, stdout, "Integration ID: "+integrationID)
	assert.Contains(t, stdout, "Revision: 3")
	assert.Contains(t, stdout, `1. dash0.cloud.tags.team is_one_of [checkout, payments] AND dash0.cloud.tags.env is "production"`)
	assert.Contains(t, stdout, "2. dash0.cloud.tags.dash0-forward is_set")
	assert.NotContains(t, stdout, "Deleted:")
}

func TestGet_DeletedShowsDisposition(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureDeleted))

	stdout, _, err := runCmd(t, server.URL, "get", integrationID)

	require.NoError(t, err)
	assert.Contains(t, stdout, "Rules: none (matches no log group)")
	assert.Contains(t, stdout, "Deleted: 2026-11-18 11:00:00")
	assert.Contains(t, stdout, "Deletion disposition: keep")
}

func TestGet_YAMLAndJSON(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))

	yamlOut, _, err := runCmd(t, server.URL, "get", integrationID, "-o", "yaml")
	require.NoError(t, err)
	var fromYAML dash0api.AwsLogGroupInstrumentationPolicy
	require.NoError(t, sigsyaml.Unmarshal([]byte(yamlOut), &fromYAML))
	assert.Equal(t, integrationID, dash0api.GetAwsLogGroupInstrumentationPolicyID(&fromYAML))

	jsonOut, _, err := runCmd(t, server.URL, "get", integrationID, "-o", "json")
	require.NoError(t, err)
	var fromJSON dash0api.AwsLogGroupInstrumentationPolicy
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &fromJSON))
	require.Len(t, fromJSON.Spec.Rules, 2)
}

func TestGet_NotFound(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusNotFound, fixtureNotFound))

	_, _, err := runCmd(t, server.URL, "get", integrationID)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestGet_Unauthorized(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusUnauthorized, fixtureUnauthorized))

	_, _, err := runCmd(t, server.URL, "get", integrationID)

	require.Error(t, err)
}

func TestUpdate_CreateSendsOriginAndRevisionZero(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusNotFound, fixtureNotFound))
	server.On(http.MethodPut, apiPath, respond(http.StatusOK, fixtureActive))

	stdout, stderr, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, policyYAML))

	require.NoError(t, err)
	assert.Equal(t, `AWS log-group policy of integration "`+integrationID+`" created`+"\n", stdout)
	assert.Empty(t, stderr)

	puts := requestsFor(server, http.MethodPut)
	require.Len(t, puts, 1)
	var sent map[string]any
	require.NoError(t, json.Unmarshal(puts[0].Body, &sent))
	assert.Equal(t, map[string]any{"labels": map[string]any{
		"dash0.com/origin":  "dash0-cli_4e71485746a455ba40ef4c1ebdf6ac09",
		"dash0.com/version": "0",
	}}, sent["metadata"])
	spec := sent["spec"].(map[string]any)
	assert.Len(t, spec["rules"], 2)
}

func TestUpdate_DeletedPolicyIsRecreated(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureDeleted))
	server.On(http.MethodPut, apiPath, respond(http.StatusOK, fixtureActive))

	stdout, _, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, policyYAML))

	require.NoError(t, err)
	assert.Contains(t, stdout, "created")
}

func TestUpdate_ExpectsTheRevisionItRead(t *testing.T) {
	cases := map[string]struct {
		stored       string
		wantRevision string
		wantOrigin   bool
	}{
		"active policy":  {stored: fixtureActive, wantRevision: "3"},
		"deleted policy": {stored: fixtureDeleted, wantRevision: "4", wantOrigin: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			server := newServer(t)
			server.On(http.MethodGet, apiPath, respond(http.StatusOK, tc.stored))
			server.On(http.MethodPut, apiPath, respond(http.StatusOK, fixtureActive))
			doc := strings.Replace(policyYAML, "dash0.com/id: "+integrationID, "dash0.com/id: "+integrationID+"\n    dash0.com/version: \"1\"", 1)

			_, _, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, doc))

			require.NoError(t, err)
			puts := requestsFor(server, http.MethodPut)
			require.Len(t, puts, 1)
			var sent dash0api.AwsLogGroupInstrumentationPolicy
			require.NoError(t, json.Unmarshal(puts[0].Body, &sent))
			require.NotNil(t, sent.Metadata.Labels)
			require.NotNil(t, sent.Metadata.Labels.Dash0Comversion)
			assert.Equal(t, tc.wantRevision, *sent.Metadata.Labels.Dash0Comversion, "the file's version is ignored")
			assert.Equal(t, tc.wantOrigin, sent.Metadata.Labels.Dash0Comorigin != nil, "only a create sends the origin")
		})
	}
}

func TestUpdate_SupersededRevisionAsksToRerun(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))
	server.On(http.MethodPut, apiPath, respond(http.StatusBadRequest, fixtureSuperseded))

	_, _, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, policyYAML))

	require.Error(t, err)
	assert.Equal(t, `AWS log-group policy of integration "`+integrationID+`" changed since it was read; re-run the command`, err.Error())
}

func TestUpdate_UnknownIntegrationReportsTheIntegration(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusNotFound, fixtureNotFound))
	server.On(http.MethodPut, apiPath, respond(http.StatusNotFound, fixtureNotFound))

	_, _, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, policyYAML))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `AWS integration "`+integrationID+`" not found`)
}

func TestUpdate_WarnsAboutIgnoredMetadata(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))
	server.On(http.MethodPut, apiPath, respond(http.StatusOK, fixtureActive))
	doc := strings.Replace(policyYAML, "dash0.com/id: "+integrationID, "dash0.com/id: "+integrationID+"\n    team: platform\n  annotations:\n    owner: alice", 1)

	_, stderr, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, doc))

	require.NoError(t, err)
	assert.Contains(t, stderr, `warning: the Dash0 API ignores metadata.annotations["owner"], metadata.labels["team"] on an AWS log-group policy; only spec is stored`)
}

func TestUpdate_ExportedPolicyReappliesWithoutDiff(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))
	exported, err := os.ReadFile(filepath.Join(testutil.FixturesDir(), fixtureActive))
	require.NoError(t, err)

	stdout, stderr, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, string(exported)), "--dry-run")

	require.NoError(t, err)
	assert.Contains(t, stdout, "no changes")
	assert.Empty(t, stderr, "an exported document must not warn")
	assert.Empty(t, requestsFor(server, http.MethodPut))
}

func TestUpdate_DryRunShowsDiffWithoutPut(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))
	changed := strings.Replace(policyYAML, "value: production", "value: staging", 1)

	stdout, _, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, changed), "--dry-run")

	require.NoError(t, err)
	assert.Contains(t, stdout, "-      value: production")
	assert.Contains(t, stdout, "+      value: staging")
	assert.Empty(t, requestsFor(server, http.MethodPut))
}

func TestUpdate_ValidationFailsBeforeAnyAPICall(t *testing.T) {
	cases := map[string]struct {
		doc     string
		wantErr string
	}{
		"missing rules": {
			doc:     strings.Split(policyYAML, "spec:")[0] + "spec:\n  onNoLongerMatching: keep\n",
			wantErr: "spec.rules is required",
		},
		"unknown spec field": {
			doc:     policyYAML + "  ruless: []\n",
			wantErr: "invalid spec",
		},
		"unsupported operator": {
			doc:     strings.Replace(policyYAML, "operator: is_set", "operator: matches", 1),
			wantErr: `spec.rules[1].conditions[0].operator "matches" is not supported`,
		},
		"invalid disposition": {
			doc:     policyYAML + "  onNoLongerMatching: delete\n",
			wantErr: "spec.onNoLongerMatching must be",
		},
		"wrong kind": {
			doc:     strings.Replace(policyYAML, "Dash0AwsLogGroupInstrumentationPolicy", "Dash0AwsMetricScrapeConfig", 1),
			wantErr: "kind must be Dash0AwsLogGroupInstrumentationPolicy",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			server := newServer(t)

			_, _, err := runCmd(t, server.URL, "update", "-f", writeYAML(t, tc.doc))

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
			assert.Empty(t, server.Requests())
		})
	}
}

func TestUpdate_PositionalIDMustMatchFile(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)

	_, _, err := runCmd(t, server.URL, "update", "00000000-0000-4000-8000-000000000000", "-f", writeYAML(t, policyYAML))

	require.Error(t, err)
	assert.Empty(t, server.Requests())
}

func TestDelete_DefaultKeepsForwarding(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))
	server.On(http.MethodDelete, apiPath, respond(http.StatusOK, fixtureDeleted))

	stdout, _, err := runCmd(t, server.URL, "delete", integrationID, "--force")

	require.NoError(t, err)
	assert.Contains(t, stdout, "its log groups keep forwarding")
	deletes := requestsFor(server, http.MethodDelete)
	require.Len(t, deletes, 1)
	assert.Equal(t, "disposition=keep&expectedRevision=3", deletes[0].Query)
}

func TestDelete_RemoveForwardingSendsRemove(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))
	server.On(http.MethodDelete, apiPath, respond(http.StatusOK, fixtureDeleted))

	stdout, _, err := runCmd(t, server.URL, "delete", integrationID, "--force", "--remove-forwarding")

	require.NoError(t, err)
	assert.Contains(t, stdout, "forwarding is being removed")
	deletes := requestsFor(server, http.MethodDelete)
	require.Len(t, deletes, 1)
	assert.Equal(t, "disposition=remove&expectedRevision=3", deletes[0].Query)
}

func TestDelete_AgentModeRemoveForwardingRequiresForce(t *testing.T) {
	testutil.SetupTestEnv(t)
	prev := agentmode.Enabled
	agentmode.Enabled = true
	t.Cleanup(func() { agentmode.Enabled = prev })
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))
	server.On(http.MethodDelete, apiPath, respond(http.StatusOK, fixtureDeleted))

	_, _, err := runCmd(t, server.URL, "delete", integrationID, "--remove-forwarding")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires --force when run in agent mode")
	assert.Empty(t, server.Requests())

	_, _, err = runCmd(t, server.URL, "delete", integrationID)

	require.NoError(t, err, "a delete that keeps forwarding is auto-confirmed like other deletes")
	deletes := requestsFor(server, http.MethodDelete)
	require.Len(t, deletes, 1)
	assert.Equal(t, "disposition=keep&expectedRevision=3", deletes[0].Query)
}

func TestDelete_PromptNamesRemoval(t *testing.T) {
	testutil.SetupTestEnv(t)
	t.Cleanup(confirmation.SetReaderForTest(strings.NewReader("n\n")))
	server := newServer(t)

	stdout, stderr, err := runCmd(t, server.URL, "delete", integrationID, "--remove-forwarding")

	require.NoError(t, err)
	assert.Contains(t, stdout+stderr, "remove forwarding from every log group it matched")
	assert.Contains(t, stdout, "Deletion cancelled")
	assert.Empty(t, server.Requests())
}

func TestDelete_ForceAlreadyGone(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusNotFound, fixtureNotFound))

	stdout, stderr, err := runCmd(t, server.URL, "delete", integrationID, "--force")

	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "was already deleted")
	assert.Empty(t, requestsFor(server, http.MethodDelete))
}

// Deleting again with the stored disposition restarts a cleanup that failed to
// start; the other disposition would change what the first delete consented to.
func TestDelete_AlreadyDeleted(t *testing.T) {
	cases := map[string]struct {
		stored     string
		args       []string
		wantDelete string
	}{
		"keep again restarts the cleanup":         {stored: fixtureDeleted, wantDelete: "disposition=keep&expectedRevision=4"},
		"remove again restarts the cleanup":       {stored: fixtureDeletedRm, args: []string{"--remove-forwarding"}, wantDelete: "disposition=remove&expectedRevision=4"},
		"keep does not cancel a pending remove":   {stored: fixtureDeletedRm},
		"remove does not change a completed keep": {stored: fixtureDeleted, args: []string{"--remove-forwarding"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			server := newServer(t)
			server.On(http.MethodGet, apiPath, respond(http.StatusOK, tc.stored))
			server.On(http.MethodDelete, apiPath, respond(http.StatusOK, tc.stored))

			stdout, stderr, err := runCmd(t, server.URL, append([]string{"delete", integrationID, "--force"}, tc.args...)...)

			require.NoError(t, err)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, `AWS log-group policy "`+integrationID+`" was already deleted`)
			deletes := requestsFor(server, http.MethodDelete)
			if tc.wantDelete == "" {
				assert.Empty(t, deletes)
				return
			}
			require.Len(t, deletes, 1)
			assert.Equal(t, tc.wantDelete, deletes[0].Query)
		})
	}
}

// The API saved the delete but its cleanup did not start, so the client's
// retry found the revision advanced; the CLI repeats the delete at the new one.
func TestDelete_RepeatsADeleteWhoseRetryWasSuperseded(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	gets, deletes := 0, 0
	server.OnDefault(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fixture := fixtureActive
		switch r.Method {
		case http.MethodGet:
			if gets++; gets > 1 {
				fixture = fixtureDeleted
			}
		case http.MethodDelete:
			if deletes++; deletes == 1 {
				fixture = fixtureSuperseded
				w.WriteHeader(http.StatusBadRequest)
			} else {
				fixture = fixtureDeleted
			}
		}
		body, err := os.ReadFile(filepath.Join(testutil.FixturesDir(), fixture))
		require.NoError(t, err)
		_, _ = w.Write(body)
	})

	stdout, _, err := runCmd(t, server.URL, "delete", integrationID, "--force")

	require.NoError(t, err)
	assert.Contains(t, stdout, "deleted; its log groups keep forwarding")
	recorded := requestsFor(server, http.MethodDelete)
	require.Len(t, recorded, 2)
	assert.Equal(t, "disposition=keep&expectedRevision=3", recorded[0].Query)
	assert.Equal(t, "disposition=keep&expectedRevision=4", recorded[1].Query)
}

func TestDelete_SupersededRevisionAsksToRerun(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newServer(t)
	server.On(http.MethodGet, apiPath, respond(http.StatusOK, fixtureActive))
	server.On(http.MethodDelete, apiPath, respond(http.StatusBadRequest, fixtureSuperseded))

	_, _, err := runCmd(t, server.URL, "delete", integrationID, "--force")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "changed since it was read; re-run the command")
}
