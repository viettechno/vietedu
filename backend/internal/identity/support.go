package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// Organization is an organization as VietClass's own staff see it in their
// list, without anything about its people.
type Organization struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	CreatedAt   time.Time  `json:"created_at"`
	SuspendedAt *time.Time `json:"suspended_at"`
}

const organizationColumns = `id, name, kind, created_at, suspended_at`

// Organizations lists every organization by name, in a transaction of
// db.InStaff. Row-level security leaves out all of them for staff who may not
// see the list.
func Organizations(ctx context.Context, tx pgx.Tx) ([]Organization, error) {
	rows, err := tx.Query(ctx, `SELECT `+organizationColumns+` FROM identity.organizations ORDER BY lower(name), id`)
	if err != nil {
		return nil, fmt.Errorf("list organizations: %w", err)
	}

	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Organization])
	if err != nil {
		return nil, fmt.Errorf("list organizations: %w", err)
	}

	return list, nil
}

// OrganizationByID returns one of Organizations.
func OrganizationByID(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Organization, error) {
	return oneOrganization(tx.Query(ctx, `SELECT `+organizationColumns+` FROM identity.organizations WHERE id = $1`, id))
}

// SetSuspended closes an organization to its staff and parents, or opens it
// again, in a transaction of db.InStaff. It takes effect at their next request:
// see Authorize and CheckOpen. It returns ErrConflict if that is how it was.
func SetSuspended(ctx context.Context, tx pgx.Tx, id uuid.UUID, suspended bool) (Organization, error) {
	changed, err := oneOrganization(tx.Query(ctx, `
		UPDATE identity.organizations SET suspended_at = CASE WHEN $2 THEN now() END
		WHERE id = $1 AND (suspended_at IS NOT NULL) <> $2 RETURNING `+organizationColumns, id, suspended))
	if !errors.Is(err, httpapi.ErrNotFound) {
		return changed, err
	}

	if _, err := OrganizationByID(ctx, tx, id); err != nil {
		return Organization{}, err
	}

	return Organization{}, httpapi.ErrConflict
}

func oneOrganization(rows pgx.Rows, err error) (Organization, error) {
	if err != nil {
		return Organization{}, fmt.Errorf("read organization: %w", err)
	}

	found, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Organization])
	if errors.Is(err, pgx.ErrNoRows) {
		return Organization{}, httpapi.ErrNotFound
	}

	if err != nil {
		return Organization{}, fmt.Errorf("read organization: %w", err)
	}

	return found, nil
}
