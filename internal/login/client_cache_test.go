package login

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
