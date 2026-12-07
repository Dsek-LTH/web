package dbutil

import (
	"math"
	"testing"
)

func TestPageOffset(t *testing.T) {
	for _, tc := range []struct {
		page, pageSize int
		want           int32
		ok             bool
	}{
		{1, 20, 0, true},
		{3, 20, 40, true},
		{math.MaxInt32/20 + 1, 20, math.MaxInt32 / 20 * 20, true},
		{math.MaxInt32/20 + 2, 20, 0, false},
		{math.MaxInt, 500, 0, false},
		{0, 20, 0, false},
	} {
		got, ok := PageOffset(tc.page, tc.pageSize)
		if got != tc.want || ok != tc.ok {
			t.Errorf("PageOffset(%d, %d) = %d, %v; want %d, %v",
				tc.page, tc.pageSize, got, ok, tc.want, tc.ok)
		}
	}
}
