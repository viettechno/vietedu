package subscription

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// vietnam has had one offset since 1975, so it needs no time zone data.
var vietnam = time.FixedZone("Asia/Ho_Chi_Minh", 7*60*60)

// Accounts is what this module needs from the identity service.
type Accounts interface {
	SignedIn(next identity.Handler) identity.Handler
}

// Options is what the service needs from outside.
type Options struct {
	DB       *db.DB
	Logger   *slog.Logger
	Accounts Accounts
	Rules    *Rules
}

// Service shows organizations their plan.
type Service struct{ Options }

// New returns the service.
func New(options Options) *Service { return &Service{options} }

// Register adds the module's routes.
func (s *Service) Register(mux *http.ServeMux) {
	mux.Handle("GET /v1/organizations/{organizationId}/subscription",
		httpapi.Handle(s.Logger, s.Accounts.SignedIn(s.handleGet)))
}

type feature struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type plan struct {
	id      uuid.UUID
	onSale  bool
	retired bool

	Code         string   `json:"code"`
	Name         string   `json:"name"`
	StudentLimit *int64   `json:"student_limit"`
	MonthlyPrice int64    `json:"monthly_price"`
	Features     []string `json:"features"`
}

// use is a period as the organization sees it, in days it can use the plan.
type use struct {
	Plan     plan   `json:"plan"`
	Kind     string `json:"kind"`
	FirstDay string `json:"first_day"`
	LastDay  string `json:"last_day"`
}

type view struct {
	Status Status `json:"status"`
	// Current is the latest plan, also after it ended.
	Current        *use `json:"current"`
	ActiveStudents int  `json:"active_students"`
	// LimitedFrom is the first day without new students, unless a plan follows.
	LimitedFrom *string   `json:"limited_from"`
	Next        *use      `json:"next"`
	Plans       []plan    `json:"plans"`
	Features    []feature `json:"features"`
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	orgID, err := uuid.Parse(r.PathValue("organizationId"))
	if err != nil {
		return httpapi.ErrNotFound
	}

	ctx, userID := r.Context(), identity.CurrentUser(r.Context()).ID

	var found view

	if err := s.DB.InOrg(ctx, orgID, userID, func(tx pgx.Tx) error {
		if _, err := identity.Authorize(ctx, tx, orgID, userID, identity.SubscriptionView); err != nil {
			return err
		}

		found, err = read(ctx, tx, orgID, s.Rules.now())

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, found)

	return nil
}

func read(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, at time.Time) (view, error) {
	all, err := readPlans(ctx, tx)
	if err != nil {
		return view{}, err
	}

	current, err := latest(ctx, tx, orgID, at)
	if err != nil {
		return view{}, err
	}

	following, err := next(ctx, tx, orgID, at)
	if err != nil {
		return view{}, err
	}

	features, err := readFeatures(ctx, tx)
	if err != nil {
		return view{}, err
	}

	students, err := activeStudents(ctx, tx, orgID)
	if err != nil {
		return view{}, err
	}

	found := view{
		ActiveStudents: students,
		Status:         current.status(at), Current: current.show(all), Next: following.show(all), Features: features,
		Plans: slices.DeleteFunc(slices.Clone(all), func(p plan) bool { return !p.onSale || p.retired }),
	}

	if current != nil && !current.stopped {
		day := day(current.graceEnds())
		found.LimitedFrom = &day
	}

	return found, nil
}

func (p *period) show(all []plan) *use {
	if p == nil {
		return nil
	}

	i := slices.IndexFunc(all, func(candidate plan) bool { return candidate.id == p.planID })

	return &use{Plan: all[i], Kind: p.kind, FirstDay: day(p.starts), LastDay: day(p.ends.Add(-time.Nanosecond))}
}

func day(at time.Time) string { return at.In(vietnam).Format(time.DateOnly) }

// readPlans returns every plan there was, cheapest first.
func readPlans(ctx context.Context, tx pgx.Tx) ([]plan, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id, p.on_sale, p.retired_at IS NOT NULL, p.code, p.name, p.student_limit, p.monthly_price,
			ARRAY(SELECT f.code FROM subscription.plan_features i JOIN subscription.features f ON f.code = i.feature
				WHERE i.plan_id = p.id ORDER BY f.position)
		FROM subscription.plans p ORDER BY p.monthly_price, p.id`)
	if err != nil {
		return nil, fmt.Errorf("read plans: %w", err)
	}

	plans, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (plan, error) {
		var p plan

		err := row.Scan(&p.id, &p.onSale, &p.retired, &p.Code, &p.Name, &p.StudentLimit, &p.MonthlyPrice, &p.Features)

		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("read plans: %w", err)
	}

	return plans, nil
}

func readFeatures(ctx context.Context, tx pgx.Tx) ([]feature, error) {
	rows, err := tx.Query(ctx, `SELECT code, name FROM subscription.features ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("read features: %w", err)
	}

	features, err := pgx.CollectRows(rows, pgx.RowToStructByPos[feature])
	if err != nil {
		return nil, fmt.Errorf("read features: %w", err)
	}

	return features, nil
}
