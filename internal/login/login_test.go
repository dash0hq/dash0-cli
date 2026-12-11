package login

import "testing"

// TestExpiresInCap guards the maxAccessTokenLifetimeSeconds constant from
// silent drift. The CAP LOGIC itself is exercised by the integration test
// TestRunLogin_ExpiresInCappedAt24h (which drives a fake AS returning a
// year-long expires_in and asserts the persisted ExpiresAt is bounded to
// ~24h). Both tests must pass: this one catches a renamed/deleted const,
// the integration test catches a deleted cap branch.
func TestExpiresInCap(t *testing.T) {
	if maxAccessTokenLifetimeSeconds != 86400 {
		t.Fatalf("maxAccessTokenLifetimeSeconds drifted from 24h; bump tests if intentional")
	}
}

func TestInCI_NeedsTheCIVariableAndNoTerminal(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ci       string
		terminal bool
		want     bool
	}{
		{name: "CI set, no terminal", ci: "true", want: true},
		{name: "CI=1, no terminal", ci: "1", want: true},
		{name: "CI set, terminal", ci: "true", terminal: true, want: false},
		{name: "CI=false, no terminal", ci: "false", want: false},
		{name: "CI=0, no terminal", ci: "0", want: false},
		{name: "CI unset, no terminal", ci: "", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CI", tc.ci)
			prev := stdinIsTerminal
			stdinIsTerminal = func() bool { return tc.terminal }
			t.Cleanup(func() { stdinIsTerminal = prev })

			if got := inCI(); got != tc.want {
				t.Errorf("inCI() = %v, want %v", got, tc.want)
			}
		})
	}
}
