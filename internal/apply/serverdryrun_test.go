package apply

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/stretchr/testify/assert"

	"github.com/dash0hq/dash0-cli/internal/client"
)

func TestStopsDryRun(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	apiError := func(status int) error {
		return &dash0api.APIError{StatusCode: status, Status: http.StatusText(status), Body: `{"error":{"message":"m"}}`}
	}
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want bool
	}{
		{name: "401", err: apiError(http.StatusUnauthorized), want: true},
		{name: "OAuth token error", err: &dash0api.OAuthTokenError{StatusCode: http.StatusBadRequest, Code: "invalid_grant"}, want: true},
		{name: "429", err: apiError(http.StatusTooManyRequests), want: true},
		{name: "500", err: apiError(http.StatusInternalServerError), want: true},
		{name: "503", err: apiError(http.StatusServiceUnavailable), want: true},
		{name: "network error", err: &url.Error{Op: "Put", URL: "https://api.example.com", Err: errors.New("connection refused")}, want: true},
		{name: "cancelled command", ctx: cancelled, err: errors.New("context canceled"), want: true},
		{name: "400", err: apiError(http.StatusBadRequest), want: false},
		{name: "403", err: apiError(http.StatusForbidden), want: false},
		{name: "404", err: apiError(http.StatusNotFound), want: false},
		{name: "409", err: apiError(http.StatusConflict), want: false},
		{name: "local error", err: errors.New("invalid document"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			err := fmt.Errorf("check rule %q: %w", "r", client.HandleAPIError(tt.err, client.ErrorContext{AssetType: "check rule", AssetName: "r"}))
			assert.Equal(t, tt.want, stopsDryRun(ctx, err))
		})
	}
}
