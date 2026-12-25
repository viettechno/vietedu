package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

var (
	errAlreadyMember = &httpapi.Error{Status: http.StatusConflict, Code: "already_member", Field: fieldEmail}
	errLoginRequired = &httpapi.Error{Status: http.StatusConflict, Code: "login_required"}
	errWrongAccount  = &httpapi.Error{Status: http.StatusConflict, Code: "wrong_account"}
)

type invitationPreview struct {
	OrganizationName string `json:"organization_name"`
	Email            string `json:"email"`
	Role             Role   `json:"role"`
	HasAccount       bool   `json:"has_account"`

	id, organizationID uuid.UUID
}

func (s *Service) lookupInvitation(ctx context.Context, token string) (invitationPreview, error) {
	var found invitationPreview

	err := s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT i.organization_id, i.id, i.organization_name, i.email, i.role,
				EXISTS (SELECT FROM identity.users u WHERE lower(u.email) = i.email)
			FROM identity.find_invitation($1) i`, HashToken(token)).
			Scan(&found.organizationID, &found.id, &found.OrganizationName, &found.Email, &found.Role, &found.HasAccount)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return invitationPreview{}, errLinkInvalid
	}

	if err != nil {
		return invitationPreview{}, fmt.Errorf("find invitation: %w", err)
	}

	return found, nil
}

type acceptance struct {
	Token       string `json:"token"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

// accept makes the invited person a member. current is who is signed in, if
// anyone. A new account gets a session, returned as its token.
func (s *Service) accept(ctx context.Context, current *User, request acceptance) (User, string, error) {
	invited, err := s.lookupInvitation(ctx, request.Token)
	if err != nil {
		return User{}, "", err
	}

	user, passwordHash, err := s.invitee(ctx, current, invited, request)
	if err != nil {
		return User{}, "", err
	}

	var session string

	err = s.DB.InOrg(ctx, invited.organizationID, user.ID, func(tx pgx.Tx) error {
		if err := lockOrganization(ctx, tx, invited.organizationID); err != nil {
			return err
		}

		if passwordHash != "" {
			if err := insertUser(ctx, tx, user, passwordHash); err != nil {
				return err
			}

			if session, err = s.startSession(ctx, tx, user.ID); err != nil {
				return err
			}
		}

		return s.join(ctx, tx, invited, user)
	})
	if errors.Is(err, errEmailTaken) {
		return User{}, "", errLoginRequired // Registered since the lookup.
	}

	if err != nil {
		return User{}, "", err
	}

	// The link may have come from the inviter by Zalo, so it does not prove that
	// the mailbox is theirs.
	if passwordHash != "" && s.Mailer != nil && s.limits.email.Allow("verify "+user.Email) {
		s.background(ctx, "verification email", func(ctx context.Context) error { return s.sendVerification(ctx, user) })
	}

	return user, session, nil
}

// invitee decides who accepts: the signed-in user, or a new account, which comes
// with its password hash.
func (s *Service) invitee(ctx context.Context, current *User, invited invitationPreview, request acceptance) (User, string, error) {
	if current != nil && current.Email == invited.Email {
		return *current, "", nil
	}

	if current != nil {
		return User{}, "", errWrongAccount
	}

	if invited.HasAccount {
		return User{}, "", errLoginRequired
	}

	account := registration{Email: invited.Email, Password: request.Password, DisplayName: request.DisplayName}
	if err := account.clean(); err != nil {
		return User{}, "", err
	}

	passwordHash, err := s.hasher.Hash(ctx, account.Password)
	if err != nil {
		return User{}, "", err
	}

	return User{ID: uuid.New(), Email: account.Email, DisplayName: account.DisplayName}, passwordHash, nil
}

// join spends the invitation. The organization is locked, and the invitation is
// checked again because it was found before the lock.
func (s *Service) join(ctx context.Context, tx pgx.Tx, invited invitationPreview, user User) error {
	var role Role

	err := tx.QueryRow(ctx, `
		UPDATE identity.invitations i SET accepted_at = $3, accepted_by = $4
		FROM identity.organizations o
		WHERE i.organization_id = $1 AND i.id = $2 AND i.accepted_at IS NULL AND i.revoked_at IS NULL
		  AND i.expires_at > $3 AND o.id = i.organization_id AND o.suspended_at IS NULL
		RETURNING i.role`, invited.organizationID, invited.id, s.Now(), user.ID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return errLinkInvalid
	}

	if err != nil {
		return fmt.Errorf("spend invitation: %w", err)
	}

	var membershipID uuid.UUID

	// A former member returns with the new role; a current one keeps theirs.
	err = tx.QueryRow(ctx, `
		INSERT INTO identity.memberships AS m (organization_id, user_id, role) VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, user_id) DO UPDATE
			SET role = excluded.role, status = 'ACTIVE', extra_permissions = '{}' WHERE m.status = 'REVOKED'
		RETURNING id`, invited.organizationID, user.ID, role).Scan(&membershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errAlreadyMember
	}

	if err != nil {
		return fmt.Errorf("insert membership: %w", err)
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "invitation.accept", EntityType: entityMembership, EntityID: membershipID,
		After: staffState{Role: role, Status: statusActive},
	})
}
