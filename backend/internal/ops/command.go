package ops

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

var errAdminDisabled = errors.New("this account is locked: another administrator has to unlock it, or choose another email")

// CreateAdmin makes email a system administrator and returns a link to set up
// their password and two-step codes. It is for whoever runs the server: the
// first administrator starts with it, and one who has lost their phone, with
// nobody left to help, comes back with it. ownerURL is the schema owner's
// connection, which the policies of the ops schema do not bind.
func CreateAdmin(ctx context.Context, ownerURL, site, email, displayName string) (string, error) {
	email, err := textinput.Email(fieldEmail, email)
	if err != nil {
		return "", fmt.Errorf("email: %w", err)
	}

	if displayName, err = textinput.Name(fieldDisplayName, displayName); err != nil {
		return "", fmt.Errorf("name: %w", err)
	}

	conn, err := pgx.Connect(ctx, ownerURL)
	if err != nil {
		return "", fmt.Errorf("connect as the schema owner: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	token, hash := identity.NewToken()

	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ops.staff_users (email, display_name) VALUES ($1, $2) ON CONFLICT (lower(email)) DO NOTHING`,
			email, displayName); err != nil {
			return err
		}

		var (
			staffID  uuid.UUID
			disabled bool
		)

		if err := tx.QueryRow(ctx, `SELECT id, disabled_at IS NOT NULL FROM ops.staff_users WHERE lower(email) = $1`, email).
			Scan(&staffID, &disabled); err != nil {
			return err
		}

		if disabled {
			return errAdminDisabled
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO ops.group_members (group_id, staff_id)
			SELECT g.group_id, $1 FROM ops.group_roles g JOIN ops.roles r ON r.id = g.role_id
			WHERE r.is_superuser ORDER BY g.granted_at, g.group_id LIMIT 1
			ON CONFLICT DO NOTHING`, staffID); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `UPDATE ops.staff_links SET ended_at = now() WHERE staff_id = $1 AND ended_at IS NULL`,
			staffID); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `INSERT INTO ops.staff_links (token_hash, staff_id, expires_at) VALUES ($1, $2, $3)`,
			hash, staffID, time.Now().Add(linkLife)); err != nil {
			return err
		}

		_, err := tx.Exec(ctx, `
			INSERT INTO ops.audit_logs (action, entity_type, entity_id) VALUES ('staff.create_admin', $2, $1)`, staffID, entityStaff)

		return err
	})
	if err != nil {
		return "", fmt.Errorf("create administrator: %w", err)
	}

	return setupURL(site, token), nil
}
