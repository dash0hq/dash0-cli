//go:build integration

package apply

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/confirmation"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	automergeRepositoriesPath = "/api/darkplane/repositories"
	automergeSettingsPath     = automergeRepositoriesPath + "/" + automergeRepositoryID + "/settings"
)

// automergeSettingsDoc names the repository by its slug and raises the
// threshold from the stored 75 to 80.
func automergeSettingsDoc(metadata, pathRules string) string {
	return "apiVersion: dash0.com/v1alpha1\nkind: DarkplaneRepositorySettings\nmetadata:\n" + metadata +
		"spec:\n  botMode: auto_approve\n  triggerMode: auto\n  waitForChecks: true\n  softThreshold: 80\n" +
		"  softRiskCriteria:\n  - name: Blast radius\n    prompt: Score containment of this change's impact.\n    multiplier: 0.5\n    threshold: 40\n    tools: [read_file, git_diff_base]\n" +
		"  - name: Evidence quality\n    prompt: Score how strong the evidence is.\n    multiplier: 0.5\n    tools: [pr_checks]\n" +
		pathRules
}

const automergePathRules = "  pathRules:\n  - level: protected\n    paths: [\"deploy/**\"]\n  - level: auto_merge\n    name: Docs\n    paths: [\"docs/**\"]\n    authors: [\"1234\"]\n"

func newAutomergeServer(t *testing.T) *testutil.MockServer {
	t.Helper()
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, automergeRepositoriesPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "automerge/list_repositories.json", Validator: testutil.RequireHeaders})
	server.On(http.MethodGet, automergeSettingsPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "automerge/get_settings.json", Validator: testutil.RequireHeaders})
	server.On(http.MethodPut, automergeSettingsPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "automerge/put_settings.json", Validator: testutil.RequireHeaders})
	return server
}

func writeAutomergeDoc(t *testing.T, doc string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "automerge.yaml")
	require.NoError(t, os.WriteFile(path, []byte(doc), 0644))
	return path
}

func TestApply_AutoMergeSettings_UpdatesTheRepositoryNamedBySlug(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newAutomergeServer(t)

	output, stderr, err := runApplyFile(t, server.URL, writeAutomergeDoc(t, automergeSettingsDoc("  name: acme/api\n", automergePathRules)), "--dataset", "ignored")

	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Contains(t, output, "-softThreshold: 75")
	assert.Contains(t, output, "+softThreshold: 80")
	put := findRequest(server.Requests(), http.MethodPut, automergeSettingsPath)
	require.NotNil(t, put)
	assert.Empty(t, put.Query, "the settings are organization-level, so no dataset is sent")
	var sent dash0api.RepositorySettingsRequest
	require.NoError(t, json.Unmarshal(put.Body, &sent))
	assert.Equal(t, float32(80), sent.Spec.SoftThreshold)
	assert.Equal(t, []string{"deploy/**"}, sent.Spec.ProtectedPaths)
}

func TestApply_AutoMergeSettings_IDLabelSkipsTheLookup(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newAutomergeServer(t)
	metadata := "  name: acme/api\n  labels:\n    dash0.com/id: " + automergeRepositoryID + "\n"

	_, _, err := runApplyFile(t, server.URL, writeAutomergeDoc(t, automergeSettingsDoc(metadata, automergePathRules)))

	require.NoError(t, err)
	for _, r := range server.Requests() {
		assert.NotEqual(t, automergeRepositoriesPath, r.Path, "the id needs no search")
	}
	require.NotNil(t, findRequest(server.Requests(), http.MethodPut, automergeSettingsPath))
}

func TestApply_AutoMergeSettings_ReapplyShowsNoChanges(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newAutomergeServer(t)
	exported, err := os.ReadFile(filepath.Join(testutil.FixturesDir(), "automerge", "get_settings.json"))
	require.NoError(t, err)
	server.On(http.MethodPut, automergeSettingsPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "automerge/get_settings.json"})

	output, stderr, err := runApplyFile(t, server.URL, writeAutomergeDoc(t, string(exported)))

	require.NoError(t, err)
	assert.Contains(t, output, `AutoMerge settings "acme/api": no changes`)
	assert.Empty(t, stderr, "an exported document must not warn")
}

func TestApply_AutoMergeSettings_MissingPathRulesKeepsProtectedRules(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newAutomergeServer(t)

	_, _, err := runApplyFile(t, server.URL, writeAutomergeDoc(t, automergeSettingsDoc("  name: acme/api\n", "")))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.pathRules is missing")
	assert.Nil(t, findRequest(server.Requests(), http.MethodPut, automergeSettingsPath))
}

func TestApply_AutoMergeSettings_UnknownRepositoryFails(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newAutomergeServer(t)

	_, _, err := runApplyFile(t, server.URL, writeAutomergeDoc(t, automergeSettingsDoc("  name: acme/unknown\n", automergePathRules)))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `repository "acme/unknown" not found`)
	assert.Nil(t, findRequest(server.Requests(), http.MethodPut, automergeRepositoriesPath))
}

func TestApply_AutoMergeSettings_SupersededVersionExplainsWhatToDo(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newAutomergeServer(t)
	server.On(http.MethodPut, automergeSettingsPath, testutil.MockResponse{StatusCode: http.StatusBadRequest, BodyFile: "automerge/error_superseded.json"})
	metadata := "  name: acme/api\n  labels:\n    dash0.com/version: \"1\"\n"

	_, _, err := runApplyFile(t, server.URL, writeAutomergeDoc(t, automergeSettingsDoc(metadata, automergePathRules)))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "changed since they were read")
}

// A document that would wipe settings fails during validation, before the
// dashboard next to it is written.
func TestApply_AutoMergeSettings_InvalidDocumentsFailValidation(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		wantErr string
	}{
		{
			name:    "no repository",
			doc:     automergeSettingsDoc("  labels:\n    team: platform\n", automergePathRules),
			wantErr: `requires metadata.labels["dash0.com/id"] or metadata.name`,
		},
		{
			name:    "missing criteria",
			doc:     "kind: DarkplaneRepositorySettings\nmetadata:\n  name: acme/api\nspec:\n  botMode: auto_approve\n",
			wantErr: "spec.softRiskCriteria",
		},
		{
			name:    "unknown spec field",
			doc:     strings.Replace(automergeSettingsDoc("  name: acme/api\n", automergePathRules), "softThreshold: 80", "softTreshold: 80\n  softThreshold: 80", 1),
			wantErr: "softTreshold",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupTestEnv(t)
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "a-dashboard.yaml"), []byte("kind: Dashboard\nmetadata:\n  name: d\n  dash0Extensions:\n    id: dash-1\nspec:\n  display:\n    name: d\n"), 0644))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "automerge.yaml"), []byte(tt.doc), 0644))
			server := testutil.NewMockServer(t, testutil.FixturesDir())

			_, _, err := runApplyFile(t, server.URL, dir)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assert.Empty(t, server.Requests())
		})
	}
}

func TestApply_AutoMergeSettings_IgnoredMetadataWarns(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := newAutomergeServer(t)
	metadata := "  name: acme/api\n  labels:\n    team: platform\n"

	_, stderr, err := runApplyFile(t, server.URL, writeAutomergeDoc(t, automergeSettingsDoc(metadata, automergePathRules)))

	require.NoError(t, err)
	assert.Contains(t, stderr, `warning:`)
	assert.Contains(t, stderr, `metadata.labels["team"]`)
}

// commitRemovedAutomergeSettings commits doc, then a commit that removes it,
// and returns the repository and the first commit.
func commitRemovedAutomergeSettings(t *testing.T, doc string) (dir, before string) {
	t.Helper()
	dir = t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")
	writeFileFixture(t, dir, "automerge.yaml", doc)
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "add settings")
	before = strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))
	require.NoError(t, os.Remove(filepath.Join(dir, "automerge.yaml")))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-q", "-m", "remove settings")
	return dir, before
}

func runAutomergeSince(t *testing.T, serverURL, dir, before string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{"-f", dir, "--since", before, "--force", "--experimental", "--api-url", serverURL, "--auth-token", testAuthToken})
	stderr = testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() { err = cmd.Execute() })
	})
	return stdout, stderr, err
}

func TestApply_Since_RemovedAutoMergeSettingsAreReset(t *testing.T) {
	testutil.SetupTestEnv(t)
	metadata := "  name: acme/api\n  labels:\n    dash0.com/id: " + automergeRepositoryID + "\n"
	dir, before := commitRemovedAutomergeSettings(t, automergeSettingsDoc(metadata, automergePathRules))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodDelete, automergeSettingsPath, testutil.MockResponse{StatusCode: http.StatusNoContent, ContentType: "text/plain", Validator: testutil.RequireHeaders})

	output, _, err := runAutomergeSince(t, server.URL, dir, before)

	require.NoError(t, err)
	assert.Contains(t, output, `AutoMerge settings "acme/api" (`+automergeRepositoryID+`) cleared`)
	del := findRequest(server.Requests(), http.MethodDelete, automergeSettingsPath)
	require.NotNil(t, del)
	assert.Empty(t, del.Query, "the settings are organization-level, so no dataset is sent")
	assert.Len(t, server.Requests(), 1, "the id needs no lookup")
}

// A document without the id label was applied at the repository its slug
// names, so --since resolves the slug before the reset.
func TestApply_Since_RemovedAutoMergeSettingsBySlugAreReset(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, before := commitRemovedAutomergeSettings(t, automergeSettingsDoc("  name: acme/api\n", automergePathRules))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, automergeRepositoriesPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "automerge/list_repositories.json"})
	server.On(http.MethodDelete, automergeSettingsPath, testutil.MockResponse{StatusCode: http.StatusNoContent, ContentType: "text/plain"})

	output, _, err := runAutomergeSince(t, server.URL, dir, before)

	require.NoError(t, err)
	assert.Contains(t, output, `AutoMerge settings "acme/api" cleared`)
	require.NotNil(t, findRequest(server.Requests(), http.MethodDelete, automergeSettingsPath))
}

func TestApply_Since_RemovedAutoMergeSettingsOfAnUnknownRepositoryAreAlreadyGone(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir, before := commitRemovedAutomergeSettings(t, automergeSettingsDoc("  name: acme/gone\n", automergePathRules))
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodGet, automergeRepositoriesPath, testutil.MockResponse{StatusCode: http.StatusOK, BodyFile: "automerge/list_repositories.json"})

	output, stderr, err := runAutomergeSince(t, server.URL, dir, before)

	require.NoError(t, err)
	assert.NotContains(t, output, "cleared")
	assert.Contains(t, stderr, "was already deleted")
	assert.Nil(t, findRequest(server.Requests(), http.MethodDelete, automergeRepositoriesPath))
}

func TestApply_Since_AutoMergeSettingsResetPromptSaysDefaults(t *testing.T) {
	testutil.SetupTestEnv(t)
	metadata := "  name: acme/api\n  labels:\n    dash0.com/id: " + automergeRepositoryID + "\n"
	dir, before := commitRemovedAutomergeSettings(t, automergeSettingsDoc(metadata, automergePathRules))
	server := testutil.NewMockServer(t, testutil.FixturesDir())

	restore := confirmation.SetReaderForTest(strings.NewReader("n\n"))
	defer restore()
	cmd := newSinceTestCmd()
	cmd.SetArgs([]string{"-f", dir, "--since", before, "--experimental", "--api-url", server.URL, "--auth-token", testAuthToken})
	var err error
	var stdout string
	stderr := testutil.CaptureStderr(t, func() {
		stdout = testutil.CaptureStdout(t, func() { err = cmd.Execute() })
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "1 deletion declined")
	assert.Contains(t, stdout, `reset AutoMerge settings "acme/api" (`+automergeRepositoryID+`) to the defaults`)
	assert.Contains(t, stderr, "declined")
	assert.Empty(t, server.Requests())
}
