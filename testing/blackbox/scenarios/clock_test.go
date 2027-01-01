package scenarios_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

var ict = time.FixedZone("ICT", 7*60*60)

func today() time.Time {
	year, month, date := time.Now().In(ict).Date()

	return time.Date(year, month, date, 0, 0, 0, 0, ict)
}

func day(date time.Time) string { return date.Format(time.DateOnly) }

// days from today.
func days(count int) string { return day(today().AddDate(0, 0, count)) }

// monthAgo is a day of a month before this one. The last month is over, so
// scenarios about tuition give the same result on every day of the year.
func monthAgo(months, date int) time.Time {
	now := today()

	return time.Date(now.Year(), now.Month()-time.Month(months), date, 0, 0, 0, 0, ict)
}

func lastMonth(date int) time.Time { return monthAgo(1, date) }

func monthOf(date time.Time) string { return date.Format("2006-01") }

// shift moves something in the past, instead of waiting for days. It is only
// for preparing a scenario: what happened is always read through the API.
func shift(t *testing.T, sql string, args ...any) {
	t.Helper()

	conn, err := pgx.Connect(t.Context(), databaseURL)
	require.NoError(t, err)

	defer func() { _ = conn.Close(t.Context()) }()

	changed, err := conn.Exec(t.Context(), sql, args...)
	require.NoError(t, err)
	require.NotZero(t, changed.RowsAffected(), "nothing to move: %s", sql)
}

const (
	// planEnded makes the trial of an organization end some days ago.
	planEnded = `UPDATE subscription.periods SET starts_at = starts_at - (ends_at - now()) - make_interval(days => $2),
		ends_at = now() - make_interval(days => $2) WHERE organization_id = $1 AND kind = 'TRIAL'`
	staffInvitationExpired = `UPDATE identity.invitations SET created_at = now() - interval '8 days',
		expires_at = now() - interval '1 hour' WHERE id = $1`
	parentInvitationExpired = `UPDATE learning.guardian_links SET invite_expires_at = now() - interval '1 second'
		WHERE student_id = $1`
	supportAccessExpired = `UPDATE ops.support_access SET opened_at = now() - interval '61 minutes',
		expires_at = now() - interval '1 minute' WHERE id = $1`
)
