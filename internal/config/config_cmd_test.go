package config

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/dash0hq/dash0-api-client-go/profiles"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/spf13/cobra"
)

// executeCommand is a helper function that executes a command and returns its output
func executeCommand(root *cobra.Command, args ...string) (string, error) {
	// Redirect stdout
	stdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	// Reset args for testing
	root.SetArgs(args)

	// Execute the command
	execErr := root.Execute()

	// Restore stdout
	w.Close()
	os.Stdout = stdout

	// Read output
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)

	return buf.String(), execErr
}

// TestShowCmd tests the show command
func TestShowCmd(t *testing.T) {
	// Setup test environment
	configDir := setupTestConfigDir(t)

	// Create test profiles
	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "test1")

	// Create root command and add config command
	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	// Execute show command
	output, err := executeCommand(rootCmd, "config", "show")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Verify output contains expected data (note: spacing is "API URL:    " with alignment)
	if !bytes.Contains([]byte(output), []byte("https://test1.example.com")) {
		t.Errorf("Expected output to contain https://test1.example.com, got: %s", output)
	}
}

// TestShowCmdNoProfile tests the show command when no profile is configured
func TestShowCmdNoProfile(t *testing.T) {
	// Setup test environment with no profiles
	_ = setupTestConfigDir(t)

	// Create root command and add config command
	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	// Execute show command — should not error
	output, err := executeCommand(rootCmd, "config", "show")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if !bytes.Contains([]byte(output), []byte("Profile:    (none)")) {
		t.Errorf("Expected output to contain 'Profile:    (none)', got: %s", output)
	}
	if !bytes.Contains([]byte(output), []byte("API URL:    (not set)")) {
		t.Errorf("Expected output to contain 'API URL:    (not set)', got: %s", output)
	}
	if !bytes.Contains([]byte(output), []byte("OTLP URL:   (not set)")) {
		t.Errorf("Expected output to contain 'OTLP URL:   (not set)', got: %s", output)
	}
	if !bytes.Contains([]byte(output), []byte("Auth Token: (not set)")) {
		t.Errorf("Expected output to contain 'Auth Token: (not set)', got: %s", output)
	}
}

// TestShowCmdWithDataset tests the show command displays dataset
func TestShowCmdWithDataset(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
				Dataset:   "my-dataset",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "test1")

	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	output, err := executeCommand(rootCmd, "config", "show")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if !bytes.Contains([]byte(output), []byte("Dataset:    my-dataset")) {
		t.Errorf("Expected output to contain 'Dataset:    my-dataset', got: %s", output)
	}
}

// TestShowCmdDatasetDefault tests the show command displays 'default' when dataset is empty
func TestShowCmdDatasetDefault(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "test1")

	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	output, err := executeCommand(rootCmd, "config", "show")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if !bytes.Contains([]byte(output), []byte("Dataset:    default")) {
		t.Errorf("Expected output to contain 'Dataset:    default', got: %s", output)
	}
}

// TestShowCmdDatasetEnvVar tests the show command with DASH0_DATASET env var
func TestShowCmdDatasetEnvVar(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "test1")

	os.Setenv(profiles.EnvDataset, "env-dataset")
	defer os.Unsetenv(profiles.EnvDataset)

	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	output, err := executeCommand(rootCmd, "config", "show")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if !bytes.Contains([]byte(output), []byte("Dataset:    env-dataset")) {
		t.Errorf("Expected output to contain 'Dataset:    env-dataset', got: %s", output)
	}
	if !bytes.Contains([]byte(output), []byte("(from DASH0_DATASET environment variable)")) {
		t.Errorf("Expected output to contain env var annotation, got: %s", output)
	}
}

// TestListProfileCmdJSON tests the JSON output format
func TestListProfileCmdJSON(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "dev",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api.dev.example.com",
				AuthToken: "auth_long_enough_token_dev",
				OtlpUrl:   "https://otlp.dev.example.com",
				Dataset:   "my-dataset",
			},
		},
		{
			Name: "prod",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api.prod.example.com",
				AuthToken: "auth_long_enough_token_prod",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "dev")

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	out, err := executeCommand(rootCmd, "config", "profiles", "list", "-o", "json")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	var result []profileJSON
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("Failed to parse JSON output: %v\nOutput: %s", err, out)
	}

	if len(result) != 2 {
		t.Fatalf("Expected 2 profiles, got %d", len(result))
	}

	// First profile: dev (active)
	if result[0].Name != "dev" {
		t.Errorf("Expected name 'dev', got %q", result[0].Name)
	}
	if !result[0].Active {
		t.Error("Expected dev profile to be active")
	}
	if result[0].ApiUrl != "https://api.dev.example.com" {
		t.Errorf("Expected apiUrl, got %q", result[0].ApiUrl)
	}
	if result[0].OtlpUrl != "https://otlp.dev.example.com" {
		t.Errorf("Expected otlpUrl, got %q", result[0].OtlpUrl)
	}
	if result[0].Dataset != "my-dataset" {
		t.Errorf("Expected dataset 'my-dataset', got %q", result[0].Dataset)
	}
	// Auth token should be masked
	if result[0].AuthToken == "auth_long_enough_token_dev" {
		t.Error("Expected auth token to be masked, but got the raw token")
	}
	if result[0].AuthToken != maskToken("auth_long_enough_token_dev") {
		t.Errorf("Expected masked token %q, got %q", maskToken("auth_long_enough_token_dev"), result[0].AuthToken)
	}

	// Second profile: prod (not active, empty dataset defaults to "default")
	if result[1].Name != "prod" {
		t.Errorf("Expected name 'prod', got %q", result[1].Name)
	}
	if result[1].Active {
		t.Error("Expected prod profile to not be active")
	}
	if result[1].Dataset != "default" {
		t.Errorf("Expected dataset 'default', got %q", result[1].Dataset)
	}
}

// TestListProfileCmdJSONEmpty tests JSON output when no profiles exist
func TestListProfileCmdJSONEmpty(t *testing.T) {
	_ = setupTestConfigDir(t)

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	out, err := executeCommand(rootCmd, "config", "profiles", "list", "-o", "json")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	trimmed := bytes.TrimSpace([]byte(out))
	if string(trimmed) != "[]" {
		t.Errorf("Expected empty JSON array, got: %s", out)
	}
}

// TestListProfileCmdAgentModeDefaultsToJSON tests that agent mode defaults to JSON output
func TestListProfileCmdAgentModeDefaultsToJSON(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "dev",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api.example.com",
				AuthToken: "auth_long_enough_token",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "dev")

	prev := agentmode.Enabled
	agentmode.Enabled = true
	defer func() { agentmode.Enabled = prev }()

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	out, err := executeCommand(rootCmd, "config", "profiles", "list")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	var result []profileJSON
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("Expected JSON output in agent mode, got parse error: %v\nOutput: %s", err, out)
	}

	if len(result) != 1 {
		t.Fatalf("Expected 1 profile, got %d", len(result))
	}
	if result[0].Name != "dev" {
		t.Errorf("Expected name 'dev', got %q", result[0].Name)
	}
}

// TestListProfileCmdSkipHeaderWithJSON tests that --skip-header is rejected with JSON format
func TestListProfileCmdSkipHeaderWithJSON(t *testing.T) {
	_ = setupTestConfigDir(t)

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	rootCmd.SetArgs([]string{"config", "profiles", "list", "-o", "json", "--skip-header"})
	err := rootCmd.Execute()
	if err == nil {
		t.Fatal("Expected error for --skip-header with JSON format, got nil")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("--skip-header is not supported")) {
		t.Errorf("Expected skip-header error message, got: %s", err.Error())
	}
}

// TestCreateProfileCmdPartialFields tests that profile creation succeeds with any combination of fields
func TestCreateProfileCmdPartialFields(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected profiles.Configuration
	}{
		{
			name: "auth-token only",
			args: []string{"--auth-token", "token1"},
			expected: profiles.Configuration{
				AuthToken: "token1",
			},
		},
		{
			name: "api-url only",
			args: []string{"--api-url", "https://api.example.com"},
			expected: profiles.Configuration{
				ApiUrl: "https://api.example.com",
			},
		},
		{
			name: "otlp-url only",
			args: []string{"--otlp-url", "https://otlp.example.com"},
			expected: profiles.Configuration{
				OtlpUrl: "https://otlp.example.com",
			},
		},
		{
			name: "dataset only",
			args: []string{"--dataset", "my-dataset"},
			expected: profiles.Configuration{
				Dataset: "my-dataset",
			},
		},
		{
			name: "auth-token and api-url",
			args: []string{"--auth-token", "token1", "--api-url", "https://api.example.com"},
			expected: profiles.Configuration{
				AuthToken: "token1",
				ApiUrl:    "https://api.example.com",
			},
		},
		{
			name: "auth-token and otlp-url",
			args: []string{"--auth-token", "token1", "--otlp-url", "https://otlp.example.com"},
			expected: profiles.Configuration{
				AuthToken: "token1",
				OtlpUrl:   "https://otlp.example.com",
			},
		},
		{
			name: "all fields",
			args: []string{"--auth-token", "token1", "--api-url", "https://api.example.com", "--otlp-url", "https://otlp.example.com", "--dataset", "prod"},
			expected: profiles.Configuration{
				AuthToken: "token1",
				ApiUrl:    "https://api.example.com",
				OtlpUrl:   "https://otlp.example.com",
				Dataset:   "prod",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_ = setupTestConfigDir(t)

			rootCmd := &cobra.Command{Use: "dash0"}
			configCmd := NewConfigCmd()
			rootCmd.AddCommand(configCmd)

			args := append([]string{"config", "profiles", "create", "test-profile"}, tc.args...)
			output, err := executeCommand(rootCmd, args...)
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if !bytes.Contains([]byte(output), []byte(`Profile "test-profile" added`)) {
				t.Errorf("Expected success message, got: %s", output)
			}

			store, err := profiles.NewStore()
			if err != nil {
				t.Fatalf("Failed to create store: %v", err)
			}

			result, err := store.GetProfiles()
			if err != nil {
				t.Fatalf("Failed to get profiles: %v", err)
			}

			if len(result) != 1 {
				t.Fatalf("Expected 1 profile, got %d", len(result))
			}

			cfg := result[0].Configuration
			if cfg.ApiUrl != tc.expected.ApiUrl {
				t.Errorf("Expected ApiUrl %q, got %q", tc.expected.ApiUrl, cfg.ApiUrl)
			}
			if cfg.AuthToken != tc.expected.AuthToken {
				t.Errorf("Expected AuthToken %q, got %q", tc.expected.AuthToken, cfg.AuthToken)
			}
			if cfg.OtlpUrl != tc.expected.OtlpUrl {
				t.Errorf("Expected OtlpUrl %q, got %q", tc.expected.OtlpUrl, cfg.OtlpUrl)
			}
			if cfg.Dataset != tc.expected.Dataset {
				t.Errorf("Expected Dataset %q, got %q", tc.expected.Dataset, cfg.Dataset)
			}
		})
	}
}

// TestCreateProfileCmdWithDataset tests profile creation with --dataset
func TestCreateProfileCmdWithDataset(t *testing.T) {
	_ = setupTestConfigDir(t)

	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	_, err := executeCommand(rootCmd, "config", "profiles", "create", "new-profile",
		"--api-url", "https://new.example.com", "--auth-token", "new-token", "--dataset", "my-dataset")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	store, err := profiles.NewStore()
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}

	result, err := store.GetProfiles()
	if err != nil {
		t.Fatalf("Failed to get profiles: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("Expected 1 profile, got %d", len(result))
	}

	if result[0].Configuration.Dataset != "my-dataset" {
		t.Errorf("Expected dataset my-dataset, got %s", result[0].Configuration.Dataset)
	}
}

// TestUpdateProfileCmdWithDataset tests profile update with --dataset
func TestUpdateProfileCmdWithDataset(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)

	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	_, err := executeCommand(rootCmd, "config", "profiles", "update", "test1", "--dataset", "updated-dataset")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	store, err := profiles.NewStore()
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}

	result, err := store.GetProfiles()
	if err != nil {
		t.Fatalf("Failed to get profiles: %v", err)
	}

	if result[0].Configuration.Dataset != "updated-dataset" {
		t.Errorf("Expected dataset updated-dataset, got %s", result[0].Configuration.Dataset)
	}

	// Verify other fields were not changed
	if result[0].Configuration.ApiUrl != "https://test1.example.com" {
		t.Errorf("Expected API URL to remain unchanged, got %s", result[0].Configuration.ApiUrl)
	}
}

// TestListProfileCmd tests the list profile command
func TestListProfileCmd(t *testing.T) {
	// Setup test environment
	configDir := setupTestConfigDir(t)

	// Create test profiles
	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
			},
		},
		{
			Name: "test2",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test2.example.com",
				AuthToken: "token2",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "test2")

	// Create root command and add config command
	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	// Execute list command
	output, err := executeCommand(rootCmd, "config", "profiles", "list")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Verify output contains expected data
	if !bytes.Contains([]byte(output), []byte("* test2")) {
		t.Errorf("Expected output to contain active profile marker (* test2), got: %s", output)
	}

	if !bytes.Contains([]byte(output), []byte("test1")) {
		t.Errorf("Expected output to contain test1, got: %s", output)
	}
}

// TestListProfileCmdSkipHeader tests the --skip-header flag on list profiles
func TestListProfileCmdSkipHeader(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "dev",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api.example.com",
				AuthToken: "token_abc",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "dev")

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	out, err := executeCommand(rootCmd, "config", "profiles", "list", "--skip-header")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if bytes.Contains([]byte(out), []byte("NAME")) {
		t.Errorf("Expected header to be omitted, but output contains NAME: %s", out)
	}
	if bytes.Contains([]byte(out), []byte("API URL")) {
		t.Errorf("Expected header to be omitted, but output contains API URL: %s", out)
	}
	if !bytes.Contains([]byte(out), []byte("dev")) {
		t.Errorf("Expected output to contain profile name 'dev', got: %s", out)
	}
}

// TestCreateProfileCmd tests the create profile command
func TestCreateProfileCmd(t *testing.T) {
	// Setup test environment
	_ = setupTestConfigDir(t)

	// Create root command and add config command
	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	// Execute create command
	output, err := executeCommand(rootCmd, "config", "profiles", "create", "new-profile", "--api-url", "https://new.example.com", "--auth-token", "new-token")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Verify output contains success message
	if !bytes.Contains([]byte(output), []byte(`Profile "new-profile" added`)) {
		t.Errorf("Expected output to contain success message, got: %s", output)
	}

	// Verify profile was added
	store, err := profiles.NewStore()
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}

	result, err := store.GetProfiles()
	if err != nil {
		t.Fatalf("Failed to get profiles: %v", err)
	}

	if len(result) != 1 {
		t.Errorf("Expected 1 profile, got %d", len(result))
		return // Avoid index out of range error
	}

	if result[0].Name != "new-profile" {
		t.Errorf("Expected profile name new-profile, got %s", result[0].Name)
	}

	if result[0].Configuration.ApiUrl != "https://new.example.com" {
		t.Errorf("Expected API URL https://new.example.com, got %s", result[0].Configuration.ApiUrl)
	}
}

// TestDeleteProfileCmd tests the delete profile command
func TestDeleteProfileCmd(t *testing.T) {
	// Setup test environment
	configDir := setupTestConfigDir(t)

	// Create test profiles
	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
			},
		},
		{
			Name: "test2",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test2.example.com",
				AuthToken: "token2",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "test1")

	// Create root command and add config command
	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	// Execute delete command
	output, err := executeCommand(rootCmd, "config", "profiles", "delete", "test2")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Verify output contains success message
	if !bytes.Contains([]byte(output), []byte("Profile 'test2' deleted")) {
		t.Errorf("Expected output to contain success message, got: %s", output)
	}

	// Verify profile was removed
	store, err := profiles.NewStore()
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}

	result, err := store.GetProfiles()
	if err != nil {
		t.Fatalf("Failed to get profiles: %v", err)
	}

	if len(result) != 1 {
		t.Errorf("Expected 1 profile, got %d", len(result))
	}

	if result[0].Name != "test1" {
		t.Errorf("Expected profile name test1, got %s", result[0].Name)
	}
}

// TestSelectProfileCmd tests the select profile command
func TestSelectProfileCmd(t *testing.T) {
	// Setup test environment
	configDir := setupTestConfigDir(t)

	// Create test profiles
	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
			},
		},
		{
			Name: "test2",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test2.example.com",
				AuthToken: "token2",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "test1")

	// Create root command and add config command
	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	// Execute select command
	output, err := executeCommand(rootCmd, "config", "profiles", "select", "test2")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Verify output contains success message
	if !bytes.Contains([]byte(output), []byte("Profile 'test2' is now active")) {
		t.Errorf("Expected output to contain success message, got: %s", output)
	}

	// Verify active profile was updated
	store, err := profiles.NewStore()
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}

	activeProfile, err := store.GetActiveProfile()
	if err != nil {
		t.Fatalf("Failed to get active profile: %v", err)
	}

	if activeProfile.Name != "test2" {
		t.Errorf("Expected active profile name test2, got %s", activeProfile.Name)
	}
}

// TestActivateProfileAlias tests that "activate" works as an alias for "select"
func TestActivateProfileAlias(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "test1",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test1.example.com",
				AuthToken: "token1",
			},
		},
		{
			Name: "test2",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://test2.example.com",
				AuthToken: "token2",
			},
		},
	}

	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "test1")

	rootCmd := &cobra.Command{Use: "dash0"}
	configCmd := NewConfigCmd()
	rootCmd.AddCommand(configCmd)

	output, err := executeCommand(rootCmd, "config", "profiles", "activate", "test2")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if !bytes.Contains([]byte(output), []byte("Profile 'test2' is now active")) {
		t.Errorf("Expected output to contain success message, got: %s", output)
	}

	store, err := profiles.NewStore()
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}

	activeProfile, err := store.GetActiveProfile()
	if err != nil {
		t.Fatalf("Failed to get active profile: %v", err)
	}

	if activeProfile.Name != "test2" {
		t.Errorf("Expected active profile name test2, got %s", activeProfile.Name)
	}
}

// executeCommandWithContext is like executeCommand but runs the command with
// a caller-supplied context. It is used by tests that need to seed the
// profile selector into the context.
func executeCommandWithContext(ctx context.Context, root *cobra.Command, args ...string) (string, error) {
	stdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	root.SetArgs(args)
	execErr := root.ExecuteContext(ctx)

	w.Close()
	os.Stdout = stdout

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)

	return buf.String(), execErr
}

// TestShowCmdProfileSelectorFlag verifies that config show uses the profile
// selected via the --profile flag (seeded into the context) and annotates
// the source on the Profile: line.
func TestShowCmdProfileSelectorFlag(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "dev",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api-dev.example.com",
				AuthToken: "dev_token",
			},
		},
		{
			Name: "prod",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api-prod.example.com",
				AuthToken: "prod_token",
			},
		},
	}
	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "dev")

	ctx := WithProfileSelector(context.Background(), ProfileSelector{
		Name:   "prod",
		Source: ProfileSourceFlag,
	})

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	output, err := executeCommandWithContext(ctx, rootCmd, "config", "show")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if !bytes.Contains([]byte(output), []byte("Profile:    prod    (from --profile flag)")) {
		t.Errorf("Expected 'Profile:    prod    (from --profile flag)', got:\n%s", output)
	}
	if !bytes.Contains([]byte(output), []byte("https://api-prod.example.com")) {
		t.Errorf("Expected prod api url in output, got:\n%s", output)
	}
}

// TestShowCmdProfileSelectorEnv verifies that config show annotates the
// source with the environment variable name when selected via DASH0_PROFILE.
func TestShowCmdProfileSelectorEnv(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "dev",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api-dev.example.com",
				AuthToken: "dev_token",
			},
		},
		{
			Name: "prod",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api-prod.example.com",
				AuthToken: "prod_token",
			},
		},
	}
	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "dev")

	ctx := WithProfileSelector(context.Background(), ProfileSelector{
		Name:   "prod",
		Source: ProfileSourceEnv,
	})

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	output, err := executeCommandWithContext(ctx, rootCmd, "config", "show")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if !bytes.Contains([]byte(output), []byte("Profile:    prod    (from DASH0_PROFILE environment variable)")) {
		t.Errorf("Expected env annotation, got:\n%s", output)
	}
}

// TestShowCmdProfileSelectorUnknown verifies that config show returns the
// profile-not-found error when the selector points at a missing profile.
func TestShowCmdProfileSelectorUnknown(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "dev",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api-dev.example.com",
				AuthToken: "dev_token",
			},
		},
	}
	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "dev")

	ctx := WithProfileSelector(context.Background(), ProfileSelector{
		Name:   "typo",
		Source: ProfileSourceFlag,
	})

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	_, err := executeCommandWithContext(ctx, rootCmd, "config", "show")
	if err == nil {
		t.Fatal("Expected error for unknown profile selector, got nil")
	}
	if !bytes.Contains([]byte(err.Error()), []byte(`profile "typo" does not exist`)) {
		t.Errorf("Expected profile-not-exist error, got: %v", err)
	}
	if !bytes.Contains([]byte(err.Error()), []byte("dev")) {
		t.Errorf("Expected available profiles list, got: %v", err)
	}
}

// TestShowCmdProfileSelectorJSONSource verifies that JSON output exposes
// the source field when a profile is selected via --profile.
func TestShowCmdProfileSelectorJSONSource(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "prod",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api-prod.example.com",
				AuthToken: "prod_token",
			},
		},
	}
	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "prod")

	ctx := WithProfileSelector(context.Background(), ProfileSelector{
		Name:   "prod",
		Source: ProfileSourceFlag,
	})

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	output, err := executeCommandWithContext(ctx, rootCmd, "config", "show", "-o", "json")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	var parsed configShowJSON
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("Failed to parse JSON output: %v\nOutput: %s", err, output)
	}

	if parsed.Profile == nil {
		t.Fatal("Expected profile field in JSON output")
	}
	if parsed.Profile.Value != "prod" {
		t.Errorf("Expected profile value 'prod', got %q", parsed.Profile.Value)
	}
	if parsed.Profile.Source != "flag:--profile" {
		t.Errorf("Expected profile source 'flag:--profile', got %q", parsed.Profile.Source)
	}
}

// TestShowCmdNoSelectorNoAnnotation verifies that the Profile line is not
// annotated when no selector is set, preserving existing behavior.
func TestShowCmdNoSelectorNoAnnotation(t *testing.T) {
	configDir := setupTestConfigDir(t)

	testProfiles := []profiles.Profile{
		{
			Name: "dev",
			Configuration: profiles.Configuration{
				ApiUrl:    "https://api-dev.example.com",
				AuthToken: "dev_token",
			},
		},
	}
	createTestProfilesFile(t, configDir, testProfiles)
	setActiveProfile(t, configDir, "dev")

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	output, err := executeCommand(rootCmd, "config", "show")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if bytes.Contains([]byte(output), []byte("(from --profile")) ||
		bytes.Contains([]byte(output), []byte("(from DASH0_PROFILE")) {
		t.Errorf("Did not expect profile source annotation, got:\n%s", output)
	}
	if !bytes.Contains([]byte(output), []byte("Profile:    dev\n")) {
		t.Errorf("Expected unannotated Profile: dev line, got:\n%s", output)
	}
}

// TestCreateProfileCmdOAuth verifies that --oauth creates an OAuth-empty
// profile with no AuthToken and a non-nil OAuth block.
func TestCreateProfileCmdOAuth(t *testing.T) {
	_ = setupTestConfigDir(t)

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	out, err := executeCommand(rootCmd, "config", "profiles", "create", "oauth-prof",
		"--oauth", "--api-url", "https://api.example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Contains([]byte(out), []byte("(OAuth)")) {
		t.Errorf("expected output to mention OAuth, got: %s", out)
	}
	if !bytes.Contains([]byte(out), []byte("dash0 login")) {
		t.Errorf("expected output to include the login hint, got: %s", out)
	}

	store, _ := profiles.NewStore()
	all, _ := store.GetProfiles()
	if len(all) != 1 {
		t.Fatalf("expected 1 profile, got %d", len(all))
	}
	p := all[0]
	if p.Configuration.AuthToken != "" {
		t.Errorf("expected empty AuthToken, got %q", p.Configuration.AuthToken)
	}
	if p.Configuration.OAuth == nil {
		t.Fatalf("expected non-nil OAuth block")
	}
	if p.Configuration.OAuth.RefreshToken != "" {
		t.Errorf("expected empty RefreshToken on a fresh OAuth-empty profile")
	}
}

// TestCreateProfileCmdOAuthRejectsAuthToken verifies the mutual-exclusion.
func TestCreateProfileCmdOAuthRejectsAuthToken(t *testing.T) {
	_ = setupTestConfigDir(t)

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	_, err := executeCommand(rootCmd, "config", "profiles", "create", "x",
		"--oauth", "--api-url", "https://api.example.com",
		"--auth-token", "auth_xxxxx")
	if err == nil {
		t.Fatalf("expected error for --oauth + --auth-token combo")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("mutually exclusive")) {
		t.Errorf("expected mutual-exclusion error, got: %v", err)
	}
}

// TestCreateProfileCmdOAuthRequiresApiUrl verifies --oauth needs --api-url.
func TestCreateProfileCmdOAuthRequiresApiUrl(t *testing.T) {
	_ = setupTestConfigDir(t)

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	_, err := executeCommand(rootCmd, "config", "profiles", "create", "x", "--oauth")
	if err == nil {
		t.Fatalf("expected error when --oauth is set without --api-url")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("--api-url")) {
		t.Errorf("expected --api-url mention in error, got: %v", err)
	}
}

// TestUpdateProfileCmdOAuthOnStaticDiscardsTokenWithForce verifies the
// Static → OAuth-empty transition works with --force (no prompt).
func TestUpdateProfileCmdOAuthOnStaticDiscardsTokenWithForce(t *testing.T) {
	_ = setupTestConfigDir(t)

	store, _ := profiles.NewStore()
	if err := store.AddProfile(profiles.Profile{
		Name: "stat",
		Configuration: profiles.Configuration{
			ApiUrl:    "https://api.example.com",
			AuthToken: "auth_old_xxxxxxxxxxx",
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	if _, err := executeCommand(rootCmd, "config", "profiles", "update", "stat",
		"--oauth", "--force"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	all, _ := store.GetProfiles()
	if len(all) != 1 {
		t.Fatalf("expected 1 profile, got %d", len(all))
	}
	if all[0].Configuration.AuthToken != "" {
		t.Errorf("expected AuthToken cleared, got %q", all[0].Configuration.AuthToken)
	}
	if all[0].Configuration.OAuth == nil {
		t.Errorf("expected non-nil OAuth block after conversion")
	}
}

// TestUpdateProfileCmdAuthTokenOnOAuthActiveErrors verifies we refuse
// `--auth-token` on an OAuth-active profile unless `--oauth=false` is set.
func TestUpdateProfileCmdAuthTokenOnOAuthActiveErrors(t *testing.T) {
	_ = setupTestConfigDir(t)

	store, _ := profiles.NewStore()
	if err := store.AddProfile(profiles.Profile{
		Name: "oauth-active",
		Configuration: profiles.Configuration{
			ApiUrl:    "https://api.example.com",
			AuthToken: "dash0_at_xxxxxxxxxxxx",
			OAuth: &profiles.OAuthState{
				ClientID:     "cli",
				RefreshToken: "dash0_rt_yyy",
			},
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	_, err := executeCommand(rootCmd, "config", "profiles", "update", "oauth-active",
		"--auth-token", "auth_xxxxxx")
	if err == nil {
		t.Fatalf("expected error setting --auth-token on OAuth-active")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("--oauth=false")) {
		t.Errorf("expected error to suggest --oauth=false, got: %v", err)
	}
}

func TestUpdateProfileCmdOAuthFalseRevokesWithClientID(t *testing.T) {
	_ = setupTestConfigDir(t)

	var gotForm url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/revoke" {
			t.Errorf("unexpected request to %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("failed to parse revoke form: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotForm = r.Form
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store, _ := profiles.NewStore()
	if err := store.AddProfile(profiles.Profile{
		Name: "oauth-active",
		Configuration: profiles.Configuration{
			ApiUrl:    server.URL,
			AuthToken: "dash0_at_xxxxxxxxxxxx",
			OAuth: &profiles.OAuthState{
				ClientID:     "cli-client-id-abc",
				RefreshToken: "dash0_rt_yyy",
			},
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rootCmd := &cobra.Command{Use: "dash0"}
	rootCmd.AddCommand(NewConfigCmd())

	if _, err := executeCommand(rootCmd, "config", "profiles", "update", "oauth-active",
		"--oauth=false", "--auth-token", "auth_new_xxxxxx", "--force"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotForm == nil {
		t.Fatalf("expected a revoke request to reach the server")
	}
	if got := gotForm.Get("client_id"); got != "cli-client-id-abc" {
		t.Errorf("expected client_id %q on the revoke request, got %q", "cli-client-id-abc", got)
	}
	if got := gotForm.Get("token"); got != "dash0_rt_yyy" {
		t.Errorf("expected token %q on the revoke request, got %q", "dash0_rt_yyy", got)
	}

	all, _ := store.GetProfiles()
	if len(all) != 1 {
		t.Fatalf("expected 1 profile, got %d", len(all))
	}
	if all[0].Configuration.AuthToken != "auth_new_xxxxxx" {
		t.Errorf("expected new AuthToken to be set, got %q", all[0].Configuration.AuthToken)
	}
	if all[0].Configuration.OAuth != nil {
		t.Errorf("expected OAuth block cleared after --oauth=false, got %+v", all[0].Configuration.OAuth)
	}
}

func TestMaskToken_ShowsOnlyTheLastSevenCharacters(t *testing.T) {
	tests := map[string]string{
		"auth_long_enough_token_dev":           "...ken_dev",
		"dash0_sk_AbC1234xYz9876qRs5432wVu10a": "...2wVu10a",
		"dash0_pk_AbC1234xYz9876qRs5432wVu10b": "...2wVu10b",
	}
	for token, want := range tests {
		t.Run(token, func(t *testing.T) {
			if got := maskToken(token); got != want {
				t.Errorf("maskToken(%q) = %q, want %q", token, got, want)
			}
		})
	}
}
