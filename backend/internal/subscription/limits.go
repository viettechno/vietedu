package subscription

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// Feature is something that only some plans include (subscription.features).
type Feature string

// Features.
const (
	StaffAccounts      Feature = "staff_accounts"
	SubstituteTeachers Feature = "substitute_teachers"
	ParentAccounts     Feature = "parent_accounts"
	OwedMakeups        Feature = "owed_makeups"
	BulkCancellation   Feature = "bulk_cancellation"
)

var (
	errExpired     = &httpapi.Error{Status: http.StatusConflict, Code: "subscription_expired"}
	errNotIncluded = &httpapi.Error{Status: http.StatusConflict, Code: "feature_not_included"}
)

// The checks below allow everything if the rules are nil, for tests without plans.

// CheckGrowth refuses if the organization's plan ended too long ago to open
// classes and enroll students.
func (r *Rules) CheckGrowth(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	if r == nil {
		return nil
	}

	_, err := r.usable(ctx, tx, orgID)

	return err
}

// CheckFeature refuses if the organization's plan ended or does not include
// feature. Check before adding to what it has: that itself stays.
func (r *Rules) CheckFeature(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, wanted Feature) error {
	if r == nil {
		return nil
	}

	current, err := r.usable(ctx, tx, orgID)
	if err != nil {
		return err
	}

	var included bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM subscription.plan_features WHERE plan_id = $1 AND feature = $2)`,
		current.planID, wanted).Scan(&included); err != nil {
		return fmt.Errorf("read plan features: %w", err)
	}

	if !included {
		return errNotIncluded
	}

	return nil
}

// CheckStaffAccounts is CheckFeature for the identity module, which this one imports.
func (r *Rules) CheckStaffAccounts(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	return r.CheckFeature(ctx, tx, orgID, StaffAccounts)
}

// StudentsChange records how many active students the organization is about to
// have, and refuses to go over the plan's limit. Going down is always allowed.
//
// The caller holds a lock from counting now until its transaction ends, so that
// two people cannot both take the last place.
func (r *Rules) StudentsChange(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, now, then int) error {
	if r == nil {
		return nil
	}

	if then > now {
		current, err := r.usable(ctx, tx, orgID)
		if err != nil {
			return err
		}

		var limit *int
		if err := tx.QueryRow(ctx,
			`SELECT student_limit FROM subscription.plans WHERE id = $1`, current.planID).Scan(&limit); err != nil {
			return fmt.Errorf("read student limit: %w", err)
		}

		if limit != nil && then > *limit {
			return &httpapi.Error{Status: http.StatusConflict, Code: "student_limit_reached", Limit: *limit, Used: now}
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO subscription.usage (organization_id, active_students, counted_at) VALUES ($1, $2, now())
		ON CONFLICT (organization_id) DO UPDATE SET active_students = excluded.active_students, counted_at = excluded.counted_at`,
		orgID, then); err != nil {
		return fmt.Errorf("record active students: %w", err)
	}

	return nil
}

// usable returns the plan in use, unless its days of grace are over too.
func (r *Rules) usable(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (*period, error) {
	now := r.now()

	current, err := latest(ctx, tx, orgID, now)
	if err != nil {
		return nil, err
	}

	if current.status(now) == Expired {
		return nil, errExpired
	}

	return current, nil
}

func activeStudents(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (int, error) {
	var count int

	err := tx.QueryRow(ctx, `SELECT active_students FROM subscription.usage WHERE organization_id = $1`, orgID).Scan(&count)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("read active students: %w", err)
	}

	return count, nil
}
