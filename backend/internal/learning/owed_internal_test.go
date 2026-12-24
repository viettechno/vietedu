package learning

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestStillOwing(t *testing.T) {
	t.Parallel()

	on := func(month time.Month, date int) time.Time { return time.Date(2027, month, date, 0, 0, 0, 0, time.UTC) }
	canceled := func(day time.Time) owedLesson {
		return owedLesson{Canceled: true, weekly: true, Status: markNone, on: day}
	}
	absent := func(status string) owedLesson { return owedLesson{Status: status, on: on(3, 1)} }
	dropped := func(lesson owedLesson) owedLesson {
		lesson.Dropped = &droppedMakeup{}

		return lesson
	}
	extra := canceled(on(3, 1))
	extra.weekly = false

	for name, test := range map[string]struct {
		missed  []owedLesson
		settled bool
		added   []time.Time
		want    []int // which of missed
	}{
		"excused":                    {missed: []owedLesson{absent("EXCUSED"), absent("ABSENT")}, want: []int{0}},
		"canceled":                   {missed: []owedLesson{canceled(on(3, 1))}, want: []int{0}},
		"settled by tuition":         {missed: []owedLesson{absent("EXCUSED"), canceled(on(3, 1))}, settled: true},
		"expected anyway":            {missed: []owedLesson{dropped(absent("ABSENT")), dropped(extra)}, settled: true, want: []int{0, 1}},
		"added lesson canceled":      {missed: []owedLesson{extra}},
		"one lesson added for two":   {missed: []owedLesson{canceled(on(3, 1)), canceled(on(3, 3))}, added: []time.Time{on(3, 7)}, want: []int{1}},
		"two lessons added":          {missed: []owedLesson{canceled(on(3, 1)), canceled(on(3, 3))}, added: []time.Time{on(2, 20), on(3, 7)}},
		"added long before":          {missed: []owedLesson{canceled(on(3, 1))}, added: []time.Time{on(1, 10)}, want: []int{0}},
		"an added lesson and a sick": {missed: []owedLesson{absent("EXCUSED")}, added: []time.Time{on(3, 7)}, want: []int{0}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			settled := make([]bool, len(test.missed))
			for i := range settled {
				settled[i] = test.settled
			}

			want := []owedLesson{}
			for _, at := range test.want {
				want = append(want, test.missed[at])
			}

			assert.Equal(t, want, stillOwing(test.missed, settled, map[uuid.UUID][]time.Time{{}: test.added}))
		})
	}
}
