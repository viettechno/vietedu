package learning

import (
	"net/http"
	"time"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const (
	day = 24 * time.Hour
	// maxAway is how far from today classes can be planned or entered late.
	maxAway = 366 * day

	timeOfDay = "15:04"

	fieldOn       = "on"
	fieldFrom     = "from"
	fieldTo       = "to"
	fieldStartsOn = "starts_on"
)

var errDateOrder = &httpapi.Error{Status: http.StatusConflict, Code: "date_out_of_order"}

// vietnam has had no daylight saving time since 1975, and a fixed zone needs no
// time zone files on the server.
var vietnam = time.FixedZone("ICT", 7*60*60)

// sqlToday is today in Vietnam.
const sqlToday = `(now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date`

// today is midnight in Vietnam.
func (s *Service) today() time.Time {
	year, month, date := s.Now().In(vietnam).Date()

	return time.Date(year, month, date, 0, 0, 0, 0, vietnam)
}

// parseDate reads a required date that is not in the future.
func (s *Service) parseDate(field, text string) (time.Time, error) {
	date, err := time.ParseInLocation(time.DateOnly, text, vietnam)
	if err != nil || date.Year() < 1900 || date.After(s.Now()) {
		return time.Time{}, errInvalidDate.On(field)
	}

	return date, nil
}

// nearDate reads a required date within a year of today, before or after.
func (s *Service) nearDate(field, text string) (time.Time, error) {
	date, err := time.ParseInLocation(time.DateOnly, text, vietnam)
	if err != nil || date.Sub(s.today()).Abs() > maxAway {
		return time.Time{}, errInvalidDate.On(field)
	}

	return date, nil
}

func dayBefore(date time.Time) time.Time { return date.AddDate(0, 0, -1) }
func dayAfter(date time.Time) time.Time  { return date.AddDate(0, 0, 1) }
