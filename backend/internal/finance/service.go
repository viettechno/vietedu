package finance

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/ratelimit"
)

var (
	errInvalidDate    = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_date"}
	errInvalidAmount  = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_amount"}
	errInstallments   = &httpapi.Error{Status: http.StatusBadRequest, Code: "installments_mismatch", Field: "installments"}
	errPolicyName     = &httpapi.Error{Status: http.StatusConflict, Code: "policy_name_taken", Field: "name"}
	errPolicyInUse    = &httpapi.Error{Status: http.StatusConflict, Code: "policy_in_use", Field: "policy_id"}
	errChanged        = &httpapi.Error{Status: http.StatusConflict, Code: "tuition_changed"}
	errRefunded       = &httpapi.Error{Status: http.StatusConflict, Code: "credit_refunded"}
	errConsentRefused = &httpapi.Error{Status: http.StatusConflict, Code: "consent_refused"}
	errStudentErased  = &httpapi.Error{Status: http.StatusConflict, Code: "student_erased"}
)

// Accounts is what this module needs from the identity service.
type Accounts interface {
	SignedIn(next identity.Handler) identity.Handler
}

// Options is what the service needs from outside.
type Options struct {
	DB       *db.DB
	Logger   *slog.Logger
	Accounts Accounts
	// Now is time.Now outside of tests.
	Now func() time.Time
}

// Service charges tuition and keeps what each student owes. It is the
// learning.Billing of the server.
type Service struct {
	Options

	exports *ratelimit.Limiter // per user
}

// New returns the service.
func New(options Options) *Service {
	if options.Now == nil {
		options.Now = time.Now
	}

	return &Service{Options: options, exports: ratelimit.New(exportsPerHour, time.Hour, options.Now)}
}

// Register adds the module's routes.
func (s *Service) Register(mux *http.ServeMux) {
	handle := func(pattern string, h identity.Handler) {
		mux.Handle(pattern, httpapi.Handle(s.Logger, s.Accounts.SignedIn(h)))
	}

	const org = "/v1/organizations/{organizationId}"

	handle("GET "+org+"/tuition-policies", s.handleListPolicies)
	handle("POST "+org+"/tuition-policies", s.handleCreatePolicy)
	handle("PUT "+org+"/tuition-policies/{policyId}", s.handleUpdatePolicy)
	handle("GET "+org+"/classes/{classId}/tuition", s.handleGetClass)
	handle("PUT "+org+"/classes/{classId}/tuition", s.handleSetClass)
	handle("PUT "+org+"/enrollments/{enrollmentId}/tuition", s.handleSetEnrollment)
	handle("POST "+org+"/enrollments/{enrollmentId}/settlement", s.handleSettle)
	handle("GET "+org+"/tuition-tasks", s.handleListTasks)
	handle("POST "+org+"/tuition-charges", s.handleCreateCharges)
	handle("GET "+org+"/tuition-months/{month}", s.handleGetMonth)
	handle("POST "+org+"/tuition-months/{month}/issue", s.handleIssueMonth)
	handle("POST "+org+"/charges/{chargeId}/recalculation", s.handleRecalculate)
	handle("POST "+org+"/charges/{chargeId}/adjustments", s.handleAdjust)
	handle("GET "+org+"/opening-debts", s.handleListOpeningDebts)
	handle("POST "+org+"/opening-debts", s.handleAddOpeningDebts)
	handle("POST "+org+"/classes/{classId}/opening-sessions", s.handleAddOpeningSessions)
	handle("POST "+org+"/enrollments/{enrollmentId}/opening-sessions/{packageId}/reversal", s.handleReverseOpeningSessions)
	handle("GET "+org+"/exports/finance", s.handleExport)
	handle("GET "+org+"/debts", s.handleListDebts)
	handle("GET "+org+"/students/{studentId}/tuition", s.handleGetStudent)
	handle("GET "+org+"/payment-account", s.handleGetAccount)
	handle("PUT "+org+"/payment-account", s.handleSetAccount)
	handle("GET "+org+"/open-statements", s.handleListOpen)
	handle("GET "+org+"/statements/{statementId}/reminder", s.handleDraftReminder)
	handle("POST "+org+"/statements/{statementId}/reminder", s.handleOpenReminder)
	handle("GET "+org+"/payments", s.handleListPayments)
	handle("POST "+org+"/payments", s.handleRecordPayments)
	handle("POST "+org+"/payments/{paymentId}/decision", s.handleDecidePayment)
	handle("GET "+org+"/students/{studentId}/payments", s.handleGetPayments)
	handle("POST "+org+"/students/{studentId}/credit-use", s.handleUseCredit)
	handle("POST "+org+"/students/{studentId}/refunds", s.handleRefund)
	handle("POST "+org+"/refunds/{refundId}/reversal", s.handleReverseRefund)
	handle("GET "+org+"/children/{studentId}/tuition", s.handleGetChild)
}

// answer runs fn in a transaction of the organization in the path, for a member
// who manages tuition there, and sends what it returns.
func answer[T any](s *Service, w http.ResponseWriter, r *http.Request, status int,
	fn func(ctx context.Context, tx pgx.Tx, member identity.Member) (T, error),
) error {
	return answerFor(s, w, r, status, identity.TuitionManage, fn)
}

// answerFor is answer for a member with some other permission.
func answerFor[T any](s *Service, w http.ResponseWriter, r *http.Request, status int, permission identity.Permission,
	fn func(ctx context.Context, tx pgx.Tx, member identity.Member) (T, error),
) error {
	orgID, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	ctx, userID := r.Context(), identity.CurrentUser(r.Context()).ID

	var found T

	if err := s.DB.InOrg(ctx, orgID, userID, func(tx pgx.Tx) error {
		member, err := identity.Authorize(ctx, tx, orgID, userID, permission)
		if err != nil {
			return err
		}

		found, err = fn(ctx, tx, member)

		return err
	}); err != nil {
		return err
	}

	if status == http.StatusNoContent {
		w.WriteHeader(status)
	} else {
		httpapi.WriteJSON(w, status, found)
	}

	return nil
}

// pathID reads a UUID from the path. A malformed one names nothing.
func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, httpapi.ErrNotFound
	}

	return id, nil
}

// violates reports whether err breaks the constraint called name.
func violates(err error, name string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)

	return ok && pgErr.ConstraintName == name
}

const monthOnly = "2006-01"

// vietnam has no daylight saving time; see the learning module.
var vietnam = time.FixedZone("ICT", 7*60*60)

// today is midnight in Vietnam.
func (s *Service) today() time.Time {
	year, month, date := s.Now().In(vietnam).Date()

	return time.Date(year, month, date, 0, 0, 0, 0, vietnam)
}

func dayOf(date time.Time) string { return date.In(vietnam).Format(time.DateOnly) }

// parseDay reads a required date at most limit days before or after today.
func (s *Service) parseDay(field, text string, before, after int) (time.Time, error) {
	date, err := time.ParseInLocation(time.DateOnly, text, vietnam)
	if err != nil || date.Before(s.today().AddDate(0, 0, -before)) || date.After(s.today().AddDate(0, 0, after)) {
		return time.Time{}, errInvalidDate.On(field)
	}

	return date, nil
}

func monthStart(date time.Time) time.Time { return date.AddDate(0, 0, 1-date.Day()) }

// periodOf returns the first and the last day of the month of a class that
// begins on a day of the month first. A shorter month begins on its last day.
func periodOf(first time.Time, day int) (from, to time.Time) {
	begin := func(first time.Time) time.Time {
		return first.AddDate(0, 0, min(day, first.AddDate(0, 1, -1).Day())-1)
	}

	return begin(first), begin(first.AddDate(0, 1, 0)).AddDate(0, 0, -1)
}
