package login

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/version"
)

// cachedClientCheckTimeout bounds the request that checks a cached client
// before the browser opens, so a slow authorization server cannot eat the
// login budget before the user sees the consent page. The caller also caps
// the check at the end of the login budget, whichever comes first.
const cachedClientCheckTimeout = 10 * time.Second

// sameLoopbackRedirect reports whether two redirect URIs differ at most in
// their port, with both on http and the same loopback IP literal. RFC 8252
// section 7.3 asks the authorization server to accept any port for a
// loopback redirect URI, because a native app binds an ephemeral port on
// every run; the Dash0 authorization server does, so a client registered
// for one port serves every later login. Everything except the port must
// match, as it must on the server.
func sameLoopbackRedirect(registered, requested string) bool {
	if registered == requested {
		return true
	}
	a, ok := parseLoopbackRedirect(registered)
	if !ok {
		return false
	}
	b, ok := parseLoopbackRedirect(requested)
	if !ok {
		return false
	}
	return a.Hostname() == b.Hostname() &&
		a.EscapedPath() == b.EscapedPath() &&
		a.RawQuery == b.RawQuery &&
		a.User.String() == b.User.String()
}

func parseLoopbackRedirect(uri string) (*url.URL, bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "http" || u.Opaque != "" || u.Fragment != "" {
		return nil, false
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !(ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv6loopback)) {
		return nil, false
	}
	return u, true
}

// authorizationServerAcceptsClient asks the authorize endpoint, without
// following its redirect, whether it accepts clientID with redirectURI.
// The authorization server checks the client and the redirect URI before
// it redirects to the login page, and answers a rejection with a 4xx that
// the browser would show to the user while the CLI waits for a callback
// that never comes. The token endpoint cannot tell us instead: the Dash0
// authorization server answers an unknown client there with invalid_grant,
// not invalid_client.
//
// Only a 400 counts as a rejection: the Dash0 authorization server answers
// an unknown client and a redirect URI it does not accept with 400. Any
// other answer keeps the cached client, a network error included: a 401,
// 403, 408, or 429 can come from a rate limit, a proxy, or a gateway and
// says nothing about the client, and registering a new client then would
// leave another one behind, or fail the same way.
//
// The error is ctx.Err() when ctx is canceled or its deadline passes,
// before or during the check, so that the caller stops the login instead
// of opening the browser. A timeout of the check itself is not an error:
// it keeps the cached client, like any other answer that is not a 400.
//
// The check costs one pending authorization request on the server, which
// expires unused after a few minutes.
func authorizationServerAcceptsClient(ctx context.Context, oauthClient dash0api.OAuthClient, clientID, redirectURI string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	pkce, err := dash0api.GeneratePKCEPair()
	if err != nil {
		return true, nil
	}
	state, err := dash0api.GenerateOAuthState()
	if err != nil {
		return true, nil
	}
	authorizeURL, err := oauthClient.AuthorizeURL(&dash0api.AuthorizeURLParams{
		ResponseType:        dash0api.Code,
		ClientID:            clientID,
		RedirectURI:         redirectURI,
		CodeChallenge:       pkce.Challenge,
		CodeChallengeMethod: dash0api.S256,
		State:               state,
	})
	if err != nil {
		return true, nil
	}

	checkCtx, cancel := context.WithTimeout(ctx, cachedClientCheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(checkCtx, http.MethodGet, authorizeURL, nil)
	if err != nil {
		return true, nil
	}
	req.Header.Set("User-Agent", version.UserAgent())
	httpClient := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return false, ctxErr
		}
		return true, nil
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode != http.StatusBadRequest, nil
}
