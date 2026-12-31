package learning_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

func TestReadSchedule(t *testing.T) {
	t.Parallel()

	week := func(start string, minutes int, days ...int) []learning.Lesson {
		lessons := []learning.Lesson{}
		for _, day := range days {
			lessons = append(lessons, learning.Lesson{Weekday: day, StartTime: start, DurationMinutes: minutes})
		}

		return lessons
	}

	for text, want := range map[string][]learning.Lesson{
		"T2, T4 18:00-19:30": week("18:00", 90, 1, 3),
		"2-4-6 18h-19h30":    week("18:00", 90, 1, 3, 5),
		"357 (17h30 – 19h)":  week("17:30", 90, 2, 4, 6),
		"T246: 17h30-19h00":  week("17:30", 90, 1, 3, 5),
		"Thứ 2,4,6 từ 18 giờ đến 19 giờ 30 phút": week("18:00", 90, 1, 3, 5),
		"thứ hai, tư và sáu lúc 18h00 - 19h30":   week("18:00", 90, 1, 3, 5),
		"thu tu 18h-19h30":                        week("18:00", 90, 3),
		"T7-CN 8h-9h30":                           week("08:00", 90, 6, 7),
		"Chủ nhật 8.00-9.30":                      week("08:00", 90, 7),
		"18h-19h30 T2/T5":                         week("18:00", 90, 1, 4),
		"CN 8h-9h; T2 8h-9h":                      week("08:00", 60, 1, 7),
		"T3 18h-19h30\nT5 18h-19h30":              week("18:00", 90, 2, 4),
		"T3 18h-19h30, T5 18h-19h30":              week("18:00", 90, 2, 4),
		"T6 22:30-00:00":                          week("22:30", 90, 5),
		"T7 8h-9h, 14h-15h":                       append(week("08:00", 60, 6), week("14:00", 60, 6)...),
		"thứ\u00a02 18h-19h":                      week("18:00", 60, 1),
		"Thu\u031b\u0301 ba 18h-19h (gồm cả tối)": nil,
		"T2-T6 18h-19h":                           nil, // Two days or five?
		"T2-T6, CN 18h-19h":                       nil,
		"T2 18h":                                  nil,
		"T2, T4":                                  nil,
		"18h-19h30":                               nil,
		"T2 18h-19h, T4":                          nil,
		"T2,4,6: 10-12h":                          nil,
		"T2,4,6:10-12h":                           nil,
		"T3,5,7: 08-10h":                          nil,
		"T2,4,6: 7:30-9:00":                       week("07:30", 90, 1, 3, 5),
		"T7 7:30-9:00":                            week("07:30", 90, 6),
		"246 8h-9h 35 14h-15h": {
			{Weekday: 1, StartTime: "08:00", DurationMinutes: 60},
			{Weekday: 2, StartTime: "14:00", DurationMinutes: 60},
			{Weekday: 3, StartTime: "08:00", DurationMinutes: 60},
			{Weekday: 4, StartTime: "14:00", DurationMinutes: 60},
			{Weekday: 5, StartTime: "08:00", DurationMinutes: 60},
		},
		"T8 18h-19h":             nil,
		"T2 7h-8h30 tối":         nil,
		"T2 5-7h":                nil,
		"T2 19h30-18h":           nil,
		"T2 25h-26h":             nil,
		"642 18h-19h":            nil,
		"2 buổi, T2 18h-19h":     nil,
		"18h-19h T2, 19h-20h T3": nil,
		"theo lịch của trường":   nil,
		";":                      nil,
	} {
		slots, err := learning.ReadSchedule(text)

		if want == nil {
			refusal := &httpapi.Error{}
			require.ErrorAs(t, err, &refusal, text)
			assert.Equal(t, "invalid_schedule", refusal.Code, text)

			continue
		}

		require.NoError(t, err, text)
		assert.Equal(t, want, slots, text)
	}

	_, err := learning.ReadSchedule("T2 18h-19h30, T2 19h-20h")
	require.ErrorContains(t, err, "overlapping_slots")
}

func TestReadClassSheet(t *testing.T) {
	t.Parallel()

	rows, err := learning.ReadClassCells(workbook(t,
		[]any{"DANH SÁCH LỚP HỌC KỲ 2"},
		[]any{"STT", "Lớp", "Môn học", "GV", "Thời khóa biểu", "Khai giảng"},
		[]any{1, "Toán 6A", "Toán", "Lan", "T2 18h-19h", time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)},
		[]any{2, 7, "Văn", "", "", "6/1/2027"},
		[]any{3, 8.0999999999999996, "Văn"},
		[]any{4, "1.1000000000000001", "Văn"},
	))
	require.NoError(t, err)
	assert.Equal(t, map[int]map[string]string{
		3: {"name": "Toán 6A", "subject": "Toán", "teachers": "Lan", "schedule": "T2 18h-19h", "from": "2027-01-05"},
		4: {"name": "7", "subject": "Văn", "from": "2027-01-06"},
		5: {"name": "8.1", "subject": "Văn"},
		6: {"name": "1.1", "subject": "Văn"},
	}, rows)

	_, err = learning.ReadClassCells(workbook(t, []any{"Tên lớp", "Giáo viên"}, []any{"Toán 6A", "Lan"}))
	refusal := &httpapi.Error{}
	require.ErrorAs(t, err, &refusal)
	assert.Equal(t, "missing_columns", refusal.Code)
	assert.Equal(t, "subject", refusal.Field)
}

func TestClassTemplate(t *testing.T) {
	t.Parallel()

	var file bytes.Buffer

	require.NoError(t, learning.WriteClassTemplate(&file))

	rows, err := learning.ReadClassCells(&file)
	require.NoError(t, err)
	assert.Empty(t, rows)
}
