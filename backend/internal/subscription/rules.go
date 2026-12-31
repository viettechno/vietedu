package subscription

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Status tells how much of the app an organization may use.
type Status string

// Statuses. In grace nothing is blocked yet.
const (
	Active  Status = "ACTIVE"
	Grace   Status = "GRACE"
	Expired Status = "EXPIRED"
)

// graceDays is how long an organization keeps growing after its plan ended.
const graceDays = 14

// Rules decide what an organization's plan allows. Other modules ask them within
// their own transactions.
type Rules struct{ now func() time.Time }

// NewRules returns the rules by the clock now, which is time.Now outside of tests.
func NewRules(now func() time.Time) *Rules {
	if now == nil {
		now = time.Now
	}

	return &Rules{now}
}

// StartTrial gives a new organization three free months. Someone who has had
// theirs gets none: the organization then starts without a plan.
//
// The last day has the same number as today, or is the last day of a shorter month.
func (*Rules) StartTrial(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO subscription.periods (organization_id, plan_id, kind, trial_user_id, starts_at, ends_at)
		SELECT $1, id, 'TRIAL', $2, now(),
			((now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date + interval '3 months' + interval '1 day') AT TIME ZONE 'Asia/Ho_Chi_Minh'
		FROM subscription.plans WHERE code = 'TRIAL' AND retired_at IS NULL
		ON CONFLICT (trial_user_id) WHERE kind = 'TRIAL' DO NOTHING`, orgID, userID); err != nil {
		return fmt.Errorf("start trial: %w", err)
	}

	return nil
}

// period is a plan that an organization has for some time.
type period struct {
	planID uuid.UUID
	kind   string
	starts time.Time
	ends   time.Time // when it ends or was stopped
	// stopped periods are followed by another plan at once, or were a mistake.
	stopped bool
}

// status returns what the latest period allows at a time after its start.
func (p *period) status(at time.Time) Status {
	switch {
	case p == nil:
		return Expired
	case at.Before(p.ends):
		return Active
	case !p.stopped && at.Before(p.graceEnds()):
		return Grace
	default:
		return Expired
	}
}

// graceEnds is midnight in Vietnam, as ends is: there is no daylight saving time.
func (p *period) graceEnds() time.Time { return p.ends.Add(graceDays * 24 * time.Hour) }

const periodColumns = `SELECT plan_id, kind, starts_at, coalesce(stopped_at, ends_at), stopped_at IS NOT NULL
	FROM subscription.periods WHERE organization_id = $1 AND stopped_at IS DISTINCT FROM starts_at`

// latest returns the last period that started, or nil.
func latest(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, at time.Time) (*period, error) {
	return readPeriod(ctx, tx, periodColumns+` AND starts_at <= $2 ORDER BY starts_at DESC LIMIT 1`, orgID, at)
}

// next returns the first period that has yet to start, or nil.
func next(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, at time.Time) (*period, error) {
	return readPeriod(ctx, tx, periodColumns+` AND starts_at > $2 ORDER BY starts_at LIMIT 1`, orgID, at)
}

func readPeriod(ctx context.Context, tx pgx.Tx, sql string, orgID uuid.UUID, at time.Time) (*period, error) {
	var found period

	err := tx.QueryRow(ctx, sql, orgID, at).Scan(&found.planID, &found.kind, &found.starts, &found.ends, &found.stopped)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // Not having one is no error.
	}

	if err != nil {
		return nil, fmt.Errorf("read plan period: %w", err)
	}

	return &found, nil
}
