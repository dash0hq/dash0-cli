// Package testutil provides testing utilities for the Dash0 CLI.
package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// Fixture paths relative to the fixtures directory.
const (
	// Dashboards fixtures
	FixtureDashboardsListSuccess   = "dashboards/list_success.json"
	FixtureDashboardsListEmpty     = "dashboards/list_empty.json"
	FixtureDashboardsGetSuccess    = "dashboards/get_success.json"
	FixtureDashboardsImportSuccess = "dashboards/import_success.json"
	FixtureDashboardsGetDeleted    = "dashboards/get_deleted.json"
	FixtureDashboardsNotFound      = "dashboards/error_not_found.json"
	FixtureDashboardsUnauthorized  = "dashboards/error_unauthorized.json"

	// Check rules fixtures
	FixtureCheckRulesListSuccess    = "checkrules/list_success.json"
	FixtureCheckRulesListEmpty      = "checkrules/list_empty.json"
	FixtureCheckRulesGetSuccess     = "checkrules/get_success.json"
	FixtureCheckRulesImportSuccess  = "checkrules/import_success.json"
	FixtureCheckRulesGetDeleted     = "checkrules/get_deleted.json"
	FixtureCheckRulesRestoreSuccess = "checkrules/restore_success.json"
	FixtureCheckRulesRestoreChanged = "checkrules/restore_changed.json"
	FixtureCheckRulesNotFound       = "checkrules/error_not_found.json"

	// Views fixtures
	FixtureViewsListSuccess   = "views/list_success.json"
	FixtureViewsListEmpty     = "views/list_empty.json"
	FixtureViewsGetSuccess    = "views/get_success.json"
	FixtureViewsImportSuccess = "views/import_success.json"
	FixtureViewsGetDeleted    = "views/get_deleted.json"
	FixtureViewsNotFound      = "views/error_not_found.json"

	// Logs fixtures
	FixtureLogsQuerySuccess = "logs/query_success.json"
	FixtureLogsQueryEmpty   = "logs/query_empty.json"

	// Spans fixtures
	FixtureSpansQuerySuccess = "spans/query_success.json"
	FixtureSpansQueryEmpty   = "spans/query_empty.json"

	// Traces fixtures
	FixtureTracesGetSuccess   = "traces/get_success.json"
	FixtureTracesGetWithLinks = "traces/get_with_links.json"

	// Members fixtures
	FixtureMembersListSuccess  = "members/list_success.json"
	FixtureMembersListEmpty    = "members/list_empty.json"
	FixtureMembersUnauthorized = "members/error_unauthorized.json"

	// Synthetic checks fixtures
	FixtureSyntheticChecksListSuccess   = "syntheticchecks/list_success.json"
	FixtureSyntheticChecksListEmpty     = "syntheticchecks/list_empty.json"
	FixtureSyntheticChecksGetSuccess    = "syntheticchecks/get_success.json"
	FixtureSyntheticChecksImportSuccess = "syntheticchecks/import_success.json"
	FixtureSyntheticChecksGetDeleted    = "syntheticchecks/get_deleted.json"
	FixtureSyntheticChecksNotFound      = "syntheticchecks/error_not_found.json"

	// Notification channels fixtures
	FixtureNotificationChannelsListSuccess   = "notificationchannels/list_success.json"
	FixtureNotificationChannelsListEmpty     = "notificationchannels/list_empty.json"
	FixtureNotificationChannelsGetSuccess    = "notificationchannels/get_success.json"
	FixtureNotificationChannelsCreateSuccess = "notificationchannels/create_success.json"
	FixtureNotificationChannelsNotFound      = "notificationchannels/error_not_found.json"
	FixtureNotificationChannelsUnauthorized  = "notificationchannels/error_unauthorized.json"

	// Agent0 custom skills fixtures
	FixtureAgent0SkillsListSuccess          = "agent0skills/list_success.json"
	FixtureAgent0SkillsListEmpty            = "agent0skills/list_empty.json"
	FixtureAgent0SkillsGetSuccess           = "agent0skills/get_success.json"
	FixtureAgent0SkillsGetDeleted           = "agent0skills/get_deleted.json"
	FixtureAgent0SkillsCreateSuccess        = "agent0skills/create_success.json"
	FixtureAgent0SkillsUpdateSuccess        = "agent0skills/update_success.json"
	FixtureAgent0SkillsNotFound             = "agent0skills/error_not_found.json"
	FixtureAgent0SkillsUnauthorized         = "agent0skills/error_unauthorized.json"
	FixtureAgent0SkillsDuplicateName        = "agent0skills/error_duplicate_name.json"
	FixtureAgent0SkillsDefaultEnabledDenied = "agent0skills/error_default_enabled_forbidden.json"

	// Generative AI evaluation (eval) fixtures. The error messages are the server's own.
	FixtureEvalsListSuccess         = "evals/list_success.json"
	FixtureEvalsListEmpty           = "evals/list_empty.json"
	FixtureEvalsGetSuccess          = "evals/get_success.json"
	FixtureEvalsGetDeleted          = "evals/get_deleted.json"
	FixtureEvalsCreateSuccess       = "evals/create_success.json"
	FixtureEvalsUpdateSuccess       = "evals/update_success.json"
	FixtureEvalsUpdateUnchanged     = "evals/update_unchanged.json"
	FixtureEvalsNotFound            = "evals/error_not_found.json"
	FixtureEvalsNameImmutable       = "evals/error_name_immutable.json"
	FixtureEvalsOutputKindImmutable = "evals/error_output_kind_immutable.json"
	FixtureEvalsNameTaken           = "evals/error_name_taken.json"

	// Datasets fixtures
	FixtureDatasetsListSuccess   = "datasets/list_success.json"
	FixtureDatasetsListEmpty     = "datasets/list_empty.json"
	FixtureDatasetsGetSuccess    = "datasets/get_success.json"
	FixtureDatasetsCreateSuccess = "datasets/create_success.json"
	FixtureDatasetsUpdateSuccess = "datasets/update_success.json"
	FixtureDatasetsNotFound      = "datasets/error_not_found.json"
	FixtureDatasetsUnauthorized  = "datasets/error_unauthorized.json"
	FixtureDatasetsBadRequest    = "datasets/error_bad_request.json"

	// Recording rules fixtures
	FixtureRecordingRulesListSuccess   = "recordingrules/list_success.json"
	FixtureRecordingRulesListEmpty     = "recordingrules/list_empty.json"
	FixtureRecordingRulesGetSuccess    = "recordingrules/get_success.json"
	FixtureRecordingRulesCreateSuccess = "recordingrules/create_success.json"
	FixtureRecordingRulesGetDeleted    = "recordingrules/get_deleted.json"
	FixtureRecordingRulesNotFound      = "recordingrules/error_not_found.json"

	// Teams fixtures
	FixtureTeamsListSuccess   = "teams/list_success.json"
	FixtureTeamsListEmpty     = "teams/list_empty.json"
	FixtureTeamsGetSuccess    = "teams/get_success.json"
	FixtureTeamsCreateSuccess = "teams/create_success.json"
	FixtureTeamsNotFound      = "teams/error_not_found.json"
	FixtureTeamsUnauthorized  = "teams/error_unauthorized.json"

	// Spam filters fixtures
	FixtureSpamFiltersListSuccess   = "spamfilters/list_success.json"
	FixtureSpamFiltersListEmpty     = "spamfilters/list_empty.json"
	FixtureSpamFiltersGetSuccess    = "spamfilters/get_success.json"
	FixtureSpamFiltersCreateSuccess = "spamfilters/create_success.json"
	FixtureSpamFiltersNotFound      = "spamfilters/error_not_found.json"
)

// FixturesDir returns the absolute path to the fixtures directory.
func FixturesDir() string {
	_, filename, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(filename), "fixtures")
}

// MockResponse defines how the mock server should respond to a request.
type MockResponse struct {
	// StatusCode is the HTTP status code to return.
	StatusCode int
	// BodyFile is the path to a fixture file containing the response body.
	// If empty, Body is used instead.
	BodyFile string
	// Body is the response body to return if BodyFile is not set.
	Body interface{}
	// Validator is an optional function to validate the incoming request.
	// If it returns an error, the mock server returns a 400 Bad Request.
	Validator func(r *http.Request) error
	// ContentType overrides the response Content-Type, which defaults to
	// application/json. Set it to reproduce a success status whose body the
	// API client will not decode.
	ContentType string
}

// RequireAuthHeader is a validator that checks for the presence of an Authorization header.
func RequireAuthHeader(r *http.Request) error {
	if r.Header.Get("Authorization") == "" {
		return fmt.Errorf("missing Authorization header")
	}
	return nil
}

// RequireUserAgentHeader is a validator that checks that the User-Agent header starts with "dash0-cli/".
func RequireUserAgentHeader(r *http.Request) error {
	ua := r.Header.Get("User-Agent")
	if !strings.HasPrefix(ua, "dash0-cli/") {
		return fmt.Errorf("expected User-Agent to start with \"dash0-cli/\", got %q", ua)
	}
	return nil
}

// RequireHeaders is a validator that checks for both the Authorization and User-Agent headers.
func RequireHeaders(r *http.Request) error {
	if err := RequireAuthHeader(r); err != nil {
		return err
	}
	return RequireUserAgentHeader(r)
}

// routeKey uniquely identifies an HTTP route.
type routeKey struct {
	Method string
	Path   string
}

// patternRoute matches requests by regex pattern.
type patternRoute struct {
	Method   string
	Pattern  *regexp.Regexp
	Response MockResponse
}

// RecordedRequest stores information about a received request.
type RecordedRequest struct {
	Method string
	Path   string
	Query  string
	Body   []byte
	Header http.Header
}

// MockServer is a test HTTP server that serves responses from fixtures.
type MockServer struct {
	*httptest.Server
	t              *testing.T
	mu             sync.RWMutex
	routes         map[routeKey]MockResponse
	patternRoutes  []patternRoute
	requests       []RecordedRequest
	fixturesDir    string
	defaultHandler http.HandlerFunc
}

// NewMockServer creates a new mock server for testing.
// The fixturesDir parameter specifies the base directory for fixture files.
func NewMockServer(t *testing.T, fixturesDir string) *MockServer {
	t.Helper()

	m := &MockServer{
		t:           t,
		routes:      make(map[routeKey]MockResponse),
		fixturesDir: fixturesDir,
	}

	m.Server = httptest.NewServer(http.HandlerFunc(m.handleRequest))
	t.Cleanup(func() {
		m.Server.Close()
	})

	// Address the server by a domain name instead of 127.0.0.1. The CLI derives
	// Dash0 deep links from the API host and omits them for an IP address, so
	// with the raw listener address no test could check a deep link.
	routeMockHostToLoopback()
	m.Server.URL = strings.Replace(m.Server.URL, "127.0.0.1", MockServerHost, 1)

	return m
}

// MockServerHost is the host name in MockServer.URL. It uses the reserved
// ".test" top-level domain, so it never resolves to a real host, and deep
// links derived from it point to "https://app.dash0.test".
const MockServerHost = "api.dash0.test"

var routeMockHostOnce sync.Once

// routeMockHostToLoopback makes http.DefaultTransport, which the CLI's API
// clients use, connect to 127.0.0.1 for MockServerHost, never through a proxy
// from HTTP_PROXY, as for the 127.0.0.1 address itself. Other hosts connect as
// before.
func routeMockHostToLoopback() {
	routeMockHostOnce.Do(func() {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		proxy := transport.Proxy
		transport.Proxy = func(req *http.Request) (*url.URL, error) {
			if req.URL.Hostname() == MockServerHost || proxy == nil {
				return nil, nil
			}
			return proxy(req)
		}
		dial := transport.DialContext
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			if host, port, err := net.SplitHostPort(addr); err == nil && host == MockServerHost {
				addr = net.JoinHostPort("127.0.0.1", port)
			}
			return dial(ctx, network, addr)
		}
		http.DefaultTransport = transport
	})
}

// On registers a mock response for a specific method and path.
func (m *MockServer) On(method, path string, resp MockResponse) *MockServer {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.routes[routeKey{Method: method, Path: path}] = resp
	return m
}

// OnPattern registers a mock response for requests matching a regex pattern.
func (m *MockServer) OnPattern(method string, pattern *regexp.Regexp, resp MockResponse) *MockServer {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.patternRoutes = append(m.patternRoutes, patternRoute{
		Method:   method,
		Pattern:  pattern,
		Response: resp,
	})
	return m
}

// OnDefault sets a default handler for unmatched requests.
func (m *MockServer) OnDefault(handler http.HandlerFunc) *MockServer {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.defaultHandler = handler
	return m
}

// Requests returns all recorded requests.
func (m *MockServer) Requests() []RecordedRequest {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return append([]RecordedRequest{}, m.requests...)
}

// LastRequest returns the most recent request, or nil if no requests were made.
func (m *MockServer) LastRequest() *RecordedRequest {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if len(m.requests) == 0 {
		return nil
	}
	req := m.requests[len(m.requests)-1]
	return &req
}

// RequestBodies returns the decoded JSON bodies of all recorded requests
// matching method and path, in the order they were received. Use this
// instead of LastRequest when a command issues more than one request to the
// same route and the test needs to inspect all of them, not just the last.
func (m *MockServer) RequestBodies(t *testing.T, method, path string) []map[string]any {
	t.Helper()
	var bodies []map[string]any
	for _, req := range m.Requests() {
		if req.Method != method || req.Path != path {
			continue
		}
		var body map[string]any
		require.NoError(t, json.Unmarshal(req.Body, &body))
		bodies = append(bodies, body)
	}
	return bodies
}

// Reset clears all recorded requests.
func (m *MockServer) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.requests = nil
}

func (m *MockServer) handleRequest(w http.ResponseWriter, r *http.Request) {
	// Record the request
	body, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	m.requests = append(m.requests, RecordedRequest{
		Method: r.Method,
		Path:   r.URL.Path,
		Query:  r.URL.RawQuery,
		Body:   body,
		Header: r.Header.Clone(),
	})
	m.mu.Unlock()
	// Handlers and validators can read the body again
	r.Body = io.NopCloser(bytes.NewReader(body))

	// Find matching route
	resp, found := m.findRoute(r)
	if !found {
		if m.defaultHandler != nil {
			m.defaultHandler(w, r)
			return
		}
		m.t.Logf("MockServer: no route matched for %s %s", r.Method, r.URL.Path)
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// Validate request if validator is provided
	if resp.Validator != nil {
		if err := resp.Validator(r); err != nil {
			m.t.Logf("MockServer: request validation failed: %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	// Get response body
	var responseBody []byte
	var err error

	if resp.BodyFile != "" {
		responseBody, err = m.loadFixture(resp.BodyFile)
		if err != nil {
			m.t.Logf("MockServer: failed to load fixture %s: %v", resp.BodyFile, err)
			http.Error(w, "fixture not found", http.StatusInternalServerError)
			return
		}
	} else if resp.Body != nil {
		responseBody, err = json.Marshal(resp.Body)
		if err != nil {
			m.t.Logf("MockServer: failed to marshal response body: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	}

	// Write response
	contentType := resp.ContentType
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	if resp.StatusCode != 0 {
		w.WriteHeader(resp.StatusCode)
	}
	if responseBody != nil {
		_, _ = w.Write(responseBody)
	}
}

func (m *MockServer) findRoute(r *http.Request) (MockResponse, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Check exact routes first
	key := routeKey{Method: r.Method, Path: r.URL.Path}
	if resp, ok := m.routes[key]; ok {
		return resp, true
	}

	// Check pattern routes
	for _, pr := range m.patternRoutes {
		if pr.Method == r.Method && pr.Pattern.MatchString(r.URL.Path) {
			return pr.Response, true
		}
	}

	return MockResponse{}, false
}

func (m *MockServer) loadFixture(filename string) ([]byte, error) {
	path := filepath.Join(m.fixturesDir, filename)
	return os.ReadFile(path)
}

// --- Convenience methods for common API routes ---

// WithDashboardsList sets up the mock server to return a list of dashboards.
func (m *MockServer) WithDashboardsList(fixture string) *MockServer {
	return m.On(http.MethodGet, "/api/dashboards", MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithDashboardsGet sets up the mock server to return a dashboard by ID.
func (m *MockServer) WithDashboardsGet(fixture string) *MockServer {
	return m.OnPattern(http.MethodGet, regexp.MustCompile(`^/api/dashboards/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithDashboardsCreate sets up the mock server to accept dashboard creation.
func (m *MockServer) WithDashboardsCreate(fixture string) *MockServer {
	return m.On(http.MethodPost, "/api/dashboards", MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithDashboardsUpdate sets up the mock server to accept dashboard updates.
func (m *MockServer) WithDashboardsUpdate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/dashboards/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithDashboardsDelete sets up the mock server to accept dashboard deletion.
func (m *MockServer) WithDashboardsDelete() *MockServer {
	return m.OnPattern(http.MethodDelete, regexp.MustCompile(`^/api/dashboards/[^/]+$`), MockResponse{
		StatusCode: http.StatusNoContent,
	})
}

// WithCheckRulesList sets up the mock server to return a list of check rules.
func (m *MockServer) WithCheckRulesList(fixture string) *MockServer {
	return m.On(http.MethodGet, "/api/alerting/check-rules", MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithCheckRulesGet sets up the mock server to return a check rule by ID.
func (m *MockServer) WithCheckRulesGet(fixture string) *MockServer {
	return m.OnPattern(http.MethodGet, regexp.MustCompile(`^/api/alerting/check-rules/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithCheckRulesCreate sets up the mock server to accept check rule creation.
func (m *MockServer) WithCheckRulesCreate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/alerting/check-rules/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithCheckRulesUpdate sets up the mock server to accept check rule updates.
func (m *MockServer) WithCheckRulesUpdate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/alerting/check-rules/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithCheckRulesDelete sets up the mock server to accept check rule deletion.
func (m *MockServer) WithCheckRulesDelete() *MockServer {
	return m.OnPattern(http.MethodDelete, regexp.MustCompile(`^/api/alerting/check-rules/[^/]+$`), MockResponse{
		StatusCode: http.StatusNoContent,
	})
}

// WithViewsList sets up the mock server to return a list of views.
func (m *MockServer) WithViewsList(fixture string) *MockServer {
	return m.On(http.MethodGet, "/api/views", MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithViewsGet sets up the mock server to return a view by ID.
func (m *MockServer) WithViewsGet(fixture string) *MockServer {
	return m.OnPattern(http.MethodGet, regexp.MustCompile(`^/api/views/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithViewsCreate sets up the mock server to accept view creation.
func (m *MockServer) WithViewsCreate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/views/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithViewsUpdate sets up the mock server to accept view updates.
func (m *MockServer) WithViewsUpdate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/views/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithViewsDelete sets up the mock server to accept view deletion.
func (m *MockServer) WithViewsDelete() *MockServer {
	return m.OnPattern(http.MethodDelete, regexp.MustCompile(`^/api/views/[^/]+$`), MockResponse{
		StatusCode: http.StatusNoContent,
	})
}

// WithSyntheticChecksList sets up the mock server to return a list of synthetic checks.
func (m *MockServer) WithSyntheticChecksList(fixture string) *MockServer {
	return m.On(http.MethodGet, "/api/synthetic-checks", MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithSyntheticChecksGet sets up the mock server to return a synthetic check by ID.
func (m *MockServer) WithSyntheticChecksGet(fixture string) *MockServer {
	return m.OnPattern(http.MethodGet, regexp.MustCompile(`^/api/synthetic-checks/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithSyntheticChecksCreate sets up the mock server to accept synthetic check creation.
func (m *MockServer) WithSyntheticChecksCreate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/synthetic-checks/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithSyntheticChecksUpdate sets up the mock server to accept synthetic check updates.
func (m *MockServer) WithSyntheticChecksUpdate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/synthetic-checks/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithSyntheticChecksDelete sets up the mock server to accept synthetic check deletion.
func (m *MockServer) WithSyntheticChecksDelete() *MockServer {
	return m.OnPattern(http.MethodDelete, regexp.MustCompile(`^/api/synthetic-checks/[^/]+$`), MockResponse{
		StatusCode: http.StatusNoContent,
	})
}

// WithRecordingRulesList sets up the mock server to return a list of recording rules.
func (m *MockServer) WithRecordingRulesList(fixture string) *MockServer {
	return m.On(http.MethodGet, "/api/recording-rules", MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithRecordingRulesGet sets up the mock server to return a recording rule by ID.
func (m *MockServer) WithRecordingRulesGet(fixture string) *MockServer {
	return m.OnPattern(http.MethodGet, regexp.MustCompile(`^/api/recording-rules/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
	})
}

// WithRecordingRulesCreate sets up the mock server to accept recording rule creation.
func (m *MockServer) WithRecordingRulesCreate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/recording-rules/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithRecordingRulesUpdate sets up the mock server to accept recording rule updates.
func (m *MockServer) WithRecordingRulesUpdate(fixture string) *MockServer {
	return m.OnPattern(http.MethodPut, regexp.MustCompile(`^/api/recording-rules/[^/]+$`), MockResponse{
		StatusCode: http.StatusOK,
		BodyFile:   fixture,
		Validator:  RequireHeaders,
	})
}

// WithRecordingRulesDelete sets up the mock server to accept recording rule deletion.
func (m *MockServer) WithRecordingRulesDelete() *MockServer {
	return m.OnPattern(http.MethodDelete, regexp.MustCompile(`^/api/recording-rules/[^/]+$`), MockResponse{
		StatusCode: http.StatusNoContent,
	})
}

// WithNotFound sets up any unmatched route to return 404.
func (m *MockServer) WithNotFound(fixture string) *MockServer {
	return m.OnDefault(func(w http.ResponseWriter, r *http.Request) {
		body, err := m.loadFixture(fixture)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(body)
	})
}

// WithUnauthorized sets up the mock server to return 401 Unauthorized.
func (m *MockServer) WithUnauthorized(fixture string) *MockServer {
	return m.OnDefault(func(w http.ResponseWriter, r *http.Request) {
		body, err := m.loadFixture(fixture)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write(body)
	})
}

// SetupTestEnv sets environment variables for testing and returns a cleanup function.
func SetupTestEnv(t testing.TB) {
	t.Helper()

	t.Setenv("DASH0_CONFIG_DIR", t.TempDir())
}

// CaptureStderr captures stderr during the execution of the given function.
// It returns the captured output as a string.
func CaptureStderr(t *testing.T, fn func()) string {
	t.Helper()

	oldStderr := os.Stderr

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}

	os.Stderr = w

	fn()

	w.Close()
	os.Stderr = oldStderr

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	r.Close()

	return buf.String()
}

// CaptureStdout captures stdout during the execution of the given function.
// It returns the captured output as a string.
func CaptureStdout(t testing.TB, fn func()) string {
	t.Helper()

	// Save original stdout
	oldStdout := os.Stdout

	// Create a pipe
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}

	// Redirect stdout to the pipe
	os.Stdout = w

	// Read while fn runs, so output larger than the pipe buffer does not block fn.
	var buf bytes.Buffer
	copied := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		close(copied)
	}()

	// Run the function
	fn()

	// Close writer and restore stdout
	w.Close()
	os.Stdout = oldStdout

	<-copied
	r.Close()

	return buf.String()
}

// CursorPages answers each request with the next page of pages, chosen by the
// request's pagination.cursor, and sets cursors.after on every page but the last.
func CursorPages(t *testing.T, pages []map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Pagination struct {
				Cursor string `json:"cursor"`
			} `json:"pagination"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		index := 0
		if request.Pagination.Cursor != "" {
			_, err := fmt.Sscanf(request.Pagination.Cursor, "page-%d", &index)
			require.NoError(t, err)
		}
		require.Less(t, index, len(pages), "request for a page after the last one")
		page := map[string]any{}
		for key, value := range pages[index] {
			page[key] = value
		}
		if index+1 < len(pages) {
			page["cursors"] = map[string]any{"after": fmt.Sprintf("page-%d", index+1)}
		}
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(page))
	}
}
