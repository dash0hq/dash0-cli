//go:build integration

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dash0hq/dash0-cli/internal/apply"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/diff"
	"github.com/dash0hq/dash0-cli/internal/testutil"
)

// kindDocument returns a valid document of the kind, carrying the identifier
// the kind upserts by. It reuses the documents of
// TestUpdateKey_Characterization where a command shares the kind.
func kindDocument(t *testing.T, kind string) string {
	t.Helper()
	identifiers := updateWithID
	if kindUpsertsByOrigin[kind] {
		identifiers = updateWithOrigin
	}
	return kindDocumentWith(t, kind, identifiers)
}

// kindDocumentWith is kindDocument with the given identifiers.
func kindDocumentWith(t *testing.T, kind string, identifiers updateIdentifiers) string {
	t.Helper()
	switch kind {
	case "ephemeraldashboard":
		return "kind: EphemeralDashboard\nmetadata:\n  name: checkout\n" + identifiers.labelBlock(false) + "spec:\n  ttl: 1d\n  display:\n    name: checkout\n"
	case "persesdashboard":
		return "apiVersion: perses.dev/v1alpha1\nkind: PersesDashboard\nmetadata:\n  name: checkout\n" + identifiers.labelBlock(true) + "spec:\n  display:\n    name: checkout\n  duration: 5m\n  panels: {}\n"
	case "telemetrytransformationrule":
		return "kind: Dash0TelemetryTransformationRule\nmetadata:\n  name: checkout\n" + identifiers.labelBlock(true) +
			"spec:\n  enabled: true\n  display:\n    name: checkout\n  signal: logs\n  context: log\n  priority: 100\n  transformations:\n    - name: t\n      statements:\n        - set(attributes[\"a\"], \"b\")\n"
	case "prometheusrule":
		return "apiVersion: monitoring.coreos.com/v1\nkind: PrometheusRule\nmetadata:\n  name: checkout\n" + identifiers.labelBlock(true) +
			"spec:\n  groups:\n    - name: g\n      rules:\n        - alert: a\n          expr: up == 0\n        - record: r\n          expr: up\n"
	case "darkplanerepositorysettings":
		return "apiVersion: dash0.com/v1alpha1\nkind: DarkplaneRepositorySettings\nmetadata:\n  name: acme/api\n" + identifiers.labelBlock(true) +
			"spec:\n  botMode: auto_approve\n  triggerMode: auto\n  waitForChecks: true\n  softThreshold: 75\n" +
			"  softRiskCriteria:\n    - name: Blast radius\n      prompt: Score containment.\n      multiplier: 1\n  pathRules: []\n"
	}
	for _, command := range updateCommands {
		if command.name == updateCommandByKind[kind] {
			// The YAML decoder reads a plain n as false, so a name of n reads as "false".
			return strings.ReplaceAll(command.document(identifiers), "name: n\n", "name: checkout\n")
		}
	}
	t.Fatalf("no characterization document for kind %q; add one to kindDocument", kind)
	return ""
}

var updateCommandByKind = map[string]string{
	"dashboard":                        "dashboards",
	"checkrule":                        "check-rules",
	"syntheticcheck":                   "synthetic-checks",
	"slo":                              "slos",
	"view":                             "views",
	"spamfilter":                       "spam-filters v1alpha1",
	"notificationchannel":              "notification-channels",
	"team":                             "teams",
	"timeseriesaggregation":            "time-series-aggregations",
	"dataset":                          "datasets",
	"skill":                            "agent0 skills",
	"awsmetricscrapeconfig":            "aws-metric-scrape-configs",
	"awsloggroupinstrumentationpolicy": "aws-log-group-policies",
	"generativeaievaluation":           "evals",
	"signaltometrics":                  "signal-to-metrics-rules",
	"sampling":                         "sampling-rules",
}

var kindUpsertsByOrigin = map[string]bool{
	"dashboard": true, "ephemeraldashboard": true, "slo": true, "spamfilter": true, "notificationchannel": true,
	"team": true, "timeseriesaggregation": true, "skill": true, "generativeaievaluation": true,
	"signaltometrics": true, "sampling": true, "telemetrytransformationrule": true,
}

// changedKindDocument is kindDocument with a different name, or for a scrape
// config, which has none, different namespaces, so applying it over
// kindDocument is an update. A view and a synthetic check change an
// annotation instead, and a PrometheusRule an expression, so their diff shows
// a field other than the name.
func changedKindDocument(t *testing.T, kind string) string {
	t.Helper()
	switch kind {
	case "syntheticcheck", "view":
		return strings.Replace(kindDocument(t, kind), "  labels:\n", "  annotations:\n    dash0.com/folder-path: /changed\n  labels:\n", 1)
	case "persesdashboard":
		return strings.Replace(kindDocument(t, kind), "    name: checkout\n", "    name: changed\n", 1)
	case "prometheusrule":
		return strings.Replace(kindDocument(t, kind), "expr: up\n", "expr: up + 1\n", 1)
	case "darkplanerepositorysettings":
		return strings.Replace(kindDocument(t, kind), "softThreshold: 75\n", "softThreshold: 80\n", 1)
	case "awsloggroupinstrumentationpolicy":
		return strings.Replace(kindDocument(t, kind), "rules: []\n", "rules:\n    - conditions:\n        - key: dash0.cloud.tags.team\n          operator: is\n          value: checkout\n", 1)
	}
	document := strings.ReplaceAll(kindDocument(t, kind), "name: checkout\n", "name: changed\n")
	return strings.Replace(document, "namespaces: []\n", "namespaces:\n    - namespace: AWS/Lambda\n      metrics: [Errors]\n", 1)
}

// invalidKindDocument returns a document of the kind that apply rejects
// before any API call.
func invalidKindDocument(t *testing.T, kind string) string {
	t.Helper()
	switch kind {
	case "dashboard":
		return "apiVersion: dash0.com/v1alpha1\nkind: Dashboard\nmetadata:\n  name: checkout\n  labels:\n    dash0.com/origin: o\n  dash0Extensions:\n    id: i\nspec:\n  display:\n    name: checkout\n"
	case "ephemeraldashboard":
		return "kind: EphemeralDashboard\nmetadata:\n  name: checkout\nspec:\n  display:\n    name: checkout\n"
	case "checkrule":
		return "apiVersion: dash0.com/v1alpha1\nkind: CheckRule\nid: " + characterizationID + "\nname: checkout\nexpression: up == 0\nlabels:\n  dash0.com/origin: o\n"
	case "prometheusrule":
		return "apiVersion: monitoring.coreos.com/v1\nkind: PrometheusRule\nmetadata:\n  name: checkout\nspec:\n  groups:\n    - name: g\n      rules: []\n"
	case "spamfilter":
		return "apiVersion: v9\nkind: Dash0SpamFilter\nmetadata:\n  name: checkout\nspec:\n  contexts: [log]\n  filter: []\n"
	case "dataset":
		return "apiVersion: dash0.com/v1alpha1\nkind: Dash0Dataset\nmetadata:\n  name: checkout\nspec: {}\n"
	case "skill":
		return "kind: Dash0Skill\nmetadata:\n  labels:\n    dash0.com/origin: o\nspec:\n  files: []\n"
	case "awsmetricscrapeconfig":
		return "apiVersion: dash0.com/v1alpha1\nkind: Dash0AwsMetricScrapeConfig\nmetadata:\n  labels:\n    dash0.com/id: " + characterizationID + "\nspec: {}\n"
	case "awsloggroupinstrumentationpolicy":
		return "apiVersion: dash0.com/v1alpha1\nkind: Dash0AwsLogGroupInstrumentationPolicy\nmetadata:\n  labels:\n    dash0.com/id: " + characterizationID + "\nspec: {}\n"
	case "generativeaievaluation":
		return "kind: Dash0GenerativeAiEvaluation\nmetadata:\n  name: checkout\n  labels:\n    dash0.com/origin: o\nspec:\n  enabled: true\n"
	case "telemetrytransformationrule":
		return strings.Replace(kindDocument(t, kind), "priority: 100", "priority: 7", 1)
	case "sampling":
		return "kind: Dash0Sampling\nmetadata:\n  name: checkout\n  labels:\n    dash0.com/origin: o\nspec:\n  conditions:\n    kind: error\n    spec: {}\n"
	case "darkplanerepositorysettings":
		return "apiVersion: dash0.com/v1alpha1\nkind: DarkplaneRepositorySettings\nmetadata:\n  name: acme/api\nspec:\n  botMode: auto_approve\n"
	}
	// Every other kind has no check of its own, so two documents without an
	// identifier that infer the same origin are the error it reports.
	document := kindDocumentWith(t, kind, updateWithNeither)
	return document + "---\n" + document
}

// fakeAPI stores what apply writes and serves it back, so a second apply of a
// changed document is an update.
type fakeAPI struct {
	mu     sync.Mutex
	stored map[string][]byte
}

// awsIntegrationPath is the scrape config of an AWS integration that exists:
// every integration has a config, so the API never answers 404 for it.
const awsIntegrationPath = "/api/aws-metric-scrape-configs/" + characterizationID

// The repositories AutoMerge observes. The CLI cannot add one, and every
// repository has settings, so the API never answers 404 for them.
const (
	darkplaneRepositoriesPath = "/api/darkplane/repositories"
	otherRepositoryID         = "22222222-2222-4222-8222-222222222222"
)

func darkplaneRepositoryJSON(account, name, id string) string {
	return `{"kind":"DarkplaneRepository","metadata":{"name":"` + account + "/" + name + `","labels":{"dash0.com/id":"` + id + `"}},"spec":{"provider":"github","account":"` + account + `","name":"` + name + `","botMode":"auto_approve","openPullRequests":0}}`
}

func darkplaneRepositorySettingsJSON(slug, id string) []byte {
	return []byte(`{"apiVersion":"dash0.com/v1alpha1","kind":"DarkplaneRepositorySettings","metadata":{"name":"` + slug + `","labels":{"dash0.com/id":"` + id + `"}},` +
		`"spec":{"botMode":"auto_approve","triggerMode":"auto","waitForChecks":true,"softThreshold":50,"softRiskCriteria":[{"name":"Blast radius","prompt":"Score containment.","multiplier":1}],"protectedPaths":[],"pathRules":[]}}`)
}

func isDarkplaneRepositorySettingsPath(urlPath string) bool {
	return strings.HasPrefix(urlPath, darkplaneRepositoriesPath+"/") && strings.HasSuffix(urlPath, "/settings")
}

func newFakeAPI(t *testing.T) (*testutil.MockServer, *fakeAPI) {
	t.Helper()
	fake := &fakeAPI{stored: map[string][]byte{
		awsIntegrationPath: []byte(`{"apiVersion":"dash0.com/v1alpha1","kind":"Dash0AwsMetricScrapeConfig","metadata":{"labels":{"dash0.com/id":"` + characterizationID + `"}},"spec":{"namespaces":[]}}`),
		darkplaneRepositoriesPath: []byte(`{"items":[` + darkplaneRepositoryJSON("acme", "api", characterizationID) + `,` +
			darkplaneRepositoryJSON("acme", "web", otherRepositoryID) + `],"cursors":{}}`),
		darkplaneRepositoriesPath + "/" + characterizationID + "/settings": darkplaneRepositorySettingsJSON("acme/api", characterizationID),
		darkplaneRepositoriesPath + "/" + otherRepositoryID + "/settings":  darkplaneRepositorySettingsJSON("acme/web", otherRepositoryID),
	}}
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.OnDefault(fake.serve)
	return server, fake
}

// serveAtID makes every asset that requests wrote at another key readable at
// id too, as the API reads an asset by its id as well as by its origin.
func (f *fakeAPI) serveAtID(requests []string, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, request := range requests {
		method, target, _ := strings.Cut(request, " ")
		target, _, _ = strings.Cut(target, " ")
		urlPath, _, _ := strings.Cut(target, "?")
		if method == http.MethodPut && path.Base(urlPath) != id {
			f.stored[path.Dir(urlPath)+"/"+id] = withIDLabel(f.stored[urlPath], id)
		}
	}
}

func (f *fakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		stored, ok := f.stored[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/teams/") {
			stored = []byte(`{"team":` + string(stored) + `,"members":[]}`)
		}
		_, _ = w.Write(stored)
	case http.MethodPut:
		if r.URL.Path == awsIntegrationPath {
			body = withCreatedAtAnnotation(body)
		}
		if isDarkplaneRepositorySettingsPath(r.URL.Path) {
			body = withStoredMetadata(body, f.stored[r.URL.Path])
		}
		f.stored[r.URL.Path] = body
		_, _ = w.Write(body)
	case http.MethodDelete:
		delete(f.stored, r.URL.Path)
		_, _ = w.Write([]byte(`{}`))
	}
}

// withIDLabel adds the dash0.com/id label that the API returns on a read.
func withIDLabel(body []byte, id string) []byte {
	var asset map[string]any
	if err := json.Unmarshal(body, &asset); err != nil {
		return body
	}
	metadata, _ := asset["metadata"].(map[string]any)
	if metadata == nil {
		return body
	}
	labels, _ := metadata["labels"].(map[string]any)
	if labels == nil {
		labels = map[string]any{}
		metadata["labels"] = labels
	}
	labels["dash0.com/id"] = id
	labeled, err := json.Marshal(asset)
	if err != nil {
		return body
	}
	return labeled
}

// withCreatedAtAnnotation adds the annotation the API sets on a scrape config
// once one is written, which is how the CLI tells a set config from none.
func withCreatedAtAnnotation(body []byte) []byte {
	var config map[string]any
	if err := json.Unmarshal(body, &config); err != nil {
		return body
	}
	metadata, _ := config["metadata"].(map[string]any)
	if metadata == nil {
		metadata = map[string]any{}
		config["metadata"] = metadata
	}
	metadata["annotations"] = map[string]string{"dash0.com/created-at": "2026-01-01T00:00:00Z"}
	annotated, err := json.Marshal(config)
	if err != nil {
		return body
	}
	return annotated
}

// withStoredMetadata returns the settings a write stores: the API keeps the
// repository's metadata, which a write cannot change, and replaces the spec.
func withStoredMetadata(body, stored []byte) []byte {
	var settings, before map[string]any
	if json.Unmarshal(body, &settings) != nil || json.Unmarshal(stored, &before) != nil {
		return body
	}
	settings["apiVersion"] = before["apiVersion"]
	settings["metadata"] = before["metadata"]
	merged, err := json.Marshal(settings)
	if err != nil {
		return body
	}
	return merged
}

// normalizedJSON returns body with its object keys sorted, so a request body
// compares by content.
func normalizedJSON(t *testing.T, body []byte) string {
	t.Helper()
	var value any
	require.NoError(t, json.Unmarshal(body, &value))
	normalized, err := json.Marshal(value)
	require.NoError(t, err)
	return string(normalized)
}

// cliRun is what one CLI invocation printed and sent. Each request is
// "METHOD path?query", and a PUT is followed by its body.
type cliRun struct {
	stdout   string
	stderr   string
	err      string
	requests []string
}

// runCLI runs dash0 with args against server. Each placeholder replaces its
// value in the output, so the result does not depend on a temporary directory
// or a commit SHA.
func runCLI(t *testing.T, server *testutil.MockServer, placeholders map[string]string, agentMode bool, args ...string) cliRun {
	t.Helper()
	withAgentMode(t, agentMode)

	requestsBefore := len(server.Requests())
	root := &cobra.Command{Use: "dash0", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().BoolP("experimental", "X", false, "Enable experimental features")
	root.AddCommand(apply.NewApplyCmd(), diff.NewDiffCmd())
	root.SetArgs(append(append([]string{"-X"}, args...), "--api-url", server.URL, "--auth-token", "auth_test_token", "--dataset", "ds"))

	var run cliRun
	var err error
	run.stderr = testutil.CaptureStderr(t, func() {
		run.stdout = testutil.CaptureStdout(t, func() { err = root.Execute() })
	})
	if err != nil {
		run.err = err.Error()
	}
	for _, request := range server.Requests()[requestsBefore:] {
		line := request.Method + " " + request.Path
		if request.Query != "" {
			line += "?" + request.Query
		}
		if request.Method == http.MethodPut {
			line += " " + normalizedJSON(t, request.Body)
		}
		run.requests = append(run.requests, line)
	}
	for placeholder, value := range placeholders {
		run.stdout = strings.ReplaceAll(run.stdout, value, placeholder)
		run.stderr = strings.ReplaceAll(run.stderr, value, placeholder)
		run.err = strings.ReplaceAll(run.err, value, placeholder)
	}
	return run
}

func writeAssetFile(t *testing.T, dir, content string) string {
	t.Helper()
	file := filepath.Join(dir, "asset.yaml")
	require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	return file
}

// assertCharacterization compares got with the row of want for the kind the
// running subtest is named after, so a kind without a row fails.
func assertCharacterization[T any](t *testing.T, want map[string]T, got T) {
	t.Helper()
	kind := filepath.Base(t.Name())
	expected, ok := want[kind]
	if !ok {
		t.Fatalf("no characterization for kind %q; add one: %#v", kind, got)
	}
	assert.Equal(t, expected, got)
}

// checkoutAt writes the files of dir as they were at ref to a new directory.
func checkoutAt(t *testing.T, repoDir, ref, dir string) string {
	t.Helper()
	target := t.TempDir()
	names, err := exec.Command("git", "-C", repoDir, "ls-tree", "--name-only", ref, dir+"/").Output()
	require.NoError(t, err)
	for _, name := range strings.Fields(string(names)) {
		content, err := exec.Command("git", "-C", repoDir, "show", ref+":"+name).Output()
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(target, filepath.Base(name)), content, 0o600))
	}
	return target
}

// sinceCharacterization is what apply --since and diff --since do for the
// documents of one kind that were removed since the ref.
type sinceCharacterization struct {
	dryRun     cliRun
	dryRunJSON cliRun
	diff       cliRun
	apply      cliRun
}

// TestApplySince_KindCharacterization pins, for every kind, which deletions
// apply --since plans, the warnings it prints, and the DELETE requests it
// sends. Change this table only together with a user-facing change.
func TestApplySince_KindCharacterization(t *testing.T) {
	testutil.SetupTestEnv(t)
	repoDir, ref := testutil.BuildGitScenario(t, "every-kind-deletion")
	placeholders := map[string]string{"$REF": ref}

	want := map[string]sinceCharacterization{
		"dashboard": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Dashboard \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Dashboard \"inferred\" (dash0-cli_987b7915740880b8da42807caedee744)\n" +
					"  origin.yaml\n" +
					"    * Delete Dashboard \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Dashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Dashboard\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_987b7915740880b8da42807caedee744\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Dashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Dashboard \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Dashboard \"inferred\" (dash0-cli_987b7915740880b8da42807caedee744)\n" +
					"origin.yaml\n" +
					"  Delete Dashboard \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/dashboards/dash0-cli_987b7915740880b8da42807caedee744?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Dashboard \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Dashboard \"inferred\" (dash0-cli_987b7915740880b8da42807caedee744) deleted\n" +
					"Dashboard \"checkout\" (o) deleted\n",
				requests: []string{
					"DELETE /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/dashboards/dash0-cli_987b7915740880b8da42807caedee744?dataset=ds",
					"DELETE /api/dashboards/dash0-cli_987b7915740880b8da42807caedee744?dataset=ds",
					"DELETE /api/dashboards/o?dataset=ds",
				},
			},
		},
		"ephemeraldashboard": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Ephemeral dashboard \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Ephemeral dashboard \"inferred\" (dash0-cli_cd12fe56845b3de5ed5614481fb751a5)\n" +
					"  origin.yaml\n" +
					"    * Delete Ephemeral dashboard \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Ephemeral dashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Ephemeral dashboard\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_cd12fe56845b3de5ed5614481fb751a5\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Ephemeral dashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Ephemeral dashboard \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Ephemeral dashboard \"inferred\" (dash0-cli_cd12fe56845b3de5ed5614481fb751a5)\n" +
					"origin.yaml\n" +
					"  Delete Ephemeral dashboard \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/dashboards/dash0-cli_cd12fe56845b3de5ed5614481fb751a5?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Ephemeral dashboard \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Ephemeral dashboard \"inferred\" (dash0-cli_cd12fe56845b3de5ed5614481fb751a5) deleted\n" +
					"Ephemeral dashboard \"checkout\" (o) deleted\n",
				requests: []string{
					"DELETE /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/dashboards/dash0-cli_cd12fe56845b3de5ed5614481fb751a5?dataset=ds",
					"DELETE /api/dashboards/dash0-cli_cd12fe56845b3de5ed5614481fb751a5?dataset=ds",
					"DELETE /api/dashboards/o?dataset=ds",
				},
			},
		},
		"checkrule": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Check rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Check rule \"inferred\" (dash0-cli_60a93cdf1ae22236a1de08feae52021b)\n" +
					"  origin.yaml\n" +
					"    * Delete Check rule \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_60a93cdf1ae22236a1de08feae52021b\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Check rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Check rule \"inferred\" (dash0-cli_60a93cdf1ae22236a1de08feae52021b)\n" +
					"origin.yaml\n" +
					"  Delete Check rule \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/alerting/check-rules/dash0-cli_60a93cdf1ae22236a1de08feae52021b?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Check rule \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Check rule \"inferred\" (dash0-cli_60a93cdf1ae22236a1de08feae52021b) deleted\n" +
					"Check rule \"checkout\" (o) deleted\n",
				requests: []string{
					"DELETE /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/alerting/check-rules/dash0-cli_60a93cdf1ae22236a1de08feae52021b?dataset=ds",
					"DELETE /api/alerting/check-rules/dash0-cli_60a93cdf1ae22236a1de08feae52021b?dataset=ds",
					"DELETE /api/alerting/check-rules/o?dataset=ds",
				},
			},
		},
		"syntheticcheck": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Synthetic check \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Synthetic check \"inferred\" (dash0-cli_b3587a6648db8ba12f6a9b1321bd5f5b)\n" +
					"  origin.yaml\n" +
					"    * Delete Synthetic check \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Synthetic check\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Synthetic check\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_b3587a6648db8ba12f6a9b1321bd5f5b\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Synthetic check\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Synthetic check \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Synthetic check \"inferred\" (dash0-cli_b3587a6648db8ba12f6a9b1321bd5f5b)\n" +
					"origin.yaml\n" +
					"  Delete Synthetic check \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/synthetic-checks/dash0-cli_b3587a6648db8ba12f6a9b1321bd5f5b?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Synthetic check \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Synthetic check \"inferred\" (dash0-cli_b3587a6648db8ba12f6a9b1321bd5f5b) deleted\n" +
					"Synthetic check \"checkout\" (o) deleted\n",
				requests: []string{
					"GET /api/synthetic-checks/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/synthetic-checks/dash0-cli_f2debf26c52f473e7a4b1816c6f299ca?dataset=ds",
					"GET /api/synthetic-checks/dash0-cli_b3587a6648db8ba12f6a9b1321bd5f5b?dataset=ds",
					"DELETE /api/synthetic-checks/dash0-cli_b3587a6648db8ba12f6a9b1321bd5f5b?dataset=ds",
					"DELETE /api/synthetic-checks/o?dataset=ds",
				},
			},
		},
		"slo": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete SLO \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete SLO \"inferred\" (dash0-cli_b50b15f1ba0c112dac75c97ca3febdf6)\n" +
					"  origin.yaml\n" +
					"    * Delete SLO \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"SLO\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"SLO\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_b50b15f1ba0c112dac75c97ca3febdf6\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"SLO\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete SLO \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete SLO \"inferred\" (dash0-cli_b50b15f1ba0c112dac75c97ca3febdf6)\n" +
					"origin.yaml\n" +
					"  Delete SLO \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/slos/dash0-cli_b50b15f1ba0c112dac75c97ca3febdf6?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "SLO \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"SLO \"inferred\" (dash0-cli_b50b15f1ba0c112dac75c97ca3febdf6) deleted\n" +
					"SLO \"checkout\" (o) deleted\n",
				stderr: "warning: SLO \"checkout\" (11111111-1111-4111-8111-111111111111) was identified by dash0.com/id alone; --since deletes it at that id, or at its inferred origin when the id is not found, but an SLO that an earlier dash0 version created by POST sits at a server-assigned id, and this delete misses it; set dash0.com/origin on SLOs you manage with --since\n",
				requests: []string{
					"GET /api/slos/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/slos/dash0-cli_2b7c28a0ab687522b9ed77c33344bc6f?dataset=ds",
					"GET /api/slos/dash0-cli_b50b15f1ba0c112dac75c97ca3febdf6?dataset=ds",
					"DELETE /api/slos/dash0-cli_b50b15f1ba0c112dac75c97ca3febdf6?dataset=ds",
					"DELETE /api/slos/o?dataset=ds",
				},
			},
		},
		"view": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete View \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete View \"inferred\" (dash0-cli_ab88accd0e693ba529398690529a95de)\n" +
					"  origin.yaml\n" +
					"    * Delete View \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"View\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"View\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_ab88accd0e693ba529398690529a95de\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"View\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete View \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete View \"inferred\" (dash0-cli_ab88accd0e693ba529398690529a95de)\n" +
					"origin.yaml\n" +
					"  Delete View \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/views/dash0-cli_ab88accd0e693ba529398690529a95de?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "View \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"View \"inferred\" (dash0-cli_ab88accd0e693ba529398690529a95de) deleted\n" +
					"View \"checkout\" (o) deleted\n",
				requests: []string{
					"GET /api/views/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/views/dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870?dataset=ds",
					"GET /api/views/dash0-cli_ab88accd0e693ba529398690529a95de?dataset=ds",
					"DELETE /api/views/dash0-cli_ab88accd0e693ba529398690529a95de?dataset=ds",
					"DELETE /api/views/o?dataset=ds",
				},
			},
		},
		"prometheusrule": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 6 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete PrometheusRule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Check rule \"g - a\" (dash0-cli_8004f302cb27e270efd5dcd8d026f5e5)\n" +
					"    * Delete Recording rule \"inferred\" (dash0-cli_850718d5833c93fc924c0ab2b34e7b4f)\n" +
					"  multi-alert.yaml\n" +
					"    * Delete Check rule \"g - a\" (m--g-a)\n" +
					"    * Delete Check rule \"g - b\" (m--g-b)\n" +
					"  origin.yaml\n" +
					"    * Delete PrometheusRule \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"PrometheusRule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"g - a\",\n" +
					"        \"originOrId\": \"dash0-cli_8004f302cb27e270efd5dcd8d026f5e5\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      },\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Recording rule\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_850718d5833c93fc924c0ab2b34e7b4f\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"multi-alert.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"g - a\",\n" +
					"        \"originOrId\": \"m--g-a\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      },\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"g - b\",\n" +
					"        \"originOrId\": \"m--g-b\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"PrometheusRule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete PrometheusRule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Check rule \"g - a\" (dash0-cli_8004f302cb27e270efd5dcd8d026f5e5)\n" +
					"  Delete Recording rule \"inferred\" (dash0-cli_850718d5833c93fc924c0ab2b34e7b4f)\n" +
					"multi-alert.yaml\n" +
					"  Delete Check rule \"g - a\" (m--g-a)\n" +
					"  Delete Check rule \"g - b\" (m--g-b)\n" +
					"origin.yaml\n" +
					"  Delete PrometheusRule \"checkout\" (o)\n",
				err: "6 differences pending",
				requests: []string{
					"GET /api/alerting/check-rules/dash0-cli_8004f302cb27e270efd5dcd8d026f5e5?dataset=ds",
					"GET /api/recording-rules/dash0-cli_850718d5833c93fc924c0ab2b34e7b4f?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Check rule \"g - a\" (dash0-cli_8004f302cb27e270efd5dcd8d026f5e5) deleted\n" +
					"PrometheusRule \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"PrometheusRule \"multi\" (m) deleted\n" +
					"PrometheusRule \"checkout\" (o) deleted\n" +
					"Recording rule \"inferred\" (dash0-cli_850718d5833c93fc924c0ab2b34e7b4f) deleted\n",
				requests: []string{
					"GET /api/alerting/check-rules/dash0-cli_8004f302cb27e270efd5dcd8d026f5e5?dataset=ds",
					"DELETE /api/alerting/check-rules/dash0-cli_8004f302cb27e270efd5dcd8d026f5e5?dataset=ds",
					"DELETE /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/recording-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/recording-rules/dash0-cli_dd2229d9c437266800ab5a5d1a8dd019?dataset=ds",
					"DELETE /api/alerting/check-rules/m?dataset=ds",
					"DELETE /api/alerting/check-rules/m--g-a?dataset=ds",
					"DELETE /api/alerting/check-rules/m--g-b?dataset=ds",
					"GET /api/recording-rules/m?dataset=ds",
					"DELETE /api/recording-rules/dash0-cli_f76ff666f70453a266b30e203dc3d79a?dataset=ds",
					"DELETE /api/alerting/check-rules/o?dataset=ds",
					"DELETE /api/recording-rules/o?dataset=ds",
					"GET /api/recording-rules/dash0-cli_850718d5833c93fc924c0ab2b34e7b4f?dataset=ds",
					"DELETE /api/recording-rules/dash0-cli_850718d5833c93fc924c0ab2b34e7b4f?dataset=ds",
				},
			},
		},
		"persesdashboard": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete PersesDashboard \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete PersesDashboard \"inferred\" (dash0-cli_987b7915740880b8da42807caedee744)\n" +
					"  origin.yaml\n" +
					"    * Delete PersesDashboard \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"PersesDashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"PersesDashboard\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_987b7915740880b8da42807caedee744\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"PersesDashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete PersesDashboard \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete PersesDashboard \"inferred\" (dash0-cli_987b7915740880b8da42807caedee744)\n" +
					"origin.yaml\n" +
					"  Delete PersesDashboard \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/dashboards/dash0-cli_987b7915740880b8da42807caedee744?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "PersesDashboard \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"PersesDashboard \"inferred\" (dash0-cli_987b7915740880b8da42807caedee744) deleted\n" +
					"PersesDashboard \"checkout\" (o) deleted\n",
				requests: []string{
					"GET /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/dashboards/dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23?dataset=ds",
					"GET /api/dashboards/dash0-cli_987b7915740880b8da42807caedee744?dataset=ds",
					"DELETE /api/dashboards/dash0-cli_987b7915740880b8da42807caedee744?dataset=ds",
					"DELETE /api/dashboards/o?dataset=ds",
				},
			},
		},
		"spamfilter": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Spam filter \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Spam filter \"inferred\" (dash0-cli_5f062d5d70a7f4a76cffb64122831d1e)\n" +
					"  origin.yaml\n" +
					"    * Delete Spam filter \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Spam filter\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Spam filter\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_5f062d5d70a7f4a76cffb64122831d1e\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Spam filter\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Spam filter \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Spam filter \"inferred\" (dash0-cli_5f062d5d70a7f4a76cffb64122831d1e)\n" +
					"origin.yaml\n" +
					"  Delete Spam filter \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/spam-filters/dash0-cli_5f062d5d70a7f4a76cffb64122831d1e?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Spam filter \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Spam filter \"inferred\" (dash0-cli_5f062d5d70a7f4a76cffb64122831d1e) deleted\n" +
					"Spam filter \"checkout\" (o) deleted\n",
				stderr: "warning: spam filter \"checkout\" (11111111-1111-4111-8111-111111111111) was identified by dash0.com/id alone; --since deletes it at that id, or at its inferred origin when the id is not found, but a spam filter that an earlier dash0 version created by POST sits at a server-assigned id, and this delete misses it; set dash0.com/origin on spam filters you manage with --since\n",
				requests: []string{
					"GET /api/spam-filters/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/spam-filters/dash0-cli_8ecbbb9380552fc47bafd305cbaccb0e?dataset=ds",
					"GET /api/spam-filters/dash0-cli_5f062d5d70a7f4a76cffb64122831d1e?dataset=ds",
					"DELETE /api/spam-filters/dash0-cli_5f062d5d70a7f4a76cffb64122831d1e?dataset=ds",
					"DELETE /api/spam-filters/o?dataset=ds",
				},
			},
		},
		"notificationchannel": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Notification channel \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Notification channel \"inferred\" (dash0-cli_2364f55867bed82210f04fe28b991a28)\n" +
					"  origin.yaml\n" +
					"    * Delete Notification channel \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Notification channel\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Notification channel\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_2364f55867bed82210f04fe28b991a28\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Notification channel\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Notification channel \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Notification channel \"inferred\" (dash0-cli_2364f55867bed82210f04fe28b991a28)\n" +
					"origin.yaml\n" +
					"  Delete Notification channel \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/notification-channels/dash0-cli_2364f55867bed82210f04fe28b991a28",
				},
			},
			apply: cliRun{
				stdout: "Notification channel \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Notification channel \"inferred\" (dash0-cli_2364f55867bed82210f04fe28b991a28) deleted\n" +
					"Notification channel \"checkout\" (o) deleted\n",
				requests: []string{
					"GET /api/notification-channels/11111111-1111-4111-8111-111111111111",
					"DELETE /api/notification-channels/dash0-cli_3ff09d342d572e09165753286efcd67f",
					"GET /api/notification-channels/dash0-cli_2364f55867bed82210f04fe28b991a28",
					"DELETE /api/notification-channels/dash0-cli_2364f55867bed82210f04fe28b991a28",
					"DELETE /api/notification-channels/o",
				},
			},
		},
		"team": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Team \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Team \"inferred\" (dash0-cli_8b742f26990688092a2ad5bbb6af74ab)\n" +
					"  origin.yaml\n" +
					"    * Delete Team \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Team\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Team\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_8b742f26990688092a2ad5bbb6af74ab\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Team\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Team \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Team \"inferred\" (dash0-cli_8b742f26990688092a2ad5bbb6af74ab)\n" +
					"origin.yaml\n" +
					"  Delete Team \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/teams/dash0-cli_8b742f26990688092a2ad5bbb6af74ab",
				},
			},
			apply: cliRun{
				stdout: "Team \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Team \"inferred\" (dash0-cli_8b742f26990688092a2ad5bbb6af74ab) deleted\n" +
					"Team \"checkout\" (o) deleted\n",
				stderr: "warning: team \"checkout\" (11111111-1111-4111-8111-111111111111) was identified by dash0.com/id alone; --since deletes it at that id, or at its inferred origin when the id is not found, but a team that an earlier dash0 version created by POST sits at a server-assigned id, and this delete misses it; set dash0.com/origin on teams you manage with --since\n",
				requests: []string{
					"GET /api/teams/11111111-1111-4111-8111-111111111111",
					"DELETE /api/teams/dash0-cli_bcd2e925dfd133e960739b9c63643445",
					"GET /api/teams/dash0-cli_8b742f26990688092a2ad5bbb6af74ab",
					"DELETE /api/teams/dash0-cli_8b742f26990688092a2ad5bbb6af74ab",
					"DELETE /api/teams/o",
				},
			},
		},
		"timeseriesaggregation": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Time series aggregation \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Time series aggregation \"inferred\" (dash0-cli_0deae68144b75e1f1bafd050a9e1391f)\n" +
					"  origin.yaml\n" +
					"    * Delete Time series aggregation \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Time series aggregation\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Time series aggregation\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_0deae68144b75e1f1bafd050a9e1391f\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Time series aggregation\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Time series aggregation \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Time series aggregation \"inferred\" (dash0-cli_0deae68144b75e1f1bafd050a9e1391f)\n" +
					"origin.yaml\n" +
					"  Delete Time series aggregation \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/time-series-aggregations/dash0-cli_0deae68144b75e1f1bafd050a9e1391f?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Time series aggregation \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Time series aggregation \"inferred\" (dash0-cli_0deae68144b75e1f1bafd050a9e1391f) deleted\n" +
					"Time series aggregation \"checkout\" (o) deleted\n",
				requests: []string{
					"GET /api/time-series-aggregations/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/time-series-aggregations/dash0-cli_41239827ed36ba40e01de4cc9d4e8315?dataset=ds",
					"GET /api/time-series-aggregations/dash0-cli_0deae68144b75e1f1bafd050a9e1391f?dataset=ds",
					"DELETE /api/time-series-aggregations/dash0-cli_0deae68144b75e1f1bafd050a9e1391f?dataset=ds",
					"DELETE /api/time-series-aggregations/o?dataset=ds",
				},
			},
		},
		"dataset": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 2 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Dataset \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  slug.yaml\n" +
					"    * Delete Dataset \"checkout\" (s)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Dataset\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"slug.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Dataset\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"s\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Dataset \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"slug.yaml\n" +
					"  Delete Dataset \"checkout\" (s)\n",
				err: "2 differences pending",
			},
			apply: cliRun{
				stdout: "Dataset \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Dataset \"checkout\" (s) deleted\n",
				requests: []string{
					"DELETE /api/datasets/11111111-1111-4111-8111-111111111111",
					"DELETE /api/datasets/s",
				},
			},
		},
		"skill": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Agent0 skill \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Agent0 skill \"inferred\" (dash0-cli_51c4c1459ed2c2c05793ac366152e767)\n" +
					"  origin.yaml\n" +
					"    * Delete Agent0 skill \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Agent0 skill\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Agent0 skill\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_51c4c1459ed2c2c05793ac366152e767\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Agent0 skill\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Agent0 skill \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Agent0 skill \"inferred\" (dash0-cli_51c4c1459ed2c2c05793ac366152e767)\n" +
					"origin.yaml\n" +
					"  Delete Agent0 skill \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/agent0/custom-skills/dash0-cli_51c4c1459ed2c2c05793ac366152e767",
				},
			},
			apply: cliRun{
				stdout: "Agent0 skill \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Agent0 skill \"inferred\" (dash0-cli_51c4c1459ed2c2c05793ac366152e767) deleted\n" +
					"Agent0 skill \"checkout\" (o) deleted\n",
				requests: []string{
					"GET /api/agent0/custom-skills/11111111-1111-4111-8111-111111111111",
					"DELETE /api/agent0/custom-skills/dash0-cli_95637659fc967c84d5d13302af42475c",
					"GET /api/agent0/custom-skills/dash0-cli_51c4c1459ed2c2c05793ac366152e767",
					"DELETE /api/agent0/custom-skills/dash0-cli_51c4c1459ed2c2c05793ac366152e767",
					"DELETE /api/agent0/custom-skills/o",
				},
			},
		},
		"awsmetricscrapeconfig": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 1 deletion pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete AWS metric scrape config \"<name>\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"AWS metric scrape config\",\n" +
					"        \"name\": \"\\u003cname\\u003e\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete AWS metric scrape config \"<name>\" (11111111-1111-4111-8111-111111111111)\n",
				err: "1 difference pending",
			},
			apply: cliRun{
				stdout: "AWS metric scrape config \"<name>\" (11111111-1111-4111-8111-111111111111) cleared\n",
				requests: []string{
					"DELETE /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111",
				},
			},
		},
		"generativeaievaluation": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Eval \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Eval \"inferred\" (dash0-cli_fd5d5116fc6e2385499da11debfc3f23)\n" +
					"  origin.yaml\n" +
					"    * Delete Eval \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Eval\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Eval\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_fd5d5116fc6e2385499da11debfc3f23\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Eval\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Eval \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Eval \"inferred\" (dash0-cli_fd5d5116fc6e2385499da11debfc3f23)\n" +
					"origin.yaml\n" +
					"  Delete Eval \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/generative-ai-evaluations/dash0-cli_fd5d5116fc6e2385499da11debfc3f23?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Eval \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Eval \"inferred\" (dash0-cli_fd5d5116fc6e2385499da11debfc3f23) deleted\n" +
					"Eval \"checkout\" (o) deleted\n",
				stderr: "warning: eval \"checkout\" (11111111-1111-4111-8111-111111111111) was identified by dash0.com/id alone; --since deletes it at that id, or at its inferred origin when the id is not found, but an eval that an earlier dash0 version created by POST sits at a server-assigned id, and this delete misses it; set dash0.com/origin on evals you manage with --since\n",
				requests: []string{
					"GET /api/generative-ai-evaluations/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/generative-ai-evaluations/dash0-cli_a066261debeec3968b41f4a0d21806cd?dataset=ds",
					"GET /api/generative-ai-evaluations/dash0-cli_fd5d5116fc6e2385499da11debfc3f23?dataset=ds",
					"DELETE /api/generative-ai-evaluations/dash0-cli_fd5d5116fc6e2385499da11debfc3f23?dataset=ds",
					"DELETE /api/generative-ai-evaluations/o?dataset=ds",
				},
			},
		},
		"signaltometrics": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Signal-to-metrics rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Signal-to-metrics rule \"inferred\" (dash0-cli_7759667f07ef098998a7d4d6be729c24)\n" +
					"  origin.yaml\n" +
					"    * Delete Signal-to-metrics rule \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Signal-to-metrics rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Signal-to-metrics rule\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_7759667f07ef098998a7d4d6be729c24\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Signal-to-metrics rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Signal-to-metrics rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Signal-to-metrics rule \"inferred\" (dash0-cli_7759667f07ef098998a7d4d6be729c24)\n" +
					"origin.yaml\n" +
					"  Delete Signal-to-metrics rule \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/signal-to-metrics/dash0-cli_7759667f07ef098998a7d4d6be729c24?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Signal-to-metrics rule \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Signal-to-metrics rule \"inferred\" (dash0-cli_7759667f07ef098998a7d4d6be729c24) deleted\n" +
					"Signal-to-metrics rule \"checkout\" (o) deleted\n",
				stderr: "warning: signal-to-metrics rule \"checkout\" (11111111-1111-4111-8111-111111111111) was identified by dash0.com/id alone; --since deletes it at that id, or at its inferred origin when the id is not found, but a signal-to-metrics rule that an earlier dash0 version created by POST sits at a server-assigned id, and this delete misses it; set dash0.com/origin on signal-to-metrics rules you manage with --since\n",
				requests: []string{
					"GET /api/signal-to-metrics/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/signal-to-metrics/dash0-cli_6a41e519ef6e238e992ee15aef91eeb4?dataset=ds",
					"GET /api/signal-to-metrics/dash0-cli_7759667f07ef098998a7d4d6be729c24?dataset=ds",
					"DELETE /api/signal-to-metrics/dash0-cli_7759667f07ef098998a7d4d6be729c24?dataset=ds",
					"DELETE /api/signal-to-metrics/o?dataset=ds",
				},
			},
		},
		"sampling": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Sampling rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Sampling rule \"inferred\" (dash0-cli_b7c250afd8e2f09be1b3bbfc20c80a0c)\n" +
					"  origin.yaml\n" +
					"    * Delete Sampling rule \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Sampling rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Sampling rule\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_b7c250afd8e2f09be1b3bbfc20c80a0c\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Sampling rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Sampling rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Sampling rule \"inferred\" (dash0-cli_b7c250afd8e2f09be1b3bbfc20c80a0c)\n" +
					"origin.yaml\n" +
					"  Delete Sampling rule \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/sampling-rules/dash0-cli_b7c250afd8e2f09be1b3bbfc20c80a0c?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Sampling rule \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Sampling rule \"inferred\" (dash0-cli_b7c250afd8e2f09be1b3bbfc20c80a0c) deleted\n" +
					"Sampling rule \"checkout\" (o) deleted\n",
				stderr: "warning: sampling rule \"checkout\" (11111111-1111-4111-8111-111111111111) was identified by dash0.com/id alone; --since deletes it at that id, or at its inferred origin when the id is not found, but a sampling rule that an earlier dash0 version created by POST sits at a server-assigned id, and this delete misses it; set dash0.com/origin on sampling rules you manage with --since\n",
				requests: []string{
					"GET /api/sampling-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/sampling-rules/dash0-cli_e284652e8ae253e0ae52087d4ea1dee1?dataset=ds",
					"GET /api/sampling-rules/dash0-cli_b7c250afd8e2f09be1b3bbfc20c80a0c?dataset=ds",
					"DELETE /api/sampling-rules/dash0-cli_b7c250afd8e2f09be1b3bbfc20c80a0c?dataset=ds",
					"DELETE /api/sampling-rules/o?dataset=ds",
				},
			},
		},
		"telemetrytransformationrule": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 3 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete Telemetry transformation rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"  inferred.yaml\n" +
					"    * Delete Telemetry transformation rule \"inferred\" (dash0-cli_977a47ffb752d454582209bf45b680f2)\n" +
					"  origin.yaml\n" +
					"    * Delete Telemetry transformation rule \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Telemetry transformation rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"inferred.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Telemetry transformation rule\",\n" +
					"        \"name\": \"inferred\",\n" +
					"        \"originOrId\": \"dash0-cli_977a47ffb752d454582209bf45b680f2\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"origin.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"Telemetry transformation rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete Telemetry transformation rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n" +
					"inferred.yaml\n" +
					"  Delete Telemetry transformation rule \"inferred\" (dash0-cli_977a47ffb752d454582209bf45b680f2)\n" +
					"origin.yaml\n" +
					"  Delete Telemetry transformation rule \"checkout\" (o)\n",
				err: "3 differences pending",
				requests: []string{
					"GET /api/telemetry-transformation-rules/dash0-cli_977a47ffb752d454582209bf45b680f2?dataset=ds",
				},
			},
			apply: cliRun{
				stdout: "Telemetry transformation rule \"checkout\" (11111111-1111-4111-8111-111111111111) deleted\n" +
					"Telemetry transformation rule \"inferred\" (dash0-cli_977a47ffb752d454582209bf45b680f2) deleted\n" +
					"Telemetry transformation rule \"checkout\" (o) deleted\n",
				requests: []string{
					"GET /api/telemetry-transformation-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"DELETE /api/telemetry-transformation-rules/dash0-cli_8a9a93a032a26d7627103a123c5aae17?dataset=ds",
					"GET /api/telemetry-transformation-rules/dash0-cli_977a47ffb752d454582209bf45b680f2?dataset=ds",
					"DELETE /api/telemetry-transformation-rules/dash0-cli_977a47ffb752d454582209bf45b680f2?dataset=ds",
					"DELETE /api/telemetry-transformation-rules/o?dataset=ds",
				},
			},
		},
		"awsloggroupinstrumentationpolicy": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 1 deletion pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete AWS log-group policy \"<name>\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"AWS log-group policy\",\n" +
					"        \"name\": \"\\u003cname\\u003e\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete AWS log-group policy \"<name>\" (11111111-1111-4111-8111-111111111111)\n",
				err: "1 difference pending",
			},
			apply: cliRun{
				stdout: "AWS log-group policy \"<name>\" (11111111-1111-4111-8111-111111111111) deleted\n",
				requests: []string{
					"GET /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111",
					"DELETE /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111?disposition=keep&expectedRevision=0",
				},
			},
		},
		"darkplanerepositorysettings": {
			dryRun: cliRun{
				stdout: "Dry run: 0 documents from 0 files validated; 2 deletions pending due to --since '$REF'\n" +
					"  id.yaml\n" +
					"    * Delete AutoMerge settings \"acme/api\" (11111111-1111-4111-8111-111111111111)\n" +
					"  slug.yaml\n" +
					"    * Delete AutoMerge settings \"acme/web\" (acme/web)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"id.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"AutoMerge settings\",\n" +
					"        \"name\": \"acme/api\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  },\n" +
					"  {\n" +
					"    \"path\": \"slug.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"delete\",\n" +
					"        \"kind\": \"AutoMerge settings\",\n" +
					"        \"name\": \"acme/web\",\n" +
					"        \"originOrId\": \"acme/web\",\n" +
					"        \"since\": \"$REF\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diff: cliRun{
				stdout: "id.yaml\n" +
					"  Delete AutoMerge settings \"acme/api\" (11111111-1111-4111-8111-111111111111)\n" +
					"slug.yaml\n" +
					"  Delete AutoMerge settings \"acme/web\" (acme/web)\n",
				err: "2 differences pending",
			},
			apply: cliRun{
				stdout: "AutoMerge settings \"acme/api\" (11111111-1111-4111-8111-111111111111) cleared\n" +
					"AutoMerge settings \"acme/web\" cleared\n",
				requests: []string{
					"DELETE /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings",
					"GET /api/darkplane/repositories?limit=200&search=acme%2Fweb",
					"DELETE /api/darkplane/repositories/22222222-2222-4222-8222-222222222222/settings",
				},
			},
		},
	}

	for _, kind := range asset.ValidKinds {
		t.Run(kind, func(t *testing.T) {
			target := filepath.Join(repoDir, kind)
			server, _ := newFakeAPI(t)
			// Apply the documents as they were at the ref, so --since finds what
			// apply wrote.
			seeded := runCLI(t, server, placeholders, false, "apply", "-f", checkoutAt(t, repoDir, ref, kind))
			require.Empty(t, seeded.err)
			got := sinceCharacterization{
				dryRun:     runCLI(t, server, placeholders, false, "apply", "-f", target, "--since", ref, "--dry-run"),
				dryRunJSON: runCLI(t, server, placeholders, true, "apply", "-f", target, "--since", ref, "--dry-run"),
				diff:       runCLI(t, server, placeholders, false, "diff", "-f", target, "--since", ref),
				apply:      runCLI(t, server, placeholders, false, "apply", "-f", target, "--since", ref, "--force"),
			}
			assertCharacterization(t, want, got)
		})
	}
}

// TestApplyValidation_KindCharacterization pins, for every kind, the error
// apply reports for an invalid document, before it sends any request.
func TestApplyValidation_KindCharacterization(t *testing.T) {
	testutil.SetupTestEnv(t)

	want := map[string]string{
		"dashboard": "validation failed with 1 error:\n" +
			"  document 1: metadata.labels[\"dash0.com/origin\"] (\"o\") and metadata.dash0Extensions.id (\"i\") must be equal; set only metadata.labels[\"dash0.com/origin\"], and move \"i\" to metadata.labels[\"dash0.com/id\"] if it is the id of an existing dashboard",
		"ephemeraldashboard": "validation failed with 1 error:\n" +
			"  document 1: an EphemeralDashboard requires spec.ttl, a duration such as 1d or 12h",
		"checkrule": "validation failed with 1 error:\n" +
			"  document 1: \"checkout\": the check rule sets id \"11111111-1111-4111-8111-111111111111\" and dash0.com/origin \"o\", which differ, so only the first apply would succeed; remove dash0.com/origin or the id",
		"syntheticcheck": "validation failed with 1 error:\n" +
			"  2 documents have no dash0.com/origin and the same kind, metadata.name, and dataset, so any of them created by inferred origin \"dash0-cli_f2debf26c52f473e7a4b1816c6f299ca\" would replace the others; set dash0.com/origin on each:\n" +
			"    document 1\n" +
			"    document 2",
		"slo": "validation failed with 1 error:\n" +
			"  2 documents have no dash0.com/origin and the same kind, metadata.name, and dataset, so any of them created by inferred origin \"dash0-cli_2b7c28a0ab687522b9ed77c33344bc6f\" would replace the others; set dash0.com/origin on each:\n" +
			"    document 1\n" +
			"    document 2",
		"view": "validation failed with 1 error:\n" +
			"  2 documents have no dash0.com/origin and the same kind, metadata.name, and dataset, so any of them created by inferred origin \"dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870\" would replace the others; set dash0.com/origin on each:\n" +
			"    document 1\n" +
			"    document 2",
		"prometheusrule": "validation failed with 1 error:\n" +
			"  document 1: PrometheusRule contains no alerting or recording rules",
		"persesdashboard": "validation failed with 1 error:\n" +
			"  2 documents have no dash0.com/origin and the same kind, metadata.name, and dataset, so any of them created by inferred origin \"dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23\" would replace the others; set dash0.com/origin on each:\n" +
			"    document 1\n" +
			"    document 2",
		"spamfilter": "validation failed with 1 error:\n" +
			"  document 1: unsupported spam filter apiVersion \"v9\" (supported: \"v1alpha1\", \"v1alpha2\")",
		"notificationchannel": "validation failed with 1 error:\n" +
			"  2 documents have no dash0.com/origin and the same kind, metadata.name, and dataset, so any of them created by inferred origin \"dash0-cli_3ff09d342d572e09165753286efcd67f\" would replace the others; set dash0.com/origin on each:\n" +
			"    document 1\n" +
			"    document 2",
		"team": "validation failed with 1 error:\n" +
			"  2 documents have no dash0.com/origin and the same kind, metadata.name, and dataset, so any of them created by inferred origin \"dash0-cli_bcd2e925dfd133e960739b9c63643445\" would replace the others; set dash0.com/origin on each:\n" +
			"    document 1\n" +
			"    document 2",
		"timeseriesaggregation": "validation failed with 1 error:\n" +
			"  2 documents have no dash0.com/origin and the same kind, metadata.name, and dataset, so any of them created by inferred origin \"dash0-cli_41239827ed36ba40e01de4cc9d4e8315\" would replace the others; set dash0.com/origin on each:\n" +
			"    document 1\n" +
			"    document 2",
		"dataset": "validation failed with 1 error:\n" +
			"  document 1: dataset definition requires a slug in spec.slug or metadata.labels[\"dash0.com/id\"]",
		"skill": "validation failed with 1 error:\n" +
			"  document 1: Agent0 skill definition requires a SKILL.md file in spec.files",
		"awsmetricscrapeconfig": "validation failed with 1 error:\n" +
			"  document 1: spec.namespaces is required; set it to [] to stop all scraping for the integration",
		"generativeaievaluation": "validation failed with 1 error:\n" +
			"  document 1: eval definition requires spec.judge.model",
		"signaltometrics": "validation failed with 1 error:\n" +
			"  2 documents have no dash0.com/origin and the same kind, metadata.name, and dataset, so any of them created by inferred origin \"dash0-cli_6a41e519ef6e238e992ee15aef91eeb4\" would replace the others; set dash0.com/origin on each:\n" +
			"    document 1\n" +
			"    document 2",
		"sampling": "validation failed with 1 error:\n" +
			"  document 1: sampling rule definition requires spec.enabled\n" +
			"Hint: set spec.enabled to true or false; without it the rule would be created disabled",
		"telemetrytransformationrule": "validation failed with 1 error:\n" +
			"  spec.priority must be 0, 100, 200, 300, or 400",
		"awsloggroupinstrumentationpolicy": "validation failed with 1 error:\n" +
			"  document 1: spec.rules is required; set it to [] for a policy that matches no log group",
		"darkplanerepositorysettings": "validation failed with 1 error:\n" +
			"  document 1: spec.triggerMode, spec.waitForChecks, spec.softThreshold, spec.softRiskCriteria required: an update replaces the whole settings spec, so export the current settings with 'get -o yaml' and edit that",
	}

	for _, kind := range asset.ValidKinds {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			file := writeAssetFile(t, dir, invalidKindDocument(t, kind))
			server, _ := newFakeAPI(t)
			run := runCLI(t, server, map[string]string{"$DIR": dir}, false, "apply", "-f", file)
			assert.Empty(t, run.requests)
			assertCharacterization(t, want, run.err)
		})
	}
}

// outputCharacterization is what apply, apply --dry-run, and diff print for
// one document of a kind, first as a create and then as an update.
type outputCharacterization struct {
	dryRun         cliRun
	dryRunJSON     cliRun
	diffCreate     cliRun
	diffCreateJSON cliRun
	applyCreate    cliRun
	diffUpdate     cliRun
	diffUpdateJSON cliRun
	applyUpdate    cliRun
}

// TestApplyAndDiffOutput_KindCharacterization pins, for every kind, the
// output of apply, apply --dry-run, and diff, in text and in agent mode.
// Change this table only together with a user-facing change.
func TestApplyAndDiffOutput_KindCharacterization(t *testing.T) {
	testutil.SetupTestEnv(t)

	want := map[string]outputCharacterization{
		"dashboard": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Dashboard \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Dashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Dashboard \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Dashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Dashboard \"checkout\" (o) created\n",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
					"PUT /api/dashboards/o?dataset=ds {\"kind\":\"Dashboard\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"o\"},\"name\":\"checkout\"},\"spec\":{\"display\":{\"name\":\"checkout\"}}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Dashboard (before)\n" +
					"+++ Dashboard (after)\n" +
					"@@ -1,7 +1,7 @@\n" +
					" metadata:\n" +
					"   labels:\n" +
					"     dash0.com/origin: o\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Dashboard\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Dashboard (before)\n" +
					"+++ Dashboard (after)\n" +
					"@@ -1,5 +1,5 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
					"PUT /api/dashboards/o?dataset=ds {\"kind\":\"Dashboard\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"display\":{\"name\":\"changed\"}}}",
				},
			},
		},
		"ephemeraldashboard": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Ephemeral dashboard \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Ephemeral dashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Ephemeral dashboard \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Ephemeral dashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Ephemeral dashboard \"checkout\" (o) created\n",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
					"PUT /api/dashboards/o?dataset=ds {\"kind\":\"EphemeralDashboard\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"o\"},\"name\":\"checkout\"},\"spec\":{\"display\":{\"name\":\"checkout\"},\"ttl\":\"1d\"}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Ephemeral dashboard (before)\n" +
					"+++ Ephemeral dashboard (after)\n" +
					"@@ -1,8 +1,8 @@\n" +
					" metadata:\n" +
					"   labels:\n" +
					"     dash0.com/origin: o\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   ttl: 1d\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Ephemeral dashboard\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Ephemeral dashboard (before)\n" +
					"+++ Ephemeral dashboard (after)\n" +
					"@@ -1,6 +1,6 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   ttl: 1d\n",
				requests: []string{
					"GET /api/dashboards/o?dataset=ds",
					"PUT /api/dashboards/o?dataset=ds {\"kind\":\"EphemeralDashboard\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"display\":{\"name\":\"changed\"},\"ttl\":\"1d\"}}",
				},
			},
		},
		"checkrule": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Check rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Check rule \"checkout\" (11111111-1111-4111-8111-111111111111)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Check rule \"checkout\" (11111111-1111-4111-8111-111111111111) created\n",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"PUT /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds {\"expression\":\"up == 0\",\"id\":\"11111111-1111-4111-8111-111111111111\",\"name\":\"checkout\"}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Check rule (before)\n" +
					"+++ Check rule (after)\n" +
					"@@ -1,3 +1,3 @@\n" +
					" expression: up == 0\n" +
					" id: 11111111-1111-4111-8111-111111111111\n" +
					"-name: checkout\n" +
					"+name: changed\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Check rule (before)\n" +
					"+++ Check rule (after)\n" +
					"@@ -1,3 +1,3 @@\n" +
					" expression: up == 0\n" +
					" id: 11111111-1111-4111-8111-111111111111\n" +
					"-name: checkout\n" +
					"+name: changed\n",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"PUT /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds {\"expression\":\"up == 0\",\"id\":\"11111111-1111-4111-8111-111111111111\",\"name\":\"changed\"}",
				},
			},
		},
		"syntheticcheck": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Synthetic check \"checkout\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Synthetic check\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Synthetic check \"checkout\" (dash0-cli_f2debf26c52f473e7a4b1816c6f299ca)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/synthetic-checks/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/synthetic-checks/dash0-cli_f2debf26c52f473e7a4b1816c6f299ca?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Synthetic check\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"dash0-cli_f2debf26c52f473e7a4b1816c6f299ca\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/synthetic-checks/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/synthetic-checks/dash0-cli_f2debf26c52f473e7a4b1816c6f299ca?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Synthetic check \"checkout\" created\n",
				requests: []string{
					"GET /api/synthetic-checks/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/synthetic-checks/dash0-cli_f2debf26c52f473e7a4b1816c6f299ca?dataset=ds",
					"PUT /api/synthetic-checks/dash0-cli_f2debf26c52f473e7a4b1816c6f299ca?dataset=ds {\"kind\":\"SyntheticCheck\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"dash0-cli_f2debf26c52f473e7a4b1816c6f299ca\"},\"name\":\"checkout\"},\"spec\":{\"enabled\":false,\"notifications\":{\"channels\":null},\"plugin\":null,\"retries\":null,\"schedule\":{\"interval\":\"\",\"locations\":null,\"strategy\":\"\"}}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Synthetic check (before)\n" +
					"+++ Synthetic check (after)\n" +
					"@@ -1,4 +1,6 @@\n" +
					" metadata:\n" +
					"+  annotations:\n" +
					"+    dash0.com/folder-path: /changed\n" +
					"   labels:\n" +
					"     dash0.com/id: 11111111-1111-4111-8111-111111111111\n" +
					"     dash0.com/origin: dash0-cli_f2debf26c52f473e7a4b1816c6f299ca\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/synthetic-checks/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Synthetic check\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/synthetic-checks/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Synthetic check (before)\n" +
					"+++ Synthetic check (after)\n" +
					"@@ -1,4 +1,6 @@\n" +
					" metadata:\n" +
					"+  annotations:\n" +
					"+    dash0.com/folder-path: /changed\n" +
					"   labels:\n" +
					"     dash0.com/id: 11111111-1111-4111-8111-111111111111\n" +
					"   name: checkout\n",
				requests: []string{
					"GET /api/synthetic-checks/11111111-1111-4111-8111-111111111111?dataset=ds",
					"PUT /api/synthetic-checks/11111111-1111-4111-8111-111111111111?dataset=ds {\"kind\":\"SyntheticCheck\",\"metadata\":{\"annotations\":{\"dash0.com/folder-path\":\"/changed\"},\"labels\":{\"dash0.com/id\":\"11111111-1111-4111-8111-111111111111\"},\"name\":\"checkout\"},\"spec\":{\"enabled\":false,\"notifications\":{\"channels\":null},\"plugin\":null,\"retries\":null,\"schedule\":{\"interval\":\"\",\"locations\":null,\"strategy\":\"\"}}}",
				},
			},
		},
		"slo": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply SLO \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"SLO\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create SLO \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/slos/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"SLO\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/slos/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "SLO \"checkout\" created\n",
				requests: []string{
					"GET /api/slos/o?dataset=ds",
					"PUT /api/slos/o?dataset=ds {\"apiVersion\":\"openslo.com/v1\",\"kind\":\"SLO\",\"metadata\":{\"labels\":{},\"name\":\"checkout\"},\"spec\":{\"budgetingMethod\":\"\",\"objectives\":null}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- SLO (before)\n" +
					"+++ SLO (after)\n" +
					"@@ -1,2 +1,2 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/slos/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"SLO\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/slos/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- SLO (before)\n" +
					"+++ SLO (after)\n" +
					"@@ -1,2 +1,2 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n",
				requests: []string{
					"GET /api/slos/o?dataset=ds",
					"PUT /api/slos/o?dataset=ds {\"apiVersion\":\"openslo.com/v1\",\"kind\":\"SLO\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"budgetingMethod\":\"\",\"objectives\":null}}",
				},
			},
		},
		"view": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply View \"checkout\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"View\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create View \"checkout\" (dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/views/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/views/dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"View\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/views/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/views/dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "View \"checkout\" created\n",
				requests: []string{
					"GET /api/views/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/views/dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870?dataset=ds",
					"PUT /api/views/dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870?dataset=ds {\"kind\":\"View\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870\"},\"name\":\"checkout\"},\"spec\":{\"display\":{\"name\":\"\"},\"type\":\"\"}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- View (before)\n" +
					"+++ View (after)\n" +
					"@@ -1,4 +1,6 @@\n" +
					" metadata:\n" +
					"+  annotations:\n" +
					"+    dash0.com/folder-path: /changed\n" +
					"   labels:\n" +
					"     dash0.com/id: 11111111-1111-4111-8111-111111111111\n" +
					"     dash0.com/origin: dash0-cli_7440a9a04e8812130e9c4dcbc5a3c870\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/views/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"View\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/views/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- View (before)\n" +
					"+++ View (after)\n" +
					"@@ -1,4 +1,6 @@\n" +
					" metadata:\n" +
					"+  annotations:\n" +
					"+    dash0.com/folder-path: /changed\n" +
					"   labels:\n" +
					"     dash0.com/id: 11111111-1111-4111-8111-111111111111\n" +
					"   name: checkout\n",
				requests: []string{
					"GET /api/views/11111111-1111-4111-8111-111111111111?dataset=ds",
					"PUT /api/views/11111111-1111-4111-8111-111111111111?dataset=ds {\"kind\":\"View\",\"metadata\":{\"annotations\":{\"dash0.com/folder-path\":\"/changed\"},\"labels\":{\"dash0.com/id\":\"11111111-1111-4111-8111-111111111111\"},\"name\":\"checkout\"},\"spec\":{\"display\":{\"name\":\"\"},\"type\":\"\"}}",
				},
			},
		},
		"prometheusrule": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply PrometheusRule \"checkout\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"PrometheusRule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Check rule \"g - a\" (11111111-1111-4111-8111-111111111111)\n" +
					"Create Recording rule \"checkout\" (dash0-cli_dd2229d9c437266800ab5a5d1a8dd019)\n",
				err: "2 differences pending",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/recording-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/recording-rules/dash0-cli_dd2229d9c437266800ab5a5d1a8dd019?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Check rule\",\n" +
					"        \"name\": \"g - a\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      },\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Recording rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"dash0-cli_dd2229d9c437266800ab5a5d1a8dd019\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "2 differences pending",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/recording-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/recording-rules/dash0-cli_dd2229d9c437266800ab5a5d1a8dd019?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Check rule \"g - a\" (11111111-1111-4111-8111-111111111111) created\n" +
					"Recording rule \"checkout\" created\n",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"PUT /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds {\"enabled\":true,\"expression\":\"up == 0\",\"id\":\"11111111-1111-4111-8111-111111111111\",\"name\":\"g - a\"}",
					"GET /api/recording-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/recording-rules/dash0-cli_dd2229d9c437266800ab5a5d1a8dd019?dataset=ds",
					"PUT /api/recording-rules/dash0-cli_dd2229d9c437266800ab5a5d1a8dd019?dataset=ds {\"apiVersion\":\"monitoring.coreos.com/v1\",\"kind\":\"PrometheusRule\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"dash0-cli_dd2229d9c437266800ab5a5d1a8dd019\"},\"name\":\"checkout\"},\"spec\":{\"groups\":[{\"name\":\"g\",\"rules\":[{\"expr\":\"up\",\"record\":\"r\"}]}]}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "Check rule \"g - a\": no changes\n" +
					"--- Recording rule (before)\n" +
					"+++ Recording rule (after)\n" +
					"@@ -6,5 +6,5 @@\n" +
					"   groups:\n" +
					"   - name: g\n" +
					"     rules:\n" +
					"-    - expr: up\n" +
					"+    - expr: up + 1\n" +
					"       record: r\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/recording-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Recording rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/recording-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "Check rule \"g - a\": no changes\n" +
					"--- Recording rule (before)\n" +
					"+++ Recording rule (after)\n" +
					"@@ -4,5 +4,5 @@\n" +
					"   groups:\n" +
					"   - name: g\n" +
					"     rules:\n" +
					"-    - expr: up\n" +
					"+    - expr: up + 1\n" +
					"       record: r\n",
				requests: []string{
					"GET /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"PUT /api/alerting/check-rules/11111111-1111-4111-8111-111111111111?dataset=ds {\"enabled\":true,\"expression\":\"up == 0\",\"id\":\"11111111-1111-4111-8111-111111111111\",\"name\":\"g - a\"}",
					"GET /api/recording-rules/11111111-1111-4111-8111-111111111111?dataset=ds",
					"PUT /api/recording-rules/11111111-1111-4111-8111-111111111111?dataset=ds {\"apiVersion\":\"monitoring.coreos.com/v1\",\"kind\":\"PrometheusRule\",\"metadata\":{\"labels\":{},\"name\":\"checkout\"},\"spec\":{\"groups\":[{\"name\":\"g\",\"rules\":[{\"expr\":\"up + 1\",\"record\":\"r\"}]}]}}",
				},
			},
		},
		"persesdashboard": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply PersesDashboard \"checkout\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"PersesDashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Dashboard \"checkout\" (dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/dashboards/dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"PersesDashboard\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/dashboards/dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Dashboard \"checkout\" (dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23) created\n",
				requests: []string{
					"GET /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
					"GET /api/dashboards/dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23?dataset=ds",
					"PUT /api/dashboards/dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23?dataset=ds {\"kind\":\"Dashboard\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23\"},\"name\":\"checkout\"},\"spec\":{\"display\":{\"name\":\"checkout\"},\"duration\":\"5m\",\"panels\":{}}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Dashboard (before)\n" +
					"+++ Dashboard (after)\n" +
					"@@ -1,8 +1,8 @@\n" +
					" metadata:\n" +
					"   labels:\n" +
					"     dash0.com/origin: dash0-cli_dc6fd4345ef58576eb19431fc1ccfa23\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   duration: 5m\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"PersesDashboard\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Dashboard (before)\n" +
					"+++ Dashboard (after)\n" +
					"@@ -1,6 +1,6 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   duration: 5m\n",
				requests: []string{
					"GET /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds",
					"PUT /api/dashboards/11111111-1111-4111-8111-111111111111?dataset=ds {\"kind\":\"Dashboard\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"display\":{\"name\":\"changed\"},\"duration\":\"5m\",\"panels\":{}}}",
				},
			},
		},
		"spamfilter": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Spam filter \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Spam filter\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Spam filter \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/spam-filters/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Spam filter\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/spam-filters/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Spam filter \"checkout\" created\n",
				requests: []string{
					"GET /api/spam-filters/o?dataset=ds",
					"PUT /api/spam-filters/o?dataset=ds {\"apiVersion\":\"v1alpha1\",\"kind\":\"Dash0SpamFilter\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"o\"},\"name\":\"checkout\"},\"spec\":{\"contexts\":[\"log\"],\"filter\":[]}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Spam filter (before)\n" +
					"+++ Spam filter (after)\n" +
					"@@ -1,7 +1,7 @@\n" +
					" metadata:\n" +
					"   labels:\n" +
					"     dash0.com/origin: o\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   contexts:\n" +
					"   - log\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/spam-filters/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Spam filter\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/spam-filters/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Spam filter (before)\n" +
					"+++ Spam filter (after)\n" +
					"@@ -1,5 +1,5 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   contexts:\n" +
					"   - log\n",
				requests: []string{
					"GET /api/spam-filters/o?dataset=ds",
					"PUT /api/spam-filters/o?dataset=ds {\"apiVersion\":\"v1alpha1\",\"kind\":\"Dash0SpamFilter\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"contexts\":[\"log\"],\"filter\":[]}}",
				},
			},
		},
		"notificationchannel": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Notification channel \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Notification channel\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Notification channel \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/notification-channels/o",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Notification channel\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/notification-channels/o",
				},
			},
			applyCreate: cliRun{
				stdout: "Notification channel \"checkout\" created\n",
				requests: []string{
					"GET /api/notification-channels/o",
					"PUT /api/notification-channels/o {\"kind\":\"Dash0NotificationChannel\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"o\"},\"name\":\"checkout\"},\"spec\":{\"config\":null,\"type\":\"slack\"}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Notification channel (before)\n" +
					"+++ Notification channel (after)\n" +
					"@@ -1,6 +1,6 @@\n" +
					" metadata:\n" +
					"   labels:\n" +
					"     dash0.com/origin: o\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   type: slack\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/notification-channels/o",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Notification channel\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/notification-channels/o",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Notification channel (before)\n" +
					"+++ Notification channel (after)\n" +
					"@@ -1,4 +1,4 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   type: slack\n",
				requests: []string{
					"GET /api/notification-channels/o",
					"PUT /api/notification-channels/o {\"kind\":\"Dash0NotificationChannel\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"config\":null,\"type\":\"slack\"}}",
				},
			},
		},
		"team": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Team \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Team\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Team \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/teams/o",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Team\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/teams/o",
				},
			},
			applyCreate: cliRun{
				stdout: "Team \"checkout\" created\n",
				requests: []string{
					"GET /api/teams/o",
					"PUT /api/teams/o {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"Dash0Team\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"o\"},\"name\":\"checkout\"},\"spec\":{\"display\":{\"color\":{\"from\":\"\",\"to\":\"\"},\"name\":\"checkout\"},\"members\":null}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Team (before)\n" +
					"+++ Team (after)\n" +
					"@@ -1,7 +1,7 @@\n" +
					" metadata:\n" +
					"   labels:\n" +
					"     dash0.com/origin: o\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/teams/o",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Team\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/teams/o",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Team (before)\n" +
					"+++ Team (after)\n" +
					"@@ -1,5 +1,5 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n",
				requests: []string{
					"GET /api/teams/o",
					"PUT /api/teams/o {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"Dash0Team\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"display\":{\"color\":{\"from\":\"\",\"to\":\"\"},\"name\":\"changed\"},\"members\":null}}",
				},
			},
		},
		"timeseriesaggregation": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Time series aggregation \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Time series aggregation\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Time series aggregation \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/time-series-aggregations/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Time series aggregation\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/time-series-aggregations/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Time series aggregation \"checkout\" created\n",
				requests: []string{
					"GET /api/time-series-aggregations/o?dataset=ds",
					"PUT /api/time-series-aggregations/o?dataset=ds {\"kind\":\"Dash0TimeSeriesAggregation\",\"metadata\":{\"labels\":{},\"name\":\"checkout\"},\"spec\":{\"enabled\":false,\"match\":{\"metricNameMatcher\":{\"operator\":\"\"}},\"sample\":{\"interval\":\"\"}}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Time series aggregation (before)\n" +
					"+++ Time series aggregation (after)\n" +
					"@@ -1,4 +1,4 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   enabled: false\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/time-series-aggregations/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Time series aggregation\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/time-series-aggregations/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Time series aggregation (before)\n" +
					"+++ Time series aggregation (after)\n" +
					"@@ -1,4 +1,4 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   enabled: false\n",
				requests: []string{
					"GET /api/time-series-aggregations/o?dataset=ds",
					"PUT /api/time-series-aggregations/o?dataset=ds {\"kind\":\"Dash0TimeSeriesAggregation\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"enabled\":false,\"match\":{\"metricNameMatcher\":{\"operator\":\"\"}},\"sample\":{\"interval\":\"\"}}}",
				},
			},
		},
		"dataset": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Dataset \"checkout\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Dataset\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Dataset \"checkout\" (11111111-1111-4111-8111-111111111111)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/datasets/11111111-1111-4111-8111-111111111111",
					"GET /api/datasets/dash0-cli_6607c9b6b409c12240c46a45369b2c8c",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Dataset\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/datasets/11111111-1111-4111-8111-111111111111",
					"GET /api/datasets/dash0-cli_6607c9b6b409c12240c46a45369b2c8c",
				},
			},
			applyCreate: cliRun{
				stdout: "Dataset \"checkout\" (11111111-1111-4111-8111-111111111111) created\n",
				requests: []string{
					"GET /api/datasets/11111111-1111-4111-8111-111111111111",
					"GET /api/datasets/dash0-cli_6607c9b6b409c12240c46a45369b2c8c",
					"PUT /api/datasets/dash0-cli_6607c9b6b409c12240c46a45369b2c8c {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"Dash0Dataset\",\"metadata\":{\"labels\":{\"dash0.com/id\":\"11111111-1111-4111-8111-111111111111\",\"dash0.com/origin\":\"dash0-cli_6607c9b6b409c12240c46a45369b2c8c\"},\"name\":\"checkout\"},\"spec\":{}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Dataset (before)\n" +
					"+++ Dataset (after)\n" +
					"@@ -2,4 +2,4 @@\n" +
					"   labels:\n" +
					"     dash0.com/id: 11111111-1111-4111-8111-111111111111\n" +
					"     dash0.com/origin: dash0-cli_6607c9b6b409c12240c46a45369b2c8c\n" +
					"-  name: checkout\n" +
					"+  name: changed\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/datasets/11111111-1111-4111-8111-111111111111",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Dataset\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/datasets/11111111-1111-4111-8111-111111111111",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Dataset (before)\n" +
					"+++ Dataset (after)\n" +
					"@@ -1,4 +1,4 @@\n" +
					" metadata:\n" +
					"   labels:\n" +
					"     dash0.com/id: 11111111-1111-4111-8111-111111111111\n" +
					"-  name: checkout\n" +
					"+  name: changed\n",
				requests: []string{
					"GET /api/datasets/11111111-1111-4111-8111-111111111111",
					"PUT /api/datasets/11111111-1111-4111-8111-111111111111 {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"Dash0Dataset\",\"metadata\":{\"labels\":{\"dash0.com/id\":\"11111111-1111-4111-8111-111111111111\"},\"name\":\"changed\"},\"spec\":{}}",
				},
			},
		},
		"skill": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Agent0 skill \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Agent0 skill\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Agent0 skill \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/agent0/custom-skills/o",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Agent0 skill\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/agent0/custom-skills/o",
				},
			},
			applyCreate: cliRun{
				stdout: "Agent0 skill \"checkout\" (o) created\n",
				requests: []string{
					"GET /api/agent0/custom-skills/o",
					"PUT /api/agent0/custom-skills/o {\"kind\":\"Dash0Skill\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"o\"}},\"spec\":{\"files\":[{\"content\":\"---\\nname: checkout\\ndescription: d\\n---\\n\",\"relativePath\":\"SKILL.md\"}]}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Agent0 skill (before)\n" +
					"+++ Agent0 skill (after)\n" +
					"@@ -5,7 +5,7 @@\n" +
					"   files:\n" +
					"   - content: |\n" +
					"       ---\n" +
					"-      name: checkout\n" +
					"+      name: changed\n" +
					"       description: d\n" +
					"       ---\n" +
					"     relativePath: SKILL.md\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/agent0/custom-skills/o",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Agent0 skill\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/agent0/custom-skills/o",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Agent0 skill (before)\n" +
					"+++ Agent0 skill (after)\n" +
					"@@ -1,11 +1,8 @@\n" +
					"-metadata:\n" +
					"-  labels:\n" +
					"-    dash0.com/origin: o\n" +
					" spec:\n" +
					"   files:\n" +
					"   - content: |\n" +
					"       ---\n" +
					"-      name: checkout\n" +
					"+      name: changed\n" +
					"       description: d\n" +
					"       ---\n" +
					"     relativePath: SKILL.md\n",
				requests: []string{
					"GET /api/agent0/custom-skills/o",
					"PUT /api/agent0/custom-skills/o {\"kind\":\"Dash0Skill\",\"metadata\":{\"labels\":{}},\"spec\":{\"files\":[{\"content\":\"---\\nname: changed\\ndescription: d\\n---\\n\",\"relativePath\":\"SKILL.md\"}]}}",
				},
			},
		},
		"awsmetricscrapeconfig": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply AWS metric scrape config (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"AWS metric scrape config\",\n" +
					"        \"name\": \"\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create AWS metric scrape config (11111111-1111-4111-8111-111111111111)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"AWS metric scrape config\",\n" +
					"        \"name\": \"\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111",
				},
			},
			applyCreate: cliRun{
				stdout: "AWS metric scrape config (11111111-1111-4111-8111-111111111111) created\n",
				requests: []string{
					"GET /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111",
					"PUT /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111 {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"Dash0AwsMetricScrapeConfig\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"dash0-cli_870df0d7e94596e130ee639293026103\"}},\"spec\":{\"namespaces\":[]}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- AWS metric scrape config (before)\n" +
					"+++ AWS metric scrape config (after)\n" +
					"@@ -1 +1,5 @@\n" +
					"-{}\n" +
					"+spec:\n" +
					"+  namespaces:\n" +
					"+  - metrics:\n" +
					"+    - Errors\n" +
					"+    namespace: AWS/Lambda\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"AWS metric scrape config\",\n" +
					"        \"name\": \"\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- AWS metric scrape config (before)\n" +
					"+++ AWS metric scrape config (after)\n" +
					"@@ -1 +1,5 @@\n" +
					"-{}\n" +
					"+spec:\n" +
					"+  namespaces:\n" +
					"+  - metrics:\n" +
					"+    - Errors\n" +
					"+    namespace: AWS/Lambda\n",
				requests: []string{
					"GET /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111",
					"PUT /api/aws-metric-scrape-configs/11111111-1111-4111-8111-111111111111 {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"Dash0AwsMetricScrapeConfig\",\"metadata\":{},\"spec\":{\"namespaces\":[{\"metrics\":[\"Errors\"],\"namespace\":\"AWS/Lambda\"}]}}",
				},
			},
		},
		"generativeaievaluation": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Eval \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Eval\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Eval \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/generative-ai-evaluations/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Eval\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/generative-ai-evaluations/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Eval \"checkout\" created\n",
				requests: []string{
					"GET /api/generative-ai-evaluations/o?dataset=ds",
					"PUT /api/generative-ai-evaluations/o?dataset=ds {\"kind\":\"Dash0GenerativeAiEvaluation\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"o\"},\"name\":\"checkout\"},\"spec\":{\"display\":{\"name\":\"checkout\"},\"enabled\":true,\"judge\":{\"model\":\"standard\",\"output\":{\"kind\":\"boolean\"},\"systemPrompt\":\"s\",\"userPrompt\":\"u\"},\"match\":{\"filters\":[{\"key\":\"gen_ai.operation.name\",\"operator\":\"is_set\"}]},\"sample\":{\"rate\":0.25}}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Eval (before)\n" +
					"+++ Eval (after)\n" +
					"@@ -1,10 +1,10 @@\n" +
					" metadata:\n" +
					"   labels:\n" +
					"     dash0.com/origin: o\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   enabled: true\n" +
					"   judge:\n" +
					"     model: standard\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/generative-ai-evaluations/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Eval\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/generative-ai-evaluations/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Eval (before)\n" +
					"+++ Eval (after)\n" +
					"@@ -1,8 +1,8 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   enabled: true\n" +
					"   judge:\n" +
					"     model: standard\n",
				requests: []string{
					"GET /api/generative-ai-evaluations/o?dataset=ds",
					"PUT /api/generative-ai-evaluations/o?dataset=ds {\"kind\":\"Dash0GenerativeAiEvaluation\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"display\":{\"name\":\"changed\"},\"enabled\":true,\"judge\":{\"model\":\"standard\",\"output\":{\"kind\":\"boolean\"},\"systemPrompt\":\"s\",\"userPrompt\":\"u\"},\"match\":{\"filters\":[{\"key\":\"gen_ai.operation.name\",\"operator\":\"is_set\"}]},\"sample\":{\"rate\":0.25}}}",
				},
			},
		},
		"signaltometrics": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Signal-to-metrics rule \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Signal-to-metrics rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Signal-to-metrics rule \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/signal-to-metrics/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Signal-to-metrics rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/signal-to-metrics/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Signal-to-metrics rule \"checkout\" created\n",
				requests: []string{
					"GET /api/signal-to-metrics/o?dataset=ds",
					"PUT /api/signal-to-metrics/o?dataset=ds {\"kind\":\"Dash0SignalToMetrics\",\"metadata\":{\"labels\":{},\"name\":\"checkout\"},\"spec\":{\"display\":{\"name\":\"checkout\"},\"enabled\":true,\"match\":{\"filters\":[],\"signal\":\"logs\"},\"output\":{\"interval\":\"1m\",\"name\":\"m\"}}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Signal-to-metrics rule (before)\n" +
					"+++ Signal-to-metrics rule (after)\n" +
					"@@ -1,8 +1,8 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   enabled: true\n" +
					"   match:\n" +
					"     signal: logs\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/signal-to-metrics/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Signal-to-metrics rule\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/signal-to-metrics/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Signal-to-metrics rule (before)\n" +
					"+++ Signal-to-metrics rule (after)\n" +
					"@@ -1,8 +1,8 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   enabled: true\n" +
					"   match:\n" +
					"     signal: logs\n",
				requests: []string{
					"GET /api/signal-to-metrics/o?dataset=ds",
					"PUT /api/signal-to-metrics/o?dataset=ds {\"kind\":\"Dash0SignalToMetrics\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"display\":{\"name\":\"changed\"},\"enabled\":true,\"match\":{\"filters\":[],\"signal\":\"logs\"},\"output\":{\"interval\":\"1m\",\"name\":\"m\"}}}",
				},
			},
		},
		"sampling": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Sampling rule \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Sampling rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Sampling rule \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/sampling-rules/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Sampling rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/sampling-rules/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Sampling rule \"checkout\" created\n",
				requests: []string{
					"GET /api/sampling-rules/o?dataset=ds",
					"PUT /api/sampling-rules/o?dataset=ds {\"kind\":\"Dash0Sampling\",\"metadata\":{\"labels\":{},\"name\":\"checkout\"},\"spec\":{\"conditions\":{\"kind\":\"error\",\"spec\":{}},\"display\":{\"name\":\"checkout\"},\"enabled\":false}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Sampling rule (before)\n" +
					"+++ Sampling rule (after)\n" +
					"@@ -1,8 +1,8 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   conditions:\n" +
					"     kind: error\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   enabled: false\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/sampling-rules/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Sampling rule\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/sampling-rules/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Sampling rule (before)\n" +
					"+++ Sampling rule (after)\n" +
					"@@ -1,8 +1,8 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   conditions:\n" +
					"     kind: error\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   enabled: false\n",
				requests: []string{
					"GET /api/sampling-rules/o?dataset=ds",
					"PUT /api/sampling-rules/o?dataset=ds {\"kind\":\"Dash0Sampling\",\"metadata\":{\"labels\":{},\"name\":\"changed\"},\"spec\":{\"conditions\":{\"kind\":\"error\",\"spec\":{}},\"display\":{\"name\":\"changed\"},\"enabled\":false}}",
				},
			},
		},
		"telemetrytransformationrule": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply Telemetry transformation rule \"checkout\" (o)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"Telemetry transformation rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "Create Telemetry transformation rule \"checkout\" (o)\n",
				err:    "1 difference pending",
				requests: []string{
					"GET /api/telemetry-transformation-rules/o?dataset=ds",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"Telemetry transformation rule\",\n" +
					"        \"name\": \"checkout\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/telemetry-transformation-rules/o?dataset=ds",
				},
			},
			applyCreate: cliRun{
				stdout: "Telemetry transformation rule \"checkout\" created\n",
				requests: []string{
					"GET /api/telemetry-transformation-rules/o?dataset=ds",
					"PUT /api/telemetry-transformation-rules/o?dataset=ds {\"kind\":\"Dash0TelemetryTransformationRule\",\"metadata\":{\"labels\":{\"dash0.com/dataset\":\"ds\"},\"name\":\"checkout\"},\"spec\":{\"context\":\"log\",\"display\":{\"name\":\"checkout\"},\"enabled\":true,\"priority\":100,\"signal\":\"logs\",\"transformations\":[{\"name\":\"t\",\"statements\":[\"set(attributes[\\\"a\\\"], \\\"b\\\")\"]}]}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- Telemetry transformation rule (before)\n" +
					"+++ Telemetry transformation rule (after)\n" +
					"@@ -1,9 +1,9 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   context: log\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   enabled: true\n" +
					"   priority: 100\n" +
					"   signal: logs\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/telemetry-transformation-rules/o?dataset=ds",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"Telemetry transformation rule\",\n" +
					"        \"name\": \"changed\",\n" +
					"        \"originOrId\": \"o\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/telemetry-transformation-rules/o?dataset=ds",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- Telemetry transformation rule (before)\n" +
					"+++ Telemetry transformation rule (after)\n" +
					"@@ -1,9 +1,9 @@\n" +
					" metadata:\n" +
					"-  name: checkout\n" +
					"+  name: changed\n" +
					" spec:\n" +
					"   context: log\n" +
					"   display:\n" +
					"-    name: checkout\n" +
					"+    name: changed\n" +
					"   enabled: true\n" +
					"   priority: 100\n" +
					"   signal: logs\n",
				requests: []string{
					"GET /api/telemetry-transformation-rules/o?dataset=ds",
					"PUT /api/telemetry-transformation-rules/o?dataset=ds {\"kind\":\"Dash0TelemetryTransformationRule\",\"metadata\":{\"labels\":{\"dash0.com/dataset\":\"ds\"},\"name\":\"changed\"},\"spec\":{\"context\":\"log\",\"display\":{\"name\":\"changed\"},\"enabled\":true,\"priority\":100,\"signal\":\"logs\",\"transformations\":[{\"name\":\"t\",\"statements\":[\"set(attributes[\\\"a\\\"], \\\"b\\\")\"]}]}}",
				},
			},
		},
		"awsloggroupinstrumentationpolicy": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply AWS log-group policy (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"AWS log-group policy\",\n" +
					"        \"name\": \"\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout:   "Create AWS log-group policy (11111111-1111-4111-8111-111111111111)\n",
				err:      "1 difference pending",
				requests: []string{"GET /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111"},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"create\",\n" +
					"        \"kind\": \"AWS log-group policy\",\n" +
					"        \"name\": \"\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err:      "1 difference pending",
				requests: []string{"GET /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111"},
			},
			applyCreate: cliRun{
				stdout:   "AWS log-group policy (11111111-1111-4111-8111-111111111111) created\n",
				requests: []string{"GET /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111", "PUT /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111 {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"Dash0AwsLogGroupInstrumentationPolicy\",\"metadata\":{\"labels\":{\"dash0.com/origin\":\"dash0-cli_f0d284d476f9a33d20698d054ff4b85c\",\"dash0.com/version\":\"0\"}},\"spec\":{\"rules\":[]}}"},
			},
			diffUpdate: cliRun{
				stdout: "--- AWS log-group policy (before)\n" +
					"+++ AWS log-group policy (after)\n" +
					"@@ -1,2 +1,7 @@\n" +
					" spec:\n" +
					"   onNoLongerMatching: keep\n" +
					"+  rules:\n" +
					"+  - conditions:\n" +
					"+    - key: dash0.cloud.tags.team\n" +
					"+      operator: is\n" +
					"+      value: checkout\n",
				err:      "1 difference pending",
				requests: []string{"GET /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111"},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"AWS log-group policy\",\n" +
					"        \"name\": \"\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err:      "1 difference pending",
				requests: []string{"GET /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111"},
			},
			applyUpdate: cliRun{
				stdout: "--- AWS log-group policy (before)\n" +
					"+++ AWS log-group policy (after)\n" +
					"@@ -1,2 +1,7 @@\n" +
					" spec:\n" +
					"   onNoLongerMatching: keep\n" +
					"+  rules:\n" +
					"+  - conditions:\n" +
					"+    - key: dash0.cloud.tags.team\n" +
					"+      operator: is\n" +
					"+      value: checkout\n",
				requests: []string{"GET /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111", "PUT /api/aws-log-group-instrumentation-policies/11111111-1111-4111-8111-111111111111 {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"Dash0AwsLogGroupInstrumentationPolicy\",\"metadata\":{\"labels\":{\"dash0.com/version\":\"0\"}},\"spec\":{\"rules\":[{\"conditions\":[{\"key\":\"dash0.cloud.tags.team\",\"operator\":\"is\",\"value\":\"checkout\"}]}]}}"},
			},
		},
		"darkplanerepositorysettings": {
			dryRun: cliRun{
				stdout: "Dry run: 1 document validated\n" +
					"  * Apply AutoMerge settings \"acme/api\" (11111111-1111-4111-8111-111111111111)\n",
			},
			dryRunJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"apply\",\n" +
					"        \"kind\": \"AutoMerge settings\",\n" +
					"        \"name\": \"acme/api\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
			},
			diffCreate: cliRun{
				stdout: "--- AutoMerge settings (before)\n" +
					"+++ AutoMerge settings (after)\n" +
					"@@ -3,6 +3,6 @@\n" +
					" - multiplier: 1\n" +
					"   name: Blast radius\n" +
					"   prompt: Score containment.\n" +
					"-softThreshold: 50\n" +
					"+softThreshold: 75\n" +
					" triggerMode: auto\n" +
					" waitForChecks: true\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings",
				},
			},
			diffCreateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"AutoMerge settings\",\n" +
					"        \"name\": \"acme/api\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings",
				},
			},
			applyCreate: cliRun{
				stdout: "--- AutoMerge settings (before)\n" +
					"+++ AutoMerge settings (after)\n" +
					"@@ -3,6 +3,6 @@\n" +
					" - multiplier: 1\n" +
					"   name: Blast radius\n" +
					"   prompt: Score containment.\n" +
					"-softThreshold: 50\n" +
					"+softThreshold: 75\n" +
					" triggerMode: auto\n" +
					" waitForChecks: true\n",
				requests: []string{
					"GET /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings",
					"PUT /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"DarkplaneRepositorySettings\",\"spec\":{\"botMode\":\"auto_approve\",\"pathRules\":[],\"protectedPaths\":[],\"softRiskCriteria\":[{\"multiplier\":1,\"name\":\"Blast radius\",\"prompt\":\"Score containment.\"}],\"softThreshold\":75,\"triggerMode\":\"auto\",\"waitForChecks\":true}}",
				},
			},
			diffUpdate: cliRun{
				stdout: "--- AutoMerge settings (before)\n" +
					"+++ AutoMerge settings (after)\n" +
					"@@ -3,6 +3,6 @@\n" +
					" - multiplier: 1\n" +
					"   name: Blast radius\n" +
					"   prompt: Score containment.\n" +
					"-softThreshold: 75\n" +
					"+softThreshold: 80\n" +
					" triggerMode: auto\n" +
					" waitForChecks: true\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings",
				},
			},
			diffUpdateJSON: cliRun{
				stdout: "[\n" +
					"  {\n" +
					"    \"path\": \"$DIR/asset.yaml\",\n" +
					"    \"changes\": [\n" +
					"      {\n" +
					"        \"op\": \"update\",\n" +
					"        \"kind\": \"AutoMerge settings\",\n" +
					"        \"name\": \"acme/api\",\n" +
					"        \"originOrId\": \"11111111-1111-4111-8111-111111111111\"\n" +
					"      }\n" +
					"    ]\n" +
					"  }\n" +
					"]\n",
				err: "1 difference pending",
				requests: []string{
					"GET /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings",
				},
			},
			applyUpdate: cliRun{
				stdout: "--- AutoMerge settings (before)\n" +
					"+++ AutoMerge settings (after)\n" +
					"@@ -3,6 +3,6 @@\n" +
					" - multiplier: 1\n" +
					"   name: Blast radius\n" +
					"   prompt: Score containment.\n" +
					"-softThreshold: 75\n" +
					"+softThreshold: 80\n" +
					" triggerMode: auto\n" +
					" waitForChecks: true\n",
				requests: []string{
					"GET /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings",
					"PUT /api/darkplane/repositories/11111111-1111-4111-8111-111111111111/settings {\"apiVersion\":\"dash0.com/v1alpha1\",\"kind\":\"DarkplaneRepositorySettings\",\"spec\":{\"botMode\":\"auto_approve\",\"pathRules\":[],\"protectedPaths\":[],\"softRiskCriteria\":[{\"multiplier\":1,\"name\":\"Blast radius\",\"prompt\":\"Score containment.\"}],\"softThreshold\":80,\"triggerMode\":\"auto\",\"waitForChecks\":true}}",
				},
			},
		},
	}

	for _, kind := range asset.ValidKinds {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			placeholders := map[string]string{"$DIR": dir}
			server, fake := newFakeAPI(t)
			file := writeAssetFile(t, dir, kindDocument(t, kind))
			var got outputCharacterization
			got.dryRun = runCLI(t, server, placeholders, false, "apply", "-f", file, "--dry-run")
			got.dryRunJSON = runCLI(t, server, placeholders, true, "apply", "-f", file, "--dry-run")
			got.diffCreate = runCLI(t, server, placeholders, false, "diff", "-f", file)
			got.diffCreateJSON = runCLI(t, server, placeholders, true, "diff", "-f", file)
			got.applyCreate = runCLI(t, server, placeholders, false, "apply", "-f", file)
			// A document routed by id was created at its inferred origin, because
			// the id was not found. Serving it at the id too makes the update find
			// it there and write at the id.
			fake.serveAtID(got.applyCreate.requests, characterizationID)
			writeAssetFile(t, dir, changedKindDocument(t, kind))
			got.diffUpdate = runCLI(t, server, placeholders, false, "diff", "-f", file)
			got.diffUpdateJSON = runCLI(t, server, placeholders, true, "diff", "-f", file)
			got.applyUpdate = runCLI(t, server, placeholders, false, "apply", "-f", file)
			assertCharacterization(t, want, got)
		})
	}
}
