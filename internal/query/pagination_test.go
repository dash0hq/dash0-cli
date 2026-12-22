package query

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPageSize(t *testing.T) {
	for _, tc := range []struct {
		limit int64
		want  int64
	}{
		{limit: 0, want: 200},
		{limit: 1, want: 1},
		{limit: 199, want: 199},
		{limit: 200, want: 200},
		{limit: 201, want: 200},
	} {
		assert.Equal(t, tc.want, PageSize(tc.limit), "limit %d", tc.limit)
	}
}
