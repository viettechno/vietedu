package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	kindIndividual = "INDIVIDUAL"
	kindCenter     = "CENTER"

	entityOrganization = "organization"
)

type newOrganization struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// createOrganization also creates the default branch, which every record of the
// organization belongs to until branches have their own screens.
func (s *Service) createOrganization(ctx context.Context, user User, request newOrganization) (Membership, error) {
	name, err := textinput.Name(fieldName, request.Name)
	if err != nil {
		return Membership{}, err
	}

	if request.Kind != kindIndividual && request.Kind != kindCenter {
		return Membership{}, httpapi.ErrInvalidRequest.On(fieldKind)
	}

	if !s.limits.organizations.Allow(user.ID.String()) {
		return Membership{}, httpapi.ErrTooManyAttempts
	}

	orgID := uuid.New()

	var created Membership

	err = s.DB.InOrg(ctx, orgID, user.ID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO identity.organizations (id, kind, name) VALUES ($1, $2, $3)`, orgID, request.Kind, name); err != nil {
			return fmt.Errorf("insert organization: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO identity.branches (organization_id, name, is_default) VALUES ($1, 'Cơ sở chính', true)`,
			orgID); err != nil {
			return fmt.Errorf("insert default branch: %w", err)
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO identity.memberships (organization_id, user_id, role) VALUES ($1, $2, $3)`,
			orgID, user.ID, Owner); err != nil {
			return fmt.Errorf("insert owner: %w", err)
		}

		if s.Plans != nil {
			if err := s.Plans.StartTrial(ctx, tx, orgID, user.ID); err != nil {
				return err
			}
		}

		if err := audit.Record(ctx, tx, audit.Entry{
			Action: "organization.create", EntityType: entityOrganization, EntityID: orgID,
			After: newOrganization{Kind: request.Kind, Name: name},
		}); err != nil {
			return err
		}

		created, err = currentMembership(ctx, tx, user.ID)

		return err
	})

	return created, err
}

type organizationChange struct {
	Kind *string `json:"kind"`
	Name *string `json:"name"`
}

func (c *organizationChange) clean() error {
	if c.Name != nil {
		name, err := textinput.Name(fieldName, *c.Name)
		if err != nil {
			return err
		}

		c.Name = &name
	}

	if c.Kind != nil && *c.Kind != kindIndividual && *c.Kind != kindCenter {
		return httpapi.ErrInvalidRequest.On(fieldKind)
	}

	return nil
}

func (c *organizationChange) apply(before newOrganization) (newOrganization, error) {
	after := before
	if c.Kind != nil {
		after.Kind = *c.Kind
	}

	if c.Name != nil {
		after.Name = *c.Name
	}

	if before.Kind == kindCenter && after.Kind == kindIndividual {
		return before, httpapi.ErrConflict.On(fieldKind) // Its staff would be left without a screen.
	}

	return after, nil
}

func (s *Service) updateOrganization(ctx context.Context, user User, orgID uuid.UUID, change organizationChange) (Membership, error) {
	if err := change.clean(); err != nil {
		return Membership{}, err
	}

	var updated Membership

	err := s.DB.InOrg(ctx, orgID, user.ID, func(tx pgx.Tx) error {
		if err := lockOrganization(ctx, tx, orgID); err != nil {
			return err
		}

		if _, err := Authorize(ctx, tx, orgID, user.ID, OrganizationManage); err != nil {
			return err
		}

		if err := saveOrganization(ctx, tx, orgID, change); err != nil {
			return err
		}

		var err error

		updated, err = currentMembership(ctx, tx, user.ID)

		return err
	})

	return updated, err
}

func saveOrganization(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, change organizationChange) error {
	var before newOrganization
	if err := tx.QueryRow(ctx, `SELECT kind, name FROM identity.organizations WHERE id = $1`, orgID).
		Scan(&before.Kind, &before.Name); err != nil {
		return fmt.Errorf("read organization: %w", err)
	}

	after, err := change.apply(before)
	if err != nil || after == before {
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE identity.organizations SET kind = $2, name = $3 WHERE id = $1`,
		orgID, after.Kind, after.Name); err != nil {
		return fmt.Errorf("update organization: %w", err)
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "organization.update", EntityType: entityOrganization, EntityID: orgID, Before: before, After: after,
	})
}

var errNoMembership = errors.New("membership is missing right after it was used")

// currentMembership reads the user's membership in the transaction's organization.
func currentMembership(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (Membership, error) {
	list, err := readMemberships(ctx, tx, userID)
	if err != nil {
		return Membership{}, err
	}

	if len(list) != 1 {
		return Membership{}, errNoMembership
	}

	return list[0], nil
}
