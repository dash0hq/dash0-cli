package login

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSameLoopbackRedirect(t *testing.T) {
	tests := []struct {
		name       string
		registered string
		requested  string
		want       bool
	}{
		{"identical", "http://127.0.0.1:52922/callback", "http://127.0.0.1:52922/callback", true},
		{"other port", "http://127.0.0.1:52922/callback", "http://127.0.0.1:61234/callback", true},
		{"IPv6 loopback, other port", "http://[::1]:52922/callback", "http://[::1]:61234/callback", true},
		{"other path", "http://127.0.0.1:52922/callback", "http://127.0.0.1:52922/other", false},
		{"other loopback host", "http://127.0.0.1:52922/callback", "http://[::1]:52922/callback", false},
		{"localhost is not a loopback literal", "http://localhost:52922/callback", "http://localhost:61234/callback", false},
		{"https", "https://127.0.0.1:52922/callback", "https://127.0.0.1:61234/callback", false},
		{"other loopback address", "http://127.0.0.2:52922/callback", "http://127.0.0.2:61234/callback", false},
		{"other query", "http://127.0.0.1:52922/callback?a=1", "http://127.0.0.1:61234/callback?a=2", false},
		{"empty cache record", "", "http://127.0.0.1:61234/callback", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, sameLoopbackRedirect(tt.registered, tt.requested))
		})
	}
}

func newTestOAuthClient(t *testing.T, apiURL string) dash0api.OAuthClient {
	t.Helper()
	c, err := dash0api.NewOAuthClient(dash0api.WithApiUrl(apiURL))
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func TestAuthorizationServerAcceptsClient_StatusCodes(t *testing.T) {
	tests := []struct {
		status int
		want   bool
	}{
		{http.StatusFound, true},
		{http.StatusOK, true},
		{http.StatusBadRequest, false},
		{http.StatusUnauthorized, true},
		{http.StatusForbidden, true},
		{http.StatusNotFound, true},
		{http.StatusRequestTimeout, true},
		{http.StatusTooManyRequests, true},
		{http.StatusInternalServerError, true},
		{http.StatusServiceUnavailable, true},
	}
	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				assert.Equal(t, "client-1", r.URL.Query().Get("client_id"))
				assert.Equal(t, "http://127.0.0.1:1234/callback", r.URL.Query().Get("redirect_uri"))
				if tt.status == http.StatusFound {
					// A followed redirect would come back here and count twice.
					http.Redirect(w, r, "/login", http.StatusFound)
					return
				}
				w.WriteHeader(tt.status)
			}))
			defer server.Close()

			got, err := authorizationServerAcceptsClient(context.Background(), newTestOAuthClient(t, server.URL), "client-1", "http://127.0.0.1:1234/callback")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, int32(1), requests.Load(), "the check must send one request and not follow a redirect")
		})
	}
}

func TestAuthorizationServerAcceptsClient_NetworkErrorKeepsClient(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	apiURL := server.URL
	server.Close()

	accepted, err := authorizationServerAcceptsClient(context.Background(), newTestOAuthClient(t, apiURL), "client-1", "http://127.0.0.1:1234/callback")
	require.NoError(t, err)
	assert.True(t, accepted)
}

func TestAuthorizationServerAcceptsClient_CanceledContextSendsNoRequest(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := authorizationServerAcceptsClient(ctx, newTestOAuthClient(t, server.URL), "client-1", "http://127.0.0.1:1234/callback")
	assert.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, int32(0), requests.Load())
}

func TestAuthorizationServerAcceptsClient_CancelDuringCheckIsAnError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Ctrl-C arrives while the authorization server has not answered yet.
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()

	_, err := authorizationServerAcceptsClient(ctx, newTestOAuthClient(t, server.URL), "client-1", "http://127.0.0.1:1234/callback")
	assert.ErrorIs(t, err, context.Canceled)
}

func TestAuthorizationServerAcceptsClient_EndsAtCallerDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := authorizationServerAcceptsClient(ctx, newTestOAuthClient(t, server.URL), "client-1", "http://127.0.0.1:1234/callback")
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), cachedClientCheckTimeout, "the check must end at the caller's deadline, not at its own timeout")
}
