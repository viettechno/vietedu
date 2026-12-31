package subscription

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpan(t *testing.T) {
	t.Parallel()

	at := time.Date(2027, 1, 24, 23, 30, 0, 0, vietnam)

	for _, one := range []struct {
		first  string
		months int
		last   string
	}{
		{"2027-03-01", 1, "2027-03-31"},
		{"2027-03-16", 1, "2027-04-15"},
		{"2027-01-31", 1, "2027-02-28"},
		{"2027-08-31", 6, "2028-02-29"},
		{"2027-12-01", 12, "2028-11-30"},
		{"2027-01-24", 1, "2027-02-23"},
	} {
		starts, ends, err := NewPeriod{FirstDay: one.first, Months: one.months}.span(at)
		require.NoError(t, err)
		assert.Equal(t, one.first, day(starts))
		assert.Equal(t, one.last, day(ends.Add(-time.Nanosecond)), "%s, %d months", one.first, one.months)
		assert.Zero(t, ends.Hour())
	}

	starts, _, err := NewPeriod{FirstDay: "2027-01-24", Months: 1}.span(at)
	require.NoError(t, err)
	assert.Equal(t, at, starts) // today's plan starts now
}
