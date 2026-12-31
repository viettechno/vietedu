package identity

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	statusActive  = "ACTIVE"
	statusRevoked = "REVOKED"

	entityMembership = "membership"
)

type staffMember struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Role        Role      `json:"role"`
	Status      string    `json:"status"`
	IsSelf      bool      `json:"is_self"`
	Editable    bool      `json:"editable"`

	userID      uuid.UUID
	permissions []Permission
}

type staffList struct {
	Members         []staffMember `json:"members"`
	Invitations     []invitation  `json:"invitations"`
	AssignableRoles []Role        `json:"assignable_roles"`
}

// readStaff lists the organization's members, or only member id if it is set.
func readStaff(ctx context.Context, tx pgx.Tx, actor Member, id uuid.UUID) ([]staffMember, error) {
	rows, err := tx.Query(ctx, `
		SELECT m.id, u.display_name, coalesce(u.email, ''), m.role, m.status, m.user_id, `+permissionsOf+`
		FROM identity.memberships m JOIN identity.users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND ($2 = '00000000-0000-0000-0000-000000000000'::uuid OR m.id = $2)
		ORDER BY m.status, m.role = 'OWNER' DESC, u.display_name, m.id`, actor.OrganizationID, id)
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}

	members, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (staffMember, error) {
		var m staffMember

		err := row.Scan(&m.ID, &m.DisplayName, &m.Email, &m.Role, &m.Status, &m.userID, &m.permissions)
		m.IsSelf = m.userID == actor.UserID
		m.Editable = !m.IsSelf && m.Role != Owner && actor.covers(m.permissions)

		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}

	return members, nil
}

func (s *Service) listStaff(ctx context.Context, user User, orgID uuid.UUID) (staffList, error) {
	var list staffList

	err := s.DB.InOrg(ctx, orgID, user.ID, func(tx pgx.Tx) error {
		actor, err := Authorize(ctx, tx, orgID, user.ID, StaffManage)
		if err != nil {
			return err
		}

		if list.Members, err = readStaff(ctx, tx, actor, uuid.Nil); err != nil {
			return err
		}

		if list.AssignableRoles, err = assignableRoles(ctx, tx, actor); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT id, email, role, expires_at, expires_at <= $2 FROM identity.invitations
			WHERE organization_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL ORDER BY created_at DESC, id`,
			orgID, s.Now())
		if err != nil {
			return fmt.Errorf("list invitations: %w", err)
		}

		if list.Invitations, err = pgx.CollectRows(rows, pgx.RowToStructByPos[invitation]); err != nil {
			return fmt.Errorf("list invitations: %w", err)
		}

		return nil
	})

	return list, err
}

type staffChange struct {
	Role   *Role   `json:"role"`
	Status *string `json:"status"`
}

// staffState is what the audit log keeps about a member.
type staffState struct {
	Role   Role   `json:"role"`
	Status string `json:"status"`
}

func (c staffChange) check() error {
	if c.Role != nil && !slices.Contains(staffRoles, *c.Role) {
		return httpapi.ErrInvalidRequest.On(fieldRole)
	}

	if c.Status != nil && *c.Status != statusActive && *c.Status != statusRevoked {
		return httpapi.ErrInvalidRequest.On(fieldStatus)
	}

	return nil
}

func (c staffChange) apply(state staffState) staffState {
	if c.Role != nil {
		state.Role = *c.Role
	}

	if c.Status != nil {
		state.Status = *c.Status
	}

	return state
}

func (s *Service) updateStaff(ctx context.Context, user User, orgID, id uuid.UUID, change staffChange) (staffMember, error) {
	if err := change.check(); err != nil {
		return staffMember{}, err
	}

	var updated staffMember

	err := s.DB.InOrg(ctx, orgID, user.ID, func(tx pgx.Tx) error {
		if err := lockOrganization(ctx, tx, orgID); err != nil {
			return err
		}

		actor, err := Authorize(ctx, tx, orgID, user.ID, StaffManage)
		if err != nil {
			return err
		}

		target, err := findStaff(ctx, tx, actor, id)
		if err != nil {
			return err
		}

		if !target.Editable {
			return httpapi.ErrForbidden
		}

		if err := changeStaff(ctx, tx, actor, target, change); err != nil {
			return err
		}

		updated, err = findStaff(ctx, tx, actor, id)

		return err
	})

	return updated, err
}

func findStaff(ctx context.Context, tx pgx.Tx, actor Member, id uuid.UUID) (staffMember, error) {
	found, err := readStaff(ctx, tx, actor, id)
	if err != nil {
		return staffMember{}, err
	}

	if id == uuid.Nil || len(found) != 1 {
		return staffMember{}, httpapi.ErrNotFound
	}

	return found[0], nil
}

func checkAssignable(ctx context.Context, tx pgx.Tx, actor Member, role Role) error {
	roles, err := assignableRoles(ctx, tx, actor)
	if err != nil {
		return err
	}

	if !slices.Contains(roles, role) {
		return httpapi.ErrForbidden.On(fieldRole)
	}

	return nil
}

func changeStaff(ctx context.Context, tx pgx.Tx, actor Member, target staffMember, change staffChange) error {
	before := staffState{Role: target.Role, Status: target.Status}

	after := change.apply(before)
	if after == before {
		return nil
	}

	if after.Role != before.Role {
		if err := checkAssignable(ctx, tx, actor, after.Role); err != nil {
			return err
		}
	}

	// What the owner delegated was meant for the old role.
	if _, err := tx.Exec(ctx, `
		UPDATE identity.memberships SET role = $3, status = $4, extra_permissions = '{}'
		WHERE organization_id = $1 AND id = $2`, actor.OrganizationID, target.ID, after.Role, after.Status); err != nil {
		return fmt.Errorf("update membership: %w", err)
	}

	// They could return through a link they made and so have seen, or through one
	// sent to them before this change.
	if _, err := tx.Exec(ctx, `
		UPDATE identity.invitations SET revoked_at = now()
		WHERE organization_id = $1 AND (invited_by = $2 OR email = lower($3))
		  AND accepted_at IS NULL AND revoked_at IS NULL`,
		actor.OrganizationID, target.userID, target.Email); err != nil {
		return fmt.Errorf("revoke invitations: %w", err)
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "membership.update", EntityType: entityMembership, EntityID: target.ID, Before: before, After: after,
	})
}

const (
	invitationLife   = 7 * 24 * time.Hour
	entityInvitation = "invitation"
)

type invitation struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Role      Role      `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
	Expired   bool      `json:"expired"`
}

type newInvitation struct {
	Email string `json:"email"`
	Role  Role   `json:"role"`
}

type createdInvitation struct {
	Invitation  invitation `json:"invitation"`
	Link        string     `json:"link"`
	EmailQueued bool       `json:"email_queued"`
}

func (s *Service) invite(ctx context.Context, user User, orgID uuid.UUID, request newInvitation) (createdInvitation, error) {
	email, err := textinput.Email(fieldEmail, request.Email)
	if err != nil {
		return createdInvitation{}, err
	}

	if !slices.Contains(staffRoles, request.Role) {
		return createdInvitation{}, httpapi.ErrInvalidRequest.On(fieldRole)
	}

	if !s.limits.invitations.Allow(user.ID.String()) {
		return createdInvitation{}, httpapi.ErrTooManyAttempts
	}

	token, hash := NewToken()
	created := invitation{ID: uuid.New(), Email: email, Role: request.Role, ExpiresAt: s.Now().Add(invitationLife).UTC()}

	var organization string

	err = s.DB.InOrg(ctx, orgID, user.ID, func(tx pgx.Tx) error {
		if err := s.storeInvitation(ctx, tx, orgID, user.ID, created, hash); err != nil {
			return err
		}

		return tx.QueryRow(ctx, `SELECT name FROM identity.organizations WHERE id = $1`, orgID).Scan(&organization)
	})
	if err != nil {
		return createdInvitation{}, err
	}

	link := s.link("/loi-moi", token)

	// The email carries a name its sender chose. Only someone who proved their own
	// address may have it sent to others; the link works either way.
	queued := s.Mailer != nil && user.EmailVerified && s.limits.email.Allow("invite "+email)
	if queued {
		s.background(ctx, "invitation email", func(ctx context.Context) error {
			return s.send(ctx, invitationEmail(email, organization, created.Role, link))
		})
	}

	return createdInvitation{Invitation: created, Link: link, EmailQueued: queued}, nil
}

func (s *Service) storeInvitation(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID, created invitation, hash []byte) error {
	if err := lockOrganization(ctx, tx, orgID); err != nil {
		return err
	}

	actor, err := Authorize(ctx, tx, orgID, userID, StaffManage)
	if err != nil {
		return err
	}

	// A teacher working alone has no staff screen, so nobody could be managed there.
	var kind string
	if err := tx.QueryRow(ctx, `SELECT kind FROM identity.organizations WHERE id = $1`, orgID).Scan(&kind); err != nil {
		return fmt.Errorf("read organization: %w", err)
	}

	if kind != kindCenter {
		return httpapi.ErrConflict
	}

	if s.Plans != nil {
		if err := s.Plans.CheckStaffAccounts(ctx, tx, orgID); err != nil {
			return err
		}
	}

	if err := checkAssignable(ctx, tx, actor, created.Role); err != nil {
		return err
	}

	if err := s.checkInvitee(ctx, tx, actor, created.Email); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO identity.invitations (organization_id, id, email, role, token_hash, invited_by, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		orgID, created.ID, created.Email, created.Role, hash, userID, s.Now(), created.ExpiresAt); err != nil {
		return fmt.Errorf("insert invitation: %w", err)
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "invitation.create", EntityType: entityInvitation, EntityID: created.ID,
		After: map[string]Role{fieldRole: created.Role},
	})
}

// checkInvitee refuses someone who already works here, and makes room for a new
// invitation by revoking the open one.
func (s *Service) checkInvitee(ctx context.Context, tx pgx.Tx, actor Member, email string) error {
	if err := checkReturning(ctx, tx, actor, email); err != nil {
		return err
	}

	var open uuid.UUID

	err := tx.QueryRow(ctx, `
		SELECT id FROM identity.invitations
		WHERE organization_id = $1 AND email = $2 AND accepted_at IS NULL AND revoked_at IS NULL`,
		actor.OrganizationID, email).Scan(&open)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("look for an open invitation: %w", err)
	}

	return s.withdraw(ctx, tx, actor, open)
}

// checkReturning refuses a current member, and a former one whom the actor could
// not bring back from the staff list either.
func checkReturning(ctx context.Context, tx pgx.Tx, actor Member, email string) error {
	var id uuid.UUID

	err := tx.QueryRow(ctx, `
		SELECT m.id FROM identity.memberships m JOIN identity.users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND lower(u.email) = $2`, actor.OrganizationID, email).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("look for the member: %w", err)
	}

	member, err := findStaff(ctx, tx, actor, id)

	switch {
	case err != nil:
		return err
	case member.Status == statusActive:
		return errAlreadyMember
	case !member.Editable:
		return httpapi.ErrForbidden
	default:
		return nil
	}
}

func (s *Service) revokeInvitation(ctx context.Context, user User, orgID, id uuid.UUID) error {
	return s.DB.InOrg(ctx, orgID, user.ID, func(tx pgx.Tx) error {
		if err := lockOrganization(ctx, tx, orgID); err != nil {
			return err
		}

		actor, err := Authorize(ctx, tx, orgID, user.ID, StaffManage)
		if err != nil {
			return err
		}

		return s.withdraw(ctx, tx, actor, id)
	})
}

// withdraw revokes an open invitation, if its role is one the actor could give.
// An expired one gives nothing any more, so anyone who manages staff may clear it.
func (s *Service) withdraw(ctx context.Context, tx pgx.Tx, actor Member, id uuid.UUID) error {
	var (
		role    Role
		expired bool
	)

	err := tx.QueryRow(ctx, `
		UPDATE identity.invitations SET revoked_at = now()
		WHERE organization_id = $1 AND id = $2 AND accepted_at IS NULL AND revoked_at IS NULL 
		RETURNING role, expires_at <= $3`, actor.OrganizationID, id, s.Now()).Scan(&role, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.ErrNotFound
	}

	if err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}

	if !expired {
		if err := checkAssignable(ctx, tx, actor, role); err != nil {
			return err // Rolls the update back.
		}
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "invitation.revoke", EntityType: entityInvitation, EntityID: id,
	})
}
