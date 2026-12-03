//go:build integration

package apply

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const transformationAPIPath = "/api/telemetry-transformation-rules"

func transformationInput(t *testing.T) *dash0api.TelemetryTransformationRuleDefinition {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(testutil.FixturesDir(), "telemetrytransformationrules/get_success.json"))
	require.NoError(t, err)
	rule, err := asset.ParseTelemetryTransformationRule(raw)
	require.NoError(t, err)
	rule.Metadata.Annotations = nil
	return rule
}

func TestApply_TelemetryTransformationRuleLifecycle(t *testing.T) {
	testutil.SetupTestEnv(t)
	t.Setenv("DASH0_MAX_RETRIES", "0")
	var mu sync.Mutex
	stored := map[string]*dash0api.TelemetryTransformationRuleDefinition{}
	deleted := map[string]bool{}
	hideOnce := ""
	version := 0
	lookup := func(key string) string {
		if stored[key] != nil {
			return key
		}
		for origin, rule := range stored {
			if dash0api.GetTelemetryTransformationRuleID(rule) == key {
				return origin
			}
		}
		return ""
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, testutil.RequireHeaders(r))
		assert.Equal(t, "production", r.URL.Query().Get("dataset"))
		key := strings.TrimPrefix(r.URL.Path, transformationAPIPath+"/")
		origin := lookup(key)
		notFound := func() {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"message":"not found"}}`))
		}
		switch r.Method {
		case http.MethodGet:
			if origin == "" || deleted[origin] || hideOnce == key {
				hideOnce = ""
				notFound()
				return
			}
			_ = json.NewEncoder(w).Encode(stored[origin])
		case http.MethodPut:
			var incoming dash0api.TelemetryTransformationRuleDefinition
			if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			assert.Equal(t, "production", dash0api.GetTelemetryTransformationRuleDataset(&incoming))
			assert.Empty(t, asset.GetTelemetryTransformationRuleOrigin(&incoming), "the path carries the origin")
			assert.Empty(t, dash0api.GetTelemetryTransformationRuleID(&incoming), "the path carries the id")
			token := incoming.Metadata.Annotations
			if origin == "" {
				if strings.HasPrefix(key, "rule-") || strings.HasPrefix(key, "ttr-") {
					notFound()
					return
				}
				if token != nil && token.Dash0ComupdatedAt != nil {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":{"message":"superseded_version"}}`))
					return
				}
				origin = key
				dash0api.SetTelemetryTransformationRuleID(&incoming, fmt.Sprintf("rule-%d", len(stored)+1))
			} else {
				if token != nil && token.Dash0ComupdatedAt != nil && !token.Dash0ComupdatedAt.Equal(*stored[origin].Metadata.Annotations.Dash0ComupdatedAt) {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":{"message":"superseded_version","traceId":"trace-apply"}}`))
					return
				}
				dash0api.SetTelemetryTransformationRuleID(&incoming, dash0api.GetTelemetryTransformationRuleID(stored[origin]))
			}
			version++
			updated := time.Date(2026, 10, 27, 14, 3, 8, version, time.UTC)
			incoming.Metadata.Annotations = &dash0api.TelemetryTransformationRuleAnnotations{Dash0ComupdatedAt: &updated}
			incoming.Metadata.Labels.Dash0Comorigin = &origin
			stored[origin], deleted[origin] = &incoming, false
			_ = json.NewEncoder(w).Encode(incoming)
		default:
			t.Errorf("unexpected method %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)

	first, second := transformationInput(t), transformationInput(t)
	firstOrigin, secondOrigin := "dash0-cli-normalize-logs", "dash0-cli-second"
	second.Metadata.Name = "second"
	second.Metadata.Labels.Dash0Comorigin = &secondOrigin
	dash0api.ClearTelemetryTransformationRuleID(second)
	path := filepath.Join(t.TempDir(), "rules.yaml")
	run := func(extra ...string) (string, error) {
		t.Helper()
		a, err := json.Marshal(first)
		require.NoError(t, err)
		b, err := json.Marshal(second)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, append(append(a, []byte("\n---\n")...), b...), 0o600))
		cmd := NewApplyCmd()
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(append([]string{"-f", path, "--api-url", server.URL, "--auth-token", testAuthToken, "--dataset", "production"}, extra...))
		var runErr error
		out := testutil.CaptureStdout(t, func() { runErr = cmd.Execute() })
		mu.Lock()
		defer mu.Unlock()
		return out, runErr
	}

	out, err := run("--dry-run")
	require.NoError(t, err)
	assert.Contains(t, out, "2 documents validated")
	assert.Empty(t, stored)
	out, err = run()
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(out, "created"))
	require.Len(t, stored, 2)
	id := dash0api.GetTelemetryTransformationRuleID(stored[firstOrigin])
	originalVersion := *stored[firstOrigin].Metadata.Annotations.Dash0ComupdatedAt

	out, err = run()
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(out, "no changes"))
	slices.Reverse(first.Spec.Transformations)
	(*first.Spec.Examples)[0].Name = "Changed example"
	out, err = run()
	require.NoError(t, err)
	assert.Contains(t, out, "+  - name: a-tag")
	assert.Equal(t, "a-tag", stored[firstOrigin].Spec.Transformations[0].Name)
	assert.Equal(t, "Changed example", (*stored[firstOrigin].Spec.Examples)[0].Name)
	first.Spec.Examples = nil
	out, err = run()
	require.NoError(t, err)
	assert.Contains(t, out, "-  examples:")
	assert.Nil(t, stored[firstOrigin].Spec.Examples)

	mu.Lock()
	deleted[firstOrigin] = true
	mu.Unlock()
	_, err = run()
	require.NoError(t, err)
	assert.False(t, deleted[firstOrigin])
	assert.Equal(t, id, dash0api.GetTelemetryTransformationRuleID(stored[firstOrigin]), "the PUT revives the deleted rule")
	require.Len(t, stored, 2)

	mu.Lock()
	hideOnce = firstOrigin
	mu.Unlock()
	_, err = run()
	require.NoError(t, err)
	require.Len(t, stored, 2)
	assert.Equal(t, id, dash0api.GetTelemetryTransformationRuleID(stored[firstOrigin]), "a missed read updates the same rule")
	first.Metadata.Annotations = &dash0api.TelemetryTransformationRuleAnnotations{Dash0ComupdatedAt: &originalVersion}
	slices.Reverse(first.Spec.Transformations)
	_, err = run()
	require.NoError(t, err, "an exported file with an old updated-at applies again")
	assert.Equal(t, first.Spec.Transformations[0].Name, stored[firstOrigin].Spec.Transformations[0].Name)
	assert.Equal(t, id, dash0api.GetTelemetryTransformationRuleID(stored[firstOrigin]))
}

func TestApply_TelemetryTransformationRuleValidationBeforeWrites(t *testing.T) {
	testutil.SetupTestEnv(t)
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	first, err := json.Marshal(transformationInput(t))
	require.NoError(t, err)
	invalid := strings.Replace(string(first), `"enabled":false,`, "", 1)
	path := filepath.Join(t.TempDir(), "rules.yaml")
	require.NoError(t, os.WriteFile(path, []byte(string(first)+"\n---\n"+invalid), 0o600))
	cmd := NewApplyCmd()
	cmd.SetArgs([]string{"-f", path, "--api-url", server.URL, "--auth-token", testAuthToken})
	require.ErrorContains(t, cmd.Execute(), "spec.enabled is required")
	assert.Empty(t, server.Requests())
}

func TestApply_TelemetryTransformationRuleRoutes(t *testing.T) {
	testutil.SetupTestEnv(t)
	inferred := asset.InferKindOrigin("telemetrytransformationrule", "normalize-logs", new("production"))
	for _, tc := range []struct {
		name, lookup, wantError string
		getStatus               int
		wantRequests            []string
	}{
		{"unknown ID falls back to its origin", "both", "", http.StatusNotFound,
			[]string{"GET ttr-123", "GET dash0-cli-normalize-logs", "PUT dash0-cli-normalize-logs"}},
		{"ID only creates at the inferred origin", "id", "", http.StatusNotFound,
			[]string{"GET ttr-123", "GET " + inferred, "PUT " + inferred}},
		{"no identifier creates at the inferred origin", "", "", http.StatusNotFound,
			[]string{"GET " + inferred, "PUT " + inferred}},
		{"preflight denial does not write", "origin", "access denied", http.StatusForbidden,
			[]string{"GET dash0-cli-normalize-logs"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := transformationInput(t)
			if tc.lookup != "origin" && tc.lookup != "both" {
				rule.Metadata.Labels.Dash0Comorigin = nil
			}
			if tc.lookup != "id" && tc.lookup != "both" {
				dash0api.ClearTelemetryTransformationRuleID(rule)
			}
			var requests []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+strings.TrimPrefix(r.URL.Path, transformationAPIPath+"/"))
				assert.Equal(t, "production", r.URL.Query().Get("dataset"))
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					w.WriteHeader(tc.getStatus)
					_, _ = w.Write([]byte(`{"error":{"message":"lookup rejected"}}`))
					return
				}
				assert.Equal(t, http.MethodPut, r.Method)
				created := transformationInput(t)
				_ = json.NewEncoder(w).Encode(created)
			}))
			t.Cleanup(server.Close)
			raw, err := json.Marshal(rule)
			require.NoError(t, err)
			path := filepath.Join(t.TempDir(), "rule.json")
			require.NoError(t, os.WriteFile(path, raw, 0o600))
			cmd := NewApplyCmd()
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"-f", path, "--api-url", server.URL, "--auth-token", testAuthToken, "--dataset", "production"})
			var runErr error
			out := testutil.CaptureStdout(t, func() { runErr = cmd.Execute() })
			if tc.wantError != "" {
				require.ErrorContains(t, runErr, tc.wantError)
			} else {
				require.NoError(t, runErr)
				assert.Contains(t, out, "created")
			}
			assert.Equal(t, tc.wantRequests, requests)
		})
	}
}

func TestApply_Since_TelemetryTransformationRule(t *testing.T) {
	testutil.SetupTestEnv(t)
	dir := t.TempDir()
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test")
	runGitCmd(t, dir, "config", "commit.gpgsign", "false")
	raw, err := json.Marshal(transformationInput(t))
	require.NoError(t, err)
	writeFileFixture(t, dir, "rule.yaml", string(raw))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-qm", "add rule")
	before := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))
	require.NoError(t, os.Remove(filepath.Join(dir, "rule.yaml")))
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-qm", "remove rule")
	server := testutil.NewMockServer(t, testutil.FixturesDir())
	server.On(http.MethodDelete, transformationAPIPath+"/dash0-cli-normalize-logs", testutil.MockResponse{StatusCode: http.StatusOK, Validator: func(r *http.Request) error {
		assert.Equal(t, "production", r.URL.Query().Get("dataset"))
		return testutil.RequireHeaders(r)
	}})
	for _, dryRun := range []bool{true, false} {
		cmd := newSinceTestCmd()
		args := []string{"-f", dir, "--since", before, "--force", "--experimental", "--api-url", server.URL, "--auth-token", testAuthToken, "--dataset", "production"}
		if dryRun {
			args = append(args, "--dry-run")
		}
		cmd.SetArgs(args)
		var runErr error
		out := testutil.CaptureStdout(t, func() { runErr = cmd.Execute() })
		require.NoError(t, runErr)
		assert.Contains(t, out, "Telemetry transformation rule")
		if dryRun {
			assert.Empty(t, server.Requests())
		} else {
			requests := server.Requests()
			require.Len(t, requests, 2)
			assert.Equal(t, http.MethodGet+" "+transformationAPIPath+"/ttr-123", requests[0].Method+" "+requests[0].Path, "the id is read first")
			assert.Equal(t, http.MethodDelete+" "+transformationAPIPath+"/dash0-cli-normalize-logs", requests[1].Method+" "+requests[1].Path, "an unknown id is deleted at its origin")
			assert.Contains(t, out, "deleted")
		}
	}
}
