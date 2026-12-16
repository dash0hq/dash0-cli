package client

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-api-client-go/profiles"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/dash0hq/dash0-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClientFromContext_WithEnvVars(t *testing.T) {
	os.Setenv("DASH0_API_URL", "https://api.test.dash0.com")
	os.Setenv("DASH0_AUTH_TOKEN", "auth_test-token-12345")
	defer func() {
		os.Unsetenv("DASH0_API_URL")
		os.Unsetenv("DASH0_AUTH_TOKEN")
	}()

	client, err := NewClientFromContext(context.Background(), "", "")
	assert.NoError(t, err)
	assert.NotNil(t, client)
}

func TestNewClientFromContext_WithOverrides(t *testing.T) {
	os.Setenv("DASH0_API_URL", "https://api.base.dash0.com")
	os.Setenv("DASH0_AUTH_TOKEN", "auth_base-token-12345")
	defer func() {
		os.Unsetenv("DASH0_API_URL")
		os.Unsetenv("DASH0_AUTH_TOKEN")
	}()

	client, err := NewClientFromContext(context.Background(), "https://api.override.dash0.com", "auth_override-token-12345")
	assert.NoError(t, err)
	assert.NotNil(t, client)
}

func TestNewClientFromContext_AcceptsEveryApiTokenFormat(t *testing.T) {
	tokens := []string{
		"auth_test-token-12345",
		"dash0_at_test-token-12345",
		"dash0_sk_test-token-12345",
		"dash0_xx_future-token-type",
	}
	for _, token := range tokens {
		t.Run(token, func(t *testing.T) {
			client, err := NewClientFromContext(context.Background(), "https://api.test.dash0.com", token)
			require.NoError(t, err)
			assert.NotNil(t, client)
		})
	}
}

func TestNewClientFromContext_RejectsPublicToken(t *testing.T) {
	client, err := NewClientFromContext(context.Background(), "https://api.test.dash0.com", "dash0_pk_test-token-12345")
	require.ErrorIs(t, err, dash0api.ErrPublicAuthToken)
	assert.Nil(t, client)
	assert.Contains(t, err.Error(), "use a secret token (dash0_sk_ or auth_)")
}

func TestNewRawHTTPConfig_RejectsPublicToken(t *testing.T) {
	cfg, err := NewRawHTTPConfig(context.Background(), "https://api.test.dash0.com", "dash0_pk_test-token-12345")
	require.ErrorIs(t, err, dash0api.ErrPublicAuthToken)
	assert.Nil(t, cfg)
	assert.True(t, strings.HasPrefix(err.Error(), "failed to create API client: dash0: public tokens"), err.Error())
}

func TestNewOtlpClientFromContext_RejectsPublicToken(t *testing.T) {
	client, err := NewOtlpClientFromContext(context.Background(), "https://ingress.test.dash0.com", "dash0_pk_test-token-12345")
	require.ErrorIs(t, err, dash0api.ErrPublicAuthToken)
	assert.Nil(t, client)
}

func TestResolveOtlpCredentials_RejectsPublicToken(t *testing.T) {
	_, _, err := ResolveOtlpCredentials(context.Background(), "https://ingress.test.dash0.com", "dash0_pk_test-token-12345")
	require.ErrorIs(t, err, dash0api.ErrPublicAuthToken)
}

func TestResolveOtlpCredentials_AcceptsSecretToken(t *testing.T) {
	otlpUrl, token, err := ResolveOtlpCredentials(context.Background(), "https://ingress.test.dash0.com", "dash0_sk_test-token-12345")
	require.NoError(t, err)
	assert.Equal(t, "https://ingress.test.dash0.com", otlpUrl)
	assert.Equal(t, "dash0_sk_test-token-12345", token)
}

func TestNewClientFromContext_MissingConfig(t *testing.T) {
	os.Unsetenv("DASH0_API_URL")
	os.Unsetenv("DASH0_AUTH_TOKEN")

	tempDir := t.TempDir()
	os.Setenv("DASH0_CONFIG_DIR", tempDir)
	defer os.Unsetenv("DASH0_CONFIG_DIR")

	client, err := NewClientFromContext(context.Background(), "", "")
	assert.Error(t, err)
	assert.Nil(t, client)
	assert.Contains(t, err.Error(), "no active profile configured")
}

func TestResolveMaxRetries_Default(t *testing.T) {
	t.Setenv("DASH0_MAX_RETRIES", "")
	os.Unsetenv("DASH0_MAX_RETRIES")

	n, err := ResolveMaxRetries(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, DefaultMaxRetries, n)
}

func TestResolveMaxRetries_FromEnv(t *testing.T) {
	t.Setenv("DASH0_MAX_RETRIES", "2")

	n, err := ResolveMaxRetries(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 2, n)
}

func TestResolveMaxRetries_Zero(t *testing.T) {
	t.Setenv("DASH0_MAX_RETRIES", "0")

	n, err := ResolveMaxRetries(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 0, n)
}

func TestResolveMaxRetries_InvalidNonInteger(t *testing.T) {
	t.Setenv("DASH0_MAX_RETRIES", "abc")

	_, err := ResolveMaxRetries(context.Background())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must be an integer")
}

func TestResolveMaxRetries_Negative(t *testing.T) {
	t.Setenv("DASH0_MAX_RETRIES", "-1")

	_, err := ResolveMaxRetries(context.Background())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must not be negative")
}

func TestResolveMaxRetries_ExceedsMax(t *testing.T) {
	t.Setenv("DASH0_MAX_RETRIES", "10")

	_, err := ResolveMaxRetries(context.Background())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must not exceed")
}

func TestResolveMaxRetries_FlagTakesPrecedence(t *testing.T) {
	t.Setenv("DASH0_MAX_RETRIES", "4")

	flagValue := 1
	ctx := WithMaxRetries(context.Background(), &flagValue)
	n, err := ResolveMaxRetries(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 1, n)
}

func TestResolveMaxRetries_FlagZeroOverridesEnv(t *testing.T) {
	t.Setenv("DASH0_MAX_RETRIES", "3")

	flagValue := 0
	ctx := WithMaxRetries(context.Background(), &flagValue)
	n, err := ResolveMaxRetries(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 0, n)
}

func TestResolveMaxRetries_FlagExceedsMax(t *testing.T) {
	flagValue := 10
	ctx := WithMaxRetries(context.Background(), &flagValue)
	_, err := ResolveMaxRetries(ctx)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must not exceed")
}

func TestResolveDataset_FlagTakesPrecedence(t *testing.T) {
	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.test.dash0.com",
		AuthToken: "auth_test-token-12345",
		Dataset:   "config-dataset",
	})
	ctx := profiles.WithConfiguration(context.Background(), cfg)

	result := ResolveDataset(ctx, "flag-dataset")
	assert.NotNil(t, result)
	assert.Equal(t, "flag-dataset", *result)
}

func TestResolveDataset_FallsBackToConfig(t *testing.T) {
	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.test.dash0.com",
		AuthToken: "auth_test-token-12345",
		Dataset:   "config-dataset",
	})
	ctx := profiles.WithConfiguration(context.Background(), cfg)

	result := ResolveDataset(ctx, "")
	assert.NotNil(t, result)
	assert.Equal(t, "config-dataset", *result)
}

func TestResolveDataset_NilWhenEmpty(t *testing.T) {
	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.test.dash0.com",
		AuthToken: "auth_test-token-12345",
	})
	ctx := profiles.WithConfiguration(context.Background(), cfg)

	result := ResolveDataset(ctx, "")
	assert.Nil(t, result)
}

func TestResolveDataset_NilForDefaultInConfig(t *testing.T) {
	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.test.dash0.com",
		AuthToken: "auth_test-token-12345",
		Dataset:   "default",
	})
	ctx := profiles.WithConfiguration(context.Background(), cfg)

	result := ResolveDataset(ctx, "")
	assert.Nil(t, result)
}

func TestResolveDataset_NilForDefaultFlag(t *testing.T) {
	result := ResolveDataset(context.Background(), "default")
	assert.Nil(t, result)
}

func TestResolveDataset_DefaultFlagOverridesConfig(t *testing.T) {
	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.test.dash0.com",
		AuthToken: "auth_test-token-12345",
		Dataset:   "config-dataset",
	})
	ctx := profiles.WithConfiguration(context.Background(), cfg)

	result := ResolveDataset(ctx, "default")
	assert.Nil(t, result)
}

func TestResolveDataset_NilWithoutContext(t *testing.T) {
	t.Setenv("DASH0_CONFIG_DIR", t.TempDir())
	os.Unsetenv("DASH0_DATASET")

	result := ResolveDataset(context.Background(), "")
	assert.Nil(t, result)
}

// TestResolveDataset_FromEnvWithoutContext covers the path where the context
// carries no configuration -- loadConfig() swallowed an error -- but
// DASH0_DATASET is set. NewClientFromContext still builds a working client
// from env vars on that path, so the dataset must not silently vanish.
func TestResolveDataset_FromEnvWithoutContext(t *testing.T) {
	t.Setenv("DASH0_CONFIG_DIR", t.TempDir())
	t.Setenv("DASH0_DATASET", "env-dataset")

	result := ResolveDataset(context.Background(), "")
	require.NotNil(t, result)
	assert.Equal(t, "env-dataset", *result)
}

// TestResolveDataset_FromProfileWithoutContext covers the same missing-context
// path when the dataset comes from the active profile rather than an env var.
// NewClientFromContext falls back to profiles.ResolveConfiguration here, and
// ResolveDataset must use the same source or the two disagree.
func TestResolveDataset_FromProfileWithoutContext(t *testing.T) {
	t.Setenv("DASH0_CONFIG_DIR", t.TempDir())
	os.Unsetenv("DASH0_DATASET")

	store, err := profiles.NewStore()
	require.NoError(t, err)
	require.NoError(t, store.AddProfile(profiles.Profile{
		Name: "prod",
		Configuration: profiles.Configuration{
			ApiUrl:    "https://api.test.dash0.com",
			AuthToken: "auth_test-token-12345",
			Dataset:   "production",
		},
	}))
	require.NoError(t, store.SetActiveProfile("prod"))

	result := ResolveDataset(context.Background(), "")
	require.NotNil(t, result)
	assert.Equal(t, "production", *result)
}

// TestResolveDataset_EnvCredentialsKeepProfileDataset is the regression test
// for the profile-bypass bug: DASH0_AUTH_TOKEN together with DASH0_API_URL used
// to discard the active profile wholesale, so the profile's dataset never
// reached the request and the API fell back to the default dataset -- while
// `dash0 config show` kept reporting the profile's value.
func TestResolveDataset_EnvCredentialsKeepProfileDataset(t *testing.T) {
	t.Setenv("DASH0_CONFIG_DIR", t.TempDir())
	os.Unsetenv("DASH0_DATASET")

	store, err := profiles.NewStore()
	require.NoError(t, err)
	require.NoError(t, store.AddProfile(profiles.Profile{
		Name: "prod",
		Configuration: profiles.Configuration{
			ApiUrl:    "https://api.profile.dash0.com",
			AuthToken: "auth_profile-token-12345",
			Dataset:   "production",
		},
	}))
	require.NoError(t, store.SetActiveProfile("prod"))

	t.Setenv("DASH0_API_URL", "https://api.env.dash0.com")
	t.Setenv("DASH0_AUTH_TOKEN", "auth_env-token-12345")

	cfg, err := profiles.ResolveConfiguration("", "")
	require.NoError(t, err)
	assert.Equal(t, "https://api.env.dash0.com", cfg.ApiUrl())
	assert.Equal(t, "auth_env-token-12345", cfg.Token())

	result := ResolveDataset(profiles.WithConfiguration(context.Background(), cfg), "")
	require.NotNil(t, result)
	assert.Equal(t, "production", *result)
}

func TestNewRawHTTPConfig_DatasetFromEnvWithoutContext(t *testing.T) {
	t.Setenv("DASH0_API_URL", "https://api.test.dash0.com")
	t.Setenv("DASH0_AUTH_TOKEN", "auth_test-token-12345")
	t.Setenv("DASH0_DATASET", "env-dataset")
	t.Setenv("DASH0_CONFIG_DIR", t.TempDir())

	cfg, err := NewRawHTTPConfig(context.Background(), "", "")
	assert.NoError(t, err)
	assert.Equal(t, "https://api.test.dash0.com", cfg.ApiUrl)
	assert.Equal(t, "auth_test-token-12345", cfg.AuthToken)
	assert.Equal(t, "env-dataset", cfg.Dataset)
}

func TestNewRawHTTPConfig_DatasetFromContext(t *testing.T) {
	profileCfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.test.dash0.com",
		AuthToken: "auth_test-token-12345",
		Dataset:   "profile-dataset",
	})
	ctx := profiles.WithConfiguration(context.Background(), profileCfg)

	cfg, err := NewRawHTTPConfig(ctx, "", "")
	assert.NoError(t, err)
	assert.Equal(t, "profile-dataset", cfg.Dataset)
}

func TestNewRawHTTPConfig_NoDatasetWhenUnset(t *testing.T) {
	t.Setenv("DASH0_API_URL", "https://api.test.dash0.com")
	t.Setenv("DASH0_AUTH_TOKEN", "auth_test-token-12345")
	t.Setenv("DASH0_CONFIG_DIR", t.TempDir())
	os.Unsetenv("DASH0_DATASET")

	cfg, err := NewRawHTTPConfig(context.Background(), "", "")
	assert.NoError(t, err)
	assert.Empty(t, cfg.Dataset)
}

func TestFormatAPIError_PrefersParsedMessage(t *testing.T) {
	apiErr := &dash0api.APIError{
		StatusCode: 400,
		Status:     "400 Bad Request",
		Message:    "Bad Request: origin mismatch",
		Body:       `{"error":{"code":400,"message":"Bad Request: origin mismatch","traceId":"abc123"}}`,
		TraceID:    "abc123",
	}

	result := formatAPIError("invalid request", apiErr)
	expected := "invalid request (status: 400, trace_id: abc123):\n" +
		"  Bad Request: origin mismatch"
	assert.Equal(t, expected, result.Error())
}

func TestFormatAPIError_FallsBackToBodyWhenNoMessage(t *testing.T) {
	apiErr := &dash0api.APIError{
		StatusCode: 400,
		Status:     "400 Bad Request",
		Body:       `{"details": "field 'expression' is required"}`,
	}

	result := formatAPIError("invalid request", apiErr)
	expected := "invalid request (status: 400):\n" +
		`  {"details": "field 'expression' is required"}`
	assert.Equal(t, expected, result.Error())
}

func TestFormatAPIError_EmptyMessageAndBody(t *testing.T) {
	apiErr := &dash0api.APIError{
		StatusCode: 400,
		Status:     "400 Bad Request",
		TraceID:    "abc123",
	}

	result := formatAPIError("invalid request", apiErr)
	assert.Equal(t, "invalid request (status: 400, trace_id: abc123)", result.Error())
}

func TestFormatAPIError_NonAPIError(t *testing.T) {
	err := fmt.Errorf("some other error")
	result := formatAPIError("invalid request", err)
	assert.Equal(t, "invalid request: some other error", result.Error())
}

func TestFormatAPIError_WrappedAPIError(t *testing.T) {
	apiErr := &dash0api.APIError{
		StatusCode: 400,
		Status:     "400 Bad Request",
		Message:    "missing required field",
		Body:       `{"error":{"message":"missing required field"}}`,
		TraceID:    "def456",
	}
	wrapped := fmt.Errorf("update dashboard failed: %w", apiErr)

	result := formatAPIError("invalid request", wrapped)
	assert.Equal(t,
		"invalid request (status: 400, trace_id: def456):\n  missing required field",
		result.Error())
}

func TestFormatAPIError_LongDetailTruncated(t *testing.T) {
	longMessage := strings.Repeat("x", 600)
	apiErr := &dash0api.APIError{
		StatusCode: 400,
		Status:     "400 Bad Request",
		Message:    longMessage,
	}

	result := formatAPIError("invalid request", apiErr)
	assert.Contains(t, result.Error(), "...")
	// status line + ":\n  " + 500 chars + "..."
	assert.LessOrEqual(t, len(result.Error()), 600)
}

func TestHandleAPIError_NotFoundIncludesTraceID(t *testing.T) {
	apiErr := &dash0api.APIError{
		StatusCode: 404,
		Status:     "404 Not Found",
		Message:    "Not Found: The requested dashboard does not exist or is inaccessible to you.",
		Body:       `{"error":{"code":404,"message":"Not Found: ...","traceId":"trace-404"}}`,
		TraceID:    "trace-404",
	}

	result := HandleAPIError(apiErr, ErrorContext{AssetType: "dashboard", AssetID: "abc"})
	assert.Equal(t,
		"dashboard \"abc\" not found (status: 404, trace_id: trace-404):\n"+
			"  Not Found: The requested dashboard does not exist or is inaccessible to you.",
		result.Error())
}

func TestHandleAPIError_NotFoundWithoutContext(t *testing.T) {
	apiErr := &dash0api.APIError{
		StatusCode: 404,
		Status:     "404 Not Found",
		TraceID:    "trace-404-bare",
	}

	result := HandleAPIError(apiErr)
	assert.Equal(t,
		"asset not found (status: 404, trace_id: trace-404-bare)",
		result.Error())
}

// TestCheckOAuthOnOtlp_RefusesOAuthProfile asserts that OTLP-bound
// commands (logs send / spans send) refuse upfront when the active
// profile is OAuth-typed and no static-token override is in effect.
// Without this gate, the OTLP ingress returns a generic 401 ("invalid
// authentication token starting with 'at_…'") that does not point users
// at the workaround.
func TestCheckOAuthOnOtlp_RefusesOAuthProfile(t *testing.T) {
	os.Unsetenv("DASH0_AUTH_TOKEN")

	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.eu-west-1.aws.dash0.com",
		AuthToken: "dash0_at_oauth_access_xyz",
		OAuth: &profiles.OAuthState{
			ClientID:     "client-abc",
			RefreshToken: "dash0_rt_xyz",
		},
	})

	err := checkOAuthOnOtlp(context.Background(), cfg, cfg.Token())
	if err == nil {
		t.Fatalf("expected an error for OAuth profile + no override, got nil")
	}
	if !strings.Contains(err.Error(), "OTLP ingestion does not accept OAuth access tokens") {
		t.Errorf("error does not name the root cause: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "DASH0_AUTH_TOKEN") {
		t.Errorf("error does not mention the env-var escape hatch: %q", err.Error())
	}
}

// TestCheckOAuthOnOtlp_StaticProfilePassesThrough asserts a static-token
// profile is not flagged by the OAuth check.
func TestCheckOAuthOnOtlp_StaticProfilePassesThrough(t *testing.T) {
	os.Unsetenv("DASH0_AUTH_TOKEN")

	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.eu-west-1.aws.dash0.com",
		AuthToken: "auth_static_xxx",
	})

	if err := checkOAuthOnOtlp(context.Background(), cfg, cfg.Token()); err != nil {
		t.Errorf("expected nil for static profile, got %v", err)
	}
}

// TestCheckOAuthOnOtlp_EnvOverrideShadowsOAuth asserts that
// DASH0_AUTH_TOKEN bypasses the OAuth check, matching checkOAuthEmpty's
// behavior — users with a known-good static token should not have to
// convert the whole profile to send telemetry.
func TestCheckOAuthOnOtlp_EnvOverrideShadowsOAuth(t *testing.T) {
	os.Setenv("DASH0_AUTH_TOKEN", "auth_static_override_xxx")
	defer os.Unsetenv("DASH0_AUTH_TOKEN")

	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.eu-west-1.aws.dash0.com",
		AuthToken: "dash0_at_oauth_access_xyz",
		OAuth: &profiles.OAuthState{
			ClientID:     "client-abc",
			RefreshToken: "dash0_rt_xyz",
		},
	})

	if err := checkOAuthOnOtlp(context.Background(), cfg, "auth_static_override_xxx"); err != nil {
		t.Errorf("expected env-var override to suppress the gate, got %v", err)
	}
}

// TestCheckOAuthOnOtlp_FlagOverrideShadowsOAuth asserts that a per-command
// --auth-token override (resolvedAuthToken != cfg.Token()) bypasses the
// gate.
func TestCheckOAuthOnOtlp_FlagOverrideShadowsOAuth(t *testing.T) {
	os.Unsetenv("DASH0_AUTH_TOKEN")

	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.eu-west-1.aws.dash0.com",
		AuthToken: "dash0_at_oauth_access_xyz",
		OAuth: &profiles.OAuthState{
			ClientID:     "client-abc",
			RefreshToken: "dash0_rt_xyz",
		},
	})

	if err := checkOAuthOnOtlp(context.Background(), cfg, "auth_flag_override_xxx"); err != nil {
		t.Errorf("expected --auth-token override to suppress the gate, got %v", err)
	}
}

// TestIsAlreadyDeleted_ForceAnd404 asserts that when force is true and the
// delete call returned 404, the helper prints a stderr notice and reports
// the delete as "already handled" so the caller can return nil (exit 0).
func TestIsAlreadyDeleted_ForceAnd404(t *testing.T) {
	notFound := &dash0api.APIError{StatusCode: 404, Status: "404 Not Found"}

	var handled bool
	stderr := testutil.CaptureStderr(t, func() {
		handled = IsAlreadyDeleted(notFound, true, ErrorContext{
			AssetType: "team",
			AssetID:   "team_01FAKE",
		})
	})

	assert.True(t, handled, "expected force+404 to be treated as already-deleted")
	assert.Contains(t, stderr, `Team "team_01FAKE" was already deleted`)
}

// TestIsAlreadyDeleted_WithoutForceReturnsFalse asserts that a 404 without
// --force falls through to the normal error path so the CLI still exits
// non-zero for interactive users who did not opt into idempotent deletes.
func TestIsAlreadyDeleted_WithoutForceReturnsFalse(t *testing.T) {
	notFound := &dash0api.APIError{StatusCode: 404}

	var handled bool
	stderr := testutil.CaptureStderr(t, func() {
		handled = IsAlreadyDeleted(notFound, false, ErrorContext{
			AssetType: "dashboard",
			AssetID:   "abc",
		})
	})

	assert.False(t, handled)
	assert.Empty(t, stderr, "no stderr notice expected without --force")
}

// TestIsAlreadyDeleted_NonNotFoundReturnsFalse asserts that other API errors
// (e.g. 500) are not swallowed by the idempotent-delete path even with
// --force.
func TestIsAlreadyDeleted_NonNotFoundReturnsFalse(t *testing.T) {
	serverErr := &dash0api.APIError{StatusCode: 500}

	var handled bool
	stderr := testutil.CaptureStderr(t, func() {
		handled = IsAlreadyDeleted(serverErr, true, ErrorContext{
			AssetType: "dashboard",
			AssetID:   "abc",
		})
	})

	assert.False(t, handled)
	assert.Empty(t, stderr)
}

// TestIsAlreadyDeleted_NilErrReturnsFalse asserts the helper is a no-op on
// successful (nil) responses so the caller still prints its normal success
// message.
func TestIsAlreadyDeleted_NilErrReturnsFalse(t *testing.T) {
	handled := IsAlreadyDeleted(nil, true, ErrorContext{AssetType: "team", AssetID: "abc"})
	assert.False(t, handled)
}

// TestIsAlreadyDeleted_UsesAssetNameWhenAvailable asserts that the stderr
// notice prefers the human-readable AssetName over the raw AssetID when
// both are set — mirrors HandleAPIError's identifier resolution.
func TestIsAlreadyDeleted_UsesAssetNameWhenAvailable(t *testing.T) {
	notFound := &dash0api.APIError{StatusCode: 404}

	stderr := testutil.CaptureStderr(t, func() {
		IsAlreadyDeleted(notFound, true, ErrorContext{
			AssetType: "dashboard",
			AssetID:   "abc-123",
			AssetName: "Production Overview",
		})
	})

	assert.Contains(t, stderr, `Dashboard "Production Overview" was already deleted`)
	assert.NotContains(t, stderr, "abc-123")
}

// TestCheckOAuthOnOtlp_AgentModeMessage asserts the agent-mode branch
// drops the `dash0 login` reference (a login does not help OTLP ingestion),
// names DASH0_AUTH_TOKEN, and never puts a token on the command line.
func TestCheckOAuthOnOtlp_AgentModeMessage(t *testing.T) {
	os.Unsetenv("DASH0_AUTH_TOKEN")

	prev := agentmode.Enabled
	agentmode.Enabled = true
	defer func() { agentmode.Enabled = prev }()

	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:    "https://api.eu-west-1.aws.dash0.com",
		AuthToken: "dash0_at_oauth_access_xyz",
		OAuth: &profiles.OAuthState{
			ClientID:     "client-abc",
			RefreshToken: "dash0_rt_xyz",
		},
	})

	err := checkOAuthOnOtlp(context.Background(), cfg, cfg.Token())
	if err == nil {
		t.Fatalf("expected an error in agent mode, got nil")
	}
	if strings.Contains(err.Error(), "dash0 login") {
		t.Errorf("agent-mode error must not point at `dash0 login`: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "DASH0_AUTH_TOKEN") {
		t.Errorf("agent-mode error must surface DASH0_AUTH_TOKEN: %q", err.Error())
	}
	if strings.Contains(err.Error(), "--auth-token") {
		t.Errorf("agent-mode error must not suggest a token on the command line: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "do not ask for the token in the conversation") {
		t.Errorf("agent-mode error must keep the token out of the conversation: %q", err.Error())
	}
}

// revokedRefreshTokenErrorBody is the exact response body observed from the
// token endpoint when exchanging a refresh token that has already been
// revoked (e.g. by a prior `dash0 logout`).
const revokedRefreshTokenErrorBody = `{"error":"invalid_grant","error_description":"The refresh token has already been used. The entire token family has been revoked."}`

// revokedRefreshTokenError decodes revokedRefreshTokenErrorBody the same way
// the SDK's token-exchange path would, and wraps it the same way
// NewClientFromContext's OAuth-refresh failure does, so the test starts
// from the literal bytes the authorization server sends rather than a
// hand-built struct.
func revokedRefreshTokenError(t *testing.T) error {
	t.Helper()
	var parsed dash0api.OAuthTokenErrorResponse
	require.NoError(t, json.Unmarshal([]byte(revokedRefreshTokenErrorBody), &parsed))
	description := ""
	if parsed.ErrorDescription != nil {
		description = *parsed.ErrorDescription
	}
	oauthErr := &dash0api.OAuthTokenError{
		StatusCode:  400,
		Code:        parsed.Error,
		Description: description,
	}
	return fmt.Errorf("failed to refresh OAuth access token: %w", oauthErr)
}

// TestTranslateConfigError_RevokedRefreshToken asserts that when the
// authorization server rejects a refresh token as revoked, the CLI
// surfaces the friendly re-login hint instead of leaking the wrapped SDK
// error.
func TestTranslateConfigError_RevokedRefreshToken(t *testing.T) {
	err := translateConfigError(context.Background(), revokedRefreshTokenError(t))
	if err == nil {
		t.Fatalf("expected a translated error, got nil")
	}
	if !strings.Contains(err.Error(), "your Dash0 session has expired or was revoked") {
		t.Errorf("error does not name the root cause: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "dash0 login") {
		t.Errorf("error does not point at `dash0 login`: %q", err.Error())
	}
}

// TestTranslateConfigError_RevokedRefreshToken_AgentMode asserts the
// agent-mode branch tells the agent to hand `dash0 login` to the user, names
// the static-token route second, and never suggests a token on the command line.
func TestTranslateConfigError_RevokedRefreshToken_AgentMode(t *testing.T) {
	withAgentMode(t, "claude-code")

	err := translateConfigError(context.Background(), revokedRefreshTokenError(t))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "your Dash0 session has expired or was revoked")
	assertAgentLoginHint(t, err.Error(), "! dash0 login`")
}

func TestCheckOAuthEmpty_AgentMode_HandsLoginToTheUser(t *testing.T) {
	os.Unsetenv("DASH0_AUTH_TOKEN")
	withAgentMode(t, "claude-code")

	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl: "https://api.eu-west-1.aws.dash0.com",
		OAuth:  &profiles.OAuthState{},
	})

	err := checkOAuthEmpty(context.Background(), cfg, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the active profile is OAuth-typed but not authenticated")
	assertAgentLoginHint(t, err.Error(), "! dash0 login`")
}

func TestCheckOAuthEmpty_AgentModeOutsideClaudeCode_NamesTheTerminal(t *testing.T) {
	os.Unsetenv("DASH0_AUTH_TOKEN")
	withAgentMode(t, "cursor")

	cfg := testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl: "https://api.eu-west-1.aws.dash0.com",
		OAuth:  &profiles.OAuthState{},
	})

	err := checkOAuthEmpty(context.Background(), cfg, "")
	require.Error(t, err)
	assertAgentLoginHint(t, err.Error(), "run `dash0 login` in their terminal")
	assert.NotContains(t, err.Error(), "Claude Code")
}

func withAgentMode(t *testing.T, detected string) {
	t.Helper()
	prevEnabled, prevDetected := agentmode.Enabled, agentmode.Detected
	agentmode.Enabled, agentmode.Detected = true, detected
	t.Cleanup(func() { agentmode.Enabled, agentmode.Detected = prevEnabled, prevDetected })
}

func assertAgentLoginHint(t *testing.T, msg, loginInstruction string) {
	t.Helper()
	assert.Contains(t, msg, loginInstruction)
	assert.Contains(t, msg, "DASH0_AUTH_TOKEN")
	assert.NotContains(t, msg, "--auth-token auth_", "the hint must not put a token on the command line")
	assert.NotContains(t, msg, "cannot run in agent mode")
}

// TestResolveOtlpCredentials_OAuthEmptyProfile_GetsTheOtlpHint checks that an
// OTLP command on an OAuth profile that is not logged in names the static
// token, which OTLP ingestion needs, and not `dash0 login`, which cannot help.
func TestResolveOtlpCredentials_OAuthEmptyProfile_GetsTheOtlpHint(t *testing.T) {
	os.Unsetenv("DASH0_AUTH_TOKEN")
	ctx := profiles.WithConfiguration(context.Background(), testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl:  "https://api.eu-west-1.aws.dash0.com",
		OtlpUrl: "https://ingress.eu-west-1.aws.dash0.com",
		OAuth:   &profiles.OAuthState{},
	}))

	_, _, err := ResolveOtlpCredentials(ctx, "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "OTLP ingestion does not accept OAuth access tokens")
	assert.NotContains(t, err.Error(), "dash0 login")
}

// TestNewRawHTTPConfig_OAuthEmptyProfile_SaysNotLoggedIn checks that `dash0 api`
// on an OAuth profile that is not logged in says so, instead of reporting an
// expired session.
func TestNewRawHTTPConfig_OAuthEmptyProfile_SaysNotLoggedIn(t *testing.T) {
	os.Unsetenv("DASH0_AUTH_TOKEN")
	ctx := profiles.WithConfiguration(context.Background(), testutil.ResolvedConfiguration(t, "test", profiles.Configuration{
		ApiUrl: "https://api.eu-west-1.aws.dash0.com",
		OAuth:  &profiles.OAuthState{},
	}))

	_, err := NewRawHTTPConfig(ctx, "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the active profile is OAuth-typed but not authenticated")
	assert.NotContains(t, err.Error(), "expired")
}

func TestFormatAPIError_AppendsClientHint(t *testing.T) {
	apiErr := &dash0api.APIError{
		StatusCode: 401,
		Status:     "401 Unauthorized",
		Message:    "unauthorized",
		Hint:       "the auth token does not start with a known Dash0 prefix",
	}

	result := formatAPIError("authentication failed; check your auth token", apiErr)
	assert.Equal(t,
		"authentication failed; check your auth token (status: 401):\n  unauthorized\n"+
			"Hint: the auth token does not start with a known Dash0 prefix",
		result.Error())
}

func TestFormatAPIError_AppendsClientHintWithoutDetail(t *testing.T) {
	apiErr := &dash0api.APIError{
		StatusCode: 401,
		Status:     "401 Unauthorized",
		Hint:       "the auth token does not start with a known Dash0 prefix",
	}

	result := formatAPIError("authentication failed; check your auth token", apiErr)
	assert.Equal(t,
		"authentication failed; check your auth token (status: 401)\n"+
			"Hint: the auth token does not start with a known Dash0 prefix",
		result.Error())
}
