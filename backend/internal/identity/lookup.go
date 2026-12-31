package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DefaultBranch returns the branch that new records of an organization belong
// to until branches have their own screens.
func DefaultBranch(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	if err := tx.QueryRow(ctx,
		`SELECT id FROM identity.branches WHERE organization_id = $1 AND is_default`, orgID).Scan(&id); err != nil {
		return uuid.Nil, fmt.Errorf("find default branch: %w", err)
	}

	return id, nil
}

// OrganizationName returns how an organization calls itself.
func OrganizationName(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (string, error) {
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM identity.organizations WHERE id = $1`, orgID).Scan(&name); err != nil {
		return "", fmt.Errorf("read organization name: %w", err)
	}

	return name, nil
}

// CheckOpen refuses with ErrSuspended if VietClass has suspended the
// organization. Authorize does so for members; this is for everyone else.
func CheckOpen(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	var suspended bool
	if err := tx.QueryRow(ctx,
		`SELECT suspended_at IS NOT NULL FROM identity.organizations WHERE id = $1`, orgID).Scan(&suspended); err != nil {
		return fmt.Errorf("read organization: %w", err)
	}

	if suspended {
		return ErrSuspended
	}

	return nil
}

// DisplayNames returns the names of users, for showing who did something. Pass
// only IDs that the organization's own records hold.
func DisplayNames(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := tx.Query(ctx, `SELECT id, display_name FROM identity.users WHERE id = ANY ($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("read names: %w", err)
	}

	names := map[uuid.UUID]string{}

	var (
		id   uuid.UUID
		name string
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		names[id] = name

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read names: %w", err)
	}

	return names, nil
}

// Colleague is someone who works, or worked, in an organization.
type Colleague struct {
	MembershipID uuid.UUID
	UserID       uuid.UUID
	DisplayName  string
	Role         Role
	Active       bool
}

// Colleagues lists the members of an organization by name, for showing who
// teaches and choosing who will. It includes those whose access was revoked.
func Colleagues(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) ([]Colleague, error) {
	rows, err := tx.Query(ctx, `
		SELECT m.id, m.user_id, u.display_name, m.role, m.status = 'ACTIVE'
		FROM identity.memberships m JOIN identity.users u ON u.id = m.user_id
		WHERE m.organization_id = $1 ORDER BY u.display_name, m.id`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list colleagues: %w", err)
	}

	colleagues, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Colleague])
	if err != nil {
		return nil, fmt.Errorf("list colleagues: %w", err)
	}

	return colleagues, nil
}

// WorksAlone reports whether an organization is a teacher of their own, not a
// center.
func WorksAlone(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (bool, error) {
	var alone bool
	if err := tx.QueryRow(ctx, `SELECT kind = $2 FROM identity.organizations WHERE id = $1`, orgID, kindIndividual).Scan(&alone); err != nil {
		return false, fmt.Errorf("read organization kind: %w", err)
	}

	return alone, nil
}

// EnrollmentNeedsApproval reports whether new enrollments of an organization
// wait for approval, unless their class says otherwise.
func EnrollmentNeedsApproval(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (bool, error) {
	var needed bool
	if err := tx.QueryRow(ctx,
		`SELECT enrollment_needs_approval FROM identity.organizations WHERE id = $1`, orgID).Scan(&needed); err != nil {
		return false, fmt.Errorf("read enrollment setting: %w", err)
	}

	return needed, nil
}

// PackageLowThreshold returns how many sessions a prepaid package has left when
// it is time to renew it.
func PackageLowThreshold(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (int64, error) {
	var threshold int64
	if err := tx.QueryRow(ctx,
		`SELECT package_low_threshold FROM identity.organizations WHERE id = $1`, orgID).Scan(&threshold); err != nil {
		return 0, fmt.Errorf("read package setting: %w", err)
	}

	return threshold, nil
}
