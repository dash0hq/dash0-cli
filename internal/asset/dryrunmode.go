package asset

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// DryRunMode is the value of a --dry-run flag that accepts a mode, as kubectl's does.
type DryRunMode string

const (
	// DryRunNone writes to Dash0.
	DryRunNone DryRunMode = "none"
	// DryRunClient validates documents locally and sends nothing to Dash0.
	DryRunClient DryRunMode = "client"
	// DryRunServer sends every write to Dash0 as a dry run: Dash0 runs every check of the write and
	// stores nothing.
	DryRunServer DryRunMode = "server"
)

func (m *DryRunMode) String() string {
	if *m == "" {
		return string(DryRunNone)
	}
	return string(*m)
}

// Set accepts the three modes, and true and false for the boolean flag this replaces.
func (m *DryRunMode) Set(value string) error {
	switch strings.ToLower(value) {
	case string(DryRunNone), "false":
		*m = DryRunNone
	case string(DryRunClient), "true":
		*m = DryRunClient
	case string(DryRunServer):
		*m = DryRunServer
	default:
		return fmt.Errorf("must be %q, %q or %q", DryRunNone, DryRunClient, DryRunServer)
	}
	return nil
}

func (m *DryRunMode) Type() string {
	return "mode"
}

// Enabled reports whether the mode writes nothing.
func (m DryRunMode) Enabled() bool {
	return m == DryRunClient || m == DryRunServer
}

// RegisterDryRunModeFlag adds --dry-run[=none|client|server]. A bare --dry-run means client.
func RegisterDryRunModeFlag(cmd *cobra.Command, mode *DryRunMode, usage string) {
	*mode = DryRunNone
	cmd.Flags().Var(mode, "dry-run", usage)
	cmd.Flags().Lookup("dry-run").NoOptDefVal = string(DryRunClient)
}
