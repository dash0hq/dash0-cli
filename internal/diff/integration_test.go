//go:build integration

package diff

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	dash0yaml "github.com/dash0hq/dash0-api-client-go/yaml"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/dash0hq/dash0-cli/internal/apply"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/client"
	gitutil "github.com/dash0hq/dash0-cli/internal/git"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testAuthToken = "auth_test_token"

var viewIDPattern = regexp.MustCompile(`^/api/views/[^/]+$`)

// datasetIDPattern matches a dataset read by its slug and, after a 404, by its
// inferred origin.
var datasetIDPattern = regexp.MustCompile(`^/api/datasets/[^/]+$`)

func withAgentMode(t *testing.T, enabled bool) {
	t.Helper()
	prev := agentmode.Enabled
	agentmode.Enabled = enabled
	t.Cleanup(func() { agentmode.Enabled = prev })
}

func writeViewFixture(t *testing.T, dir, file, id, name string) string {
	t.Helper()
	path := filepath.Join(dir, file)
	require.NoError(t, os.WriteFile(path, []byte(fmt.Sprintf(`kind: View
metadata:
  name: %[2]s
  labels:
    dash0.com/id: %[1]s
spec:
  type: logs
  display:
    name: %[2]s
`, id, name)), 0644))
	return path
}

func storedView(id, name string) *dash0api.ViewDefinition {
	view := &dash0api.ViewDefinition{}
	view.Kind = dash0api.ViewDefinitionKind("View")
	view.Metadata.Name = name
	view.Metadata.Labels = &dash0api.ViewLabels{Dash0Comid: &id}
	view.Spec.Type = dash0api.ViewType("logs")
	view.Spec.Display = dash0api.ViewDisplay{Name: name}
	return view
}

func TestDiff_Create(t *testing.T) {
	testutil.SetupTestEnv(t)
	tmpDir := t.TempDir()
	yamlFile := writeViewFixture(t, tmpDir, "view.yaml", "view-id", "my-view")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr, "a pending create must surface as a non-nil error so main() exits 1")
	var pending *PendingDifferencesError
	require.ErrorAs(t, cmdErr, &pending)
	assert.Equal(t, 1, pending.Count)
	assert.Contains(t, output, "Create")
	assert.Contains(t, output, "my-view")
}

func TestDiff_UpdateWithNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)
	tmpDir := t.TempDir()
	yamlFile := writeViewFixture(t, tmpDir, "view.yaml", "view-id", "my-view")

	existing := storedView("view-id", "my-view")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       existing,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr, "an update with no real change must exit clean (0)")
	assert.Contains(t, output, "No differences")
}

func TestDiff_UpdateWithChanges(t *testing.T) {
	testutil.SetupTestEnv(t)
	tmpDir := t.TempDir()
	yamlFile := writeViewFixture(t, tmpDir, "view.yaml", "view-id", "my-view")

	existing := storedView("view-id", "old-name")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       existing,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	var pending *PendingDifferencesError
	require.ErrorAs(t, cmdErr, &pending)
	assert.Equal(t, 1, pending.Count)
	assert.Contains(t, output, "old-name")
	assert.Contains(t, output, "my-view")
}

func TestDiff_FetchFailure_Aborts(t *testing.T) {
	testutil.SetupTestEnv(t)
	tmpDir := t.TempDir()
	yamlFile := writeViewFixture(t, tmpDir, "view.yaml", "view-id", "my-view")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusInternalServerError,
		Body:       map[string]any{"error": map[string]any{"code": 500, "message": "boom"}},
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	var pending *PendingDifferencesError
	assert.False(t, errors.As(cmdErr, &pending), "a genuine fetch failure must not be reported as PendingDifferencesError")
	assert.Empty(t, output, "the all-or-nothing fetch gate must print nothing when a fetch fails")
}

func TestDiff_JSONOutput_Create(t *testing.T) {
	testutil.SetupTestEnv(t)
	withAgentMode(t, true)
	tmpDir := t.TempDir()
	yamlFile := writeViewFixture(t, tmpDir, "view.yaml", "view-id", "my-view")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	assert.Contains(t, output, `"op": "create"`)
	assert.Contains(t, output, `"path": "`+yamlFile+`"`)
}

// TestDiff_Since_DeletionPreview exercises --since's deletion preview using
// the checked-in whole-file-deletion git scenario (a dashboard file removed
// entirely between "before" and HEAD, alongside a surviving view file). It
// pins that diff --since reports both the surviving document's fetch-based
// classification (view-b has no matching server-side asset yet, so it's a
// create) and the deletion candidate side by side, without ever calling a
// delete endpoint.
func TestDiff_Since_DeletionPreview(t *testing.T) {
	testutil.SetupTestEnv(t)
	repoDir, ref := testutil.BuildGitScenario(t, "whole-file-deletion")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/dash-a", testutil.MockResponse{
		StatusCode: http.StatusOK, BodyFile: testutil.FixtureDashboardsGetSuccess,
	})
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", repoDir, "--since", ref, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	var pending *PendingDifferencesError
	require.ErrorAs(t, cmdErr, &pending)
	assert.Equal(t, 2, pending.Count, "one create (view-b) plus one delete (dashboard-a)")
	assert.Contains(t, output, "Delete")
	assert.Contains(t, output, "Dashboard A")
	assert.Contains(t, output, "Create")

	// Never a delete API call -- diff must only preview.
	for _, req := range server.Requests() {
		assert.NotEqual(t, http.MethodDelete, req.Method, "diff must never call a delete endpoint")
	}
}

// TestDiff_SoftDeletedAssetIsCreate pins that a soft-deleted live asset is
// reported as a create, because apply restores it. The diff normalization
// strips the deleted-at marker, so comparing against it would report "No
// differences" for an asset apply is about to bring back.
func TestDiff_SoftDeletedAssetIsCreate(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := writeViewFixture(t, t.TempDir(), "view.yaml", "view-id", "my-view")

	deletedAt := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	existing := storedView("view-id", "my-view")
	existing.Metadata.Annotations = &dash0api.ViewAnnotations{Dash0ComdeletedAt: &deletedAt}

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       existing,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	var pending *PendingDifferencesError
	require.ErrorAs(t, cmdErr, &pending)
	assert.Equal(t, 1, pending.Count)
	assert.Contains(t, output, `Create View "my-view"`)
}

// TestDiff_SLOFetchedByOrigin pins that an SLO is looked up by its origin
// (which wins over id, as in apply), so an unchanged SLO reports no
// differences instead of a create.
func TestDiff_SLOFetchedByOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "slo.yaml")
	doc := `apiVersion: dash0.com/v1alpha1
kind: SLO
metadata:
  name: checkout-availability
  labels:
    dash0.com/origin: checkout-slo
    dash0.com/id: some-other-id
spec:
  display:
    name: Checkout availability
`
	require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))

	var existing dash0api.SloDefinition
	require.NoError(t, dash0yaml.Unmarshal([]byte(doc), &existing))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/slos/checkout-slo", testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       &existing,
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "No differences")
}

func TestDiff_SLOBuiltInCheckRuleAnnotationsAfterApply(t *testing.T) {
	const sloTemplate = `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability
  labels:
    dash0.com/origin: checkout-slo
  annotations:
    dash0.com/display-name: Checkout availability
    dash0.com/enable-default-check-rules: "false"%s
spec:
  service: checkout
  budgetingMethod: Occurrences
  objectives:
    - target: 0.99
`
	tests := []struct {
		name           string
		readOnlyInFile string
	}{
		{name: "hand-written file"},
		{
			name: "exported file",
			readOnlyInFile: `
    dash0.com/built-in-alert-enabled: "true"
    dash0.com/window-start: "2026-11-01T09:00:00Z"`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			const sloPath = "/api/slos/checkout-slo"
			yamlFile := filepath.Join(t.TempDir(), "slo.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(fmt.Sprintf(sloTemplate, tc.readOnlyInFile)), 0644))

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			serveStoredSLO(t, server, sloPath)

			applyCmd := apply.NewApplyCmd()
			applyCmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken})
			var applyErr error
			applyOutput := testutil.CaptureStdout(t, func() { applyErr = applyCmd.Execute() })
			require.NoError(t, applyErr, applyOutput)

			puts := server.RequestBodies(t, http.MethodPut, sloPath)
			require.Len(t, puts, 1)
			sentAnnotations, ok := puts[0]["metadata"].(map[string]any)["annotations"].(map[string]any)
			require.True(t, ok, "the PUT body must carry metadata.annotations")
			assert.Equal(t, "false", sentAnnotations["dash0.com/enable-default-check-rules"])
			assert.NotContains(t, sentAnnotations, "dash0.com/built-in-alert-enabled")
			assert.NotContains(t, sentAnnotations, "dash0.com/window-start")

			output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

			require.NoError(t, err, output)
			assert.Contains(t, output, "No differences")
			assert.NotContains(t, output, "dash0.com/built-in-alert-enabled")
			assert.NotContains(t, output, "dash0.com/window-start")
		})
	}
}

func serveStoredSLO(t *testing.T, server *testutil.MockServer, path string) {
	t.Helper()
	var mu sync.Mutex
	var stored map[string]any
	server.OnDefault(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPut:
			var slo map[string]any
			if err := json.NewDecoder(r.Body).Decode(&slo); err != nil {
				t.Errorf("decode PUT body: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			metadata, ok := slo["metadata"].(map[string]any)
			if !ok {
				t.Errorf("PUT body has no metadata: %v", slo)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			labels, _ := metadata["labels"].(map[string]any)
			if labels == nil {
				labels = map[string]any{}
			}
			labels["dash0.com/id"] = "slo_01kyn68gwrf22afc4vc9xjdtg5"
			labels["dash0.com/version"] = "1"
			labels["dash0.com/dataset"] = "default"
			metadata["labels"] = labels
			annotations, _ := metadata["annotations"].(map[string]any)
			if annotations == nil {
				annotations = map[string]any{}
			}
			annotations["dash0.com/built-in-alert-enabled"] = "false"
			annotations["dash0.com/window-start"] = "2026-12-01T09:00:00Z"
			annotations["dash0.com/created-at"] = "2026-12-01T09:00:00Z"
			annotations["dash0.com/updated-at"] = "2026-12-01T09:00:00Z"
			metadata["annotations"] = annotations
			stored = slo
		case http.MethodGet:
			if stored == nil {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": 404, "message": "not found"}})
				return
			}
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = json.NewEncoder(w).Encode(stored)
	})
}

func runDiffCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs(append(args, "--auth-token", testAuthToken, "--experimental"))
	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	return output, cmdErr
}

// With --since, a target that holds no YAML file anymore is an all-deletions
// run, as in apply --since, not an input error.
func TestDiff_Since_EmptyTargetListsEveryDeletion(t *testing.T) {
	testutil.SetupTestEnv(t)
	repoDir, ref := testutil.BuildGitScenario(t, "whole-directory-deletion")
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/dash-a", testutil.MockResponse{
		StatusCode: http.StatusOK, BodyFile: testutil.FixtureDashboardsGetSuccess,
	})
	server.On(http.MethodGet, "/api/views/view-b", testutil.MockResponse{
		StatusCode: http.StatusOK, Body: storedView("view-b", "View B"),
	})

	output, err := runDiffCmd(t, "-f", repoDir, "--since", ref, "--api-url", server.URL)

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending)
	assert.Equal(t, 2, pending.Count)
	assert.Contains(t, output, `Delete Dashboard "Dashboard A" (dash-a)`)
	assert.Contains(t, output, `Delete View "View B" (view-b)`)
}

func TestDiff_Since_SkipsSoftDeletedRoutedKinds(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	var plan gitutil.SincePlan
	for _, tt := range []struct {
		kind    string
		path    string
		fixture string
	}{
		{"dashboard", "/api/dashboards", testutil.FixtureDashboardsGetDeleted},
		{"persesdashboard", "/api/dashboards", testutil.FixtureDashboardsGetDeleted},
		{"checkrule", "/api/alerting/check-rules", testutil.FixtureCheckRulesGetDeleted},
		{"syntheticcheck", "/api/synthetic-checks", testutil.FixtureSyntheticChecksGetDeleted},
		{"view", "/api/views", testutil.FixtureViewsGetDeleted},
		{"recordingrule", "/api/recording-rules", testutil.FixtureRecordingRulesGetDeleted},
		{"slo", "/api/slos", "slos/get_deleted.json"},
		{"generativeaievaluation", "/api/generative-ai-evaluations", testutil.FixtureEvalsGetDeleted},
		{"timeseriesaggregation", "/api/time-series-aggregations", "timeseriesaggregations/get_deleted.json"},
		{"signaltometrics", "/api/signal-to-metrics", "signaltometricsrules/get_deleted.json"},
		{"skill", "/api/agent0/custom-skills", testutil.FixtureAgent0SkillsGetDeleted},
	} {
		server.On(http.MethodGet, tt.path+"/"+tt.kind, testutil.MockResponse{
			StatusCode: http.StatusOK, BodyFile: tt.fixture,
		})
		plan.Plan.ByIdentifier = append(plan.Plan.ByIdentifier, gitutil.Deletion{Kind: tt.kind, Identifier: tt.kind})
	}
	apiClient, err := client.NewClientFromContext(t.Context(), server.URL, testAuthToken)
	require.NoError(t, err)
	stderr := testutil.CaptureStderr(t, func() {
		err = dropAlreadyDeletedAssets(t.Context(), apiClient, &plan, nil)
	})
	require.NoError(t, err)
	assert.Empty(t, plan.Plan.ByIdentifier)
	assert.Equal(t, len(server.Requests()), strings.Count(stderr, "was already deleted"))
}

func TestDiff_Since_ReadsOriginAfterMissingID(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/views/view-id", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	})
	server.On(http.MethodGet, "/api/views/view-origin", testutil.MockResponse{
		StatusCode: http.StatusOK, Body: storedView("view-id", "my-view"),
	})
	deletion := gitutil.Deletion{Kind: "view", Identifier: "view-id", Alias: "view-origin"}
	plan := &gitutil.SincePlan{Plan: gitutil.DeletionPlan{ByIdentifier: []gitutil.Deletion{deletion}}}
	apiClient, err := client.NewClientFromContext(t.Context(), server.URL, testAuthToken)
	require.NoError(t, err)
	require.NoError(t, dropAlreadyDeletedAssets(t.Context(), apiClient, plan, nil))
	assert.Equal(t, []gitutil.Deletion{deletion}, plan.Plan.ByIdentifier)
	assert.Equal(t, 1, countRequests(server, http.MethodGet, "/api/views/view-origin"))
}

// With --since, a target directory removed together with its files is an
// all-deletions run too.
func TestDiff_Since_RemovedTargetChecksWhetherDeletionIsPending(t *testing.T) {
	testutil.SetupTestEnv(t)
	repoDir := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repoDir}, args...)...).CombinedOutput()
		require.NoErrorf(t, err, "git %v: %s", args, out)
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "test")
	target := filepath.Join(repoDir, "views")
	require.NoError(t, os.MkdirAll(target, 0o755))
	writeViewFixture(t, target, "view.yaml", "view-id", "my-view")
	git("add", "-A")
	git("commit", "-q", "-m", "add view")
	ref := git("rev-parse", "HEAD")
	require.NoError(t, os.RemoveAll(target))
	git("add", "-A")
	git("commit", "-q", "-m", "remove views directory")
	missing := testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	}
	for _, tt := range []struct {
		name     string
		response testutil.MockResponse
		pending  bool
	}{
		{"active", testutil.MockResponse{StatusCode: http.StatusOK, Body: storedView("view-id", "my-view")}, true},
		{"soft-deleted", testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "views/get_deleted.json"}, false},
		{"absent", missing, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, "/api/views/view-id", tt.response)
			server.OnPattern(http.MethodGet, viewIDPattern, missing)
			var output string
			var err error
			stderr := testutil.CaptureStderr(t, func() {
				output, err = runDiffCmd(t, "-f", target, "--since", ref, "--api-url", server.URL)
			})
			if tt.pending {
				var pending *PendingDifferencesError
				require.ErrorAs(t, err, &pending)
				assert.Equal(t, 1, pending.Count)
				assert.Contains(t, output, `Delete View "my-view" (view-id)`)
			} else {
				require.NoError(t, err, output)
				assert.Contains(t, output, "No differences")
				assert.Contains(t, stderr, "was already deleted")
			}
			for _, req := range server.Requests() {
				assert.Equal(t, http.MethodGet, req.Method)
			}
		})
	}
}

// The server stores member ids and the file lists emails, so diff resolves the
// stored ids before it compares, with one members lookup per team. A failed
// members lookup means diff cannot compare the team's members, so it aborts
// like any other failed read instead of reporting a guessed update.
func TestDiff_TeamMembers(t *testing.T) {
	tests := []struct {
		name    string
		members testutil.MockResponse
		check   func(t *testing.T, server *testutil.MockServer, output string, err error)
	}{
		{
			name:    "emails match stored ids",
			members: testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureMembersListSuccess, Validator: testutil.RequireHeaders},
			check: func(t *testing.T, server *testutil.MockServer, output string, err error) {
				require.NoError(t, err, output)
				assert.Contains(t, output, "No differences")
				assert.Equal(t, 1, countRequests(server, http.MethodGet, "/api/members"), "one members lookup must cover the stored and the local team")
			},
		},
		{
			name: "lookup failure aborts",
			members: testutil.MockResponse{
				StatusCode: http.StatusInternalServerError,
				Body:       map[string]any{"error": map[string]any{"code": 500, "message": "boom"}},
				Validator:  testutil.RequireHeaders,
			},
			check: func(t *testing.T, _ *testutil.MockServer, output string, err error) {
				require.Error(t, err)
				var pending *PendingDifferencesError
				assert.False(t, errors.As(err, &pending), "a failed members lookup must exit 2, not 1")
				assert.Contains(t, err.Error(), "boom", "the error must come from the members lookup")
				assert.Empty(t, output, "no plan may be printed when a read fails")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			yamlFile := filepath.Join(t.TempDir(), "team.yaml")
			doc := `apiVersion: dash0.com/v1alpha1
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
`
			require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))
			var stored dash0api.TeamDefinitionV1Alpha1
			require.NoError(t, dash0yaml.Unmarshal([]byte(doc), &stored))
			stored.Spec.Members = []string{"user-1"}

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, "/api/teams/backend-team", testutil.MockResponse{StatusCode: http.StatusOK, Body: map[string]any{"team": &stored}, Validator: testutil.RequireHeaders})
			server.On(http.MethodGet, "/api/members", tt.members)

			output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

			tt.check(t, server, output, err)
		})
	}
}

func countRequests(server *testutil.MockServer, method, path string) int {
	count := 0
	for _, req := range server.Requests() {
		if req.Method == method && req.Path == path {
			count++
		}
	}
	return count
}

// A file whose assets are all unchanged has nothing pending, so it is left out
// of the agent-mode JSON.
func TestDiff_JSONOutput_LeavesOutUnchangedFile(t *testing.T) {
	testutil.SetupTestEnv(t)
	withAgentMode(t, true)
	dir := t.TempDir()
	writeViewFixture(t, dir, "changed.yaml", "view-changed", "new-name")
	writeViewFixture(t, dir, "unchanged.yaml", "view-unchanged", "same-name")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/views/view-changed", testutil.MockResponse{StatusCode: http.StatusOK, Body: storedView("view-changed", "old-name"), Validator: testutil.RequireHeaders})
	server.On(http.MethodGet, "/api/views/view-unchanged", testutil.MockResponse{StatusCode: http.StatusOK, Body: storedView("view-unchanged", "same-name"), Validator: testutil.RequireHeaders})

	output, err := runDiffCmd(t, "-f", dir, "--api-url", server.URL)

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	var files []struct {
		Path    string            `json:"path"`
		Changes []json.RawMessage `json:"changes"`
	}
	require.NoError(t, json.Unmarshal([]byte(output), &files), output)
	require.Len(t, files, 1, output)
	assert.Equal(t, "changed.yaml", files[0].Path)
	assert.Len(t, files[0].Changes, 1)
}

// A dataset update keeps every spec field the file leaves out, so a partial
// file that matches the stored values is not a change.
func TestDiff_PartialDatasetKeepsStoredFields(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "dataset.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`apiVersion: dash0.com/v1alpha1
kind: Dash0Dataset
metadata:
  name: Staging
  labels:
    dash0.com/id: staging
spec:
  retention:
    logs: 60d
`), 0644))
	var stored dash0api.DatasetDefinition
	require.NoError(t, dash0yaml.Unmarshal([]byte(`apiVersion: dash0.com/v1alpha1
kind: Dash0Dataset
metadata:
  name: Staging
  labels:
    dash0.com/id: staging
spec:
  retention:
    traces: 30d
    logs: 60d
  processing:
    spanEventsToLogs: false
`), &stored))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/datasets/staging", testutil.MockResponse{StatusCode: http.StatusOK, Body: &stored, Validator: testutil.RequireHeaders})

	output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

	require.NoError(t, err, output)
	assert.Contains(t, output, "No differences")
}

func TestDiff_ViewFoundByLocalIDWithServerAssignedID(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "view.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`apiVersion: dash0.com/v1alpha1
kind: View
metadata:
  name: Error Logs
  labels:
    dash0.com/id: error-logs
spec:
  display:
    name: Error Logs
  type: logs
`), 0644))
	var stored dash0api.ViewDefinition
	require.NoError(t, dash0yaml.Unmarshal([]byte(`kind: View
metadata:
  name: Error Logs
  labels:
    dash0.com/id: 5a939b78-98c2-424e-94c0-98a5f9814c21
    dash0.com/source: api
spec:
  display:
    name: Error Logs
  type: logs
`), &stored))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/views/error-logs", testutil.MockResponse{StatusCode: http.StatusOK, Body: &stored, Validator: testutil.RequireHeaders})

	output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

	require.NoError(t, err, output)
	assert.Contains(t, output, "No differences")
}

const skillDoc = `kind: Dash0Skill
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

func TestDiff_Skill(t *testing.T) {
	const skillOriginPath = "/api/agent0/custom-skills/dash0-cli_incident-triage"
	cases := map[string]struct {
		stored     testutil.MockResponse
		wantOutput string
		wantErr    bool
	}{
		"stored skill matches": {
			stored:     testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsGetSuccess, Validator: testutil.RequireHeaders},
			wantOutput: "No differences",
		},
		"deleted skill is a create, because apply restores it": {
			stored:     testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: testutil.FixtureAgent0SkillsGetDeleted, Validator: testutil.RequireHeaders},
			wantOutput: `Create Agent0 skill "incident-triage" (dash0-cli_incident-triage)`,
			wantErr:    true,
		},
		"new origin is a create": {
			stored:     testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: testutil.FixtureAgent0SkillsNotFound, Validator: testutil.RequireHeaders},
			wantOutput: `Create Agent0 skill "incident-triage" (dash0-cli_incident-triage)`,
			wantErr:    true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			yamlFile := filepath.Join(t.TempDir(), "skill.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(skillDoc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, skillOriginPath, c.stored)

			output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

			assert.Equal(t, c.wantErr, err != nil, "differences pending is reported as an error so the exit code is 1")
			assert.Contains(t, output, c.wantOutput)
			for _, request := range server.Requests() {
				assert.Equal(t, http.MethodGet, request.Method, "diff must never write")
			}
		})
	}
}

func TestDiff_SyntheticCheckFoundByLocalIDWithServerAssignedID(t *testing.T) {
	testutil.SetupTestEnv(t)
	local := `apiVersion: dash0.com/v1alpha1
kind: Dash0SyntheticCheck
metadata:
  name: checkout-health
  labels:
    dash0.com/id: checkout-health
  annotations:
    dash0.com/folder-path: /checkout
spec:
  enabled: false
`
	yamlFile := filepath.Join(t.TempDir(), "check.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(local), 0644))
	var stored dash0api.SyntheticCheckDefinition
	require.NoError(t, dash0yaml.Unmarshal([]byte(strings.Replace(local, "dash0.com/id: checkout-health", "dash0.com/id: 64617368-3073-796e-7468-50cf467aaec7", 1)), &stored))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/synthetic-checks/checkout-health", testutil.MockResponse{StatusCode: http.StatusOK, Body: &stored, Validator: testutil.RequireHeaders})

	output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

	require.NoError(t, err, output)
	assert.Contains(t, output, "No differences")
}

func TestDiff_AwsMetricScrapeConfig(t *testing.T) {
	const integrationID = "27755ed0-0009-422d-8c11-19c6dd72df98"
	exported, err := os.ReadFile(filepath.Join(testutil.FixturesDir(), "awsmetricscrapeconfigs", "get_configured.json"))
	require.NoError(t, err)
	cases := map[string]struct {
		storedFixture string
		wantOutput    string
		wantErr       bool
	}{
		"exported config is unchanged":           {storedFixture: "awsmetricscrapeconfigs/get_configured.json", wantOutput: "No differences"},
		"integration without config is a create": {storedFixture: "awsmetricscrapeconfigs/get_unconfigured.json", wantOutput: "Create AWS metric scrape config", wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			// diff only discovers .yaml files; JSON is valid YAML.
			yamlFile := filepath.Join(t.TempDir(), "scrape.yaml")
			require.NoError(t, os.WriteFile(yamlFile, exported, 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, "/api/aws-metric-scrape-configs/"+integrationID, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: c.storedFixture, Validator: testutil.RequireHeaders})

			output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

			assert.Equal(t, c.wantErr, err != nil, output)
			assert.Contains(t, output, c.wantOutput)
			for _, request := range server.Requests() {
				assert.Equal(t, http.MethodGet, request.Method, "diff must never write")
			}
		})
	}
}

// writeNewDatasetWithView writes a dataset document for slug "staging" and a
// view document next to it, the shape of a run that creates a dataset and
// fills it.
func writeNewDatasetWithView(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "dataset.yaml"), []byte(`apiVersion: dash0.com/v1alpha1
kind: Dash0Dataset
metadata:
  name: Staging
  labels:
    dash0.com/id: staging
spec:
  retention:
    logs: 60d
`), 0644))
	writeViewFixture(t, dir, "view.yaml", "view-id", "my-view")
	return dir
}

var forbiddenResponse = testutil.MockResponse{
	StatusCode: http.StatusForbidden,
	Body:       map[string]any{"error": map[string]any{"code": 403, "message": "Forbidden: The given principal does not have the required permissions."}},
	Validator:  testutil.RequireHeaders,
}

// The API answers 403 for a read in a dataset that does not exist yet. apply
// creates the dataset first, so the view in it is a create, not an error.
func TestDiff_ViewInDatasetCreatedInSameRunIsCreate(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := writeNewDatasetWithView(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodGet, viewIDPattern, forbiddenResponse)

	output, err := runDiffCmd(t, "-f", dir, "--dataset", "staging", "--api-url", server.URL)

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	assert.Equal(t, 2, pending.Count)
	// The dataset is named by its slug, as apply --dry-run names it.
	assert.Contains(t, output, `Create Dataset "Staging" (staging)`)
	// apply creates the dataset first, so the id is not found and the view is
	// created by its inferred origin.
	assert.Contains(t, output, `Create View "my-view" (`+asset.InferOrigin("view", "my-view", "staging")+`)`)
}

// A token without access to an existing dataset also gets a 404 for the
// dataset and a 403 for the view, so the dropped 403 must be visible.
func TestDiff_DroppedForbiddenReadWarnsOnStderr(t *testing.T) {
	testutil.SetupTestEnv(t)
	withAgentMode(t, true)
	dir := writeNewDatasetWithView(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodGet, viewIDPattern, forbiddenResponse)

	var output string
	var err error
	stderr := testutil.CaptureStderr(t, func() {
		output, err = runDiffCmd(t, "-f", dir, "--dataset", "staging", "--api-url", server.URL)
	})

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	assert.Equal(t, 2, pending.Count)
	assert.True(t, json.Valid([]byte(output)), "stdout must stay valid JSON in agent mode: %s", output)
	assert.Contains(t, stderr,
		`warning: View "my-view" (`+asset.InferOrigin("view", "my-view", "staging")+`): read denied in dataset "staging", assumed new because this run creates "staging"; a token without access to "staging" gives the same result`+"\n")
}

// A 403 is only read as "nothing stored" for the dataset this run creates.
// Anywhere else it is a real permission error and aborts the preview.
func TestDiff_ForbiddenReadOutsideNewDatasetAborts(t *testing.T) {
	var stored dash0api.DatasetDefinition
	require.NoError(t, dash0yaml.Unmarshal([]byte(`apiVersion: dash0.com/v1alpha1
kind: Dash0Dataset
metadata:
  name: Staging
  labels:
    dash0.com/id: staging
spec:
  retention:
    logs: 60d
`), &stored))
	notFound := testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
		Validator:  testutil.RequireHeaders,
	}

	for _, tc := range []struct {
		name           string
		datasetRead    testutil.MockResponse
		datasetFlagArg string
	}{
		{name: "dataset already exists", datasetRead: testutil.MockResponse{StatusCode: http.StatusOK, Body: &stored, Validator: testutil.RequireHeaders}, datasetFlagArg: "staging"},
		{name: "view read from another dataset", datasetRead: notFound, datasetFlagArg: "production"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir := writeNewDatasetWithView(t)
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, "/api/datasets/staging", tc.datasetRead)
			server.OnPattern(http.MethodGet, viewIDPattern, forbiddenResponse)

			output, err := runDiffCmd(t, "-f", dir, "--dataset", tc.datasetFlagArg, "--api-url", server.URL)

			require.Error(t, err)
			var pending *PendingDifferencesError
			assert.False(t, errors.As(err, &pending), "a real 403 must abort, not report pending differences")
			assert.Contains(t, err.Error(), "403")
			assert.Empty(t, output)
		})
	}
}

// A failed read aborts the preview, so diff stops starting new reads once one
// has failed instead of reading every document.
func TestDiff_FetchFailure_StopsStartingReads(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := t.TempDir()
	const documents = 3 * maxConcurrentReads
	for i := range documents {
		path := filepath.Join(dir, fmt.Sprintf("view-%02d.yaml", i))
		require.NoError(t, os.WriteFile(path, []byte(fmt.Sprintf("kind: View\nmetadata:\n  name: view-%02d\n  labels:\n    dash0.com/id: view-%02d\nspec:\n  type: logs\n", i, i)), 0644))
	}
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{StatusCode: http.StatusUnauthorized, BodyFile: testutil.FixtureDashboardsUnauthorized, Validator: testutil.RequireHeaders})

	output, err := runDiffCmd(t, "-f", dir, "--api-url", server.URL)

	require.Error(t, err)
	var pending *PendingDifferencesError
	assert.False(t, errors.As(err, &pending))
	assert.Empty(t, output)
	reads := 0
	for _, request := range server.Requests() {
		if request.Method == http.MethodGet && viewIDPattern.MatchString(request.Path) {
			reads++
		}
	}
	assert.LessOrEqual(t, reads, maxConcurrentReads, "only the reads already running when the first one failed may reach the API")
}

// TestDiff_TeamOriginUnresolvableFallsBackToID pins that a team carrying both
// dash0.com/origin and dash0.com/id is found when the origin cannot be
// resolved but the id can.
//
// SSO/SCIM-provisioned teams carry an origin like
// "saml://samlc_<x>/scim_grp_<y>". `dash0 -X teams get -o yaml` exports both
// labels, but PlanTeam reads only by the origin whenever one is present, and
// the teams endpoint answers that origin with 404 -- verified against a live
// org, both percent-escaped and raw, while the same team's id resolves fine.
// The export of a team that plainly exists is therefore reported as a create.
//
// The origin stays the write key, as documented -- this only widens the read,
// mirroring the id fallback PlanTeam already applies when origin is absent.
func TestDiff_TeamOriginUnresolvableFallsBackToID(t *testing.T) {
	testutil.SetupTestEnv(t)

	const (
		origin = "saml://samlc_3HaZJapoevVMBqEQlS26ECW7SIs/scim_grp_3HrbZLyAWOCqso7zjnuJKfeBa92"
		teamID = "team_01m6dypvgbex58dp137ngtrhhp"
	)

	yamlFile := filepath.Join(t.TempDir(), "team.yaml")
	doc := fmt.Sprintf(`apiVersion: dash0.com/v1alpha1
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
`, teamID, origin)
	require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))

	var stored dash0api.TeamDefinitionV1Alpha1
	require.NoError(t, dash0yaml.Unmarshal([]byte(doc), &stored))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// The identity provider's origin is not an addressable key for this endpoint.
	server.On(http.MethodGet, "/api/teams/"+origin, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	})
	server.On(http.MethodGet, "/api/teams/"+teamID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{"team": &stored},
		Validator:  testutil.RequireHeaders,
	})

	output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

	require.NoError(t, err, output)
	assert.Contains(t, output, "No differences", "an existing team must not be reported as a create just because its origin is unresolvable")
	assert.Equal(t, 1, countRequests(server, http.MethodGet, "/api/teams/"+teamID), "the id must be tried once the origin read 404s")
}

// TestDiff_TeamOriginWithSlashIsPercentEscapedIntoThePath pins the escaping
// of an origin that contains characters significant in a URL path.
//
// This passes today and is a regression pin, not a defect: the generated
// client escapes path parameters, so "saml://a/b" is sent as
// "saml:%2F%2Fa%2Fb" rather than becoming extra path segments. It is recorded
// next to the fallback test above so the two are not conflated -- escaping is
// correct and still does not make an identity-provider origin resolvable,
// which is why the fallback is needed.
func TestDiff_TeamOriginWithSlashIsPercentEscapedIntoThePath(t *testing.T) {
	testutil.SetupTestEnv(t)

	const origin = "saml://samlc_abc/scim_grp_def"

	yamlFile := filepath.Join(t.TempDir(), "team.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(fmt.Sprintf(`apiVersion: dash0.com/v1alpha1
kind: Dash0Team
metadata:
  name: Dash0PushGroup
  labels:
    dash0.com/origin: %s
spec:
  display:
    name: Dash0PushGroup
  members: []
`, origin)), 0644))

	var escapedPath string
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/teams/"+origin, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
		Validator: func(r *http.Request) error {
			escapedPath = r.URL.EscapedPath()
			return nil
		},
	})

	_, _ = runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

	assert.Equal(t, "/api/teams/"+url.PathEscape(origin), escapedPath,
		"an origin with path-significant characters must be percent-escaped, not concatenated raw")
}

// TestDiff_JSONKindMatchesApplyDryRun pins that `diff --agent-mode` and
// `apply --dry-run --agent-mode` report the same "kind" for the same document.
//
// The agent-mode JSON of the two commands is documented as the same shape,
// with "op" the only intended difference (diff distinguishes create from
// update). They disagree on "kind" for any document whose `kind:` is not the
// CLI's own display name for the asset: apply emits the document's declared
// kind (asset.Document.Kind), while diff emits a display kind hardcoded per
// kind's plan entry in asset.PlanDocument -- so a PersesDashboard reads as "PersesDashboard"
// from apply and "Dashboard" from diff. Consumers such as the sync-assets
// GitHub Action key off this field.
//
// PrometheusRule is deliberately not covered here: apply reports one row for
// the CRD while diff reports one row per alert, which is a documented
// difference in granularity, not a disagreement about one row's kind.
func TestDiff_JSONKindMatchesApplyDryRun(t *testing.T) {
	testutil.SetupTestEnv(t)
	withAgentMode(t, true)

	dir := t.TempDir()
	yamlFile := filepath.Join(dir, "perses.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`apiVersion: perses.dev/v1alpha1
kind: PersesDashboard
metadata:
  name: my-perses-dashboard
spec:
  display:
    name: My Perses Dashboard
  duration: 5m
  panels: {}
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())

	diffOutput, _ := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

	applyCmd := apply.NewApplyCmd()
	applyCmd.SetArgs([]string{"-f", yamlFile, "--dry-run", "--api-url", server.URL, "--auth-token", testAuthToken})
	var applyErr error
	applyOutput := testutil.CaptureStdout(t, func() { applyErr = applyCmd.Execute() })
	require.NoError(t, applyErr, applyOutput)

	kindsOf := func(t *testing.T, raw string) []string {
		t.Helper()
		var files []struct {
			Changes []struct {
				Kind string `json:"kind"`
			} `json:"changes"`
		}
		require.NoError(t, json.Unmarshal([]byte(raw), &files), raw)
		var kinds []string
		for _, f := range files {
			for _, c := range f.Changes {
				kinds = append(kinds, c.Kind)
			}
		}
		return kinds
	}

	assert.Equal(t, kindsOf(t, applyOutput), kindsOf(t, diffOutput),
		"diff and apply --dry-run must agree on the kind they report for the same document")
}

// TestDiff_Since_MultiAlertCRDRemovalListsEachAlert pins that removing a whole
// multi-alert PrometheusRule CRD is previewed as one deletion per alert,
// keyed on the derived id each alert's check rule actually lives at.
//
// A CRD with two or more alerting rules upserts each alert at
// "<dash0.com/id>--<slug of '<group> - <alert>'>", so nothing is ever stored
// at the CRD's literal dash0.com/id. Today the preview collapses the removal
// into a single row -- Delete PrometheusRule "<crd name>" (<crd id>) -- naming
// a kind that is not a check rule and an id no check rule has, while hiding
// which alerts go away. The run itself does delete both derived check rules
// (verified against a live org: both carried dash0.com/deleted-at afterwards),
// so the preview under-reports what apply --since actually does.
//
// This is shared code: preview.Plan.AddDeletions backs both `diff --since` and
// `apply --since`, so apply's own output has the same gap.
func TestDiff_Since_MultiAlertCRDRemovalListsEachAlert(t *testing.T) {
	testutil.SetupTestEnv(t)
	repoDir, ref := testutil.BuildGitScenario(t, "prometheus-multi-alert-crd-removal")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	})

	output, err := runDiffCmd(t, "-f", repoDir, "--since", ref, "--api-url", server.URL)

	require.Error(t, err)
	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending)

	assert.Contains(t, output, `Delete Check rule "Alerting - HighLatency" (service-rule-id--alerting-highlatency)`,
		"each alert of a removed multi-alert CRD must be listed at the derived id its check rule lives at")
	assert.Contains(t, output, `Delete Check rule "Alerting - HighErrorRate" (service-rule-id--alerting-higherrorrate)`,
		"each alert of a removed multi-alert CRD must be listed at the derived id its check rule lives at")
	assert.NotContains(t, output, `Delete PrometheusRule "service-alerts" (service-rule-id)`,
		"no check rule is stored at a multi-alert CRD's literal dash0.com/id, so it must not be reported as the thing being deleted")
}

// A dropped 403 for an eval keeps its origin, so the warning names the eval by
// the key that apply would PUT to.
func TestDiff_EvalInDatasetCreatedInSameRunKeepsOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)
	withAgentMode(t, true)
	dir := writeNewDatasetWithView(t)
	require.NoError(t, os.Remove(filepath.Join(dir, "view.yaml")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "eval.yaml"), []byte(`kind: Dash0GenerativeAiEvaluation
metadata:
  name: answer-relevance
  labels:
    dash0.com/origin: eval-origin
spec:
  enabled: true
  judge:
    model: standard
    output:
      kind: boolean
    userPrompt: "{{ gen_ai.input.messages }}"
  match:
    filters:
      - key: gen_ai.operation.name
        operator: is_set
  sample:
    rate: 1
`), 0644))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
		Validator:  testutil.RequireHeaders,
	})
	server.On(http.MethodGet, "/api/generative-ai-evaluations/eval-origin", forbiddenResponse)

	var output string
	var err error
	stderr := testutil.CaptureStderr(t, func() {
		output, err = runDiffCmd(t, "-f", dir, "--dataset", "staging", "--api-url", server.URL)
	})

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	assert.Contains(t, output, `"originOrId": "eval-origin"`)
	assert.Contains(t, stderr, `Eval "answer-relevance" (eval-origin): read denied`)
}

const signalToMetricsRuleDoc = `kind: Dash0SignalToMetrics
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

func TestDiff_SignalToMetricsRule(t *testing.T) {
	const originPath = "/api/signal-to-metrics/dash0-cli_checkout-errors"
	cases := map[string]struct {
		doc        string
		stored     testutil.MockResponse
		wantOutput string
		wantErr    bool
	}{
		"stored rule matches": {
			doc:        signalToMetricsRuleDoc,
			stored:     testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/get_success.json", Validator: testutil.RequireHeaders},
			wantOutput: "No differences",
		},
		"changed spec is an update": {
			doc:        strings.Replace(signalToMetricsRuleDoc, "enabled: true", "enabled: false", 1),
			stored:     testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/get_success.json", Validator: testutil.RequireHeaders},
			wantOutput: "+  enabled: false",
			wantErr:    true,
		},
		"deleted rule is a create, because apply restores it": {
			doc:        signalToMetricsRuleDoc,
			stored:     testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/get_deleted.json", Validator: testutil.RequireHeaders},
			wantOutput: `Create Signal-to-metrics rule "Checkout error logs" (dash0-cli_checkout-errors)`,
			wantErr:    true,
		},
		"new origin is a create": {
			doc:        signalToMetricsRuleDoc,
			stored:     testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "signaltometricsrules/error_not_found.json", Validator: testutil.RequireHeaders},
			wantOutput: `Create Signal-to-metrics rule "Checkout error logs" (dash0-cli_checkout-errors)`,
			wantErr:    true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(c.doc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, originPath, c.stored)

			output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

			assert.Equal(t, c.wantErr, err != nil, "differences pending is reported as an error so the exit code is 1")
			assert.Contains(t, output, c.wantOutput)
			for _, request := range server.Requests() {
				assert.Equal(t, http.MethodGet, request.Method, "diff must never write")
			}
		})
	}
}

// The API's GET ignores --dataset and returns the rule stored in "default".
// apply would fail on the PUT, so diff must fail too, not report no changes.
func TestDiff_SignalToMetricsRuleInAnotherDatasetIsAnError(t *testing.T) {
	cases := map[string]struct {
		label string
		path  string
		key   string
	}{
		"by origin": {"dash0.com/origin: dash0-cli_checkout-errors", "/api/signal-to-metrics/dash0-cli_checkout-errors", "dash0-cli_checkout-errors"},
		"by id":     {"dash0.com/id: signal_to_metrics_01kq3m8x2v7d9f4h6j1n5p0r2t", "/api/signal-to-metrics/signal_to_metrics_01kq3m8x2v7d9f4h6j1n5p0r2t", "signal_to_metrics_01kq3m8x2v7d9f4h6j1n5p0r2t"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			doc := strings.Replace(signalToMetricsRuleDoc, "dash0.com/origin: dash0-cli_checkout-errors", c.label, 1)
			yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, c.path, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/get_success.json", Validator: testutil.RequireHeaders})

			output, err := runDiffCmd(t, "-f", yamlFile, "--dataset", "staging", "--api-url", server.URL)

			require.Error(t, err)
			var pending *PendingDifferencesError
			assert.False(t, errors.As(err, &pending), "a rule apply cannot write is an error, not a pending difference")
			assert.Contains(t, err.Error(), `signal-to-metrics rule "`+c.key+`" belongs to dataset "default", not "staging"`)
			assert.NotContains(t, output, "No differences")
		})
	}
}

// An id-only rule whose id is unknown here is a create, because apply POSTs it.
func TestDiff_SignalToMetricsRuleWithUnknownIDIsACreate(t *testing.T) {
	testutil.SetupTestEnv(t)
	doc := strings.Replace(signalToMetricsRuleDoc, "dash0.com/origin: dash0-cli_checkout-errors", "dash0.com/id: signal_to_metrics_01kq3mcz9y8x7w6v5t4s3r2q1p", 1)
	yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/signal-to-metrics/signal_to_metrics_01kq3mcz9y8x7w6v5t4s3r2q1p", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   "signaltometricsrules/error_not_found.json",
		Validator:  testutil.RequireHeaders,
	})

	output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	assert.Contains(t, output, `Create Signal-to-metrics rule "Checkout error logs"`)
}

const samplingRuleDoc = `kind: Dash0Sampling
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

func TestDiff_SamplingRule(t *testing.T) {
	const originPath = "/api/sampling-rules/dash0-cli_checkout-errors"
	cases := map[string]struct {
		doc        string
		stored     testutil.MockResponse
		wantOutput string
		wantErr    bool
	}{
		"stored rule matches": {
			doc:        samplingRuleDoc,
			stored:     testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/get_success.json", Validator: testutil.RequireHeaders},
			wantOutput: "No differences",
		},
		"changed spec is an update": {
			doc:        strings.Replace(samplingRuleDoc, "rate: 100", "rate: 250", 1),
			stored:     testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/get_success.json", Validator: testutil.RequireHeaders},
			wantOutput: "+    rate: 250",
			wantErr:    true,
		},
		"new origin is a create": {
			doc:        samplingRuleDoc,
			stored:     testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "samplingrules/error_not_found.json", Validator: testutil.RequireHeaders},
			wantOutput: `Create Sampling rule "Keep checkout errors" (dash0-cli_checkout-errors)`,
			wantErr:    true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(c.doc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, originPath, c.stored)
			server.On(http.MethodGet, "/api/sampling-rules", testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/list_success.json", Validator: testutil.RequireHeaders})

			output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

			assert.Equal(t, c.wantErr, err != nil, "differences pending is reported as an error so the exit code is 1")
			assert.Contains(t, output, c.wantOutput)
			for _, request := range server.Requests() {
				assert.Equal(t, http.MethodGet, request.Method, "diff must never write")
			}
		})
	}
}

// diff warns as apply does when the rule would turn sampling on.
func TestDiff_SamplingRuleThatTurnsSamplingOnWarns(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(samplingRuleDoc), 0644))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/sampling-rules/dash0-cli_checkout-errors", testutil.MockResponse{StatusCode: http.StatusNotFound, BodyFile: "samplingrules/error_not_found.json", Validator: testutil.RequireHeaders})
	server.On(http.MethodGet, "/api/sampling-rules", testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/list_empty.json", Validator: testutil.RequireHeaders})

	var output string
	var err error
	stderr := testutil.CaptureStderr(t, func() {
		output, err = runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)
	})

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	assert.Contains(t, stderr, "is the first enabled sampling rule in dataset \"default\", so it turns sampling on")
}

// In a dataset the same run creates, the read is denied and no rule can be
// listed, but an enabled rule there always turns sampling on, so diff must
// still warn, as apply does once the dataset exists.
func TestDiff_SamplingRuleInDatasetCreatedInSameRunWarns(t *testing.T) {
	for name, c := range map[string]struct {
		enabled  string
		wantWarn bool
	}{
		"enabled rule warns":          {enabled: "enabled: true", wantWarn: true},
		"disabled rule does not warn": {enabled: "enabled: false", wantWarn: false},
	} {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir := writeNewDatasetWithView(t)
			require.NoError(t, os.Remove(filepath.Join(dir, "view.yaml")))
			doc := strings.Replace(samplingRuleDoc, "enabled: true", c.enabled, 1)
			require.NoError(t, os.WriteFile(filepath.Join(dir, "rule.yaml"), []byte(doc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{
				StatusCode: http.StatusNotFound,
				Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
				Validator:  testutil.RequireHeaders,
			})
			server.On(http.MethodGet, "/api/sampling-rules/dash0-cli_checkout-errors", forbiddenResponse)

			var output string
			var err error
			stderr := testutil.CaptureStderr(t, func() {
				output, err = runDiffCmd(t, "-f", dir, "--dataset", "staging", "--api-url", server.URL)
			})

			var pending *PendingDifferencesError
			require.ErrorAs(t, err, &pending, output)
			assert.Contains(t, output, `Create Sampling rule "Keep checkout errors" (dash0-cli_checkout-errors)`)
			const warning = `is the first enabled sampling rule in dataset "staging", so it turns sampling on`
			if c.wantWarn {
				assert.Contains(t, stderr, warning)
			} else {
				assert.NotContains(t, stderr, warning)
			}
			for _, request := range server.Requests() {
				assert.NotEqual(t, "/api/sampling-rules", request.Path, "the dataset does not exist yet, so nothing is listed")
			}
		})
	}
}

// The GET honors --dataset, so a rule stored in another dataset fails it. apply
// would fail the same way, so diff must fail too, not report a create.
func TestDiff_SamplingRuleInAnotherDatasetIsAnError(t *testing.T) {
	cases := map[string]struct {
		label string
		path  string
		key   string
	}{
		"by origin": {"dash0.com/origin: dash0-cli_checkout-errors", "/api/sampling-rules/dash0-cli_checkout-errors", "dash0-cli_checkout-errors"},
		"by id":     {"dash0.com/id: 4b7e2d91-3c5a-4f08-9e61-2a8d7c4f1b35", "/api/sampling-rules/4b7e2d91-3c5a-4f08-9e61-2a8d7c4f1b35", "4b7e2d91-3c5a-4f08-9e61-2a8d7c4f1b35"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			doc := strings.Replace(samplingRuleDoc, "dash0.com/origin: dash0-cli_checkout-errors", c.label, 1)
			yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, c.path, testutil.MockResponse{StatusCode: http.StatusBadRequest, BodyFile: "samplingrules/error_wrong_dataset.json", Validator: testutil.RequireHeaders})

			output, err := runDiffCmd(t, "-f", yamlFile, "--dataset", "staging", "--api-url", server.URL)

			require.Error(t, err)
			var pending *PendingDifferencesError
			assert.False(t, errors.As(err, &pending), "a rule apply cannot write is an error, not a pending difference")
			assert.Contains(t, err.Error(), `sampling rule "`+c.key+`" already exists in another dataset`)
			assert.NotContains(t, output, "No differences")
		})
	}
}

// An id-only rule whose id is unknown here is a create, because apply POSTs it.
func TestDiff_SamplingRuleWithUnknownIDIsACreate(t *testing.T) {
	testutil.SetupTestEnv(t)
	doc := strings.Replace(samplingRuleDoc, "dash0.com/origin: dash0-cli_checkout-errors", "dash0.com/id: 0e5d3b71-8a2c-4f9e-b6d4-1c7a9e3f5b08", 1)
	yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/sampling-rules/0e5d3b71-8a2c-4f9e-b6d4-1c7a9e3f5b08", testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   "samplingrules/error_not_found.json",
		Validator:  testutil.RequireHeaders,
	})
	server.On(http.MethodGet, "/api/sampling-rules", testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/list_success.json", Validator: testutil.RequireHeaders})

	output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	assert.Contains(t, output, `Create Sampling rule "Keep checkout errors"`)
}

func TestDiff_EphemeralDashboardTTLChange(t *testing.T) {
	testutil.SetupTestEnv(t)
	yamlFile := filepath.Join(t.TempDir(), "preview.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte(`kind: EphemeralDashboard
metadata:
  name: orders
  dash0Extensions:
    id: orders-preview
spec:
  ttl: 7d
  display:
    name: Orders
`), 0644))

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/dashboards/orders-preview", testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body: map[string]any{
			"kind":     "EphemeralDashboard",
			"metadata": map[string]any{"name": "orders", "dash0Extensions": map[string]any{"id": "orders-preview"}},
			"spec":     map[string]any{"ttl": "1d", "display": map[string]any{"name": "Orders"}},
		},
		Validator: testutil.RequireHeaders,
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	var pending *PendingDifferencesError
	require.ErrorAs(t, cmdErr, &pending)
	assert.Equal(t, 1, pending.Count)
	assert.Contains(t, output, "Ephemeral dashboard")
	assert.Contains(t, output, "1d")
	assert.Contains(t, output, "7d")
}

// diff must report the collision apply fails on: both ids are not found, so
// both documents would write the same inferred origin.
func TestDiff_DocumentsWithIDsThatFallBackToTheSameInferredOriginFail(t *testing.T) {
	testutil.SetupTestEnv(t)
	tmpDir := t.TempDir()
	for name, id := range map[string]string{"a.yaml": "id-a", "b.yaml": "id-b"} {
		doc := "kind: Dashboard\nmetadata:\n  name: checkout\n  labels:\n    dash0.com/id: " + id + "\nspec:\n  display:\n    name: Checkout\n"
		require.NoError(t, os.WriteFile(filepath.Join(tmpDir, name), []byte(doc), 0644))
	}

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", tmpDir, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })

	require.Error(t, cmdErr)
	var pending *PendingDifferencesError
	assert.False(t, errors.As(cmdErr, &pending), "a collision is an error, not a pending difference")
	assert.Contains(t, cmdErr.Error(), "a.yaml")
	assert.Contains(t, cmdErr.Error(), "b.yaml")
	assert.Contains(t, cmdErr.Error(), asset.InferOrigin("Dashboard", "checkout", "default"))
}

// In a dataset the same run creates, a PrometheusRule alert is created at its
// id, and recording rules by their own inferred origin, never by the CRD's.
func TestDiff_PrometheusRuleInDatasetCreatedInSameRunUsesItsOwnKeys(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := writeNewDatasetWithView(t)
	require.NoError(t, os.Remove(filepath.Join(dir, "view.yaml")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "alerts.yaml"), []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: alerts
  labels:
    dash0.com/id: alerts-id
spec:
  groups:
    - name: g
      rules:
        - alert: Down
          expr: up == 0
`), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "records.yaml"), []byte(`apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: records
  labels:
    dash0.com/id: records-id
spec:
  groups:
    - name: g
      rules:
        - record: up:sum
          expr: sum(up)
`), 0644))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodGet, regexp.MustCompile(`^/api/alerting/check-rules/[^/]+$`), forbiddenResponse)
	server.OnPattern(http.MethodGet, regexp.MustCompile(`^/api/recording-rules/[^/]+$`), forbiddenResponse)

	output, err := runDiffCmd(t, "-f", dir, "--dataset", "staging", "--api-url", server.URL)

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	dataset := "staging"
	assert.Contains(t, output, "(alerts-id)")
	assert.NotContains(t, output, asset.InferKindOrigin("prometheusrule", "alerts\x00g - Down", &dataset))
	assert.Contains(t, output, "("+asset.InferOrigin("recordingrule", "records", "staging")+")")
	assert.NotContains(t, output, asset.InferKindOrigin("prometheusrule", "alerts", &dataset))
	assert.NotContains(t, output, asset.InferKindOrigin("prometheusrule", "records", &dataset))
}

// Two PrometheusRules whose ids are not found create the same alert at their
// own ids, so they never collide at the alert's inferred origin.
func TestDiff_PrometheusRuleAlertsWithIDsNotFoundCreateAtTheirIDs(t *testing.T) {
	testutil.SetupTestEnv(t)
	tmpDir := t.TempDir()
	for name, id := range map[string]string{"a.yaml": "id-a", "b.yaml": "id-b"} {
		doc := "apiVersion: monitoring.coreos.com/v1\nkind: PrometheusRule\nmetadata:\n  name: alerts\n  labels:\n    dash0.com/id: " + id + "\nspec:\n  groups:\n    - name: g\n      rules:\n        - alert: Down\n          expr: up == 0\n"
		require.NoError(t, os.WriteFile(filepath.Join(tmpDir, name), []byte(doc), 0644))
	}
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, regexp.MustCompile(`^/api/alerting/check-rules/[^/]+$`), testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
		Validator:  testutil.RequireHeaders,
	})

	output, err := runDiffCmd(t, "-f", tmpDir, "--api-url", server.URL)

	var pending *PendingDifferencesError
	require.ErrorAs(t, err, &pending, output)
	assert.Contains(t, output, "(id-a)")
	assert.Contains(t, output, "(id-b)")
}

// A document without an identifier is read at its inferred origin, so an asset
// that apply already wrote there shows as no change instead of a create.
func TestDiff_DocumentWithoutIdentifierComparesWithItsInferredOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "view.yaml")
	require.NoError(t, os.WriteFile(yamlFile, []byte("kind: View\nmetadata:\n  name: my-view\nspec:\n  type: logs\n  display:\n    name: my-view\n"), 0644))
	inferred := asset.InferOrigin("view", "my-view", "staging")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/views/"+inferred, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       storedView(inferred, "my-view"),
		Validator:  testutil.RequireHeaders,
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", yamlFile, "--dataset", "staging", "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "No differences")
}

// diff --since lists a removed or renamed document without an identifier as a
// deletion at its inferred origin, in the JSON the sync-assets action parses.
func TestDiff_Since_DocumentWithoutIdentifierIsDeletedAtItsInferredOrigin(t *testing.T) {
	testutil.SetupTestEnv(t)
	withAgentMode(t, true)
	repoDir, ref := testutil.BuildGitScenario(t, "no-identifier-deletion")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	for _, name := range []string{"View A", "View B"} {
		server.On(http.MethodGet, "/api/views/"+asset.InferOrigin("view", name, "default"), testutil.MockResponse{
			StatusCode: http.StatusOK,
			BodyFile:   testutil.FixtureViewsGetSuccess,
		})
	}
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	})

	cmd := NewDiffCmd()
	withExperimentalFlag(cmd)
	cmd.SetArgs([]string{"-f", repoDir, "--since", ref, "--api-url", server.URL, "--auth-token", testAuthToken, "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	var pending *PendingDifferencesError
	require.ErrorAs(t, cmdErr, &pending)
	var files []struct {
		Path    string `json:"path"`
		Changes []struct {
			Op         string `json:"op"`
			Name       string `json:"name"`
			OriginOrID string `json:"originOrId"`
			Since      string `json:"since"`
		} `json:"changes"`
	}
	require.NoError(t, json.Unmarshal([]byte(output), &files))
	var deletes []string
	for _, file := range files {
		for _, change := range file.Changes {
			if change.Op == "delete" {
				assert.Equal(t, ref, change.Since)
				deletes = append(deletes, change.Name+" "+change.OriginOrID)
			}
		}
	}
	assert.ElementsMatch(t, []string{
		"View A " + asset.InferOrigin("view", "View A", "default"),
		"View B " + asset.InferOrigin("view", "View B", "default"),
	}, deletes)
	for _, req := range server.Requests() {
		assert.Equal(t, http.MethodGet, req.Method, "diff must not mutate")
	}
}

// An asset that an earlier dash0 version created, or that was applied with
// another dataset, is not at the inferred origin. apply --since reads it there
// and skips the delete, so diff must not list it either.
func TestDiff_Since_NothingAtTheInferredOriginIsNotListed(t *testing.T) {
	testutil.SetupTestEnv(t)
	repoDir := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repoDir}, args...)...).CombinedOutput()
		require.NoErrorf(t, err, "git %v: %s", args, out)
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "test")
	target := filepath.Join(repoDir, "views")
	require.NoError(t, os.MkdirAll(target, 0o755))
	view := "kind: View\nmetadata:\n  name: ghost\nspec:\n  type: logs\n  display:\n    name: ghost\n"
	require.NoError(t, os.WriteFile(filepath.Join(target, "ghost.yaml"), []byte(view), 0o644))
	git("add", "-A")
	git("commit", "-q", "-m", "add view")
	ref := git("rev-parse", "HEAD")
	require.NoError(t, os.RemoveAll(target))
	git("add", "-A")
	git("commit", "-q", "-m", "remove view")

	inferred := asset.InferOrigin("view", "ghost", "default")
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/views/"+inferred, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{"error": map[string]any{"code": 404, "message": "not found"}},
	})

	var output string
	var err error
	stderr := testutil.CaptureStderr(t, func() {
		output, err = runDiffCmd(t, "-f", target, "--since", ref, "--api-url", server.URL)
	})

	require.NoError(t, err, output)
	assert.NotContains(t, output, "Delete")
	assert.Contains(t, output, "No differences")
	assert.Contains(t, stderr, "nothing to delete at inferred origin "+inferred)
}

// After apply --since deleted the asset, the read at the inferred origin finds
// it soft-deleted. diff must not list the delete again, or it never comes out
// clean after a full sync.
func TestDiff_Since_SoftDeletedAtTheInferredOriginIsNotListed(t *testing.T) {
	testutil.SetupTestEnv(t)
	repoDir := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repoDir}, args...)...).CombinedOutput()
		require.NoErrorf(t, err, "git %v: %s", args, out)
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "test")
	target := filepath.Join(repoDir, "views")
	require.NoError(t, os.MkdirAll(target, 0o755))
	view := "kind: View\nmetadata:\n  name: ghost\nspec:\n  type: logs\n  display:\n    name: ghost\n"
	require.NoError(t, os.WriteFile(filepath.Join(target, "ghost.yaml"), []byte(view), 0o644))
	git("add", "-A")
	git("commit", "-q", "-m", "add view")
	ref := git("rev-parse", "HEAD")
	require.NoError(t, os.RemoveAll(target))
	git("add", "-A")
	git("commit", "-q", "-m", "remove view")

	inferred := asset.InferOrigin("view", "ghost", "default")
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, "/api/views/"+inferred, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   "views/get_deleted.json",
	})

	var output string
	var err error
	stderr := testutil.CaptureStderr(t, func() {
		output, err = runDiffCmd(t, "-f", target, "--since", ref, "--api-url", server.URL)
	})

	require.NoError(t, err, output)
	assert.NotContains(t, output, "Delete")
	assert.Contains(t, output, "No differences")
	assert.Contains(t, stderr, "was already deleted")
}

var datasetEditBundle = []string{
	"dataset:read", "dataset:createSyntheticCheck", "dataset:createCheckRule",
	"dataset:createRecordingRuleGroup", "dataset:createSLO", "dataset:managePlatformVariablesAndSecrets",
}

// diffDatasetGrant diffs a dataset whose role grant holds actions against a stored edit bundle.
func diffDatasetGrant(t *testing.T, actions string) (string, error) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(testutil.FixturesDir(), testutil.FixtureDatasetsGetSuccess))
	require.NoError(t, err)
	var stored map[string]any
	require.NoError(t, json.Unmarshal(raw, &stored))
	stored["spec"].(map[string]any)["permissions"] = []any{map[string]any{"role": "basic_member", "actions": datasetEditBundle}}
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, datasetIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, Body: stored, Validator: testutil.RequireHeaders})

	yamlFile := filepath.Join(t.TempDir(), "dataset.yaml")
	doc := "apiVersion: dash0.com/v1alpha1\nkind: Dash0Dataset\nmetadata:\n  name: Production\n  labels:\n    dash0.com/id: production\nspec:\n  permissions:\n    - role: basic_member\n      actions: " + actions + "\n"
	require.NoError(t, os.WriteFile(yamlFile, []byte(doc), 0644))
	return runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)
}

func TestDiff_Dataset_PermissionLevelMatchingStoredBundleIsNoDifference(t *testing.T) {
	testutil.SetupTestEnv(t)

	output, err := diffDatasetGrant(t, "[dataset:read, dataset:write]")

	require.NoError(t, err)
	assert.Contains(t, output, "No differences")
}

func TestDiff_Dataset_GranularListComparesLiterally(t *testing.T) {
	testutil.SetupTestEnv(t)

	output, err := diffDatasetGrant(t, "[dataset:read, dataset:createCheckRule]")

	require.Error(t, err)
	assert.Contains(t, output, "-    - dataset:createSLO")
}

func TestDiff_Dataset_GranularListEqualToBundleIsNoDifference(t *testing.T) {
	testutil.SetupTestEnv(t)

	output, err := diffDatasetGrant(t, "["+strings.Join(datasetEditBundle, ", ")+"]")

	require.NoError(t, err)
	assert.Contains(t, output, "No differences")
}

// A check rule threshold of 0 is a value that $__threshold reads, so a stored
// 0 the file leaves out is a change, and the same 0 on both sides is not.
func TestDiff_CheckRuleZeroThreshold(t *testing.T) {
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
	cases := map[string]struct {
		doc     string
		wantOut string
		wantErr bool
	}{
		"stored 0 left out of the file": {doc: base, wantOut: "-  failed: 0", wantErr: true},
		"same 0 in the file":            {doc: base + "thresholds:\n  failed: 0\n", wantOut: "no changes"},
		"PrometheusRule without the 0":  {doc: crd, wantOut: "-  failed: 0", wantErr: true},
		"PrometheusRule with the 0 annotation": {
			doc:     crd + "          annotations:\n            dash0-threshold-critical: \"0\"\n",
			wantOut: "no changes",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			yamlFile := filepath.Join(t.TempDir(), "rule.yaml")
			require.NoError(t, os.WriteFile(yamlFile, []byte(c.doc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, "/api/alerting/check-rules/"+ruleID, testutil.MockResponse{
				StatusCode: http.StatusOK,
				Body:       stored,
				Validator:  testutil.RequireHeaders,
			})

			output, err := runDiffCmd(t, "-f", yamlFile, "--api-url", server.URL)

			assert.Equal(t, c.wantErr, err != nil, output)
			assert.Contains(t, output, c.wantOut)
		})
	}
}
