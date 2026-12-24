package learning

import (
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

// Fields of a request that a refusal can name. They are also the columns of an
// imported file (ImportColumn in api/openapi.yaml).
const (
	fieldCode          = "code"
	fieldFullName      = "full_name"
	fieldBirthDate     = "birth_date"
	fieldAddress       = "address"
	fieldGuardianName  = "guardian_name"
	fieldRelation      = "relation"
	fieldPhone         = "phone"
	fieldEmail         = "email"
	fieldConsent       = "consent"
	fieldConsentMethod = "consent_method"
	fieldConsentDate   = "consent_date"
	fieldEvidence      = "consent_evidence"
)

var (
	errInvalidDate       = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_date"}
	errInvalidChoice     = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_choice"}
	errContactRequired   = &httpapi.Error{Status: http.StatusBadRequest, Code: "contact_required", Field: fieldPhone}
	errConsentParent     = &httpapi.Error{Status: http.StatusBadRequest, Code: "consent_needs_parent"}
	errCodeTaken         = &httpapi.Error{Status: http.StatusConflict, Code: "code_taken", Field: fieldCode}
	errPossibleDuplicate = &httpapi.Error{Status: http.StatusConflict, Code: "possible_duplicate"}
	errConsentOrder      = &httpapi.Error{Status: http.StatusConflict, Code: "consent_out_of_order", Field: "decided_on"}
	errLastGuardian      = &httpapi.Error{Status: http.StatusConflict, Code: "last_guardian"}
	errGuardianConsent   = &httpapi.Error{Status: http.StatusConflict, Code: "guardian_has_consent"}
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

// Service manages students, their guardians and consent.
type Service struct {
	Options

	uploads *ratelimit.Limiter // per user
	// reading holds one token per file being read, which bounds memory.
	reading chan struct{}
}

// New returns the service.
func New(options Options) *Service {
	if options.Now == nil {
		options.Now = time.Now
	}

	return &Service{
		Options: options,
		uploads: ratelimit.New(uploadsPerHour, time.Hour, options.Now),
		reading: make(chan struct{}, filesAtOnce),
	}
}

// Register adds the module's routes.
func (s *Service) Register(mux *http.ServeMux) {
	handle := func(pattern string, h identity.Handler) {
		mux.Handle(pattern, httpapi.Handle(s.Logger, s.Accounts.SignedIn(h)))
	}

	const (
		org     = "/v1/organizations/{organizationId}"
		student = org + "/students/{studentId}"
	)

	handle("GET "+org+"/students", s.handleListStudents)
	handle("POST "+org+"/students", s.handleCreateStudent)
	handle("GET "+student, s.handleGetStudent)
	handle("PATCH "+student, s.handleUpdateStudent)
	handle("POST "+student+"/guardians", s.handleAddGuardian)
	handle("PATCH "+student+"/guardians/{guardianId}", s.handleUpdateGuardian)
	handle("DELETE "+student+"/guardians/{guardianId}", s.handleRemoveGuardian)
	handle("POST "+student+"/consents", s.handleRecordConsent)
	handle("GET "+org+"/consent-form", s.handleConsentForm)
	handle("GET /v1/student-import-template", s.handleImportTemplate)
	handle("POST "+org+"/student-imports/preview", s.handlePreviewImport)
	handle("POST "+org+"/student-imports", s.handleImport)
}

// inOrg runs fn in a transaction of the organization in the path, if the
// signed-in user has permission there.
func (s *Service) inOrg(r *http.Request, permission identity.Permission, fn func(pgx.Tx, identity.Member) error) error {
	orgID, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	ctx, userID := r.Context(), identity.CurrentUser(r.Context()).ID

	return s.DB.InOrg(ctx, orgID, userID, func(tx pgx.Tx) error {
		member, err := identity.Authorize(ctx, tx, orgID, userID, permission)
		if err != nil {
			return err
		}

		return fn(tx, member)
	})
}

// pathID reads a UUID from the path. A malformed one names nothing.
func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, httpapi.ErrNotFound
	}

	return id, nil
}

// vietnam has had no daylight saving time since 1975, and a fixed zone needs no
// time zone files on the server.
var vietnam = time.FixedZone("ICT", 7*60*60)

// parseDate reads a required date that is not in the future.
func (s *Service) parseDate(field, text string) (time.Time, error) {
	date, err := time.ParseInLocation(time.DateOnly, text, vietnam)
	if err != nil || date.Year() < 1900 || date.After(s.Now()) {
		return time.Time{}, errInvalidDate.On(field)
	}

	return date, nil
}

// violates reports whether err breaks the constraint called name.
func violates(err error, name string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)

	return ok && pgErr.ConstraintName == name
}
