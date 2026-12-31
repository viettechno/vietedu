package identity

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// Permission is one thing a member may do. Code checks permissions, never role
// names; which role has which is data (identity.role_permissions).
type Permission string

// Permissions. Those ending in "_own" cover only the classes the member teaches.
const (
	OrganizationManage Permission = "organization.manage"
	StaffManage        Permission = "staff.manage"
	SubscriptionView   Permission = "subscription.view"
	StudentViewOwn     Permission = "student.view_own"
	StudentView        Permission = "student.view"
	StudentManage      Permission = "student.manage"
	ClassViewOwn       Permission = "class.view_own"
	ClassView          Permission = "class.view"
	ClassManage        Permission = "class.manage"
	AttendanceMarkOwn  Permission = "attendance.mark_own"
	AttendanceView     Permission = "attendance.view"
	AttendanceMark     Permission = "attendance.mark"
	TuitionManage      Permission = "tuition.manage"
	PaymentRecord      Permission = "payment.record"
	PaymentConfirm     Permission = "payment.confirm"
	PaymentRefund      Permission = "payment.refund"
	ExpenseManage      Permission = "expense.manage"
	FinanceReport      Permission = "finance.report"
)

// Role is a preset role of an organization.
type Role string

// Roles. Academic exists in the database but is not offered in the trial.
const (
	Owner        Role = "OWNER"
	Admin        Role = "ADMIN"
	Academic     Role = "ACADEMIC"
	Accountant   Role = "ACCOUNTANT"
	Receptionist Role = "RECEPTIONIST"
	Teacher      Role = "TEACHER"
)

// staffRoles are the roles that can be given to someone, in display order.
var staffRoles = []Role{Admin, Accountant, Receptionist, Teacher}

// ErrSuspended refuses every request about an organization VietClass has suspended.
var ErrSuspended = &httpapi.Error{Status: 403, Code: "organization_suspended"}

// Member is an active member of an organization, with their effective permissions.
type Member struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	Role           Role
	Permissions    []Permission
}

// Can reports whether the member has permission.
func (m Member) Can(permission Permission) bool { return slices.Contains(m.Permissions, permission) }

// covers reports whether the member has every one of permissions. Nobody may
// give, change or take away more than they have themselves.
func (m Member) covers(permissions []Permission) bool {
	return !slices.ContainsFunc(permissions, func(p Permission) bool { return !m.Can(p) })
}

// permissionsOf lists the effective permissions of membership m.
const permissionsOf = `ARRAY(
	SELECT permission FROM identity.role_permissions WHERE role = m.role
	UNION SELECT unnest(m.extra_permissions) ORDER BY 1)`

// Authorize returns who userID is in organization orgID if they have
// permission. Call it first in every db.InOrg transaction: it reads the
// membership anew, so revoking someone takes effect at their next request.
// A stranger gets ErrNotFound, which does not tell whether the organization exists.
func Authorize(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID, permission Permission) (Member, error) {
	member := Member{OrganizationID: orgID, UserID: userID}

	var suspended bool

	err := tx.QueryRow(ctx, `
		SELECT m.id, m.role, `+permissionsOf+`, o.suspended_at IS NOT NULL
		FROM identity.memberships m JOIN identity.organizations o ON o.id = m.organization_id
		WHERE m.organization_id = $1 AND m.user_id = $2 AND m.status = 'ACTIVE'`, orgID, userID).
		Scan(&member.ID, &member.Role, &member.Permissions, &suspended)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Member{}, httpapi.ErrNotFound
	case err != nil:
		return Member{}, fmt.Errorf("read membership: %w", err)
	case suspended:
		return Member{}, ErrSuspended
	case !member.Can(permission):
		return Member{}, httpapi.ErrForbidden
	default:
		return member, nil
	}
}

// lockOrganization makes changes to an organization's members and invitations
// wait for each other, so that Authorize and what follows it see one state.
func lockOrganization(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	if _, err := tx.Exec(ctx,
		`SELECT FROM identity.organizations WHERE id = $1 FOR NO KEY UPDATE`, orgID); err != nil {
		return fmt.Errorf("lock organization: %w", err)
	}

	return nil
}

func rolePermissions(ctx context.Context, tx pgx.Tx) (map[Role][]Permission, error) {
	rows, err := tx.Query(ctx, `SELECT role, permission FROM identity.role_permissions`)
	if err != nil {
		return nil, fmt.Errorf("read role permissions: %w", err)
	}

	byRole := map[Role][]Permission{}

	var (
		role       Role
		permission Permission
	)

	if _, err := pgx.ForEachRow(rows, []any{&role, &permission}, func() error {
		byRole[role] = append(byRole[role], permission)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read role permissions: %w", err)
	}

	return byRole, nil
}

// assignableRoles lists the roles member may give to someone else.
func assignableRoles(ctx context.Context, tx pgx.Tx, member Member) ([]Role, error) {
	byRole, err := rolePermissions(ctx, tx)
	if err != nil {
		return nil, err
	}

	maps.DeleteFunc(byRole, func(_ Role, permissions []Permission) bool { return !member.covers(permissions) })

	roles := []Role{}

	for _, role := range staffRoles {
		if _, ok := byRole[role]; ok {
			roles = append(roles, role)
		}
	}

	return roles, nil
}
