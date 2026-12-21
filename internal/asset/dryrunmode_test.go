package asset

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestDryRunModeFlag(t *testing.T) {
	tests := []struct {
		args    []string
		want    DryRunMode
		wantErr bool
	}{
		{args: nil, want: DryRunNone},
		{args: []string{"--dry-run"}, want: DryRunClient},
		{args: []string{"--dry-run=true"}, want: DryRunClient},
		{args: []string{"--dry-run=false"}, want: DryRunNone},
		{args: []string{"--dry-run=client"}, want: DryRunClient},
		{args: []string{"--dry-run=server"}, want: DryRunServer},
		{args: []string{"--dry-run=none"}, want: DryRunNone},
		{args: []string{"--dry-run=everything"}, wantErr: true},
	}
	for _, tt := range tests {
		var mode DryRunMode
		cmd := &cobra.Command{Use: "test", RunE: func(*cobra.Command, []string) error { return nil }}
		RegisterDryRunModeFlag(cmd, &mode, "")
		err := cmd.ParseFlags(tt.args)
		if tt.wantErr {
			if err == nil {
				t.Errorf("%v: expected an error", tt.args)
			}
			continue
		}
		if err != nil {
			t.Errorf("%v: %v", tt.args, err)
			continue
		}
		if mode != tt.want {
			t.Errorf("%v: mode = %q, want %q", tt.args, mode, tt.want)
		}
	}
}
