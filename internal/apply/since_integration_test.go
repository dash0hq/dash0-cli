//go:build integration

package apply

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dash0hq/dash0-api-client-go/profiles"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/confirmation"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSinceTestCmd() *cobra.Command {
	cmd := NewApplyCmd()
	withExperimentalFlag(cmd)
	return cmd
}

func TestApply_Since_WholeFileDeletion(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dashboard")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "dashboard.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove dashboard")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "a1b2c3d4-5678-90ab-cdef-1234567890ab")
	assert.Contains(t, output, "deleted")
}

// sinceSLODoc renders a minimal SLO document carrying the given metadata
// labels, for the --since tests below.
func sinceSLODoc(labels string) string {
	return `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability
  labels:
` + labels + `spec:
  description: 99 percent of checkout HTTP requests succeed over a rolling 28-day window.
  service: checkout
  budgetingMethod: Occurrences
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

// TestApply_Since_SLODeletion is a regression test for a bug where
// deleteAssetByKindAndIdentifier had no case for the "slo" kind even though
// asset.IsValidKind accepts it, so a removed SLO document was recorded as a
// deletion candidate and then hit the default branch: the run failed with
// "unsupported kind for deletion: slo" only after the surviving documents had
// already been created or updated, leaving the sync half-applied.
//
// The document carries dash0.com/origin alone, the recommended form: SLO ids
// are server-assigned, so origin is the only key a hand-authored document can
// pin. asset.ExtractIdentifier used to read only dash0.com/id for SLOs, which
// left that form identifier-less and hard-failed the run up front instead.
func TestApply_Since_SLODeletion(t *testing.T) {
	testutil.SetupTestEnv(t)

	const sloOrigin = "cli-roundtrip-origin"

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "slo.yaml", sinceSLODoc("    dash0.com/origin: "+sloOrigin+"\n"))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add slo")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "slo.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove slo")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "SLO")
	assert.Contains(t, output, sloOrigin)
	assert.Contains(t, output, "deleted")
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathSLOs+"/"+sloOrigin),
		"a removed SLO document must be deleted via DELETE /api/slos/{originOrId}")
}

// TestApply_Since_ConcurrentlyDeletedAssetIsToleratedWithoutForce is a
// regression test for a bug where an asset already deleted by someone else
// (e.g. via the Dash0 UI) before --since's own delete call ran caused the
// whole run to fail with a raw 404 error unless --force was passed --
// coupling "tolerate an asset that's already gone" to "skip every
// confirmation prompt" as if they were the same decision. They aren't:
// --since's job is reconciling Dash0 to match git, and a 404 on a planned
// deletion already IS that match, confirmed or not. This asserts the
// confirmation prompt still fires (unlike --force, which skips it), but a
// 404 on the delete itself is tolerated exactly as it would be with
// --force.
func TestApply_Since_ConcurrentlyDeletedAssetIsToleratedWithoutForce(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dashboard")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "dashboard.yaml")))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove dashboard")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// Simulates someone deleting the dashboard concurrently, e.g. via the
	// Dash0 UI, before this run's own delete call.
	server.OnPattern(http.MethodDelete, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
		Validator:  testutil.RequireHeaders,
	})

	restore := confirmation.SetReaderForTest(strings.NewReader("y\n"))
	defer restore()

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		// Deliberately no --force: the confirmation prompt must still fire.
		"-f", dir, "--since", before, "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	var stdout string
	stderr := testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr, "a concurrently-deleted asset must not fail the run even without --force")
	assert.Contains(t, stdout, "Are you sure you want to delete", "the confirmation prompt must still fire without --force")
	assert.Contains(t, stderr, "was already deleted")
}

// TestApply_Since_AllFilesDeleted_DirectorySurvives is a regression test for
// a bug where --since found nothing to delete (in fact, failed the whole
// run outright) once every asset definition under -f's target had been
// removed and the (now-empty) directory itself survived: runApply's
// directory-discovery step (readDirectory) hard-failed with "no .yaml or
// .yml files found" before computeDeletionPlan ever got a chance to run, so
// --since's very purpose -- detecting an all-deletions run -- was
// unreachable for exactly the case it exists to handle. Unlike
// TestApply_Since_WholeFileDeletion, no "keep.yaml" survivor is written
// after the removal: the point of this test is that none is needed.
func TestApply_Since_AllFilesDeleted_DirectorySurvives(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	writeFileFixture(t, dir, "view.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: my-view\n  labels:\n    dash0.com/id: b2c3d4e5-6789-01bc-def0-234567890abc\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dashboard and view")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "dashboard.yaml")))
	require.NoError(t, os.Remove(filepath.Join(dir, "view.yaml")))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove both")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodDelete, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodDelete, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "a1b2c3d4-5678-90ab-cdef-1234567890ab")
	assert.Contains(t, output, "b2c3d4e5-6789-01bc-def0-234567890abc")
	assert.Contains(t, output, "deleted")
}

// TestApply_Since_AllFilesDeleted_TargetDirectoryRemoved is the same
// all-deletions scenario as TestApply_Since_AllFilesDeleted_DirectorySurvives,
// except the -f target directory was removed entirely along with its files
// (rather than surviving empty) -- a plausible outcome of the same "delete
// everything" cleanup, and a second, independent failure mode of the
// original bug: os.Stat(flags.File) itself failed before runApply could even
// decide whether to treat the target as a directory.
func TestApply_Since_AllFilesDeleted_TargetDirectoryRemoved(t *testing.T) {
	testutil.SetupTestEnv(t)

	repoRoot := t.TempDir()
	runGitCmd(t, repoRoot, "init", "-q", "-b", "main")
	runGitCmd(t, repoRoot, "config", "user.email", "test@example.com")
	runGitCmd(t, repoRoot, "config", "user.name", "Test")
	runGitCmd(t, repoRoot, "config", "commit.gpgsign", "false")

	writeFileFixture(t, repoRoot, "dashboards/dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	runGitCmd(t, repoRoot, "add", "-A")
	runGitCmd(t, repoRoot, "commit", "-q", "-m", "add dashboard")
	before := strings.TrimSpace(runGitCmd(t, repoRoot, "rev-parse", "HEAD"))

	target := filepath.Join(repoRoot, "dashboards")
	require.NoError(t, os.RemoveAll(target))
	runGitCmd(t, repoRoot, "add", "-A")
	runGitCmd(t, repoRoot, "commit", "-q", "-m", "remove dashboards directory entirely")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodDelete, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", target, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "a1b2c3d4-5678-90ab-cdef-1234567890ab")
	assert.Contains(t, output, "deleted")
}

// TestApply_Since_WholeFileDeletion_SubdirectoryScope is a regression test
// for a bug where -f pointed at a subdirectory of the repo (rather than the
// repo root) made --since silently report zero deletions: the git-side
// pathspec is always repo-root-relative, but the git plumbing calls were
// running with -C set to the scope directory itself, so the pathspec
// resolved to a nonexistent nested path (e.g. "dashboards/dashboards") and
// git ls-tree returned an empty (not an error) result. This is the CLI's own
// documented apply --since usage pattern (-f dashboards/), so it must work.
func TestApply_Since_WholeFileDeletion_SubdirectoryScope(t *testing.T) {
	testutil.SetupTestEnv(t)

	repoRoot := t.TempDir()
	runGitCmd(t, repoRoot, "init", "-q", "-b", "main")
	runGitCmd(t, repoRoot, "config", "user.email", "test@example.com")
	runGitCmd(t, repoRoot, "config", "user.name", "Test")
	runGitCmd(t, repoRoot, "config", "commit.gpgsign", "false")

	writeFileFixture(t, repoRoot, "dashboards/dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	runGitCmd(t, repoRoot, "add", "-A")
	runGitCmd(t, repoRoot, "commit", "-q", "-m", "add dashboard")
	before := strings.TrimSpace(runGitCmd(t, repoRoot, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(repoRoot, "dashboards", "dashboard.yaml")))
	writeFileFixture(t, repoRoot, "dashboards/keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, repoRoot, "add", "-A")
	runGitCmd(t, repoRoot, "commit", "-q", "-m", "remove dashboard")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", filepath.Join(repoRoot, "dashboards"), "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "a1b2c3d4-5678-90ab-cdef-1234567890ab")
	assert.Contains(t, output, "deleted")

	deleteReq := findRequest(server.Requests(), http.MethodDelete, "/api/dashboards/a1b2c3d4-5678-90ab-cdef-1234567890ab")
	require.NotNil(t, deleteReq, "expected a DELETE request for the dashboard removed from the subdirectory-scoped repo")
}

// TestApply_Since_PrometheusRuleAlertPartialDeletion removes one of two alerts
// from an id-only CRD, so the survivor moves from its derived id back to the
// literal id.
func TestApply_Since_PrometheusRuleAlertPartialDeletion(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: shared-id
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
        - alert: DiskFull
          expr: disk > 0.9
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add rules with two alerts")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	// Remove the DiskFull alert; the CRD (and its shared identifier) survives.
	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: shared-id
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove DiskFull alert")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// The surviving alert (HighErrorRate) reads the CRD's dash0.com/id, which
	// is not found, so it is created at that id.
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)
	// The removed alert (DiskFull) must be resolved to a check rule by name,
	// since the CRD's shared identifier can't distinguish between its alerts.
	server.On(http.MethodGet, apiPathCheckRules, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body: []map[string]any{
			{"dataset": "default", "id": "disk-full-check-rule-id", "name": "test-group - DiskFull"},
		},
		Validator: testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "test-group - DiskFull")
	assert.Contains(t, output, "deleted")

	deleteReq := findRequest(server.Requests(), http.MethodDelete, "/api/alerting/check-rules/disk-full-check-rule-id")
	require.NotNil(t, deleteReq, "expected a DELETE request for the removed alert's resolved check rule id")

	// apply wrote the survivor at its derived id before, found or not.
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathCheckRules+"/shared-id--test-group-higherrorrate"),
		"expected a DELETE for the surviving alert's now-abandoned derived id")
	// Exact paths: findRequest matches by prefix, which the derived id shares.
	survivorWritten := false
	for _, req := range server.Requests() {
		if req.Path != apiPathCheckRules+"/shared-id" {
			continue
		}
		if req.Method == http.MethodDelete {
			t.Error("the literal id is the surviving alert's new home and must never be deleted")
		}
		if req.Method == http.MethodPut {
			survivorWritten = true
		}
	}
	assert.True(t, survivorWritten, "the surviving alert must be written at the literal id")
}

// TestApply_Since_PersesDashboardAlreadyDeletedPreservesCanonicalKindName is a
// regression test for deleteAssetByKindAndIdentifier's client.ErrorContext
// construction: it must pass asset.KindDisplayName's canonical form straight
// through (no case transform at all), so a compound kind name like
// "PersesDashboard" is never mangled into "persesdashboard" (a plain
// strings.ToLower) or an invented hybrid like "persesDashboard" (an earlier,
// since-reverted lowerFirst-only-first-rune attempt) — both are stand-ins for
// a kind name that doesn't correspond to anything real. Exercised via the
// --force "already deleted" idempotent-delete message
// (client.IsAlreadyDeleted -> capitalizeFirst(ectx.AssetType)), which is
// idempotent no matter the input casing, making it the cleanest place to
// observe AssetType's actual value.
func TestApply_Since_PersesDashboardAlreadyDeletedPreservesCanonicalKindName(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "dashboard.yaml", `apiVersion: perses.dev/v1alpha1
kind: PersesDashboard
metadata:
  name: my-perses-dashboard
  labels:
    dash0.com/id: perses-id
spec:
  display:
    name: My Perses Dashboard
  duration: 5m
  panels: {}
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add perses dashboard")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "dashboard.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove perses dashboard")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	// The live asset is already gone: DELETE 404s. With --force this must be
	// treated as an idempotent success (client.IsAlreadyDeleted), printing
	// "PersesDashboard ... was already deleted" to stderr.
	server.OnPattern(http.MethodDelete, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	stderr := testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr)
	// The id is not found, so the delete goes to the inferred origin apply wrote.
	assert.Contains(t, stderr, "PersesDashboard \""+asset.InferOrigin("dashboard", "my-perses-dashboard", "default")+"\" was already deleted")
	assert.NotContains(t, stderr, "persesdashboard", "the whole kind name must never be force-lowercased into an unreadable compound word")
	assert.NotContains(t, stderr, "persesDashboard", "the kind name must never be turned into an invented hybrid casing either")
}

// TestApply_Since_DashboardReauthoredBetweenKindSpellingsIsNotDeleted is a
// regression test for #270: apply upserts PersesDashboard and Dashboard
// documents through the same dashboard import, so re-authoring a file from
// one spelling to the other under the same identifier updates the live
// dashboard. --since must not then DELETE that dashboard as if it had been
// removed.
func TestApply_Since_DashboardReauthoredBetweenKindSpellingsIsNotDeleted(t *testing.T) {
	const persesYAML = `apiVersion: perses.dev/v1alpha1
kind: PersesDashboard
metadata:
  name: shared-dashboard
  labels:
    dash0.com/id: shared-id
spec:
  display:
    name: Shared Dashboard
  duration: 5m
  panels: {}
`
	const plainYAML = `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: shared-dashboard
  dash0Extensions:
    id: shared-id
spec:
  display:
    name: Shared Dashboard
`
	const originYAML = `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: shared-dashboard
  labels:
    dash0.com/origin: shared-id
spec:
  display:
    name: Shared Dashboard
`
	// An exported dashboard carries its server id in dash0.com/id. Adding an
	// origin changes its key, but apply updates it at that id, so it is the
	// same dashboard.
	const idYAML = `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: shared-dashboard
  labels:
    dash0.com/id: shared-id
spec:
  display:
    name: Shared Dashboard
`
	const originAndIDYAML = `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: shared-dashboard
  labels:
    dash0.com/id: shared-id
    dash0.com/origin: dash0-cli_shared-dashboard
spec:
  display:
    name: Shared Dashboard
`
	for _, tt := range []struct{ name, before, after string }{
		{"PersesDashboard to Dashboard", persesYAML, plainYAML},
		{"Dashboard to PersesDashboard", plainYAML, persesYAML},
		{"dash0Extensions.id to dash0.com/origin", plainYAML, originYAML},
		{"dash0.com/id gains dash0.com/origin", idYAML, originAndIDYAML},
		{"PersesDashboard dash0.com/id gains a Dashboard origin", persesYAML, originAndIDYAML},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			dir := t.TempDir()
			runGitCmd(t, dir, "init", "-q", "-b", "main")
			runGitCmd(t, dir, "config", "user.email", "test@example.com")
			runGitCmd(t, dir, "config", "user.name", "Test")
			runGitCmd(t, dir, "config", "commit.gpgsign", "false")

			writeFileFixture(t, dir, "dashboard.yaml", tt.before)
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "add dashboard")
			before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

			writeFileFixture(t, dir, "dashboard.yaml", tt.after)
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "re-author dashboard")

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
				StatusCode: http.StatusOK,
				BodyFile:   testutil.FixtureDashboardsImportSuccess,
			})
			server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)
			// Any DELETE is the bug: fail it (with a status that is not
			// retried) rather than let it pass as an idempotent "already
			// deleted".
			server.OnPattern(http.MethodDelete, dashboardIDPattern, testutil.MockResponse{
				StatusCode: http.StatusBadRequest,
				Body:       map[string]any{"error": "unexpected DELETE"},
			})

			cmd := newSinceTestCmd()
			cmd.SetArgs([]string{
				"-f", dir, "--since", before, "--force", "--experimental",
				"--api-url", server.URL, "--auth-token", testAuthToken,
			})

			var cmdErr error
			stderr := testutil.CaptureStderr(t, func() {
				testutil.CaptureStdout(t, func() {
					cmdErr = cmd.Execute()
				})
			})

			require.NoError(t, cmdErr, "stderr: %s", stderr)
			for _, req := range server.Requests() {
				assert.NotEqual(t, http.MethodDelete, req.Method, "unexpected DELETE %s", req.Path)
			}
			assert.NotNil(t, findRequest(server.Requests(), http.MethodPut, "/api/dashboards/"), "expected the dashboard to be updated")
		})
	}
}

// TestApply_Since_PrometheusRuleWholeCRDDeletion_RecordDroppedBeforeDeletion_StillDeletesRecordingRule
// is a regression test for a bug where deleting a whole PrometheusRule CRD
// undercounted which endpoints to clean up, based solely on the CRD's
// content at --since's own ref -- a single point in time, not a history of
// everything the identifier has ever used. A CRD that starts out mixed
// (alert + record), then has its record entry dropped in an earlier commit
// while keeping the alert, then is deleted entirely, shows --since a ref
// where the file only ever had an alert: the old code carried that stale
// "alerting-only" signal straight into the delete dispatch and never called
// DELETE on the recording-rules endpoint at all, permanently orphaning the
// recording rule created back when the file was still mixed -- nothing
// after the file is gone can ever recover that fact from git. The fix
// always attempts both endpoints (tolerating a 404 from whichever wasn't
// actually used), so the orphaned recording rule is cleaned up too.
func TestApply_Since_PrometheusRuleWholeCRDDeletion_RecordDroppedBeforeDeletion_StillDeletesRecordingRule(t *testing.T) {
	testutil.SetupTestEnv(t)

	const id = "app-rules-id"

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: app-rules
  labels:
    dash0.com/id: `+id+`
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
        - record: my_record
          expr: rate(x[5m])
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add mixed rules")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: app-rules
  labels:
    dash0.com/id: `+id+`
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "drop the record, keep the alert")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "rules.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove rules.yaml entirely")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	storedAt(server, "/api/alerting/check-rules/app-rules-id", "checkrules/get_success.json")
	storedAt(server, "/api/recording-rules/app-rules-id", "recordingrules/get_success.json")
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})
	// The recording rule created back when rules.yaml was still mixed --
	// still live server-side, even though the ref --since compares against
	// only ever shows the file as alerting-only.
	server.OnPattern(http.MethodDelete, recordingRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "PrometheusRule")
	assert.Contains(t, output, id)
	assert.Contains(t, output, "deleted")

	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, "/api/alerting/check-rules/"+id), "expected the CRD's check rule to be deleted")
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, "/api/recording-rules/"+id), "expected the recording rule orphaned by dropping the record entry to be deleted too, even though --since's ref only ever showed the file as alerting-only")
}

// TestApply_Since_PrometheusRuleWholeCRDDeletion_ToleratesRecordingRule404
// pins the safety side of the fix above: an alerting-only CRD that never had
// a recording rule still has DELETE attempted against the recording-rules
// endpoint (since the code no longer knows, or needs to know, whether it
// ever used it) -- that attempt must 404 harmlessly and not fail the run.
func TestApply_Since_PrometheusRuleWholeCRDDeletion_ToleratesRecordingRule404(t *testing.T) {
	testutil.SetupTestEnv(t)

	const id = "alerting-only-id"

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: alerting-only-rules
  labels:
    dash0.com/id: `+id+`
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add alerting-only rules")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "rules.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove alerting-only rules")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	storedAt(server, "/api/alerting/check-rules/alerting-only-id", "checkrules/get_success.json")
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodDelete, recordingRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureRecordingRulesNotFound,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "PrometheusRule")
	assert.Contains(t, output, id)
	assert.Contains(t, output, "deleted")

	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, "/api/alerting/check-rules/"+id))
	// No recording rule at the id, so the delete goes where apply would have
	// written one: the recording rule's inferred origin.
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, "/api/recording-rules/"+asset.InferOrigin("recordingrule", "alerting-only-rules", "default")), "the recording-rules endpoint must still be attempted even for a CRD that never had a recording rule")
}

// TestApply_Since_PrometheusRuleWholeCRDDeletion_MultiAlertDeletesEachDerivedID
// is a regression test for a bug where deleting a whole multi-alert
// PrometheusRule CRD only ever attempted DELETE against the CRD's literal
// dash0.com/id -- but composePrometheusRuleNames gives each of a
// multi-alert CRD's check rules its own derived id (asset.
// DeriveAlertCheckRuleID), never the literal shared id, once there are two
// or more alerts. The literal-id delete attempt 404s, is silently
// tolerated as "already deleted", and every real check rule the CRD ever
// created is left orphaned forever -- exactly the kind of silent data loss
// the derived-id fix was written to prevent, just moved from create-time
// collisions to delete-time blind spots.
func TestApply_Since_PrometheusRuleWholeCRDDeletion_MultiAlertDeletesEachDerivedID(t *testing.T) {
	testutil.SetupTestEnv(t)

	const id = "app-rules"

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: app-rules
  labels:
    dash0.com/id: `+id+`
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
        - alert: DiskFull
          expr: disk > 0.9
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add mixed multi-alert rules")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "rules.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove rules.yaml entirely")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	storedAt(server, "/api/alerting/check-rules/app-rules--test-group-higherrorrate", "checkrules/get_success.json")
	storedAt(server, "/api/alerting/check-rules/app-rules--test-group-diskfull", "checkrules/get_success.json")
	storedAt(server, "/api/recording-rules/app-rules", "recordingrules/get_success.json")
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	// The CRD's literal shared id was never a real check rule once
	// derivation kicked in for its 2 alerts: registered to 404, so this
	// test fails loudly if the buggy code path stops there and reports
	// success without ever reaching the real, derived-id resources.
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodDelete, recordingRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureRecordingRulesNotFound,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "PrometheusRule")
	assert.Contains(t, output, "deleted")

	highErrorRateID := "app-rules--test-group-higherrorrate"
	diskFullID := "app-rules--test-group-diskfull"
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, "/api/alerting/check-rules/"+highErrorRateID), "expected a DELETE for the HighErrorRate alert's own derived check-rule id")
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, "/api/alerting/check-rules/"+diskFullID), "expected a DELETE for the DiskFull alert's own derived check-rule id")

	// The literal shared id is attempted alongside the derived ids, never
	// instead of them: for a CRD applied before per-alert derivation existed,
	// that is where its one check rule sits.
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, "/api/alerting/check-rules/"+id),
		"expected a DELETE for the CRD's literal shared id too, to reclaim a pre-derivation orphan")
}

func TestApply_Since_MultiDocumentPartialDeletion(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "combined.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
---
apiVersion: dash0.com/v1alpha1
kind: View
metadata:
  name: my-view
  labels:
    dash0.com/id: my-view-id
spec:
  query: "true"
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add combined file")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	// Remove the View document; the Dashboard document (and the file) survives.
	writeFileFixture(t, dir, "combined.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove view document")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	storedAt(server, "/api/views/my-view-id", "views/get_success.json")
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)
	server.OnPattern(http.MethodDelete, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "View")
	assert.Contains(t, output, "my-view-id")
	assert.Contains(t, output, "deleted")

	deleteReq := findRequest(server.Requests(), http.MethodDelete, "/api/views/my-view-id")
	require.NotNil(t, deleteReq, "expected a DELETE request for the view document removed from the surviving file")
}

// TestApply_Since_PrometheusRecordingRulePartialRemovalDeletesRecordingRule
// is a regression test for a bug where a PrometheusRule CRD losing its last
// recording rule (while an alert kept the CRD's identifier alive) produced
// no deletion at all: applyPrometheusRule simply stops calling
// ImportRecordingRule once the CRD has zero records left, so the recording
// rule created back when the file was still mixed was left stale in Dash0
// forever, and --since reported "no deletions" -- a false all-clear on a
// state that no longer matched git. The fix tracks recording-rule presence
// per identifier and treats a true -> false transition on a surviving CRD
// as a deletion of that recording rule -- a coarse presence/absence signal
// rather than a per-record diff, since Dash0 models a CRD's recording
// rules as a single server-side resource, not one per record.
func TestApply_Since_PrometheusRecordingRulePartialRemovalDeletesRecordingRule(t *testing.T) {
	testutil.SetupTestEnv(t)

	const ruleID = "f47ac10b-58cc-4372-a567-0e02b2c3d479"

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: mixed-rules
  labels:
    dash0.com/id: `+ruleID+`
spec:
  groups:
    - name: mixed-group
      interval: 1m
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
        - record: instance:cpu_usage:avg5m
          expr: avg without(cpu) (rate(node_cpu_seconds_total{mode!="idle"}[5m]))
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add mixed rules")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	// Remove the recording rule; the alert (and the CRD's shared identifier)
	// survives, so it is a plain update -- but the recording rule the CRD
	// no longer declares must still be deleted.
	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: mixed-rules
  labels:
    dash0.com/id: `+ruleID+`
spec:
  groups:
    - name: mixed-group
      interval: 1m
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove recording rule")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)
	// The recording rule lives at the CRD's id.
	server.On(http.MethodGet, apiPathRecordingRules+"/"+ruleID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   "recordingrules/get_success.json",
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodDelete, recordingRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Recording rule")
	assert.Contains(t, output, ruleID)
	assert.Contains(t, output, "deleted")

	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathRecordingRules+"/"+ruleID), "expected the dropped recording rule to be deleted")
	// The alert's id is not found, so apply creates it at that id.
	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathCheckRules+"/"+ruleID), "the surviving alert must still be written")
}

func TestApply_Since_UnresolvableRef(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add file")

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{"-f", dir, "--since", "totally-bogus-ref", "--experimental"})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "could not be resolved")
}

// setUpNonAncestorRefRepo builds a repo where "branch-a" (containing a View)
// diverges from "main" (which never merges it back in) — a stand-in for a
// force-pushed/rewritten history, the same construction
// TestClassifyRef_ResolvedNonAncestor uses. main also gets an unrelated
// Dashboard with no user-defined id, present only on main, so a plain create
// is expected regardless of what --since decides about the View.
func setUpNonAncestorRefRepo(t *testing.T) (dir, branchA string) {
	t.Helper()
	dir = t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")
	runGitCmd(t, dir, "commit", "-q", "--allow-empty", "-m", "initial")

	runGitCmd(t, dir, "checkout", "-q", "-b", "branch-a")
	writeFileFixture(t, dir, "assets/a.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: a\n  labels:\n    dash0.com/id: a-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "branch a commit")
	branchA = strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	runGitCmd(t, dir, "checkout", "-q", "main")
	writeFileFixture(t, dir, "assets/keep-dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: keep-dashboard
spec:
  display:
    name: Keep Dashboard
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "main commit")

	return dir, branchA
}

// TestApply_Since_NonAncestorRef_DeclinedDeletionDoesNotBlockCreates is a
// regression test for a bug where a declined (or unconfirmable)
// confirmation for a non-ancestor --since ref aborted the entire apply run
// before any document was processed — including ordinary creates/updates
// that have nothing to do with --since's ancestry check. The confirmation
// must gate only the deletion phase, after every other document has already
// gone through.
func TestApply_Since_NonAncestorRef_DeclinedDeletionDoesNotBlockCreates(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, branchA := setUpNonAncestorRefRepo(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)
	// No DELETE route registered for views: the decline must prevent any
	// delete call from ever being attempted.

	restore := confirmation.SetReaderForTest(strings.NewReader("n\n"))
	defer restore()

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", filepath.Join(dir, "assets"), "--since", branchA, "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr, "the run must still report a non-zero exit for the skipped deletion")
	assert.Contains(t, cmdErr.Error(), "not confirmed for deletion")
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "created", "the unrelated create must succeed despite the declined deletion confirmation")

	createReq := findRequest(server.Requests(), http.MethodPut, apiPathDashboards+"/")
	require.NotNil(t, createReq, "expected the unrelated dashboard to still be created")
	assert.Nil(t, findRequest(server.Requests(), http.MethodDelete, apiPathViews), "no delete call must be attempted once the ref confirmation is declined")
}

// TestApply_Since_NonAncestorRef_NoTerminalDoesNotBlockCreates mirrors
// TestApply_Since_NonAncestorRef_DeclinedDeletionDoesNotBlockCreates for the
// no-terminal-available case (stdin closed immediately, simulating a
// non-interactive CI run without --force) — it must fail the same way a
// decline does, not hang or silently proceed with deletions.
func TestApply_Since_NonAncestorRef_NoTerminalDoesNotBlockCreates(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, branchA := setUpNonAncestorRefRepo(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)

	restore := confirmation.SetReaderForTest(strings.NewReader(""))
	defer restore()

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", filepath.Join(dir, "assets"), "--since", branchA, "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "created", "the unrelated create must succeed even when the deletion confirmation can't be obtained")
	assert.Nil(t, findRequest(server.Requests(), http.MethodDelete, apiPathViews), "no delete call must be attempted when confirmation can't be obtained")
}

// TestApply_Since_NonAncestorRef_ForceDeletesAndWarnsOnce is a regression
// test for a bug where the non-ancestor warning was printed twice: once as
// part of the confirmation prompt (now removed — see the 4.5 deviation note
// in tasks.md), and again unconditionally at the top of applyDeletions. With
// --force set, the prompt is skipped entirely, so this specifically checks
// that a run which actually goes on to perform the deletion still only ever
// shows the warning once.
func TestApply_Since_NonAncestorRef_ForceDeletesAndWarnsOnce(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, branchA := setUpNonAncestorRefRepo(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	storedAt(server, "/api/views/a-id", "views/get_success.json")
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)
	server.OnPattern(http.MethodDelete, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", filepath.Join(dir, "assets"), "--since", branchA, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	var stdout string
	stderr := testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, stdout, "Dashboard")
	assert.Contains(t, stdout, "created")
	assert.Contains(t, stdout, "View")
	assert.Contains(t, stdout, "deleted")
	assert.Equal(t, 1, strings.Count(stderr, "not an ancestor of HEAD"), "the non-ancestor warning must be printed exactly once, not once for the prompt and once again in applyDeletions")

	deleteReq := findRequest(server.Requests(), http.MethodDelete, "/api/views/a-id")
	require.NotNil(t, deleteReq, "expected the view removed since branchA to be deleted with --force")
}

// TestApply_Since_AcceptNonAncestorRefWithoutForceStillPromptsPerAsset is a
// regression test for a bug where accepting a non-ancestor --since ref
// (e.g. after a force-push) was only possible via --force, which also
// silently skipped every per-asset deletion confirmation -- coupling two
// separate decisions ("is this doubtful ref okay to proceed with" and "run
// unattended, no prompts") into a single flag. --accept-non-ancestor-ref
// answers only the first question: the ref-acceptance prompt is skipped,
// but the per-asset deletion confirmation below it still fires.
func TestApply_Since_AcceptNonAncestorRefWithoutForceStillPromptsPerAsset(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, branchA := setUpNonAncestorRefRepo(t)

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	storedAt(server, "/api/views/a-id", "views/get_success.json")
	server.OnPattern(http.MethodGet, dashboardIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureDashboardsNotFound,
	})
	server.WithDashboardsUpdate(testutil.FixtureDashboardsImportSuccess)
	server.OnPattern(http.MethodDelete, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	// Only one answer ("y") is available on the fake reader. If
	// --accept-non-ancestor-ref failed to skip the ref-acceptance prompt,
	// that prompt would consume it, leaving the per-asset deletion prompt
	// below to hit EOF -- which ConfirmDestructiveOperation treats as an
	// error ("confirmation aborted: stdin closed"), not a silent decline.
	// require.NoError below would then fail, so this single answer is
	// enough to prove both prompts didn't compete for it.
	restore := confirmation.SetReaderForTest(strings.NewReader("y\n"))
	defer restore()

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", filepath.Join(dir, "assets"), "--since", branchA, "--accept-non-ancestor-ref", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "Dashboard")
	assert.Contains(t, output, "created")
	assert.Contains(t, output, "Are you sure you want to delete View", "the per-asset deletion prompt must still fire -- --accept-non-ancestor-ref only answers the ref-acceptance question")
	assert.Contains(t, output, "View")
	assert.Contains(t, output, "deleted")

	deleteReq := findRequest(server.Requests(), http.MethodDelete, "/api/views/a-id")
	require.NotNil(t, deleteReq, "expected the view removed since branchA to be deleted")
}

func TestApply_Since_DeclinedDeletionFailsCommand(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dashboard")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "dashboard.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove dashboard")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	// No DELETE route registered: the deletion must be declined before any
	// delete call is attempted.

	restore := confirmation.SetReaderForTest(strings.NewReader("n\n"))
	defer restore()

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "declined")
}

func TestApply_Since_DryRunPreviewDoesNotDelete(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dashboard")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "dashboard.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove dashboard")

	// No mock server at all: --dry-run --since must never make an API call.
	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{"-f", dir, "--since", before, "--dry-run", "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, fmt.Sprintf("pending due to --since '%s'", before))
	assert.Contains(t, output, "a1b2c3d4-5678-90ab-cdef-1234567890ab")
	assert.Contains(t, output, "Delete Dashboard")
}

// TestApply_Since_DryRunPreview_SingleFileTargetVanishedRendersFlat is a
// regression test for a bug where a single-*file* -f target that no longer
// exists on disk at all (as opposed to a directory) still rendered as if
// it were a multi-file directory scan: fromDirectory was forced true purely
// because os.Stat couldn't tell file from directory once the path was
// gone, so agent-mode JSON grouped the deletion under its git-recorded path
// instead of the literal -f argument, and text mode added a spurious "from
// N files" clause. Once computeDeletionPlan determines from git history
// that the vanished target was a file, not a directory, rendering must
// fall back to the flat, single-target shape.
func TestApply_Since_DryRunPreview_SingleFileTargetVanishedRendersFlat(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	target := filepath.Join(dir, "dashboard.yaml")
	writeFileFixture(t, dir, "dashboard.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Dashboard
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dashboard")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(target))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove dashboard")

	t.Run("text mode", func(t *testing.T) {
		cmd := newSinceTestCmd()
		cmd.SetArgs([]string{"-f", target, "--since", before, "--dry-run", "--experimental"})

		var cmdErr error
		output := testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})

		require.NoError(t, cmdErr)
		assert.NotContains(t, output, "from 1 file", "a single-file target has no per-document file count worth stating")
		assert.Contains(t, output, "Delete Dashboard")
	})

	t.Run("agent mode JSON", func(t *testing.T) {
		withAgentMode(t, true)

		cmd := newSinceTestCmd()
		cmd.SetArgs([]string{"-f", target, "--since", before, "--dry-run", "--experimental"})

		var cmdErr error
		output := testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})

		require.NoError(t, cmdErr)
		var out []dryRunFileJSON
		require.NoError(t, json.Unmarshal([]byte(output), &out))
		require.Len(t, out, 1)
		assert.Equal(t, target, out[0].Path, "a vanished single-file target must be keyed by the literal -f argument, not its git-recorded path")
	})
}

// TestApply_Since_DryRunPreview_SubdirectoryScopeGroupsConsistently is a
// regression test for a bug where a -f target that is a subdirectory of the
// repo (not the repo root) rendered a deletion under its repo-root-relative
// path while validated documents rendered under their -f-target-relative
// path -- producing inconsistent, mismatched file-path prefixing in the same
// listing (e.g. "keep.yaml" next to "dashboards/removed.yaml") instead of
// both files rendering on the same (-f-target-relative) basis.
func TestApply_Since_DryRunPreview_SubdirectoryScopeGroupsConsistently(t *testing.T) {
	testutil.SetupTestEnv(t)

	repoRoot := t.TempDir()
	runGitCmd(t, repoRoot, "init", "-q", "-b", "main")
	runGitCmd(t, repoRoot, "config", "user.email", "test@example.com")
	runGitCmd(t, repoRoot, "config", "user.name", "Test")
	runGitCmd(t, repoRoot, "config", "commit.gpgsign", "false")

	writeFileFixture(t, repoRoot, "dashboards/keep.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: keep-dashboard
  dash0Extensions:
    id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: Keep Dashboard
`)
	writeFileFixture(t, repoRoot, "dashboards/removed.yaml", `apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: removed-dashboard
  dash0Extensions:
    id: b2c3d4e5-6789-01bc-def0-234567890abc
spec:
  display:
    name: Removed Dashboard
`)
	runGitCmd(t, repoRoot, "add", "-A")
	runGitCmd(t, repoRoot, "commit", "-q", "-m", "add dashboards")
	before := strings.TrimSpace(runGitCmd(t, repoRoot, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(repoRoot, "dashboards", "removed.yaml")))
	runGitCmd(t, repoRoot, "add", "-A")
	runGitCmd(t, repoRoot, "commit", "-q", "-m", "remove dashboard")

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{"-f", filepath.Join(repoRoot, "dashboards"), "--since", before, "--dry-run", "--experimental"})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, "  keep.yaml\n")
	assert.Contains(t, output, "  removed.yaml\n")
	assert.NotContains(t, output, "dashboards/keep.yaml")
	assert.NotContains(t, output, "dashboards/removed.yaml")
}

// TestApply_Since_SLOIDOnlyDeletionWarns is the SLO analogue of the
// spam-filter warning below. SLO ids are server-assigned, so an id-only
// document first applied to an organization without that id took ImportSLO's
// POST fallback and the live SLO sits at an id the document never learned —
// deleting by the recorded id then misses it silently.
func TestApply_Since_SLOIDOnlyDeletionWarns(t *testing.T) {
	testutil.SetupTestEnv(t)

	const sloID = "slo_01k5vpx97efdnrkqan15b41k84"

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "slo.yaml", sinceSLODoc("    dash0.com/id: "+sloID+"\n"))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add slo")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "slo.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove slo")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	stderr := testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, stderr, "SLO \"checkout-availability\" ("+sloID+") was identified by dash0.com/id alone")
}

// TestApply_Since_SLOOriginDeletionDoesNotWarn confirms the warning above is
// precise: origin is never reassigned server-side, so it must not fire.
func TestApply_Since_SLOOriginDeletionDoesNotWarn(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "slo.yaml", sinceSLODoc("    dash0.com/origin: cli-roundtrip-origin\n"))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add slo")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "slo.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove slo")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, sloIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	stderr := testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr)
	assert.NotContains(t, stderr, "identified by dash0.com/id alone")
}

// runSinceTeamDeletion commits a team document with the given labels, removes
// it in a second commit, runs apply --since against the first, and returns
// stderr.
func runSinceTeamDeletion(t *testing.T, labels string) string {
	t.Helper()
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "team.yaml", "apiVersion: dash0.com/v1alpha1\nkind: Dash0Team\nmetadata:\n  name: backend-team\n  labels:\n"+labels+"spec:\n  display:\n    name: Backend Team\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add team")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "team.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove team")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, teamIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	stderr := testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})
	require.NoError(t, cmdErr)
	return stderr
}

// TestApply_Since_TeamIDOnlyDeletionWarns: a team that an earlier CLI version
// created by POST sits at a server-assigned id, which --since cannot find.
func TestApply_Since_TeamIDOnlyDeletionWarns(t *testing.T) {
	const teamID = "team_01k5vpx97efdnrkqan15b41k84"
	stderr := runSinceTeamDeletion(t, "    dash0.com/id: "+teamID+"\n")
	assert.Contains(t, stderr, "warning: team ")
	assert.Contains(t, stderr, "("+teamID+") was identified by dash0.com/id alone")
	assert.Contains(t, stderr, "an earlier dash0 version created by POST")
}

// TestApply_Since_TeamOriginDeletionDoesNotWarn confirms the team warning
// does not fire when the document carries an origin.
func TestApply_Since_TeamOriginDeletionDoesNotWarn(t *testing.T) {
	stderr := runSinceTeamDeletion(t, "    dash0.com/origin: backend-team\n")
	assert.NotContains(t, stderr, "identified by dash0.com/id alone")
}

// TestApply_Since_SpamFilterIDOnlyDeletionWarns: a spam filter that an earlier
// CLI version created by POST sits at a server-assigned id, which --since
// cannot find.
func TestApply_Since_SpamFilterIDOnlyDeletionWarns(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "filter.yaml", `apiVersion: v1alpha1
kind: Dash0SpamFilter
metadata:
  name: Drop noisy health checks
  labels:
    dash0.com/id: spam-id-only
spec:
  contexts:
    - log
  filter:
    - key: http.target
      operator: ends_with
      value: /healthz
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add spam filter")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "filter.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove spam filter")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.On(http.MethodDelete, "/api/spam-filters/spam-id-only", testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	stderr := testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, stderr, "spam filter \"Drop noisy health checks\" (spam-id-only) was identified by dash0.com/id alone")
	assert.Contains(t, stderr, "an earlier dash0 version created by POST")
}

// TestApply_Since_SpamFilterOriginDeletionDoesNotWarn confirms the warning
// above is precise: a spam filter identified by dash0.com/origin (which is
// never reassigned server-side) must not trigger it.
func TestApply_Since_SpamFilterOriginDeletionDoesNotWarn(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "filter.yaml", `apiVersion: v1alpha1
kind: Dash0SpamFilter
metadata:
  name: Drop noisy health checks
  labels:
    dash0.com/origin: spam-origin
spec:
  contexts:
    - log
  filter:
    - key: http.target
      operator: ends_with
      value: /healthz
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add spam filter")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "filter.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove spam filter")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.On(http.MethodDelete, "/api/spam-filters/spam-origin", testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	stderr := testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr)
	assert.NotContains(t, stderr, "identified by dash0.com/id alone", "an origin-identified spam filter's id is never reassigned, so no warning is needed")
}

// TestApply_Since_WholeCRDDeletionSpares_DeclaredCheckRule is a regression
// test for silent over-deletion: a whole-CRD deletion dispatches to the
// check-rule endpoint by identifier alone, dropping the (kind, identifier)
// keying used everywhere else, so a `kind: CheckRule` document still
// declaring that id was deleted right after phase 1 created it.
func TestApply_Since_WholeCRDDeletionSpares_DeclaredCheckRule(t *testing.T) {
	testutil.SetupTestEnv(t)

	const sharedID = "collision-id"

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: `+sharedID+`
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
`)
	// A plain CheckRule that happens to carry the same identifier string.
	writeFileFixture(t, dir, "checkrule.yaml", `apiVersion: dash0.com/v1alpha1
kind: CheckRule
id: `+sharedID+`
name: Standalone Rule
expression: up == 0
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add CRD and colliding check rule")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	// Remove only the CRD. checkrule.yaml survives and is applied in phase 1.
	require.NoError(t, os.Remove(filepath.Join(dir, "rules.yaml")))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove the CRD")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// The surviving document's check rule lives at the shared id.
	server.On(http.MethodGet, apiPathCheckRules+"/"+sharedID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureCheckRulesImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodDelete, recordingRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		Body:       map[string]any{},
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	require.NoError(t, cmdErr)

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathCheckRules+"/"+sharedID),
		"the surviving CheckRule document must still be applied in phase 1")
	assert.Nil(t, findRequest(server.Requests(), http.MethodDelete, apiPathCheckRules+"/"+sharedID),
		"the CRD's deletion must not delete a check rule the current contents still declare")
}

// TestApply_Since_CheckRuleDeletionSpares_DeclaredCRDsCheckRule covers the
// other direction: a removed `kind: CheckRule` whose id is where a surviving
// single-alert CRD's check rule lives, which phase 1 just upserted.
func TestApply_Since_CheckRuleDeletionSpares_DeclaredCRDsCheckRule(t *testing.T) {
	testutil.SetupTestEnv(t)

	const sharedID = "collision-id"

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	crd := `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: ` + sharedID + `
spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
`
	writeFileFixture(t, dir, "rules.yaml", crd)
	writeFileFixture(t, dir, "checkrule.yaml", `apiVersion: dash0.com/v1alpha1
kind: CheckRule
id: `+sharedID+`
name: Standalone Rule
expression: up == 0
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add CRD and colliding check rule")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	// The surviving CRD's check rule lives at the very id this would target.
	require.NoError(t, os.Remove(filepath.Join(dir, "checkrule.yaml")))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove the standalone check rule")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	// The surviving document's check rule lives at the shared id.
	server.On(http.MethodGet, apiPathCheckRules+"/"+sharedID, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   testutil.FixtureCheckRulesImportSuccess,
		Validator:  testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	require.NoError(t, cmdErr)

	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, apiPathCheckRules+"/"+sharedID),
		"the surviving CRD's alert must still be applied in phase 1")
	assert.Nil(t, findRequest(server.Requests(), http.MethodDelete, apiPathCheckRules+"/"+sharedID),
		"the removed CheckRule must not delete the surviving CRD's check rule at the same id")
}

// TestApply_Since_MultipleAlertDeletionsListCheckRulesOnce pins that the
// alert-deletion path lists check rules once per run rather than once per
// removed alert.
func TestApply_Since_MultipleAlertDeletionsListCheckRulesOnce(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: shared-id
spec:
  groups:
    - name: test-group
      rules:
        - alert: Survivor
          expr: up == 1
        - alert: DiskFull
          expr: disk > 0.9
        - alert: MemFull
          expr: mem > 0.9
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add rules with three alerts")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	// Drop two of the three alerts; the CRD (and its identifier) survives.
	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: shared-id
spec:
  groups:
    - name: test-group
      rules:
        - alert: Survivor
          expr: up == 1
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove two alerts")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)
	server.On(http.MethodGet, apiPathCheckRules, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body: []map[string]any{
			{"dataset": "default", "id": "disk-full-id", "name": "test-group - DiskFull"},
			{"dataset": "default", "id": "mem-full-id", "name": "test-group - MemFull"},
		},
		Validator: testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	require.NoError(t, cmdErr)

	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathCheckRules+"/disk-full-id"))
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathCheckRules+"/mem-full-id"))

	listings := 0
	for _, req := range server.Requests() {
		if req.Method == http.MethodGet && req.Path == apiPathCheckRules {
			listings++
		}
	}
	assert.Equal(t, 1, listings, "two removed alerts must share one check-rule listing")
}

// TestApply_Since_AlertDeletionSkipsForeignOwnedCheckRule pins that a
// same-named check rule owned by another system of record is left alone, and
// that the API's source field actually reaches the index.
func TestApply_Since_AlertDeletionSkipsForeignOwnedCheckRule(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: shared-id
spec:
  groups:
    - name: test-group
      rules:
        - alert: Survivor
          expr: up == 1
        - alert: DiskFull
          expr: disk > 0.9
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add rules with two alerts")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: test-rules
  labels:
    dash0.com/id: shared-id
spec:
  groups:
    - name: test-group
      rules:
        - alert: Survivor
          expr: up == 1
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove DiskFull")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)
	// The only check rule with that name is Terraform's.
	server.On(http.MethodGet, apiPathCheckRules, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body: []map[string]any{
			{"dataset": "default", "id": "terraform-owned-id", "name": "test-group - DiskFull", "source": "terraform"},
		},
		Validator: testutil.RequireHeaders,
	})
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	require.NoError(t, cmdErr)

	assert.Nil(t, findRequest(server.Requests(), http.MethodDelete, apiPathCheckRules+"/terraform-owned-id"),
		"a Terraform-managed check rule must never be deleted on behalf of an alert removed from -f")
}

// --since must resolve a removed aggregation by its dash0.com/origin label,
// or by its dash0.com/id when it has no origin, because apply writes an
// id-only aggregation at that id when the id exists.
func TestApply_Since_TimeSeriesAggregationDeletedByIdentifier(t *testing.T) {
	cases := []struct {
		name       string
		document   string
		deletePath string
	}{
		{"origin", tsaDoc, apiPathTimeSeriesAggs + "/http-server-request-duration"},
		{"id only", strings.Replace(tsaDoc, "dash0.com/origin: http-server-request-duration", "dash0.com/id: tsa-id", 1), apiPathTimeSeriesAggs + "/tsa-id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			dir := t.TempDir()
			runGitCmd(t, dir, "init", "-q", "-b", "main")
			runGitCmd(t, dir, "config", "user.email", "test@example.com")
			runGitCmd(t, dir, "config", "user.name", "Test")
			runGitCmd(t, dir, "config", "commit.gpgsign", "false")

			writeFileFixture(t, dir, "aggregation.yaml", tc.document)
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "add aggregation")
			before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

			require.NoError(t, os.Remove(filepath.Join(dir, "aggregation.yaml")))
			writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "remove aggregation")

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
				StatusCode: http.StatusNotFound,
				BodyFile:   testutil.FixtureViewsNotFound,
			})
			server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
			server.OnPattern(http.MethodGet, timeSeriesAggOriginPattern, testutil.MockResponse{
				StatusCode: http.StatusOK,
				Body:       map[string]any{"kind": "Dash0TimeSeriesAggregation", "metadata": map[string]any{"name": "http-server-request-duration"}},
				Validator:  testutil.RequireHeaders,
			})
			server.OnPattern(http.MethodDelete, timeSeriesAggOriginPattern, testutil.MockResponse{
				StatusCode: http.StatusOK,
				Body:       map[string]any{},
				Validator:  testutil.RequireHeaders,
			})

			cmd := newSinceTestCmd()
			cmd.SetArgs([]string{
				"-f", dir, "--since", before, "--force", "--experimental",
				"--api-url", server.URL, "--auth-token", testAuthToken,
			})

			var cmdErr error
			output := testutil.CaptureStdout(t, func() {
				cmdErr = cmd.Execute()
			})

			require.NoError(t, cmdErr)
			assert.Contains(t, output, "Time series aggregation")
			assert.Contains(t, output, "deleted")
			require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, tc.deletePath))
		})
	}
}

// The cross-dataset 400 must not be mistaken for "already gone". --since
// tolerates a 404 because an absent asset already matches the desired end
// state. An aggregation in another dataset does not, so reporting it as
// reconciled would put a false claim in a CI log.
func TestApply_Since_TimeSeriesAggregationWrongDatasetFailsRun(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "aggregation.yaml", tsaDoc)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add aggregation")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "aggregation.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove aggregation")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.OnPattern(http.MethodDelete, timeSeriesAggOriginPattern, testutil.MockResponse{
		StatusCode: http.StatusBadRequest,
		BodyFile:   "timeseriesaggregations/error_wrong_dataset.json",
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), "unique per organization")
}

// sinceDatasetRepo builds a repo where a dataset and a view were committed and
// the dataset document was then removed. It returns the repo dir and the ref
// from before the removal.
func sinceDatasetRepo(t *testing.T) (dir, before string) {
	t.Helper()
	dir = t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "dataset.yaml", "apiVersion: dash0.com/v1alpha1\nkind: Dash0Dataset\nmetadata:\n  name: Staging\n  labels:\n    dash0.com/id: staging\nspec: {}\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dataset")
	before = strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "dataset.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove dataset")
	return dir, before
}

func sinceDatasetServer(t *testing.T, deleteStatus int) *testutil.MockServer {
	t.Helper()
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	resp := testutil.MockResponse{StatusCode: deleteStatus, Body: map[string]any{}, Validator: testutil.RequireHeaders}
	if deleteStatus == http.StatusNotFound {
		resp = testutil.MockResponse{StatusCode: deleteStatus, BodyFile: testutil.FixtureDatasetsNotFound}
	}
	server.OnPattern(http.MethodDelete, datasetIDPattern, resp)
	return server
}

func runSinceDataset(t *testing.T, args []string) (output, stderr string, err error) {
	t.Helper()
	cmd := newSinceTestCmd()
	cmd.SetArgs(args)
	stderr = testutil.CaptureStderr(t, func() {
		output = testutil.CaptureStdout(t, func() {
			err = cmd.Execute()
		})
	})
	return output, stderr, err
}

// A dataset removed from git is deleted like any other kind, and the
// surviving documents are still applied.
func TestApply_Since_DeletesRemovedDataset(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, before := sinceDatasetRepo(t)
	server := sinceDatasetServer(t, http.StatusOK)

	output, _, err := runSinceDataset(t, []string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	require.NoError(t, err)
	assert.Contains(t, output, "View")
	assert.Contains(t, output, `Dataset "Staging" (staging) deleted`)
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathDatasets+"/staging"))
}

// A dataset the server no longer has is the desired end state, not a failure.
func TestApply_Since_RemovedDatasetAlreadyDeleted(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, before := sinceDatasetRepo(t)
	server := sinceDatasetServer(t, http.StatusNotFound)

	_, stderr, err := runSinceDataset(t, []string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	require.NoError(t, err)
	assert.Contains(t, stderr, "already deleted")
}

func TestApply_Since_DryRunListsRemovedDataset(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, before := sinceDatasetRepo(t)

	output, _, err := runSinceDataset(t, []string{"-f", dir, "--since", before, "--dry-run", "--experimental"})

	require.NoError(t, err)
	assert.Contains(t, output, "1 deletion pending")
	assert.Contains(t, output, `Delete Dataset "Staging" (staging)`)
}

// In agent mode a dataset deletion needs an explicit --force, as in
// `datasets delete`, and the refusal leaves the whole run untouched.
func TestApply_Since_AgentModeDatasetDeletionRequiresForce(t *testing.T) {
	testutil.SetupTestEnv(t)
	prev := agentmode.Enabled
	agentmode.Enabled = true
	t.Cleanup(func() { agentmode.Enabled = prev })
	dir, before := sinceDatasetRepo(t)
	server := sinceDatasetServer(t, http.StatusOK)

	_, _, err := runSinceDataset(t, []string{
		"-f", dir, "--since", before, "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires --force when run in agent mode")
	assert.Empty(t, server.Requests())
}

func TestApply_Since_AgentModeDatasetDeletionWithForce(t *testing.T) {
	testutil.SetupTestEnv(t)
	prev := agentmode.Enabled
	agentmode.Enabled = true
	t.Cleanup(func() { agentmode.Enabled = prev })
	dir, before := sinceDatasetRepo(t)
	server := sinceDatasetServer(t, http.StatusOK)

	_, _, err := runSinceDataset(t, []string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	require.NoError(t, err)
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathDatasets+"/staging"))
}

// Assets live inside a dataset, and the API ignores an asset delete in a deleted dataset,
// so a removed dataset must be deleted after the removed assets, whatever the kind order.
func TestApply_Since_DeletesDatasetAfterRemovedAssets(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")
	writeFileFixture(t, dir, "dataset.yaml", "apiVersion: dash0.com/v1alpha1\nkind: Dash0Dataset\nmetadata:\n  name: Staging\n  labels:\n    dash0.com/id: staging\nspec: {}\n")
	writeFileFixture(t, dir, "view.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: gone\n  labels:\n    dash0.com/id: gone-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dataset and view")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))
	require.NoError(t, os.Remove(filepath.Join(dir, "dataset.yaml")))
	require.NoError(t, os.Remove(filepath.Join(dir, "view.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove dataset and view")

	server := sinceDatasetServer(t, http.StatusOK)
	server.OnPattern(http.MethodDelete, viewIDPattern, testutil.MockResponse{StatusCode: http.StatusOK, Body: map[string]any{}, Validator: testutil.RequireHeaders})

	_, _, err := runSinceDataset(t, []string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	require.NoError(t, err)
	viewDelete, datasetDelete := -1, -1
	for i, req := range server.Requests() {
		switch {
		case req.Method == http.MethodDelete && strings.HasPrefix(req.Path, apiPathViews+"/"):
			viewDelete = i
		case req.Method == http.MethodDelete && strings.HasPrefix(req.Path, apiPathDatasets+"/"):
			datasetDelete = i
		}
	}
	require.NotEqual(t, -1, viewDelete, "the removed view must be deleted")
	require.NotEqual(t, -1, datasetDelete, "the removed dataset must be deleted")
	assert.Less(t, viewDelete, datasetDelete, "the dataset must be deleted after the view")
}

// A dataset that names its slug in spec.slug instead of the label is still tracked, so removing it
// from git deletes it instead of failing with "no identifier".
func TestApply_Since_DeletesRemovedDatasetNamedBySpecSlug(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")
	writeFileFixture(t, dir, "dataset.yaml", "apiVersion: dash0.com/v1alpha1\nkind: Dash0Dataset\nmetadata:\n  name: Staging\nspec:\n  slug: staging\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dataset")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))
	require.NoError(t, os.Remove(filepath.Join(dir, "dataset.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove dataset")
	server := sinceDatasetServer(t, http.StatusOK)

	output, _, err := runSinceDataset(t, []string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	require.NoError(t, err)
	assert.Contains(t, output, `Dataset "Staging" (staging) deleted`)
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathDatasets+"/staging"))
}

func TestApply_Since_DeletesRemovedSkill(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "skill.yaml", "kind: Dash0Skill\nmetadata:\n  labels:\n    dash0.com/origin: dash0-cli_triage\nspec:\n  files:\n    - relativePath: SKILL.md\n      content: \"---\\nname: triage\\ndescription: d\\n---\\nBody.\\n\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add skill")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "skill.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove skill")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.On(http.MethodDelete, "/api/agent0/custom-skills/dash0-cli_triage", testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, `Agent0 skill "triage" (dash0-cli_triage) deleted`)
	del := findRequest(server.Requests(), http.MethodDelete, "/api/agent0/custom-skills/dash0-cli_triage")
	require.NotNil(t, del)
	assert.NotContains(t, del.Query, "dataset=", "skills are org-level and must not carry a dataset query parameter")
}

func TestApply_Since_RemovedAwsMetricScrapeConfigIsCleared(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "scrape-config.yaml", awsScrapeConfigDoc)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add scrape config")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "scrape-config.yaml")))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove scrape config")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodDelete, apiPathAwsScrapeConfig, testutil.MockResponse{
		StatusCode:  http.StatusNoContent,
		ContentType: "text/plain",
		Validator:   testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, `AWS metric scrape config "production-account" (`+awsScrapeIntegrationID+`) cleared`)
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, apiPathAwsScrapeConfig))
}

// Removing the file never removes forwarding: --since deletes with keep.
func TestApply_Since_RemovedAwsLogGroupPolicyIsDeletedWithKeep(t *testing.T) {
	cases := map[string]struct {
		stored     string
		wantDelete string
	}{
		"active policy": {stored: "awsloggrouppolicies/get_active.json", wantDelete: "disposition=keep&expectedRevision=3"},
		// Repeating the keep restarts a cleanup that failed to start.
		"policy deleted with keep": {stored: "awsloggrouppolicies/get_deleted.json", wantDelete: "disposition=keep&expectedRevision=4"},
		// A keep would cancel the pending remove.
		"policy deleted with remove": {stored: "awsloggrouppolicies/get_deleted_remove.json"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			dir := t.TempDir()
			runGitCmd(t, dir, "init", "-q", "-b", "main")
			runGitCmd(t, dir, "config", "user.email", "test@example.com")
			runGitCmd(t, dir, "config", "user.name", "Test")
			runGitCmd(t, dir, "config", "commit.gpgsign", "false")

			writeFileFixture(t, dir, "policy.yaml", awsLogGroupPolicyDoc)
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "add policy")
			before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

			require.NoError(t, os.Remove(filepath.Join(dir, "policy.yaml")))
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "remove policy")

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.On(http.MethodGet, apiPathAwsLogGroupPolicy, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: tc.stored, Validator: testutil.RequireHeaders})
			server.On(http.MethodDelete, apiPathAwsLogGroupPolicy, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "awsloggrouppolicies/get_deleted.json", Validator: testutil.RequireHeaders})

			cmd := newSinceTestCmd()
			cmd.SetArgs([]string{
				"-f", dir, "--since", before, "--force", "--experimental",
				"--api-url", server.URL, "--auth-token", testAuthToken,
			})

			var cmdErr error
			var output string
			stderr := testutil.CaptureStderr(t, func() {
				output = testutil.CaptureStdout(t, func() {
					cmdErr = cmd.Execute()
				})
			})

			require.NoError(t, cmdErr)
			del := findRequest(server.Requests(), http.MethodDelete, apiPathAwsLogGroupPolicy)
			if tc.stored != "awsloggrouppolicies/get_active.json" {
				assert.Contains(t, stderr, "was already deleted")
				assert.NotContains(t, output, "deleted")
			} else {
				assert.Contains(t, output, "deleted")
			}
			if tc.wantDelete == "" {
				assert.Nil(t, del)
				return
			}
			require.NotNil(t, del)
			assert.Equal(t, tc.wantDelete, del.Query)
		})
	}
}

func TestApply_Since_DeletesRemovedEval(t *testing.T) {
	testutil.SetupTestEnv(t)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "eval.yaml", "kind: Dash0GenerativeAiEvaluation\nmetadata:\n  name: relevance\n  labels:\n    dash0.com/origin: dash0-cli_relevance\nspec:\n  display:\n    name: Answer relevance\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add eval")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "eval.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove eval")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.On(http.MethodDelete, "/api/generative-ai-evaluations/dash0-cli_relevance", testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken, "--dataset", "staging",
	})

	var cmdErr error
	var output string
	stderr := testutil.CaptureStderr(t, func() {
		output = testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr)
	assert.Contains(t, output, `Eval "Answer relevance" (dash0-cli_relevance) deleted`)
	assert.NotContains(t, stderr, "identified by dash0.com/id alone", "an origin-keyed eval needs no warning")
	del := findRequest(server.Requests(), http.MethodDelete, "/api/generative-ai-evaluations/dash0-cli_relevance")
	require.NotNil(t, del)
	assert.Contains(t, del.Query, "dataset=staging", "evals are dataset-scoped")
}

func TestApply_Since_DeletesRemovedSignalToMetricsRule(t *testing.T) {
	for _, tc := range []struct {
		name        string
		label       string
		identifier  string
		wantWarning bool
	}{
		{name: "by origin", label: "dash0.com/origin: dash0-cli_checkout-errors", identifier: "dash0-cli_checkout-errors"},
		{name: "by id alone warns", label: "dash0.com/id: 7c1e2a4b", identifier: "7c1e2a4b", wantWarning: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)

			dir := t.TempDir()
			runGitCmd(t, dir, "init", "-q", "-b", "main")
			runGitCmd(t, dir, "config", "user.email", "test@example.com")
			runGitCmd(t, dir, "config", "user.name", "Test")
			runGitCmd(t, dir, "config", "commit.gpgsign", "false")

			writeFileFixture(t, dir, "rule.yaml", "kind: Dash0SignalToMetrics\nmetadata:\n  name: checkout-errors\n  labels:\n    "+tc.label+"\nspec:\n  display:\n    name: Checkout error logs\n")
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "add rule")
			before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

			require.NoError(t, os.Remove(filepath.Join(dir, "rule.yaml")))
			writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "remove rule")

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
				StatusCode: http.StatusNotFound,
				BodyFile:   testutil.FixtureViewsNotFound,
			})
			server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
			deletePath := "/api/signal-to-metrics/" + tc.identifier
			// --since reads an id-only rule at its id before it deletes there.
			server.On(http.MethodGet, deletePath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "signaltometricsrules/get_success.json", Validator: testutil.RequireHeaders})
			server.On(http.MethodDelete, deletePath, testutil.MockResponse{
				StatusCode: http.StatusOK,
				Body:       map[string]any{},
				Validator:  testutil.RequireHeaders,
			})

			cmd := newSinceTestCmd()
			cmd.SetArgs([]string{
				"-f", dir, "--since", before, "--force", "--experimental", "--dataset", "staging",
				"--api-url", server.URL, "--auth-token", testAuthToken,
			})

			var cmdErr error
			var output string
			stderr := testutil.CaptureStderr(t, func() {
				output = testutil.CaptureStdout(t, func() {
					cmdErr = cmd.Execute()
				})
			})

			require.NoError(t, cmdErr)
			assert.Contains(t, output, `Signal-to-metrics rule "Checkout error logs" (`+tc.identifier+`) deleted`)
			del := findRequest(server.Requests(), http.MethodDelete, deletePath)
			require.NotNil(t, del)
			assert.Contains(t, del.Query, "dataset=staging", "signal-to-metrics rules are dataset-scoped")
			if tc.wantWarning {
				assert.Contains(t, stderr, "identified by dash0.com/id alone")
			} else {
				assert.NotContains(t, stderr, "identified by dash0.com/id alone")
			}
		})
	}
}

// samplingSinceRepo commits a sampling rule document with the given label,
// then removes it and adds a view, and returns the repository and the commit
// before the removal.
func samplingSinceRepo(t *testing.T, label string) (dir, before string) {
	t.Helper()
	dir = t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rule.yaml", "kind: Dash0Sampling\nmetadata:\n  name: checkout-errors\n  labels:\n    "+label+
		"\n    custom:\n      team: checkout\nspec:\n  display:\n    name: Keep checkout errors\n  enabled: false\n  conditions:\n    kind: error\n    spec: {}\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add rule")
	before = strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	require.NoError(t, os.Remove(filepath.Join(dir, "rule.yaml")))
	writeFileFixture(t, dir, "keep.yaml", "apiVersion: dash0.com/v1alpha1\nkind: View\nmetadata:\n  name: keep\n  labels:\n    dash0.com/id: keep-id\nspec:\n  query: \"true\"\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove rule")
	return dir, before
}

func TestApply_Since_DeletesRemovedSamplingRule(t *testing.T) {
	for _, tc := range []struct {
		name        string
		label       string
		identifier  string
		wantWarning bool
	}{
		{name: "by origin", label: "dash0.com/origin: dash0-cli_checkout-errors", identifier: "dash0-cli_checkout-errors"},
		{name: "by id alone warns", label: "dash0.com/id: 4b7e2d91-3c5a-4f08-9e61-2a8d7c4f1b35", identifier: "4b7e2d91-3c5a-4f08-9e61-2a8d7c4f1b35", wantWarning: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir, before := samplingSinceRepo(t, tc.label)

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
				StatusCode: http.StatusNotFound,
				BodyFile:   testutil.FixtureViewsNotFound,
			})
			server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
			deletePath := "/api/sampling-rules/" + tc.identifier
			// --since reads an id-only rule at its id before it deletes there.
			server.On(http.MethodGet, deletePath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "samplingrules/get_success.json", Validator: testutil.RequireHeaders})
			server.On(http.MethodDelete, deletePath, testutil.MockResponse{StatusCode: http.StatusOK, Validator: testutil.RequireHeaders})

			cmd := newSinceTestCmd()
			cmd.SetArgs([]string{
				"-f", dir, "--since", before, "--force", "--experimental", "--dataset", "staging",
				"--api-url", server.URL, "--auth-token", testAuthToken,
			})

			var cmdErr error
			var output string
			stderr := testutil.CaptureStderr(t, func() {
				output = testutil.CaptureStdout(t, func() {
					cmdErr = cmd.Execute()
				})
			})

			require.NoError(t, cmdErr)
			assert.Contains(t, output, `Sampling rule "Keep checkout errors" (`+tc.identifier+`) deleted`)
			del := findRequest(server.Requests(), http.MethodDelete, deletePath)
			require.NotNil(t, del)
			assert.Contains(t, del.Query, "dataset=staging", "sampling rules are dataset-scoped")
			if tc.wantWarning {
				assert.Contains(t, stderr, "identified by dash0.com/id alone")
			} else {
				assert.NotContains(t, stderr, "identified by dash0.com/id alone")
			}
		})
	}
}

// In agent mode a sampling rule deletion needs an explicit --force, as in
// `sampling-rules delete`, and the refusal leaves the whole run untouched.
func TestApply_Since_AgentModeSamplingRuleDeletionRequiresForce(t *testing.T) {
	testutil.SetupTestEnv(t)
	prev := agentmode.Enabled
	agentmode.Enabled = true
	t.Cleanup(func() { agentmode.Enabled = prev })
	dir, before := samplingSinceRepo(t, "dash0.com/origin: dash0-cli_checkout-errors")
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--experimental", "--dataset", "staging",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})
	var cmdErr error
	testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
	})

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), `deleting Sampling rule "dash0-cli_checkout-errors" with --since requires --force when run in agent mode`)
	assert.Empty(t, server.Requests())
}

// The rule exists in another dataset, so the delete must fail instead of
// counting as already gone.
func TestApply_Since_SamplingRuleInAnotherDatasetFails(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, before := samplingSinceRepo(t, "dash0.com/origin: dash0-cli_checkout-errors")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, viewIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureViewsNotFound,
	})
	server.WithViewsUpdate(testutil.FixtureViewsImportSuccess)
	server.On(http.MethodDelete, "/api/sampling-rules/dash0-cli_checkout-errors", testutil.MockResponse{
		StatusCode: http.StatusBadRequest,
		BodyFile:   "samplingrules/error_wrong_dataset.json",
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental", "--dataset", "staging",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})

	var cmdErr error
	_ = testutil.CaptureStderr(t, func() {
		_ = testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.Error(t, cmdErr)
	assert.Contains(t, cmdErr.Error(), `sampling rule "dash0-cli_checkout-errors" already exists in another dataset`)
}

// A routed document with both labels is written at its dash0.com/id when that
// asset exists, else at its origin, so removing the file must delete it where
// apply wrote it, never at the other key.
func TestApply_Since_DocumentWithOriginAndIDDeletesWhereApplyWrote(t *testing.T) {
	const (
		origin = "dash0-cli_checkout"
		id     = "a1b2c3d4-5678-90ab-cdef-1234567890ab"
	)
	labels := "  labels:\n    dash0.com/id: " + id + "\n    dash0.com/origin: " + origin + "\n"
	for _, kind := range []struct {
		name     string
		document string
		apiPath  string
		found    testutil.MockResponse
	}{
		{"dashboard", "apiVersion: dash0.com/v1alpha1\nkind: Dashboard\nmetadata:\n  name: checkout\n" + labels + "spec:\n  display:\n    name: Checkout\n",
			apiPathDashboards, testutil.MockResponse{BodyFile: testutil.FixtureDashboardsImportSuccess}},
		{"notification channel", "apiVersion: dash0.com/v1alpha1\nkind: Dash0NotificationChannel\nmetadata:\n  name: checkout\n" + labels + "spec:\n  type: slack\n",
			apiPathNotificationChannels, testutil.MockResponse{BodyFile: testutil.FixtureNotificationChannelsGetSuccess}},
		{"time series aggregation", "kind: Dash0TimeSeriesAggregation\nmetadata:\n  name: checkout\n" + labels + "spec:\n  enabled: true\n",
			apiPathTimeSeriesAggs, testutil.MockResponse{Body: map[string]any{"kind": "Dash0TimeSeriesAggregation", "metadata": map[string]any{"name": "checkout"}}}},
		{"team", "apiVersion: dash0.com/v1alpha1\nkind: Dash0Team\nmetadata:\n  name: checkout\n" + labels + "spec:\n  display:\n    name: Checkout\n",
			"/api/teams", testutil.MockResponse{BodyFile: testutil.FixtureTeamsGetSuccess}},
		{"spam filter", "apiVersion: v1alpha2\nkind: Dash0SpamFilter\nmetadata:\n  name: checkout\n" + labels + "spec:\n  context: log\n",
			"/api/spam-filters", testutil.MockResponse{BodyFile: testutil.FixtureSpamFiltersGetSuccess}},
	} {
		idPath, originPath := kind.apiPath+"/"+id, kind.apiPath+"/"+origin
		for _, tt := range []struct {
			name        string
			idStatus    int
			wantDeleted string
		}{
			{"id found deletes at the id", http.StatusOK, idPath},
			{"id not found deletes at the origin", http.StatusNotFound, originPath},
		} {
			t.Run(kind.name+"/"+tt.name, func(t *testing.T) {
				testutil.SetupTestEnv(t)

				dir := t.TempDir()
				runGitCmd(t, dir, "init", "-q", "-b", "main")
				runGitCmd(t, dir, "config", "user.email", "test@example.com")
				runGitCmd(t, dir, "config", "user.name", "Test")
				runGitCmd(t, dir, "config", "commit.gpgsign", "false")

				writeFileFixture(t, dir, "asset.yaml", kind.document)
				runGitCmd(t, dir, "add", "-A")
				runGitCmd(t, dir, "commit", "-q", "-m", "add asset")
				before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

				require.NoError(t, os.Remove(filepath.Join(dir, "asset.yaml")))
				runGitCmd(t, dir, "add", "-A")
				runGitCmd(t, dir, "commit", "-q", "-m", "remove asset")

				server := testutil.NewMockServer(t, testutil.FixturesDir())
				lookup := kind.found
				if tt.idStatus == http.StatusNotFound {
					lookup = testutil.MockResponse{Body: map[string]any{"error": "not found"}}
				}
				lookup.StatusCode, lookup.Validator = tt.idStatus, testutil.RequireHeaders
				server.On(http.MethodGet, idPath, lookup)
				for _, path := range []string{idPath, originPath} {
					server.On(http.MethodDelete, path, testutil.MockResponse{
						StatusCode: http.StatusOK,
						Body:       map[string]any{},
						Validator:  testutil.RequireHeaders,
					})
				}

				cmd := newSinceTestCmd()
				cmd.SetArgs([]string{
					"-f", dir, "--since", before, "--force", "--experimental",
					"--api-url", server.URL, "--auth-token", testAuthToken,
				})

				var cmdErr error
				_ = testutil.CaptureStderr(t, func() {
					testutil.CaptureStdout(t, func() {
						cmdErr = cmd.Execute()
					})
				})

				require.NoError(t, cmdErr)
				var deletes []string
				for _, request := range server.Requests() {
					if request.Method == http.MethodDelete {
						deletes = append(deletes, request.Path)
					}
				}
				assert.Equal(t, []string{tt.wantDeleted}, deletes)
			})
		}
	}
}

// idRequired reports a kind whose id is required, so no document of it is
// written at its inferred origin for lack of an id, and --since deletes it at
// its id.
func (k routedKind) idRequired() bool {
	return k.cases != nil
}

// A routed document with only a dash0.com/id was created by its inferred
// origin when the id was not found, or at the id for kinds that create an id
// that is not found at that id. Removing the file must delete it there.
func TestApply_Since_DocumentWithOnlyIDDeletesWhereApplyWrote(t *testing.T) {
	const id = "a1b2c3d4-5678-90ab-cdef-1234567890ab"
	for kind, spec := range routedKinds {
		if spec.idRequired() {
			continue
		}
		inferred := inferredOrigin(kind, spec)
		fixture, writeResponse := routedFixtures(t, spec)
		for _, tt := range []struct {
			name       string
			idFound    bool
			idFails    bool
			wantDelete string
		}{
			{"id not found deletes at the inferred origin", false, false, "DELETE " + inferred},
			{"id found deletes at the id", true, false, "DELETE " + id},
			{"id read fails deletes nothing", false, true, ""},
		} {
			t.Run(kind+"/"+tt.name, func(t *testing.T) {
				testutil.SetupTestEnv(t)
				if spec.originIsID {
					tt.wantDelete = "DELETE " + id
				}

				dir := t.TempDir()
				runGitCmd(t, dir, "init", "-q", "-b", "main")
				runGitCmd(t, dir, "config", "user.email", "test@example.com")
				runGitCmd(t, dir, "config", "user.name", "Test")
				runGitCmd(t, dir, "config", "commit.gpgsign", "false")

				writeFileFixture(t, dir, "asset.yaml", spec.document("  labels:\n    dash0.com/id: "+id+"\n"))
				runGitCmd(t, dir, "add", "-A")
				runGitCmd(t, dir, "commit", "-q", "-m", "add asset")
				before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

				require.NoError(t, os.Remove(filepath.Join(dir, "asset.yaml")))
				runGitCmd(t, dir, "add", "-A")
				runGitCmd(t, dir, "commit", "-q", "-m", "remove asset")

				stored := map[string][]byte{inferred: storedAsset(t, fixture, spec, inferred, inferred)}
				if tt.idFound {
					stored[id] = storedAsset(t, fixture, spec, id, "")
				}
				if tt.idFails {
					stored[id] = nil
				}
				server := testutil.NewMockServer(t, testutil.FixturesDir())
				requests := serveRouted(server, spec, stored, writeResponse)

				cmd := newSinceTestCmd()
				cmd.SetArgs([]string{
					"-f", dir, "--since", before, "--force", "--experimental",
					"--api-url", server.URL, "--auth-token", testAuthToken,
				})

				var cmdErr error
				_ = testutil.CaptureStderr(t, func() {
					testutil.CaptureStdout(t, func() {
						cmdErr = cmd.Execute()
					})
				})

				var deletes []string
				for _, request := range *requests {
					if strings.HasPrefix(request.line, http.MethodDelete) {
						deletes = append(deletes, request.line)
					}
				}
				// A check rule is deleted at its id without a read, so a failed
				// read cannot stop it.
				if tt.idFails && !spec.originIsID {
					require.Error(t, cmdErr)
					assert.Empty(t, deletes)
					return
				}
				require.NoError(t, cmdErr)
				assert.Equal(t, []string{tt.wantDelete}, deletes)
			})
		}
	}
}

// A failed read by id cannot tell where apply wrote the asset, so --since must
// stop instead of guessing a key to delete at. Kinds that create an id that
// is not found at that id need no read: the delete goes to the id.
func TestApply_Since_DocumentWithOnlyIDStopsWhenTheReadFails(t *testing.T) {
	const id = "a1b2c3d4-5678-90ab-cdef-1234567890ab"
	for kind, spec := range routedKinds {
		if spec.idRequired() {
			continue
		}
		for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
			t.Run(fmt.Sprintf("%s/%d", kind, status), func(t *testing.T) {
				testutil.SetupTestEnv(t)
				t.Setenv("DASH0_MAX_RETRIES", "0")

				dir := t.TempDir()
				runGitCmd(t, dir, "init", "-q", "-b", "main")
				runGitCmd(t, dir, "config", "user.email", "test@example.com")
				runGitCmd(t, dir, "config", "user.name", "Test")
				runGitCmd(t, dir, "config", "commit.gpgsign", "false")
				writeFileFixture(t, dir, "asset.yaml", spec.document("  labels:\n    dash0.com/id: "+id+"\n"))
				runGitCmd(t, dir, "add", "-A")
				runGitCmd(t, dir, "commit", "-q", "-m", "add asset")
				before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))
				require.NoError(t, os.Remove(filepath.Join(dir, "asset.yaml")))
				runGitCmd(t, dir, "add", "-A")
				runGitCmd(t, dir, "commit", "-q", "-m", "remove asset")

				var deletes []string
				server := testutil.NewMockServer(t, testutil.FixturesDir())
				server.OnDefault(func(w http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodDelete {
						deletes = append(deletes, r.URL.Path)
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)
					_, _ = w.Write([]byte(`{"error":{"code":` + strconv.Itoa(status) + `,"message":"denied"}}`))
				})

				cmd := newSinceTestCmd()
				cmd.SetArgs([]string{
					"-f", dir, "--since", before, "--force", "--experimental",
					"--api-url", server.URL, "--auth-token", testAuthToken,
				})

				var cmdErr error
				_ = testutil.CaptureStderr(t, func() {
					testutil.CaptureStdout(t, func() {
						cmdErr = cmd.Execute()
					})
				})

				require.Error(t, cmdErr)
				if spec.originIsID {
					for _, path := range deletes {
						assert.True(t, strings.HasSuffix(path, "/"+id), path)
					}
					return
				}
				assert.Empty(t, deletes)
			})
		}
	}
}

// A file that keeps its name but drops its dash0.com/id, changes it to an id
// that is not found, or pins the inferred origin, is applied at the inferred
// origin, so --since must not delete there. Kinds that create an id that is
// not found at that id wrote the old document at its id, so --since deletes
// there, and the changed id is written at itself.
func TestApply_Since_RoutedDocumentThatDropsItsIDKeepsTheInferredOrigin(t *testing.T) {
	const id = "a1b2c3d4-5678-90ab-cdef-1234567890ab"
	const otherID = "b2c3d4e5-6789-01bc-def0-234567890abc"
	for kind, spec := range routedKinds {
		if spec.idRequired() {
			continue
		}
		inferred := inferredOrigin(kind, spec)
		fixture, writeResponse := routedFixtures(t, spec)
		for _, current := range []struct {
			name   string
			labels string
		}{
			{"drops the id", ""},
			{"changes the id", "  labels:\n    dash0.com/id: " + otherID + "\n"},
			{"pins the inferred origin", "  labels:\n    dash0.com/origin: " + inferred + "\n"},
		} {
			dir := t.TempDir()
			runGitCmd(t, dir, "init", "-q", "-b", "main")
			runGitCmd(t, dir, "config", "user.email", "test@example.com")
			runGitCmd(t, dir, "config", "user.name", "Test")
			runGitCmd(t, dir, "config", "commit.gpgsign", "false")
			writeFileFixture(t, dir, "asset.yaml", spec.document("  labels:\n    dash0.com/id: "+id+"\n"))
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "add asset")
			before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))
			writeFileFixture(t, dir, "asset.yaml", spec.document(current.labels))
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", current.name)

			for _, tt := range []struct {
				name        string
				idFound     bool
				wantDeletes []string
			}{
				{"id not found deletes nothing", false, nil},
				{"id found deletes at the id", true, []string{"DELETE " + id}},
			} {
				t.Run(kind+"/"+current.name+"/"+tt.name, func(t *testing.T) {
					testutil.SetupTestEnv(t)
					written := "PUT " + inferred
					if spec.originIsID {
						tt.wantDeletes = []string{"DELETE " + id}
						if current.name == "changes the id" {
							written = "PUT " + otherID
						}
					}
					stored := map[string][]byte{inferred: storedAsset(t, fixture, spec, inferred, inferred)}
					if tt.idFound {
						stored[id] = storedAsset(t, fixture, spec, id, "")
					}
					server := testutil.NewMockServer(t, testutil.FixturesDir())
					requests := serveRouted(server, spec, stored, writeResponse)

					cmd := newSinceTestCmd()
					cmd.SetArgs([]string{
						"-f", dir, "--since", before, "--force", "--experimental",
						"--api-url", server.URL, "--auth-token", testAuthToken,
					})
					var cmdErr error
					_ = testutil.CaptureStderr(t, func() {
						testutil.CaptureStdout(t, func() {
							cmdErr = cmd.Execute()
						})
					})

					require.NoError(t, cmdErr)
					var writes []string
					for _, request := range *requests {
						if !strings.HasPrefix(request.line, http.MethodGet) {
							writes = append(writes, request.line)
						}
					}
					assert.Equal(t, append([]string{written}, tt.wantDeletes...), writes)
				})
			}
		}
	}
}

// A PersesDashboard is applied as a Dashboard, so a file that turns an id-only
// Dashboard into a PersesDashboard of the same name keeps its inferred origin.
func TestApply_Since_DashboardRewrittenAsPersesDashboardKeepsTheInferredOrigin(t *testing.T) {
	const id = "a1b2c3d4-5678-90ab-cdef-1234567890ab"
	spec := routedKinds["dashboard"]
	inferred := inferredOrigin("dashboard", spec)
	fixture, writeResponse := routedFixtures(t, spec)

	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")
	writeFileFixture(t, dir, "asset.yaml", spec.document("  labels:\n    dash0.com/id: "+id+"\n"))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add dashboard")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))
	writeFileFixture(t, dir, "asset.yaml", "apiVersion: perses.dev/v1alpha1\nkind: PersesDashboard\nmetadata:\n  name: checkout\nspec:\n  display:\n    name: checkout\n  duration: 5m\n  panels: {}\n")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "convert to perses")

	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	requests := serveRouted(server, spec, map[string][]byte{inferred: storedAsset(t, fixture, spec, inferred, inferred)}, writeResponse)

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})
	var cmdErr error
	_ = testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})

	require.NoError(t, cmdErr)
	var writes []string
	for _, request := range *requests {
		if !strings.HasPrefix(request.line, http.MethodGet) {
			writes = append(writes, request.line)
		}
	}
	assert.Equal(t, []string{"PUT " + inferred}, writes)
}

// storedAt makes the asset at path exist, so --since deletes it at that id
// instead of falling back to the origin apply writes by when the id is not
// found.
func storedAt(server *testutil.MockServer, path, fixture string) {
	server.On(http.MethodGet, path, testutil.MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  testutil.RequireHeaders,
	})
}

// A removed multi-alert CRD with a dash0.com/id is deleted at its per-alert
// ids, found or not, because apply writes each alert at its id. The CRD's
// literal id is always deleted too, for the check rule that CLI versions
// before the per-alert ids wrote there. A CRD that drops its id counts as
// removed, because apply wrote it at the ids before.
func TestApply_Since_PrometheusRuleWholeCRDDeletion_DeletesAtTheIDs(t *testing.T) {
	const crdBody = `spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
        - alert: DiskFull
          expr: disk > 0.9
`
	atTheIDs := []string{"app-rules", "app-rules--test-group-higherrorrate", "app-rules--test-group-diskfull"}
	tests := []struct {
		name        string
		labels      string
		keepCRD     bool
		keptCRDBody string
		foundIDs    []string
	}{
		{
			name:   "id only",
			labels: "    dash0.com/id: app-rules\n",
		},
		{
			name:   "id and origin",
			labels: "    dash0.com/id: app-rules\n    dash0.com/origin: app-origin\n",
		},
		{
			name:     "id only, one alert found",
			labels:   "    dash0.com/id: app-rules\n",
			foundIDs: []string{"app-rules--test-group-higherrorrate"},
		},
		{
			name:    "id dropped",
			labels:  "    dash0.com/id: app-rules\n",
			keepCRD: true,
		},
		{
			name:    "id dropped, one alert removed",
			labels:  "    dash0.com/id: app-rules\n",
			keepCRD: true,
			keptCRDBody: `spec:
  groups:
    - name: test-group
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir := t.TempDir()
			runGitCmd(t, dir, "init", "-q", "-b", "main")
			runGitCmd(t, dir, "config", "user.email", "test@example.com")
			runGitCmd(t, dir, "config", "user.name", "Test")
			runGitCmd(t, dir, "config", "commit.gpgsign", "false")

			header := "apiVersion: monitoring.coreos.com/v1\nkind: PrometheusRule\nmetadata:\n  name: app-rules\n"
			writeFileFixture(t, dir, "rules.yaml", header+"  labels:\n"+tt.labels+crdBody)
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "add rules")
			before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

			if tt.keepCRD {
				keptCRDBody := crdBody
				if tt.keptCRDBody != "" {
					keptCRDBody = tt.keptCRDBody
				}
				writeFileFixture(t, dir, "rules.yaml", header+keptCRDBody)
			} else {
				require.NoError(t, os.Remove(filepath.Join(dir, "rules.yaml")))
			}
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "change rules")

			server := testutil.NewMockServer(t, testutil.FixturesDir())
			for _, id := range tt.foundIDs {
				server.On(http.MethodGet, "/api/alerting/check-rules/"+id, testutil.MockResponse{
					StatusCode: http.StatusOK,
					BodyFile:   testutil.FixtureCheckRulesGetSuccess,
				})
			}
			server.OnPattern(http.MethodGet, checkRuleIDPattern, testutil.MockResponse{
				StatusCode: http.StatusNotFound,
				BodyFile:   testutil.FixtureCheckRulesNotFound,
			})
			server.OnPattern(http.MethodGet, recordingRuleIDPattern, testutil.MockResponse{
				StatusCode: http.StatusNotFound,
				BodyFile:   testutil.FixtureRecordingRulesNotFound,
			})
			server.WithCheckRulesUpdate(testutil.FixtureCheckRulesImportSuccess)
			server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
				StatusCode: http.StatusOK,
				Body:       map[string]any{},
				Validator:  testutil.RequireHeaders,
			})
			server.OnPattern(http.MethodDelete, recordingRuleIDPattern, testutil.MockResponse{
				StatusCode: http.StatusNotFound,
				BodyFile:   testutil.FixtureRecordingRulesNotFound,
			})

			cmd := newSinceTestCmd()
			cmd.SetArgs([]string{
				"-f", dir, "--since", before, "--force", "--experimental",
				"--api-url", server.URL, "--auth-token", testAuthToken,
			})
			var cmdErr error
			output := testutil.CaptureStdout(t, func() {
				cmdErr = cmd.Execute()
			})
			require.NoError(t, cmdErr, output)

			var deleted []string
			for _, req := range server.Requests() {
				if req.Method == http.MethodDelete && strings.HasPrefix(req.Path, "/api/alerting/check-rules/") {
					deleted = append(deleted, strings.TrimPrefix(req.Path, "/api/alerting/check-rules/"))
				}
			}
			assert.ElementsMatch(t, atTheIDs, deleted)
		})
	}
}

func TestApply_Since_RecordingOnlyPrometheusRuleWithIDOnly_DeletesWhereApplyWrote(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")

	writeFileFixture(t, dir, "rules.yaml", `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: app-rules
  labels:
    dash0.com/id: app-rules
spec:
  groups:
    - name: cpu
      rules:
        - record: instance:cpu_usage:avg5m
          expr: avg(rate(node_cpu_seconds_total[5m]))
`)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add rules")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))
	require.NoError(t, os.Remove(filepath.Join(dir, "rules.yaml")))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove rules")

	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnPattern(http.MethodGet, recordingRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureRecordingRulesNotFound,
	})
	server.OnPattern(http.MethodDelete, checkRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusNotFound,
		BodyFile:   testutil.FixtureCheckRulesNotFound,
	})
	server.OnPattern(http.MethodDelete, recordingRuleIDPattern, testutil.MockResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]any{},
		Validator:  testutil.RequireHeaders,
	})

	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{
		"-f", dir, "--since", before, "--force", "--experimental",
		"--api-url", server.URL, "--auth-token", testAuthToken,
	})
	var cmdErr error
	output := testutil.CaptureStdout(t, func() {
		cmdErr = cmd.Execute()
	})
	require.NoError(t, cmdErr, output)

	dataset := "default"
	var deleted []string
	for _, req := range server.Requests() {
		if req.Method == http.MethodDelete && strings.HasPrefix(req.Path, "/api/recording-rules/") {
			deleted = append(deleted, strings.TrimPrefix(req.Path, "/api/recording-rules/"))
		}
	}
	assert.Equal(t, []string{asset.InferKindOrigin("recordingrule", "app-rules", &dataset)}, deleted)
}

// runSinceWrites runs apply with args and returns every request it sent
// other than a GET.
func runSinceWrites(t *testing.T, args []string, requests *[]routedRequest) []string {
	t.Helper()
	cmd := newSinceTestCmd()
	cmd.SetArgs(args)
	var cmdErr error
	_ = testutil.CaptureStderr(t, func() {
		testutil.CaptureStdout(t, func() {
			cmdErr = cmd.Execute()
		})
	})
	require.NoError(t, cmdErr)
	var writes []string
	for _, request := range *requests {
		if !strings.HasPrefix(request.line, http.MethodGet) {
			writes = append(writes, request.line)
		}
	}
	return writes
}

// A removed document without an id or an origin was written at its inferred
// origin, so --since deletes it there, for every kind that has one. Datasets
// and AWS metric scrape configs require an id, so they cannot get here.
func TestApply_Since_EveryKindDeletesADocumentWithoutIdentifierAtItsInferredOrigin(t *testing.T) {
	run := func(t *testing.T, kind string, spec routedKind) {
		testutil.SetupTestEnv(t)
		dir := t.TempDir()
		before := commitRemoval(t, dir, map[string]string{"asset.yaml": spec.document("")}, "asset.yaml")

		inferred := inferredOrigin(kind, spec)
		fixture, writeResponse := routedFixtures(t, spec)
		server := testutil.NewMockServer(t, testutil.FixturesDir())
		requests := serveRouted(server, spec, map[string][]byte{inferred: storedAsset(t, fixture, spec, inferred, inferred)}, writeResponse)

		writes := runSinceWrites(t, []string{
			"-f", dir, "--since", before, "--force", "--experimental",
			"--api-url", server.URL, "--auth-token", testAuthToken,
		}, requests)
		assert.Equal(t, []string{"DELETE " + inferred}, writes)
	}
	for _, kind := range asset.ValidKinds {
		spec := routedKinds[kind]
		if spec.idRequired() {
			continue
		}
		t.Run(kind, func(t *testing.T) { run(t, kind, spec) })
		for version, variant := range routedVariants[kind] {
			t.Run(kind+"/"+version, func(t *testing.T) { run(t, kind, variant) })
		}
	}
}

// Several delete endpoints answer a key that does not exist with 2xx, so
// --since reads the inferred origin first. An asset created by an earlier
// dash0 version, or applied with another dataset, is not there, and --since
// must not report a deletion that never happened.
func TestApply_Since_NothingAtTheInferredOriginIsNotReportedAsDeleted(t *testing.T) {
	run := func(t *testing.T, kind string, spec routedKind) {
		testutil.SetupTestEnv(t)
		dir := t.TempDir()
		before := commitRemoval(t, dir, map[string]string{"asset.yaml": spec.document("")}, "asset.yaml")

		inferred := inferredOrigin(kind, spec)
		_, writeResponse := routedFixtures(t, spec)
		server := testutil.NewMockServer(t, testutil.FixturesDir())
		requests := serveRouted(server, spec, map[string][]byte{}, writeResponse)

		cmd := newSinceTestCmd()
		cmd.SetArgs([]string{"-f", dir, "--since", before, "--force", "--experimental", "--api-url", server.URL, "--auth-token", testAuthToken})
		var cmdErr error
		var stdout string
		stderr := testutil.CaptureStderr(t, func() {
			stdout = testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
		})
		require.NoError(t, cmdErr)

		for _, request := range *requests {
			assert.Equal(t, "GET "+inferred, request.line)
		}
		assert.NotContains(t, stdout, "deleted")
		assert.Contains(t, stderr, "nothing to delete at inferred origin "+inferred)
	}
	for _, kind := range asset.ValidKinds {
		spec := routedKinds[kind]
		if spec.idRequired() {
			continue
		}
		t.Run(kind, func(t *testing.T) { run(t, kind, spec) })
	}
}

// A second --since run finds the asset it already deleted, soft-deleted, at the
// inferred origin. It reports it as already deleted and sends no delete.
func TestApply_Since_SoftDeletedAtTheInferredOriginIsAlreadyDeleted(t *testing.T) {
	for _, kind := range asset.ValidKinds {
		spec := routedKinds[kind]
		deletedFixture := strings.Replace(spec.fixture, "get_success.json", "get_deleted.json", 1)
		if spec.idRequired() || deletedFixture == spec.fixture {
			continue
		}
		if _, err := os.Stat(filepath.Join(testutil.FixturesDir(), deletedFixture)); err != nil {
			continue
		}
		t.Run(kind, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir := t.TempDir()
			before := commitRemoval(t, dir, map[string]string{"asset.yaml": spec.document("")}, "asset.yaml")

			inferred := inferredOrigin(kind, spec)
			_, writeResponse := routedFixtures(t, spec)
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			requests := serveRouted(server, spec, map[string][]byte{inferred: readFixture(t, deletedFixture)}, writeResponse)

			cmd := newSinceTestCmd()
			cmd.SetArgs([]string{"-f", dir, "--since", before, "--force", "--experimental", "--api-url", server.URL, "--auth-token", testAuthToken})
			var cmdErr error
			var stdout string
			stderr := testutil.CaptureStderr(t, func() {
				stdout = testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
			})
			require.NoError(t, cmdErr)

			for _, request := range *requests {
				assert.Equal(t, "GET "+inferred, request.line)
			}
			assert.NotContains(t, stdout, "deleted")
			assert.Contains(t, stderr, "was already deleted")
			assert.NotContains(t, stderr, "nothing to delete at inferred origin")
		})
	}
}

// Renaming a document without an identifier moves it to a new inferred origin:
// apply creates the new asset, --since deletes the old one, and plain apply
// leaves it.
func TestApply_RenamedDocumentWithoutIdentifier(t *testing.T) {
	view := func(name string) string {
		return "kind: View\nmetadata:\n  name: " + name + "\nspec:\n  type: logs\n  display:\n    name: " + name + "\n"
	}
	spec := routedKinds["view"]
	oldOrigin := asset.InferOrigin("view", "checkout", "staging")
	newOrigin := asset.InferOrigin("view", "payments", "staging")

	for _, tt := range []struct {
		name  string
		since bool
		want  []string
	}{
		{"with --since", true, []string{"PUT " + newOrigin, "DELETE " + oldOrigin}},
		{"without --since", false, []string{"PUT " + newOrigin}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir := t.TempDir()
			before := commitRemoval(t, dir, map[string]string{"old.yaml": view("checkout")}, "old.yaml")
			writeFileFixture(t, dir, "new.yaml", view("payments"))
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "rename")

			fixture, writeResponse := routedFixtures(t, spec)
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			requests := serveRouted(server, spec, map[string][]byte{oldOrigin: storedAsset(t, fixture, spec, oldOrigin, oldOrigin)}, writeResponse)

			args := []string{"-f", dir, "--dataset", "staging", "--api-url", server.URL, "--auth-token", testAuthToken}
			if tt.since {
				args = append(args, "--since", before, "--force", "--experimental")
			}
			assert.Equal(t, tt.want, runSinceWrites(t, args, requests))
		})
	}
}

// A document moved out of -f to a directory applied with another dataset still
// declares its asset there. Running --since on the old directory with that
// dataset, from any source, must not delete it.
func TestApply_Since_DoesNotDeleteAnInferredOriginDeclaredOutsideTheTarget(t *testing.T) {
	view := "kind: View\nmetadata:\n  name: checkout\nspec:\n  type: logs\n  display:\n    name: checkout\n"
	spec := routedKinds["view"]
	declared := asset.InferOrigin("view", "checkout", "two")

	for _, source := range []string{"flag", "env", "profile"} {
		t.Run(source, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir := t.TempDir()
			before := commitRemoval(t, dir, map[string]string{"old/view.yaml": view}, "old/view.yaml")
			writeFileFixture(t, dir, "new/view.yaml", view)
			runGitCmd(t, dir, "add", "-A")
			runGitCmd(t, dir, "commit", "-q", "-m", "move")

			fixture, writeResponse := routedFixtures(t, spec)
			server := testutil.NewMockServer(t, testutil.FixturesDir())
			requests := serveRouted(server, spec, map[string][]byte{declared: storedAsset(t, fixture, spec, declared, declared)}, writeResponse)

			args := []string{"-f", filepath.Join(dir, "old"), "--since", before, "--force", "--experimental", "--api-url", server.URL, "--auth-token", testAuthToken}
			cmd := newSinceTestCmd()
			switch source {
			case "flag":
				args = append(args, "--dataset", "two")
			case "env":
				t.Setenv("DASH0_DATASET", "two")
			case "profile":
				cmd.SetContext(profiles.WithConfiguration(context.Background(), testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
					ApiUrl: server.URL, AuthToken: testAuthToken, Dataset: "two",
				})))
			}
			cmd.SetArgs(args)
			var cmdErr error
			stderr := testutil.CaptureStderr(t, func() {
				testutil.CaptureStdout(t, func() { cmdErr = cmd.Execute() })
			})
			require.NoError(t, cmdErr)

			for _, request := range *requests {
				assert.NotEqual(t, "DELETE "+declared, request.line)
			}
			assert.Contains(t, stderr, "new/view.yaml")
		})
	}
}
