package ops

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	entityStaff = "staff"
	entityGroup = "group"
)

var errEmailTaken = &httpapi.Error{Status: http.StatusConflict, Code: "email_taken", Field: fieldEmail}

type staffMember struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	// Status is INVITED until they have set up their account, then ACTIVE, or DISABLED.
	Status string      `json:"status"`
	Groups []uuid.UUID `json:"group_ids"`
	// Editable: the caller may lock this account and make setup links for it.
	Editable bool `json:"editable"`
	IsSelf   bool `json:"is_self"`
}

type staffList struct {
	Staff []staffMember `json:"staff"`
}

type createdStaff struct {
	staffMember
	setupLink
}

func readStaff(ctx context.Context, tx pgx.Tx, id *uuid.UUID) ([]staffMember, error) {
	rows, err := tx.Query(ctx, `
		SELECT u.id, u.email, u.display_name,
			CASE WHEN u.disabled_at IS NOT NULL THEN 'DISABLED' WHEN u.totp_confirmed_at IS NULL THEN 'INVITED' ELSE 'ACTIVE' END,
			ARRAY(SELECT group_id FROM ops.group_members WHERE staff_id = u.id ORDER BY 1),
			ops.has_permission(ops.current_staff(), 'staff.manage') AND ops.covers_staff(ops.current_staff(), u.id),
			u.id = ops.current_staff()
		FROM ops.staff_users u WHERE $1::uuid IS NULL OR u.id = $1
		ORDER BY u.disabled_at IS NOT NULL, lower(u.display_name), u.id`, id)
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}

	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[staffMember])
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}

	return list, nil
}

func readStaffMember(ctx context.Context, tx pgx.Tx, id uuid.UUID) (staffMember, error) {
	list, err := readStaff(ctx, tx, &id)
	if err != nil {
		return staffMember{}, err
	}

	if len(list) == 0 {
		return staffMember{}, httpapi.ErrNotFound
	}

	return list[0], nil
}

// readEditable is readStaffMember for a change. Without it, a change that the
// policies do not allow would touch no row and look like a success.
func readEditable(ctx context.Context, tx pgx.Tx, id uuid.UUID) (staffMember, error) {
	member, err := readStaffMember(ctx, tx, id)
	if err == nil && !member.Editable {
		return member, httpapi.ErrForbidden
	}

	return member, err
}

func (s *Service) handleListStaff(w http.ResponseWriter, r *http.Request) error {
	return answer(s, w, r, http.StatusOK, []Permission{StaffManage, GroupManage},
		func(ctx context.Context, tx pgx.Tx) (staffList, error) {
			list, err := readStaff(ctx, tx, nil)

			return staffList{list}, err
		})
}

// handleCreateStaff also puts them into groups, for which the caller needs
// group.manage. Either all of it happens or nothing.
func (s *Service) handleCreateStaff(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[struct {
		Email       string      `json:"email"`
		DisplayName string      `json:"display_name"`
		Groups      []uuid.UUID `json:"group_ids"`
	}](w, r)
	if err != nil {
		return err
	}

	email, err := textinput.Email(fieldEmail, request.Email)
	if err != nil {
		return err
	}

	name, err := textinput.Name(fieldDisplayName, request.DisplayName)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusCreated, []Permission{StaffManage}, func(ctx context.Context, tx pgx.Tx) (createdStaff, error) {
		id := uuid.New()

		if _, err := tx.Exec(ctx, `INSERT INTO ops.staff_users (id, email, display_name) VALUES ($1, $2, $3)`, id, email, name); err != nil {
			if violates(err, "staff_users_email") {
				return createdStaff{}, errEmailTaken
			}

			return createdStaff{}, fmt.Errorf("insert staff: %w", err)
		}

		if err := record(ctx, tx, entry{action: "staff.create", entityType: entityStaff, entity: &id}); err != nil {
			return createdStaff{}, err
		}

		// Before the groups: from then on, someone who may add to a group but does
		// not cover it all could not make the link.
		link, err := s.newLink(ctx, tx, id)
		if err != nil {
			return createdStaff{}, err
		}

		for _, group := range request.Groups {
			if err := addMember(ctx, tx, group, id); err != nil {
				return createdStaff{}, err
			}
		}

		member, err := readStaffMember(ctx, tx, id)

		return createdStaff{member, link}, err
	})
}

func (s *Service) handleUpdateStaff(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "staffId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[struct {
		Disabled *bool `json:"disabled"`
	}](w, r)
	if err != nil {
		return err
	}

	if request.Disabled == nil {
		return httpapi.ErrRequired.On("disabled")
	}

	return answer(s, w, r, http.StatusOK, []Permission{StaffManage}, func(ctx context.Context, tx pgx.Tx) (staffMember, error) {
		if _, err := readEditable(ctx, tx, id); err != nil {
			return staffMember{}, err
		}

		if err := setDisabled(ctx, tx, id, *request.Disabled); err != nil {
			return staffMember{}, err
		}

		return readStaffMember(ctx, tx, id)
	})
}

// setDisabled locks an account or unlocks it. A trigger ends the sessions and
// support accesses of a locked one; setup links end here, so that an old one
// does not work again after unlocking.
func setDisabled(ctx context.Context, tx pgx.Tx, id uuid.UUID, disabled bool) error {
	if err := lockStaff(ctx, tx, id); err != nil {
		return err
	}

	// Before the change: someone who locks themselves may change nothing after it.
	action := "staff.enable"
	if disabled {
		action = "staff.disable"
	}

	if err := record(ctx, tx, entry{action: action, entityType: entityStaff, entity: &id}); err != nil {
		return err
	}

	if disabled {
		if err := endLinks(ctx, tx, id); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE ops.staff_users SET disabled_at = CASE WHEN $2 THEN now() END
		WHERE id = $1 AND (disabled_at IS NOT NULL) <> $2`, id, disabled); err != nil {
		return fmt.Errorf("lock or unlock staff: %w", err)
	}

	return nil
}

func (s *Service) handleNewLink(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "staffId")
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusCreated, []Permission{StaffManage}, func(ctx context.Context, tx pgx.Tx) (setupLink, error) {
		// First, so that nobody can lock the account between the check and the link.
		if err := lockStaff(ctx, tx, id); err != nil {
			return setupLink{}, err
		}

		member, err := readEditable(ctx, tx, id)
		if err != nil {
			return setupLink{}, err
		}

		if member.Status == "DISABLED" {
			return setupLink{}, httpapi.ErrConflict
		}

		if err := record(ctx, tx, entry{action: "staff.setup_link", entityType: entityStaff, entity: &id}); err != nil {
			return setupLink{}, err
		}

		return s.newLink(ctx, tx, id)
	})
}
