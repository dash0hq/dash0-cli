package config

import (
	"fmt"
	"strings"

	"github.com/dash0hq/dash0-api-client-go/profiles"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
)

// FlagFragmentIfNotActive returns " --profile X" when X is non-empty AND X
// is NOT the currently active profile (per ~/.dash0/profiles.json). It
// returns "" otherwise, including when X is empty. Use this in follow-up
// hints emitted by commands like `profiles create` and `config show` where
// the hint text might point at a profile that is already (or just became)
// active, in which case `--profile X` is redundant.
//
// Lookup errors bias toward eliding the fragment — better to print an
// ambiguous short hint than a confidently-wrong long one.
func FlagFragmentIfNotActive(profileName string) string {
	if profileName == "" {
		return ""
	}
	store, err := profiles.NewStore()
	if err != nil {
		return ""
	}
	active, err := store.GetActiveProfile()
	if err != nil || active == nil {
		return ""
	}
	if active.Name == profileName {
		return ""
	}
	return " --profile " + ShellQuote(profileName)
}

// ProfileDisplayName turns a profile-scoping hint into a noun phrase for
// error messages and prompts. Pass "" when the operation is implicitly
// acting on the active profile (no --profile was passed) to get "the
// active profile"; pass the actual profile name when the user is
// addressing a profile explicitly.
//
//	ProfileDisplayName("")      // "the active profile"
//	ProfileDisplayName("prod")  // `profile "prod"`
//
// The helper deliberately does not consult the on-disk active profile —
// the caller knows whether --profile was passed and is the right place to
// make that choice.
func ProfileDisplayName(profileName string) string {
	if profileName == "" {
		return "the active profile"
	}
	return fmt.Sprintf("profile %q", profileName)
}

// OAuthAuthenticateHint returns the follow-up hint printed after marking a
// profile as OAuth via `profiles create --oauth` or `profiles update
// --oauth`. In human mode it points at `dash0 login`. In agent mode it
// tells the agent to hand the login to the user (see AgentLoginHint).
func OAuthAuthenticateHint(profileName string) string {
	fragment := FlagFragmentIfNotActive(profileName)
	if agentmode.Enabled {
		return "Hint: " + AgentLoginHint(fragment)
	}
	return fmt.Sprintf("Hint: Run `dash0 login%s` to authenticate.", fragment)
}

// AgentLoginHint returns the recovery hint for an agent whose profile needs
// an OAuth login. The login happens in the user's browser, so the agent
// hands it to the user: in Claude Code, the user types `! dash0 login` in the
// prompt, which runs it in the agent's session. The static-token route comes
// second and keeps the token out of the conversation and the command line,
// where it would end up in the transcript and the shell history.
//
// profileFragment is the " --profile X" fragment to splice into the command,
// or "" for the active profile.
func AgentLoginHint(profileFragment string) string {
	login := "dash0 login" + profileFragment
	ask := fmt.Sprintf("Ask the user to run `%s` in their terminal", login)
	if agentmode.Detected == "claude-code" {
		ask = fmt.Sprintf("Ask the user to type `! %s` in the Claude Code prompt", login)
	}
	return ask + ", which opens their browser to log in. " +
		"To use a static `dash0_sk_*` or `auth_*` token instead, ask the user to set DASH0_AUTH_TOKEN in the environment the agent runs in; " +
		"do not ask for the token in the conversation or pass it on the command line."
}

// ProfileFlagFragment returns the " --profile X" fragment to splice into a
// command hint like `dash0 login`. Pass "" when the hint should NOT mention
// a profile (because the user did not pass --profile); pass the actual
// profile name to splice it in.
//
//	fmt.Sprintf("Run `dash0 login%s`.", ProfileFlagFragment(""))      // Run `dash0 login`.
//	fmt.Sprintf("Run `dash0 login%s`.", ProfileFlagFragment("prod"))  // Run `dash0 login --profile prod`.
//
// The name is shell-quoted, so the hint can be copied as is.
// Like ProfileDisplayName, this helper trusts the caller's choice and does
// not consult the on-disk active profile.
func ProfileFlagFragment(profileName string) string {
	if profileName == "" {
		return ""
	}
	return " --profile " + ShellQuote(profileName)
}

// ShellQuote returns s unchanged when a POSIX shell reads it as one word
// with no expansion, and single-quoted otherwise, so a command in a hint can
// be copied as is.
func ShellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("-_./:@%+=,", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
