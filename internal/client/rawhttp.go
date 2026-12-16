package client

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-api-client-go/profiles"
	"github.com/dash0hq/dash0-cli/internal/version"
)

// RawHTTPConfig holds the resolved configuration for raw HTTP calls against
// the Dash0 API.
type RawHTTPConfig struct {
	// HTTPClient is a plain net/http client ready to perform requests.
	HTTPClient *http.Client
	// ApiUrl is the resolved API base URL.
	ApiUrl string
	// AuthToken is the resolved bearer token.
	AuthToken string
	// Dataset is the dataset resolved from environment or active profile.
	// Flag overrides are the caller's responsibility so that "explicitly
	// unset" can be distinguished from "not provided".
	Dataset string
	// UserAgent is the User-Agent string to send with requests.
	UserAgent string
}

// NewRawHTTPConfig resolves the API URL, auth token and profile dataset from
// context, environment and flag overrides, returning a ready-to-use
// configuration for raw HTTP requests against the Dash0 API.
//
// This sits beside NewClientFromContext rather than wrapping the generated
// typed client: the typed client does not expose its underlying transport,
// and raw mode needs to emit arbitrary requests without the constraints of
// the generated surface.
func NewRawHTTPConfig(ctx context.Context, apiUrl, authToken string) (*RawHTTPConfig, error) {
	resolvedApiUrl := apiUrl
	resolvedAuthToken := authToken
	var resolvedDataset string

	if cfg := profiles.FromContext(ctx); cfg != nil {
		if resolvedApiUrl == "" {
			resolvedApiUrl = cfg.ApiUrl()
		}
		if resolvedAuthToken == "" {
			resolvedAuthToken = cfg.Token()
		}
		resolvedDataset = cfg.Dataset()
	} else {
		resolved, err := profiles.ResolveConfiguration(resolvedApiUrl, resolvedAuthToken)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve configuration: %w", err)
		}
		resolvedApiUrl = resolved.ApiUrl()
		resolvedAuthToken = resolved.Token()
		resolvedDataset = resolved.Dataset()
	}

	if resolvedApiUrl == "" {
		return nil, fmt.Errorf("api-url is required; provide it as a flag, environment variable, or configure a profile")
	}

	// Resolve the token through the profile's provider so an OAuth access token
	// that is close to (or already past) expiry is refreshed before the request
	// goes out. The context-carried configuration is not guaranteed to have been
	// refreshed: the --profile path reads the profile straight off disk.
	//
	// One resolution up front is enough here. Raw commands issue a single short
	// request, unlike the typed client, which consults its provider per request
	// because it drives multi-page operations.
	// An OAuth profile that is not logged in has no refresh token, so the
	// provider below would report an expired session; say what is wrong.
	if err := checkOAuthEmpty(ctx, profiles.FromContext(ctx), resolvedAuthToken); err != nil {
		return nil, err
	}
	// Raw requests bypass the API client, which rejects public tokens for the
	// typed commands, so they reuse its error here.
	if strings.HasPrefix(resolvedAuthToken, dash0api.AuthTokenPrefixPublic) {
		return nil, fmt.Errorf("failed to create API client: %w", dash0api.ErrPublicAuthToken)
	}
	if cfg := profiles.FromContext(ctx); useProfileProvider(cfg, resolvedAuthToken) {
		refreshed, err := cfg.AuthTokenProvider().AuthToken(ctx)
		if err != nil {
			return nil, translateConfigError(ctx, err)
		}
		resolvedAuthToken = refreshed
	}

	if resolvedAuthToken == "" {
		return nil, fmt.Errorf("auth-token is required; provide it as a flag, environment variable, or configure a profile")
	}

	return &RawHTTPConfig{
		HTTPClient: &http.Client{},
		ApiUrl:     resolvedApiUrl,
		AuthToken:  resolvedAuthToken,
		Dataset:    resolvedDataset,
		UserAgent:  version.UserAgent(),
	}, nil
}
