package learning

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// clock is a time of day. Only "18 giờ 30" can have a space before the minutes:
// in "18h-19h 35 8h-9h", 35 is Tuesday and Thursday.
const clock = `([0-9]{1,2}) *(?:(?:giờ|gio) *([0-9]{2})?|[hg]([0-9]{2})?|[:.]([0-9]{2})) *(?:phút|phut|p|')?`

var (
	timeRange    = regexp.MustCompile(`^` + clock + ` *(?:-|–|—|đến|den|tới|toi) *` + clock)
	isDay        = regexp.MustCompile(`^[2-7]$`)
	dayNumbers   = regexp.MustCompile(`^(?:(?:thứ|thu|t) *\.? *)?([2-7]+)`)
	dayName      = regexp.MustCompile(`^(?:chủ nhật|chu nhat|cn|(?:thứ|thu) *(?:hai|ba|tư|tu|năm|nam|sáu|sau|bảy|bẩy|bay)|hai|ba|tư|năm|sáu|bảy|bẩy)`)
	scheduleFill = regexp.MustCompile(`^(?:[ \t\r\n,;:.&+/|()-]|–|—|và|va|từ|lúc|luc|các|ngày)`)
)

var dayNames = map[string]int{
	"hai": 1, "ba": 2, "tư": 3, "tu": 3, "năm": 4, "nam": 4, "sáu": 5, "sau": 5, "bảy": 6, "bẩy": 6, "bay": 6,
}

// readSchedule reads a week as people write it: "T2, T4 18:00-19:30; CN 8h-9h30",
// "2-4-6 18h-19h30". It refuses whatever it does not understand, because a
// lesson on the wrong day is worse than a cell to correct.
func readSchedule(text string) ([]slot, error) {
	reading := scheduleReading{rest: strings.ToLower(norm.NFC.String(strings.ReplaceAll(text, "\u00a0", " ")))}

	for reading.rest != "" {
		if !reading.next() {
			return nil, errInvalidSchedule
		}
	}

	slots, ok := reading.finish()
	if !ok {
		return nil, errInvalidSchedule
	}

	if err := checkSlots(slots); err != nil {
		if errors.Is(err, errOverlappingSlots) {
			return nil, err
		}

		return nil, errInvalidSchedule
	}

	return slots, nil
}

type scheduleReading struct {
	rest  string
	days  []int  // since the last time
	gap   string // what stands since the last day
	run   int    // how many of the last days are joined by hyphens
	first *slot  // a time before any day
	slots []slot
	// timed tells that days already have a time, so that another day starts anew.
	timed bool
}

func (r *scheduleReading) next() bool {
	if match := r.take(timeRange); match != nil {
		return r.addTime(match)
	}

	if match := r.take(dayNumbers); match != nil {
		// "246" is Monday, Wednesday and Friday.
		for i, digit := range match[1] {
			if i > 0 && digit <= rune(match[1][i-1]) {
				return false
			}

			if !r.addDay(int(digit-'1'), i > 0) {
				return false
			}
		}

		return true
	}

	if match := r.take(dayName); match != nil {
		words := strings.Fields(match[0])
		if number, ok := dayNames[strings.TrimPrefix(strings.TrimPrefix(words[len(words)-1], "thứ"), "thu")]; ok {
			return r.addDay(number, false)
		}

		return r.addDay(7, false)
	}

	if match := scheduleFill.FindString(r.rest); match != "" {
		r.gap += match
		r.rest = r.rest[len(match):]

		return true
	}

	return false
}

// take cuts what pattern matches off the rest, if a word or number ends there.
func (r *scheduleReading) take(pattern *regexp.Regexp) []string {
	match := pattern.FindStringSubmatch(r.rest)
	if match == nil {
		return nil
	}

	after := r.rest[len(match[0]):]
	if next, _ := utf8.DecodeRuneInString(after); !strings.HasSuffix(match[0], " ") && (unicode.IsLetter(next) || unicode.IsDigit(next)) {
		return nil
	}

	r.rest = after

	return match
}

func (r *scheduleReading) addDay(day int, joined bool) bool {
	if r.timed {
		r.days, r.run, r.timed = nil, 0, false
	}

	if hyphen := strings.ContainsAny(r.gap, "-–—"); hyphen && len(r.days) > 0 && !joined {
		r.run++
	} else if !r.endRun() {
		return false
	}

	r.days, r.gap = append(r.days, day), ""

	return true
}

// endRun refuses "T2-T6", which can mean two days or five. "2-4-6" and "T7-CN"
// are clear.
func (r *scheduleReading) endRun() bool {
	last := len(r.days) - 1
	certain := r.run != 1 || r.days[last] == r.days[last-1]+1
	r.run = 0

	return certain
}

// maybeDay reports whether the hour of a time could be one more day, as the 6 in
// "T2,4,6:10-12h".
func (r *scheduleReading) maybeDay(match []string) bool {
	return match[4] != "" && isDay.MatchString(match[1]) && len(r.days) > 0 && !r.timed && strings.ContainsAny(r.gap, ",;/&+.-–—")
}

func (r *scheduleReading) addTime(match []string) bool {
	start, startOK := minuteOfDay(clockText(match[1:5]))
	end, endOK := minuteOfDay(clockText(match[5:9]))

	if !startOK || !endOK || r.maybeDay(match) {
		return false
	}

	lesson := slot{StartTime: clockText(match[1:5]), DurationMinutes: (end - start + minutesInADay) % minutesInADay}

	switch {
	case len(r.days) == 0 && r.first == nil:
		r.first = &lesson
	case len(r.days) == 0 || r.first != nil || !r.timed && !r.endRun():
		return false
	default:
		r.addSlots(lesson)
	}

	r.gap, r.timed = "", len(r.days) > 0

	return true
}

func (r *scheduleReading) addSlots(lesson slot) {
	for _, day := range r.days {
		lesson.Weekday = day
		r.slots = append(r.slots, lesson)
	}
}

// finish returns the lessons in the order of the week. Days without a time are
// a mistake, unless the only time stands before them.
func (r *scheduleReading) finish() ([]slot, bool) {
	if r.first != nil {
		if len(r.days) == 0 || !r.endRun() {
			return nil, false
		}

		r.addSlots(*r.first)
	} else if !r.timed {
		return nil, false
	}

	slices.SortFunc(r.slots, func(a, b slot) int {
		if a.Weekday != b.Weekday {
			return a.Weekday - b.Weekday
		}

		return strings.Compare(a.StartTime, b.StartTime)
	})

	return r.slots, true
}

// clockText turns the parts of clock into 18:30.
func clockText(parts []string) string {
	minutes := parts[1] + parts[2] + parts[3]
	if minutes == "" {
		minutes = "00"
	}

	return fmt.Sprintf("%02s:%s", parts[0], minutes)
}
