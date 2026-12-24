package learning

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestMissingLessons(t *testing.T) {
	t.Parallel()

	monday := time.Date(2026, 12, 21, 0, 0, 0, 0, vietnam)
	at := func(day, hour int) time.Time { return monday.AddDate(0, 0, day).Add(time.Duration(hour) * time.Hour) }
	slot := func(hour int) weekly {
		return weekly{uuid.New(), 1, hour * 60, time.Hour, monday, at(13, 0)}
	}
	// decided is a lesson of Monday that is canceled and whose slot is over.
	decided := func(hour int) lesson {
		minute := hour * 60

		return lesson{planned: monday, minute: &minute, starts: at(0, hour), ends: at(0, hour+1), canceled: true, outlived: true}
	}
	eight, ten, two, four := slot(8), slot(10), slot(14), slot(16)

	for name, test := range map[string]struct {
		slots    []weekly
		existing []lesson
		want     []time.Time
	}{
		"every week":        {[]weekly{ten, eight}, nil, []time.Time{at(0, 8), at(0, 10), at(7, 8), at(7, 10)}},
		"made already":      {[]weekly{eight}, []lesson{{slotID: &eight.id, planned: monday, starts: at(3, 8), ends: at(3, 9)}}, []time.Time{at(7, 8)}},
		"one for one":       {[]weekly{two, four}, []lesson{decided(8), decided(10)}, []time.Time{at(7, 14), at(7, 16)}},
		"the nearest":       {[]weekly{eight, two}, []lesson{decided(15)}, []time.Time{at(0, 8), at(7, 8), at(7, 14)}},
		"more than needed":  {[]weekly{two}, []lesson{decided(8), decided(10)}, []time.Time{at(7, 14)}},
		"time is taken":     {[]weekly{eight}, []lesson{{planned: monday, starts: at(0, 7), ends: at(0, 9)}}, []time.Time{at(7, 8)}},
		"next to another":   {[]weekly{eight}, []lesson{{planned: monday, starts: at(0, 7), ends: at(0, 8)}}, []time.Time{at(0, 8), at(7, 8)}},
		"canceled is free":  {[]weekly{eight}, []lesson{{planned: monday, starts: at(0, 8), ends: at(0, 9), canceled: true}}, []time.Time{at(0, 8), at(7, 8)}},
		"nothing scheduled": {nil, []lesson{decided(8)}, []time.Time{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := []time.Time{}
			for _, next := range missingLessons(test.slots, test.existing) {
				got = append(got, next.starts)
			}

			assert.Equal(t, test.want, got)
		})
	}
}
