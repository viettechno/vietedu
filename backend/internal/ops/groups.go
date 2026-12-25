package ops

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

// offeredRoles are the roles of the trial. The others are in the database, but
// there are no pages for what they do yet.
var offeredRoles = []string{"SYSTEM_ADMIN", "SUPPORT"}

const maxDescription = 200

var errGroupNameTaken = &httpapi.Error{Status: http.StatusConflict, Code: "group_name_taken", Field: fieldName}

type staffGroup struct {
	ID          uuid.UUID   `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Roles       []uuid.UUID `json:"role_ids"`
	Members     []uuid.UUID `json:"member_ids"`
	// Editable: the caller has every permission that the group gives.
	Editable bool `json:"editable"`
}

type staffRole struct {
	ID          uuid.UUID    `json:"id"`
	Code        string       `json:"code"`
	Name        string       `json:"name"`
	Permissions []Permission `json:"permissions"`
	Assignable  bool         `json:"assignable"`
}

type groupList struct {
	Groups []staffGroup `json:"groups"`
	Roles  []staffRole  `json:"roles"`
}

func readGroups(ctx context.Context, tx pgx.Tx) (groupList, error) {
	var list groupList

	rows, err := tx.Query(ctx, `
		SELECT g.id, g.name, coalesce(g.description, ''),
			ARRAY(SELECT role_id FROM ops.group_roles WHERE group_id = g.id ORDER BY 1),
			ARRAY(SELECT staff_id FROM ops.group_members WHERE group_id = g.id ORDER BY 1),
			ops.has_permission(ops.current_staff(), 'group.manage') AND ops.covers_group(ops.current_staff(), g.id)
		FROM ops.groups g ORDER BY lower(g.name), g.id`)
	if err != nil {
		return list, fmt.Errorf("list groups: %w", err)
	}

	if list.Groups, err = pgx.CollectRows(rows, pgx.RowToStructByPos[staffGroup]); err != nil {
		return list, fmt.Errorf("list groups: %w", err)
	}

	// A role that a group already has is listed too, or its name would be missing.
	rows, err = tx.Query(ctx, `
		SELECT r.id, r.code, r.name,
			ARRAY(SELECT p.code FROM ops.permissions p WHERE r.is_superuser
				OR EXISTS (SELECT FROM ops.role_permissions x WHERE x.role_id = r.id AND x.permission = p.code) ORDER BY 1),
			r.code = ANY ($1) AND ops.covers_role(ops.current_staff(), r.id)
		FROM ops.roles r WHERE r.code = ANY ($1) OR EXISTS (SELECT FROM ops.group_roles x WHERE x.role_id = r.id)
		ORDER BY r.is_superuser DESC, r.name`, offeredRoles)
	if err != nil {
		return list, fmt.Errorf("list roles: %w", err)
	}

	if list.Roles, err = pgx.CollectRows(rows, pgx.RowToStructByPos[staffRole]); err != nil {
		return list, fmt.Errorf("list roles: %w", err)
	}

	return list, nil
}

func (s *Service) handleListGroups(w http.ResponseWriter, r *http.Request) error {
	return answer(s, w, r, http.StatusOK, []Permission{StaffManage, GroupManage}, readGroups)
}

func (s *Service) handleCreateGroup(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}](w, r)
	if err != nil {
		return err
	}

	name, err := textinput.Name(fieldName, request.Name)
	if err != nil {
		return err
	}

	description, err := textinput.Line("description", request.Description, maxDescription)
	if err != nil && !errors.Is(err, httpapi.ErrRequired) {
		return err
	}

	return answer(s, w, r, http.StatusCreated, []Permission{GroupManage}, func(ctx context.Context, tx pgx.Tx) (groupList, error) {
		id := uuid.New()

		if _, err := tx.Exec(ctx, `INSERT INTO ops.groups (id, name, description) VALUES ($1, $2, nullif($3, ''))`,
			id, name, description); err != nil {
			if violates(err, "groups_name_key") {
				return groupList{}, errGroupNameTaken
			}

			return groupList{}, fmt.Errorf("insert group: %w", err)
		}

		if err := record(ctx, tx, entry{action: "group.create", entityType: entityGroup, entity: &id}); err != nil {
			return groupList{}, err
		}

		return readGroups(ctx, tx)
	})
}

// checkEditable refuses a group with permissions that the caller does not have.
func checkEditable(ctx context.Context, tx pgx.Tx, group uuid.UUID) error {
	var editable bool

	err := tx.QueryRow(ctx, `
		SELECT ops.has_permission(ops.current_staff(), 'group.manage') AND ops.covers_group(ops.current_staff(), id)
		FROM ops.groups WHERE id = $1`, group).Scan(&editable)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return httpapi.ErrNotFound
	case err != nil:
		return fmt.Errorf("check group: %w", err)
	case !editable:
		return httpapi.ErrForbidden
	default:
		return nil
	}
}

func addMember(ctx context.Context, tx pgx.Tx, group, staff uuid.UUID) error {
	if err := checkEditable(ctx, tx, group); err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO ops.group_members (group_id, staff_id, granted_by) VALUES ($1, $2, ops.current_staff())
		ON CONFLICT DO NOTHING`, group, staff)
	if err != nil {
		return fmt.Errorf("add to group: %w", err)
	}

	return recordChange(ctx, tx, tag.RowsAffected(), "group.add_member", group, map[string]any{"staff_id": staff})
}

// recordChange logs a change of a group, unless it was that way already.
func recordChange(ctx context.Context, tx pgx.Tx, changed int64, action string, group uuid.UUID, details map[string]any) error {
	if changed == 0 {
		return nil
	}

	return record(ctx, tx, entry{action: action, entityType: entityGroup, entity: &group, details: details})
}

// changeGroup runs change on the group and the other ID in the path, and sends
// the groups as they are after it.
func (s *Service) changeGroup(w http.ResponseWriter, r *http.Request, other string,
	change func(ctx context.Context, tx pgx.Tx, group, other uuid.UUID) error,
) error {
	group, groupErr := pathID(r, "groupId")
	id, idErr := pathID(r, other)

	if err := errors.Join(groupErr, idErr); err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, []Permission{GroupManage}, func(ctx context.Context, tx pgx.Tx) (groupList, error) {
		if err := checkEditable(ctx, tx, group); err != nil {
			return groupList{}, err
		}

		if err := change(ctx, tx, group, id); err != nil {
			return groupList{}, err
		}

		return readGroups(ctx, tx)
	})
}

func (s *Service) handleAddMember(w http.ResponseWriter, r *http.Request) error {
	return s.changeGroup(w, r, "staffId", addMember)
}

func (s *Service) handleRemoveMember(w http.ResponseWriter, r *http.Request) error {
	return s.changeGroup(w, r, "staffId", func(ctx context.Context, tx pgx.Tx, group, staff uuid.UUID) error {
		// First, while the caller still may, in case they take themselves out.
		if err := record(ctx, tx, entry{
			action: "group.remove_member", entityType: entityGroup, entity: &group, details: map[string]any{"staff_id": staff},
		}); err != nil {
			return err
		}

		return deleteOne(ctx, tx, `DELETE FROM ops.group_members WHERE group_id = $1 AND staff_id = $2`, group, staff)
	})
}

func deleteOne(ctx context.Context, tx pgx.Tx, sql string, group, other uuid.UUID) error {
	tag, err := tx.Exec(ctx, sql, group, other)
	if err != nil {
		return fmt.Errorf("change group: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return httpapi.ErrNotFound
	}

	return nil
}

func (s *Service) handleAddRole(w http.ResponseWriter, r *http.Request) error {
	return s.changeGroup(w, r, "roleId", func(ctx context.Context, tx pgx.Tx, group, role uuid.UUID) error {
		var offered bool

		err := tx.QueryRow(ctx, `SELECT code = ANY ($2) FROM ops.roles WHERE id = $1`, role, offeredRoles).Scan(&offered)

		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return httpapi.ErrNotFound
		case err != nil:
			return fmt.Errorf("find role: %w", err)
		case !offered:
			return errInvalidChoice
		}

		tag, err := tx.Exec(ctx, `
			INSERT INTO ops.group_roles (group_id, role_id, granted_by) VALUES ($1, $2, ops.current_staff())
			ON CONFLICT DO NOTHING`, group, role)
		if err != nil {
			return fmt.Errorf("add role to group: %w", err)
		}

		return recordChange(ctx, tx, tag.RowsAffected(), "group.add_role", group, map[string]any{"role_id": role})
	})
}

func (s *Service) handleRemoveRole(w http.ResponseWriter, r *http.Request) error {
	return s.changeGroup(w, r, "roleId", func(ctx context.Context, tx pgx.Tx, group, role uuid.UUID) error {
		if err := record(ctx, tx, entry{
			action: "group.remove_role", entityType: entityGroup, entity: &group, details: map[string]any{"role_id": role},
		}); err != nil {
			return err
		}

		return deleteOne(ctx, tx, `DELETE FROM ops.group_roles WHERE group_id = $1 AND role_id = $2`, group, role)
	})
}
