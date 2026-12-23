// Package audit appends to an organization's audit log.
package audit

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// Entry is one change. Before and After are stored as JSON; leave out personal
// data that the entity itself already holds.
type Entry struct {
	Action     string
	EntityType string
	EntityID   uuid.UUID
	Before     any
	After      any
}

// Record writes entry in tx, so that the change and its log succeed or fail
// together. The organization and the actor are those of the transaction.
func Record(ctx context.Context, tx pgx.Tx, entry Entry) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO platform.audit_logs
			(organization_id, actor_user_id, action, entity_type, entity_id, before, after, request_id)
		VALUES (platform.current_org(), platform.current_user_id(), $1, $2, $3, $4, $5, nullif($6, ''))`,
		entry.Action, entry.EntityType, entry.EntityID, entry.Before, entry.After, httpapi.RequestID(ctx))
	if err != nil {
		return fmt.Errorf("record audit log: %w", err)
	}

	return nil
}
