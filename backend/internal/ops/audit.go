package ops

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const auditPage = 50

// entry is one line of the staff's audit log. Details must not hold names or
// contacts of anyone at a center: the log is never deleted.
type entry struct {
	action       string
	organization *uuid.UUID
	access       *uuid.UUID
	entityType   string
	entity       *uuid.UUID
	details      map[string]any
}

// record writes e in tx as the staff of the transaction, so that what they did
// and its log succeed or fail together.
func record(ctx context.Context, tx pgx.Tx, e entry) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO ops.audit_logs (staff_id, organization_id, support_access_id, action, entity_type, entity_id, details, request_id)
		VALUES (ops.current_staff(), $1, $2, $3, nullif($4, ''), $5, $6, nullif($7, ''))`,
		e.organization, e.access, e.action, e.entityType, e.entity, e.details, httpapi.RequestID(ctx)); err != nil {
		return fmt.Errorf("record staff audit log: %w", err)
	}

	return nil
}

type auditLine struct {
	ID               uuid.UUID  `json:"id"`
	At               time.Time  `json:"at"`
	StaffName        string     `json:"staff_name"`
	Action           string     `json:"action"`
	OrganizationID   *uuid.UUID `json:"organization_id"`
	OrganizationName string     `json:"organization_name"`
	SubjectName      string     `json:"subject_name"`
	// ObjectName is who or which role was put into the group or taken out.
	ObjectName string         `json:"object_name"`
	Details    map[string]any `json:"details"`
}

type auditList struct {
	Entries []auditLine `json:"entries"`
	// Next is the before of the next page, or "" on the last one.
	Next string `json:"next"`
}

func (s *Service) handleListAudit(w http.ResponseWriter, r *http.Request) error {
	var before, organization *uuid.UUID

	for name, into := range map[string]**uuid.UUID{"before": &before, "organization_id": &organization} {
		if value := r.URL.Query().Get(name); value != "" {
			id, err := uuid.Parse(value)
			if err != nil {
				return httpapi.ErrInvalidRequest.On(name)
			}

			*into = &id
		}
	}

	return answer(s, w, r, http.StatusOK, []Permission{AuditView}, func(ctx context.Context, tx pgx.Tx) (auditList, error) {
		return listAudit(ctx, tx, before, organization)
	})
}

func listAudit(ctx context.Context, tx pgx.Tx, before, organization *uuid.UUID) (auditList, error) {
	list := auditList{Entries: []auditLine{}}

	// IDs are UUIDv7, so they sort by time.
	rows, err := tx.Query(ctx, `
		SELECT l.id, l.created_at, coalesce(u.display_name, ''), l.action, l.organization_id, '',
			coalesce(CASE l.entity_type WHEN 'staff' THEN (SELECT display_name FROM ops.staff_users WHERE id = l.entity_id)
				WHEN 'group' THEN (SELECT name FROM ops.groups WHERE id = l.entity_id) END, ''),
			coalesce((SELECT display_name FROM ops.staff_users WHERE id = (l.details->>'staff_id')::uuid),
				(SELECT name FROM ops.roles WHERE id = (l.details->>'role_id')::uuid), ''),
			coalesce(l.details, '{}')
		FROM ops.audit_logs l LEFT JOIN ops.staff_users u ON u.id = l.staff_id
		WHERE ($1::uuid IS NULL OR l.id < $1) AND ($2::uuid IS NULL OR l.organization_id = $2)
		ORDER BY l.id DESC LIMIT $3`, before, organization, auditPage+1)
	if err != nil {
		return list, fmt.Errorf("list staff audit log: %w", err)
	}

	if list.Entries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[auditLine]); err != nil {
		return list, fmt.Errorf("list staff audit log: %w", err)
	}

	if len(list.Entries) > auditPage {
		list.Entries = list.Entries[:auditPage]
		list.Next = list.Entries[auditPage-1].ID.String()
	}

	organizations, err := identity.Organizations(ctx, tx)
	if err != nil {
		return list, err
	}

	names := map[uuid.UUID]string{}
	for _, one := range organizations {
		names[one.ID] = one.Name
	}

	for i, line := range list.Entries {
		if line.OrganizationID != nil {
			list.Entries[i].OrganizationName = names[*line.OrganizationID]
		}
	}

	return list, nil
}
