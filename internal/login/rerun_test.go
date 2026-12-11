package login

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRerunCommand_RepeatsTheUsersFlags(t *testing.T) {
	for _, tc := range []struct {
		name  string
		opts  loginOptions
		extra []string
		want  string
	}{
		{name: "no flags", want: "dash0 login"},
		{
			name:  "every flag",
			opts:  loginOptions{ConfigDir: "/tmp/dash0", ProfileName: "prod", APIURL: "https://api.example.com", Port: 8765, Timeout: 5 * time.Minute, TimeoutExplicit: true},
			extra: []string{"--force"},
			want:  "dash0 --config-dir /tmp/dash0 login --profile prod --api-url https://api.example.com --port 8765 --timeout 5m0s --force",
		},
		{
			name: "default timeout is left out",
			opts: loginOptions{ProfileName: "prod", Timeout: DefaultCallbackTimeout},
			want: "dash0 login --profile prod",
		},
		{
			name: "values a shell would split are quoted",
			opts: loginOptions{ConfigDir: "/Users/me/My Config", ProfileName: "it's prod"},
			want: `dash0 --config-dir '/Users/me/My Config' login --profile 'it'\''s prod'`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, rerunCommand(tc.opts, tc.extra...))
		})
	}
}
