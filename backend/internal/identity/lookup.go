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
