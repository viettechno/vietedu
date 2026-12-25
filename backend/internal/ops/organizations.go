package ops

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	organizationPage = 50

	minReason = 10 // as ops.support_access has it
	maxReason = 500

	entityOrganization = "organization"
)

type organizationList struct {
	Organizations []identity.Organization `json:"organizations"`
	// Total is how many match; only the first ones are listed.
	Total int `json:"total"`
}

func (s *Service) handleListOrganizations(w http.ResponseWriter, r *http.Request) error {
	search := textinput.Key(strings.TrimSpace(r.URL.Query().Get("q")))

	return answer(s, w, r, http.StatusOK, []Permission{OrganizationView, OrganizationSuspend},
		func(ctx context.Context, tx pgx.Tx) (organizationList, error) {
			all, err := identity.Organizations(ctx, tx)
			if err != nil {
				return organizationList{}, err
			}

			list := organizationList{Organizations: []identity.Organization{}}

			for _, one := range all {
				if !strings.Contains(textinput.Key(one.Name), search) {
					continue
				}

				list.Total++

				if len(list.Organizations) < organizationPage {
					list.Organizations = append(list.Organizations, one)
				}
			}

			return list, nil
		})
}

type organizationView struct {
	identity.Organization

	// Accesses are the caller's own open ones here.
	Accesses []supportAccess `json:"accesses"`
}

func (s *Service) handleGetOrganization(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, []Permission{OrganizationView, OrganizationSuspend},
		func(ctx context.Context, tx pgx.Tx) (organizationView, error) {
			found, err := identity.OrganizationByID(ctx, tx, id)
			if err != nil {
				return organizationView{}, err
			}

			accesses, err := openAccesses(ctx, tx, &id)

			return organizationView{found, accesses}, err
		})
}

func cleanReason(text string) (string, error) {
	reason, err := textinput.Line(fieldReason, text, maxReason)
	if err != nil && !errors.Is(err, httpapi.ErrRequired) {
		return "", err
	}

	if utf8.RuneCountInString(reason) < minReason {
		return "", errReasonTooFew
	}

	return reason, nil
}

func (s *Service) handleSuspend(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[struct {
		Suspended *bool  `json:"suspended"`
		Reason    string `json:"reason"`
	}](w, r)
	if err != nil {
		return err
	}

	if request.Suspended == nil {
		return httpapi.ErrRequired.On("suspended")
	}

	reason, err := cleanReason(request.Reason)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, []Permission{OrganizationSuspend},
		func(ctx context.Context, tx pgx.Tx) (organizationView, error) {
			changed, err := identity.SetSuspended(ctx, tx, id, *request.Suspended)
			if err != nil {
				return organizationView{}, err
			}

			action := "organization.reopen"
			if *request.Suspended {
				action = "organization.suspend"
			}

			if err := record(ctx, tx, entry{
				action: action, organization: &id, entityType: entityOrganization, entity: &id, details: map[string]any{fieldReason: reason},
			}); err != nil {
				return organizationView{}, err
			}

			accesses, err := openAccesses(ctx, tx, &id)

			return organizationView{changed, accesses}, err
		})
}
