package ops

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/subscription"
)

// endingWithin is how long before the end of a plan the organization is listed.
const endingWithin = 14 * 24 * time.Hour

const (
	stateEnding  = "ENDING"
	stateGrace   = "GRACE"
	stateExpired = "EXPIRED"
)

func (s *Service) handleListPlans(w http.ResponseWriter, r *http.Request) error {
	return answer(s, w, r, http.StatusOK, []Permission{SubscriptionManage}, subscription.Plans)
}

type subscriptionSummary struct {
	subscription.Summary

	Organization identity.Organization `json:"organization"`
}

type subscriptionList struct {
	Subscriptions []subscriptionSummary `json:"subscriptions"`
	// Total is how many there are; only the first ones are listed.
	Total int `json:"total"`
}

func (s *Service) handleListSubscriptions(w http.ResponseWriter, r *http.Request) error {
	state := r.URL.Query().Get("state")
	if state != stateEnding && state != stateGrace && state != stateExpired {
		return errInvalidChoice.On("state")
	}

	return answer(s, w, r, http.StatusOK, []Permission{SubscriptionManage},
		func(ctx context.Context, tx pgx.Tx) (subscriptionList, error) {
			now := s.Now()

			organizations, err := identity.Organizations(ctx, tx)
			if err != nil {
				return subscriptionList{}, err
			}

			summaryOf, err := subscription.Summaries(ctx, tx, now)
			if err != nil {
				return subscriptionList{}, err
			}

			found := []subscriptionSummary{}

			for _, one := range organizations {
				if summary := summaryOf(one.ID); !summary.Followed && stateOf(summary, now) == state {
					found = append(found, subscriptionSummary{summary, one})
				}
			}

			// Whoever is next to lose something comes first; of those who have lost it, the latest.
			slices.SortStableFunc(found, func(a, b subscriptionSummary) int {
				if state == stateExpired {
					a, b = b, a
				}

				return cmp.Compare(a.Ends.UnixNano(), b.Ends.UnixNano())
			})

			return subscriptionList{found[:min(len(found), organizationPage)], len(found)}, nil
		})
}

// stateOf returns the list that an organization is on, or nothing if its plan runs for longer.
func stateOf(summary subscription.Summary, now time.Time) string {
	switch {
	case summary.Status == subscription.Expired:
		return stateExpired
	case summary.Status == subscription.Grace:
		return stateGrace
	case summary.Ends.Before(now.Add(endingWithin)):
		return stateEnding
	default:
		return ""
	}
}

func (s *Service) handleListPeriods(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, []Permission{SubscriptionManage},
		func(ctx context.Context, tx pgx.Tx) (subscription.History, error) {
			if _, err := identity.OrganizationByID(ctx, tx, id); err != nil {
				return subscription.History{}, err
			}

			return subscription.ReadHistory(ctx, tx, id, s.Now())
		})
}

func (s *Service) handleAddPeriod(w http.ResponseWriter, r *http.Request) error {
	return s.changePlan(w, r, http.StatusCreated, "subscription.start", subscription.AddPeriod)
}

func (s *Service) handleStopPeriod(w http.ResponseWriter, r *http.Request) error {
	periodID, err := pathID(r, "periodId")
	if err != nil {
		return err
	}

	return s.changePlan(w, r, http.StatusOK, "subscription.stop",
		func(ctx context.Context, tx pgx.Tx, id uuid.UUID, _ subscription.NewPeriod, now time.Time) (subscription.Period, error) {
			return subscription.StopPeriod(ctx, tx, id, periodID, now)
		})
}

// changePlan makes a change that has a reason, logs it and answers with what the
// organization has then.
func (s *Service) changePlan(w http.ResponseWriter, r *http.Request, status int, action string,
	change func(context.Context, pgx.Tx, uuid.UUID, subscription.NewPeriod, time.Time) (subscription.Period, error),
) error {
	id, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[struct {
		subscription.NewPeriod

		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		return err
	}

	reason, err := cleanReason(request.Reason)
	if err != nil {
		return err
	}

	return answer(s, w, r, status, []Permission{SubscriptionManage},
		func(ctx context.Context, tx pgx.Tx) (subscription.History, error) {
			if _, err := identity.OrganizationByID(ctx, tx, id); err != nil {
				return subscription.History{}, err
			}

			now := s.Now()

			changed, err := change(ctx, tx, id, request.NewPeriod, now)
			if err != nil {
				return subscription.History{}, err
			}

			if err := record(ctx, tx, entry{
				action: action, organization: &id, entityType: "plan_period", entity: &changed.ID,
				details: map[string]any{
					fieldReason: reason, "plan": changed.PlanName, "kind": changed.Kind,
					"first_day": changed.FirstDay, "last_day": changed.LastDay,
				},
			}); err != nil {
				return subscription.History{}, err
			}

			return subscription.ReadHistory(ctx, tx, id, now)
		})
}
