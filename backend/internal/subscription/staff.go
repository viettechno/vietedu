package subscription

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// This file is for VietClass's own staff. Its functions run in transactions of
// db.InStaff, and row-level security shows and changes nothing for those
// without the permission subscription.manage.

const (
	maxMonths = 36
	// maxAhead is how many days before its first day a plan can be turned on.
	maxAhead = 366

	sqlExclusionViolation = "23P01"
)

var (
	errOverlap      = &httpapi.Error{Status: http.StatusConflict, Code: "plan_overlaps"}
	errPlanChoice   = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_choice", Field: "plan_id"}
	errKindChoice   = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_choice", Field: "kind"}
	errInvalidStart = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_date", Field: "first_day"}
	errMonths       = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_choice", Field: "months"}
)

// StaffPlan is a plan that staff can turn on.
type StaffPlan struct {
	ID uuid.UUID `json:"id"`
	// OnSale is false for the free trial and for plans made for one customer.
	OnSale bool `json:"on_sale"`

	plan
}

// PlanList is every plan in use, cheapest first.
type PlanList struct {
	Plans    []StaffPlan `json:"plans"`
	Features []feature   `json:"features"`
}

// Plans lists the plans that staff can turn on.
func Plans(ctx context.Context, tx pgx.Tx) (PlanList, error) {
	all, err := readPlans(ctx, tx)
	if err != nil {
		return PlanList{}, err
	}

	features, err := readFeatures(ctx, tx)
	if err != nil {
		return PlanList{}, err
	}

	list := PlanList{Plans: []StaffPlan{}, Features: features}

	for _, one := range all {
		if !one.retired {
			list.Plans = append(list.Plans, StaffPlan{one.id, one.onSale, one})
		}
	}

	return list, nil
}

// PeriodState tells where a period is on the calendar.
type PeriodState string

// States of a period. A canceled one was stopped before it started.
const (
	Planned  PeriodState = "PLANNED"
	Current  PeriodState = "CURRENT"
	Ended    PeriodState = "ENDED"
	Stopped  PeriodState = "STOPPED"
	Canceled PeriodState = "CANCELED"
)

// Period is one line of an organization's history of plans.
type Period struct {
	ID       uuid.UUID   `json:"id"`
	PlanName string      `json:"plan_name"`
	Kind     string      `json:"kind"`
	State    PeriodState `json:"state"`
	FirstDay string      `json:"first_day"`
	// LastDay is as it was planned, also if the period was stopped.
	LastDay   string     `json:"last_day"`
	StoppedAt *time.Time `json:"stopped_at"`
}

// History is what staff see of one organization's plans.
type History struct {
	Status         Status  `json:"status"`
	ActiveStudents int     `json:"active_students"`
	StudentLimit   *int64  `json:"student_limit"`
	LimitedFrom    *string `json:"limited_from"`
	// FreeFrom is the first day on which nothing is planned yet, today at the earliest.
	FreeFrom string `json:"free_from"`
	// Periods are the latest first.
	Periods []Period `json:"periods"`
}

// ReadHistory returns the plans of an organization at a time.
func ReadHistory(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, at time.Time) (History, error) {
	found, err := read(ctx, tx, orgID, at)
	if err != nil {
		return History{}, err
	}

	history := History{
		Status: found.Status, ActiveStudents: found.ActiveStudents, LimitedFrom: found.LimitedFrom, FreeFrom: day(at),
	}
	if found.Current != nil && found.Status != Expired {
		history.StudentLimit = found.Current.Plan.StudentLimit
	}

	rows, err := tx.Query(ctx, `
		SELECT q.id, p.name, q.kind, q.starts_at, q.ends_at, q.stopped_at
		FROM subscription.periods q JOIN subscription.plans p ON p.id = q.plan_id
		WHERE q.organization_id = $1 ORDER BY q.starts_at DESC, q.created_at DESC, q.id DESC`, orgID)
	if err != nil {
		return History{}, fmt.Errorf("list plan periods: %w", err)
	}

	history.Periods, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Period, error) {
		var (
			one          Period
			starts, ends time.Time
		)

		if err := row.Scan(&one.ID, &one.PlanName, &one.Kind, &starts, &ends, &one.StoppedAt); err != nil {
			return Period{}, err
		}

		one.State = stateOf(starts, ends, one.StoppedAt, at)
		one.FirstDay, one.LastDay = day(starts), day(ends.Add(-time.Nanosecond))

		if one.StoppedAt == nil {
			history.FreeFrom = max(history.FreeFrom, day(ends))
		}

		return one, nil
	})
	if err != nil {
		return History{}, fmt.Errorf("list plan periods: %w", err)
	}

	return history, nil
}

func stateOf(starts, ends time.Time, stopped *time.Time, at time.Time) PeriodState {
	switch {
	case stopped != nil && stopped.Equal(starts):
		return Canceled
	case stopped != nil:
		return Stopped
	case at.Before(starts):
		return Planned
	case at.Before(ends):
		return Current
	default:
		return Ended
	}
}

// NewPeriod is a plan to turn on. Kind is PAID, or GRANT if it is a gift.
type NewPeriod struct {
	PlanID   uuid.UUID `json:"plan_id"`
	Kind     string    `json:"kind"`
	FirstDay string    `json:"first_day"`
	Months   int       `json:"months"`
}

// AddPeriod gives an organization a plan for some months. If the first day is
// today, it starts now, right after a plan that was just stopped.
func AddPeriod(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, wanted NewPeriod, at time.Time) (Period, error) {
	starts, ends, err := wanted.span(at)
	if err != nil {
		return Period{}, err
	}

	all, err := readPlans(ctx, tx)
	if err != nil {
		return Period{}, err
	}

	i := slices.IndexFunc(all, func(p plan) bool { return p.id == wanted.PlanID && !p.retired })
	if i < 0 {
		return Period{}, errPlanChoice
	}

	// Nobody pays for a plan that costs nothing. As a gift it extends the trial.
	switch {
	case wanted.Kind == "PAID" && all[i].MonthlyPrice == 0:
		return Period{}, errPlanChoice
	case wanted.Kind != "PAID" && wanted.Kind != "GRANT":
		return Period{}, errKindChoice
	}

	added := Period{
		PlanName: all[i].Name, Kind: wanted.Kind, State: stateOf(starts, ends, nil, at),
		FirstDay: day(starts), LastDay: day(ends.Add(-time.Nanosecond)),
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO subscription.periods (organization_id, plan_id, kind, starts_at, ends_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, orgID, wanted.PlanID, wanted.Kind, starts, ends).Scan(&added.ID)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == sqlExclusionViolation {
		return Period{}, errOverlap
	}

	if err != nil {
		return Period{}, fmt.Errorf("add plan period: %w", err)
	}

	return added, nil
}

// span returns when the period starts and ends. A month ends the day before the
// same number, or on the last day of a month too short to have that number.
func (n NewPeriod) span(at time.Time) (starts, ends time.Time, err error) {
	starts, err = time.ParseInLocation(time.DateOnly, n.FirstDay, vietnam)
	if err != nil {
		return starts, ends, errInvalidStart
	}

	if n.Months < 1 || n.Months > maxMonths {
		return starts, ends, errMonths
	}

	year, month, first := starts.Date()

	ends = time.Date(year, month+time.Month(n.Months), first, 0, 0, 0, 0, vietnam)
	if ends.Day() != first {
		ends = time.Date(year, month+time.Month(n.Months)+1, 1, 0, 0, 0, 0, vietnam)
	}

	today := day(at)
	if n.FirstDay < today || starts.After(at.AddDate(0, 0, maxAhead)) {
		return starts, ends, errInvalidStart
	}

	if n.FirstDay == today {
		starts = at
	}

	return starts, ends, nil
}

// StopPeriod ends a period now, or cancels one that has yet to start. It
// returns httpapi.ErrConflict if the period is over already.
func StopPeriod(ctx context.Context, tx pgx.Tx, orgID, periodID uuid.UUID, at time.Time) (Period, error) {
	var (
		stopped      Period
		starts, ends time.Time
	)

	err := tx.QueryRow(ctx, `
		SELECT q.id, p.name, q.kind, q.starts_at, q.ends_at, q.stopped_at
		FROM subscription.periods q JOIN subscription.plans p ON p.id = q.plan_id
		WHERE q.organization_id = $1 AND q.id = $2`, orgID, periodID).
		Scan(&stopped.ID, &stopped.PlanName, &stopped.Kind, &starts, &ends, &stopped.StoppedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Period{}, httpapi.ErrNotFound
	}

	if err != nil {
		return Period{}, fmt.Errorf("read plan period: %w", err)
	}

	// Someone else may have stopped it since, so the update checks again.
	if err := tx.QueryRow(ctx, `
		UPDATE subscription.periods SET stopped_at = greatest(starts_at, $3)
		WHERE organization_id = $1 AND id = $2 AND stopped_at IS NULL AND ends_at > $3 RETURNING stopped_at`,
		orgID, periodID, at).Scan(&stopped.StoppedAt); errors.Is(err, pgx.ErrNoRows) {
		return Period{}, httpapi.ErrConflict
	} else if err != nil {
		return Period{}, fmt.Errorf("stop plan period: %w", err)
	}

	stopped.State = stateOf(starts, ends, stopped.StoppedAt, at)
	stopped.FirstDay, stopped.LastDay = day(starts), day(ends.Add(-time.Nanosecond))

	return stopped, nil
}

// Summary is where an organization is with its plan. The zero value, with
// status Expired, stands for one that never had any.
type Summary struct {
	Status         Status  `json:"status"`
	PlanName       string  `json:"plan_name"`
	LastDay        *string `json:"last_day"`
	StudentLimit   *int64  `json:"student_limit"`
	ActiveStudents int     `json:"active_students"`

	// Ends is when the latest plan ended or will end.
	Ends time.Time `json:"-"`
	// Followed tells that another plan is to start later.
	Followed bool `json:"-"`
}

// Summaries returns a function that looks up the summary of an organization.
func Summaries(ctx context.Context, tx pgx.Tx, at time.Time) (func(orgID uuid.UUID) Summary, error) {
	students := map[uuid.UUID]int{}

	rows, err := tx.Query(ctx, `SELECT organization_id, active_students FROM subscription.usage`)
	if err != nil {
		return nil, fmt.Errorf("list active students: %w", err)
	}

	var (
		orgID uuid.UUID
		count int
	)
	if _, err := pgx.ForEachRow(rows, []any{&orgID, &count}, func() error {
		students[orgID] = count

		return nil
	}); err != nil {
		return nil, fmt.Errorf("list active students: %w", err)
	}

	found := map[uuid.UUID]Summary{}

	rows, err = tx.Query(ctx, `
		SELECT DISTINCT ON (q.organization_id) q.organization_id, p.name, p.student_limit,
			coalesce(q.stopped_at, q.ends_at), q.stopped_at IS NOT NULL
		FROM subscription.periods q JOIN subscription.plans p ON p.id = q.plan_id
		WHERE q.starts_at <= $1 AND q.stopped_at IS DISTINCT FROM q.starts_at
		ORDER BY q.organization_id, q.starts_at DESC`, at)
	if err != nil {
		return nil, fmt.Errorf("list latest plans: %w", err)
	}

	var (
		one    Summary
		latest period
	)
	if _, err := pgx.ForEachRow(rows, []any{&orgID, &one.PlanName, &one.StudentLimit, &latest.ends, &latest.stopped},
		func() error {
			last := day(latest.ends.Add(-time.Nanosecond))
			summary := one
			summary.Status, summary.LastDay, summary.Ends = latest.status(at), &last, latest.ends
			found[orgID] = summary

			return nil
		}); err != nil {
		return nil, fmt.Errorf("list latest plans: %w", err)
	}

	rows, err = tx.Query(ctx, `SELECT DISTINCT organization_id FROM subscription.periods WHERE starts_at > $1 AND stopped_at IS NULL`, at)
	if err != nil {
		return nil, fmt.Errorf("list planned plans: %w", err)
	}

	followed, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list planned plans: %w", err)
	}

	return func(orgID uuid.UUID) Summary {
		summary, ok := found[orgID]
		if !ok {
			summary.Status = Expired
		}

		summary.ActiveStudents, summary.Followed = students[orgID], slices.Contains(followed, orgID)

		return summary
	}, nil
}
