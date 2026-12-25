package ops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/finance"
	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const (
	scopeLearning = "LEARNING"
	scopeFinance  = "FINANCE"
)

// supportAccess lets one member of staff look at one part of an organization's
// data for an hour. Row-level security reads the same row, so nothing here can
// show more than it allows, nor for longer.
type supportAccess struct {
	ID               uuid.UUID `json:"id"`
	OrganizationID   uuid.UUID `json:"organization_id"`
	OrganizationName string    `json:"organization_name"`
	Scope            string    `json:"scope"`
	Reason           string    `json:"reason"`
	OpenedAt         time.Time `json:"opened_at"`
	ExpiresAt        time.Time `json:"expires_at"`
	SecondsLeft      int       `json:"seconds_left"`
}

// openAccesses lists the caller's own accesses that still work, those that end
// first at the top.
func openAccesses(ctx context.Context, tx pgx.Tx, organization *uuid.UUID) ([]supportAccess, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, organization_id, '', scope, reason, opened_at, expires_at,
		       extract(epoch FROM expires_at - clock_timestamp())::int
		FROM ops.support_access
		WHERE staff_id = ops.current_staff() AND closed_at IS NULL AND expires_at > clock_timestamp()
		  AND ($1::uuid IS NULL OR organization_id = $1) AND organization_id IN (SELECT ops.open_orgs(scope))
		ORDER BY expires_at, id`, organization)
	if err != nil {
		return nil, fmt.Errorf("list support accesses: %w", err)
	}

	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[supportAccess])
	if err != nil {
		return nil, fmt.Errorf("list support accesses: %w", err)
	}

	for i := range list {
		organization, err := identity.OrganizationByID(ctx, tx, list[i].OrganizationID)
		if err != nil && !errors.Is(err, httpapi.ErrNotFound) {
			return nil, err
		}

		list[i].OrganizationName = organization.Name
	}

	return list, nil
}

func (s *Service) handleOpenAccess(w http.ResponseWriter, r *http.Request) error {
	organization, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[struct {
		Scope  string `json:"scope"`
		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		return err
	}

	permission := SupportLearning

	switch request.Scope {
	case scopeLearning:
	case scopeFinance:
		permission = SupportFinance
	default:
		return errInvalidChoice.On(fieldScope)
	}

	reason, err := cleanReason(request.Reason)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusCreated, []Permission{permission}, func(ctx context.Context, tx pgx.Tx) (supportAccess, error) {
		found, err := identity.OrganizationByID(ctx, tx, organization)
		if err != nil {
			return supportAccess{}, err
		}

		// A second one for the same thing takes the place of the first. Otherwise
		// closing what the page shows would leave another one open.
		if err := closeAccesses(ctx, tx, organization, request.Scope); err != nil {
			return supportAccess{}, err
		}

		access := supportAccess{
			ID: uuid.New(), OrganizationID: organization, OrganizationName: found.Name, Scope: request.Scope, Reason: reason,
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO ops.support_access (id, staff_id, organization_id, scope, reason, expires_at)
			VALUES ($1, ops.current_staff(), $2, $3, $4, now() + interval '60 minutes')
			RETURNING opened_at, expires_at, extract(epoch FROM expires_at - clock_timestamp())::int`,
			access.ID, organization, request.Scope, reason).Scan(&access.OpenedAt, &access.ExpiresAt, &access.SecondsLeft); err != nil {
			return supportAccess{}, fmt.Errorf("open support access: %w", err)
		}

		return access, record(ctx, tx, entry{
			action: "support.open", organization: &organization, access: &access.ID,
			details: map[string]any{fieldScope: request.Scope, fieldReason: reason},
		})
	})
}

func closeAccesses(ctx context.Context, tx pgx.Tx, organization uuid.UUID, scope string) error {
	rows, err := tx.Query(ctx, `
		UPDATE ops.support_access SET closed_at = now()
		WHERE staff_id = ops.current_staff() AND organization_id = $1 AND scope = $2
		  AND closed_at IS NULL AND expires_at > clock_timestamp() RETURNING id`, organization, scope)
	if err != nil {
		return fmt.Errorf("close support access: %w", err)
	}

	closed, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("close support access: %w", err)
	}

	for _, id := range closed {
		if err := record(ctx, tx, entry{
			action: "support.close", organization: &organization, access: &id, details: map[string]any{fieldScope: scope},
		}); err != nil {
			return err
		}
	}

	return nil
}

// findAccess returns the caller's own access if it still works. Someone else's
// looks like one that was closed.
func findAccess(ctx context.Context, tx pgx.Tx, id uuid.UUID) (supportAccess, error) {
	list, err := openAccesses(ctx, tx, nil)
	if err != nil {
		return supportAccess{}, err
	}

	for _, one := range list {
		if one.ID == id {
			return one, nil
		}
	}

	return supportAccess{}, errAccessClosed
}

// supportPermissions are those that open an access. Which scope it has is
// checked when it is opened and by row-level security.
var supportPermissions = []Permission{SupportLearning, SupportFinance}

func (s *Service) handleGetAccess(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "accessId")
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, supportPermissions, func(ctx context.Context, tx pgx.Tx) (supportAccess, error) {
		return findAccess(ctx, tx, id)
	})
}

func (s *Service) handleCloseAccess(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "accessId")
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusNoContent, supportPermissions, func(ctx context.Context, tx pgx.Tx) (struct{}, error) {
		access, err := findAccess(ctx, tx, id)
		if errors.Is(err, errAccessClosed) {
			return struct{}{}, nil // It ended by itself, which is what they want.
		}

		if err != nil {
			return struct{}{}, err
		}

		return struct{}{}, closeAccesses(ctx, tx, access.OrganizationID, access.Scope)
	})
}

// look sends one screen of an organization's data. The screen is logged in the
// transaction that reads it, before anything is sent: no log, no data.
func look[T any](s *Service, w http.ResponseWriter, r *http.Request, scope, screen, of string,
	read func(ctx context.Context, tx pgx.Tx, organization, id uuid.UUID) (T, error),
) error {
	accessID, err := pathID(r, "accessId")
	if err != nil {
		return err
	}

	var id uuid.UUID
	if of != "" {
		if id, err = pathID(r, of); err != nil {
			return err
		}
	}

	return answer(s, w, r, http.StatusOK, supportPermissions, func(ctx context.Context, tx pgx.Tx) (T, error) {
		var none T

		access, err := findAccess(ctx, tx, accessID)
		if err != nil {
			return none, err
		}

		if access.Scope != scope {
			return none, errAccessClosed
		}

		found, err := read(ctx, tx, access.OrganizationID, id)
		if err != nil {
			return none, err
		}

		seen := entry{
			action: "support.view", organization: &access.OrganizationID, access: &access.ID, entityType: screen,
			details: map[string]any{"screen": screen},
		}
		if id != uuid.Nil {
			seen.entity = &id
		}

		return found, record(ctx, tx, seen)
	})
}

type supportClasses struct {
	Classes []learning.SupportClass `json:"classes"`
}

func (s *Service) handleSupportClasses(w http.ResponseWriter, r *http.Request) error {
	return look(s, w, r, scopeLearning, "classes", "",
		func(ctx context.Context, tx pgx.Tx, organization, _ uuid.UUID) (supportClasses, error) {
			classes, err := learning.SupportClasses(ctx, tx, organization)

			return supportClasses{classes}, err
		})
}

func (s *Service) handleSupportClass(w http.ResponseWriter, r *http.Request) error {
	return look(s, w, r, scopeLearning, "class", "classId",
		func(ctx context.Context, tx pgx.Tx, organization, id uuid.UUID) (learning.SupportClassDetail, error) {
			return learning.SupportClassByID(ctx, tx, organization, id, s.Now())
		})
}

func (s *Service) handleSupportSession(w http.ResponseWriter, r *http.Request) error {
	return look(s, w, r, scopeLearning, "session", "sessionId", learning.SupportSessionByID)
}

type supportStudents struct {
	Students []finance.SupportDebt `json:"students"`
}

func (s *Service) handleSupportStudents(w http.ResponseWriter, r *http.Request) error {
	return look(s, w, r, scopeFinance, "students", "",
		func(ctx context.Context, tx pgx.Tx, organization, _ uuid.UUID) (supportStudents, error) {
			students, err := s.Finance.SupportStudents(ctx, tx, organization)

			return supportStudents{students}, err
		})
}

func (s *Service) handleSupportStudent(w http.ResponseWriter, r *http.Request) error {
	return look(s, w, r, scopeFinance, "student", "studentId", s.Finance.SupportStudentByID)
}
