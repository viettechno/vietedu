package learning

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
	"github.com/viettechno/vietedu/backend/internal/subscription"
)

// Fields of a request that a refusal can name. They are also the columns of an
// imported file (ImportColumn and ClassImportColumn in api/openapi.yaml).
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
	errStillEnrolled     = &httpapi.Error{Status: http.StatusConflict, Code: "still_enrolled"}
	errErased            = &httpapi.Error{Status: http.StatusConflict, Code: "student_erased"}
	errErasureBlocked    = &httpapi.Error{Status: http.StatusConflict, Code: "erasure_blocked"}
	errWrongCode         = &httpapi.Error{Status: http.StatusBadRequest, Code: "wrong_code", Field: fieldCode}
	errGuardianConsent   = &httpapi.Error{Status: http.StatusConflict, Code: "guardian_has_consent"}
)

// Accounts is what this module needs from the identity service.
type Accounts interface {
	SignedIn(next identity.Handler) identity.Handler
	NewLink(path string) (link string, hash []byte)
}

// Options is what the service needs from outside.
type Options struct {
	DB       *db.DB
	Logger   *slog.Logger
	Accounts Accounts
	Billing  Billing             // nil in tests without tuition
	Plans    *subscription.Rules // nil in tests without plans
	// Now is time.Now outside of tests.
	Now func() time.Time
}

// Service manages students, their guardians and consent, classes, lessons,
// enrollments and attendance.
type Service struct {
	Options

	uploads *ratelimit.Limiter // per user
	exports *ratelimit.Limiter // per user
	lookups *ratelimit.Limiter // per IP
	accepts *ratelimit.Limiter // per user, and per link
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
		exports: ratelimit.New(exportsPerHour, time.Hour, options.Now),
		lookups: ratelimit.New(lookupsPerHour, time.Hour, options.Now),
		accepts: ratelimit.New(acceptsPerHour, time.Hour, options.Now),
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
		class   = org + "/classes/{classId}"
		session = org + "/sessions/{sessionId}"
	)

	handle("GET "+org+"/students", s.handleListStudents)
	handle("POST "+org+"/students", s.handleCreateStudent)
	handle("GET "+student, s.handleGetStudent)
	handle("PATCH "+student, s.handleUpdateStudent)
	handle("GET "+student+"/export", s.handleExportStudent)
	handle("GET "+student+"/erasure", s.handlePreviewErasure)
	handle("POST "+student+"/erasure", s.handleEraseStudent)
	handle("POST "+student+"/guardians", s.handleAddGuardian)
	handle("PATCH "+student+"/guardians/{guardianId}", s.handleUpdateGuardian)
	handle("DELETE "+student+"/guardians/{guardianId}", s.handleRemoveGuardian)
	handle("POST "+student+"/guardians/{guardianId}/invitation", s.handleInviteGuardian)
	handle("DELETE "+student+"/guardians/{guardianId}/invitation", s.handleWithdrawInvitation)
	handle("DELETE "+student+"/guardians/{guardianId}/access", s.handleRevokeAccess)
	handle("POST "+student+"/consents", s.handleRecordConsent)
	handle("GET "+org+"/consent-form", s.handleConsentForm)
	handle("GET "+org+"/exports/learning", s.handleExport)
	handle("GET /v1/student-import-template", s.handleImportTemplate)
	handle("POST "+org+"/student-imports/preview", s.handlePreviewImport)
	handle("POST "+org+"/student-imports", s.handleImport)
	handle("GET /v1/class-import-template", s.handleClassImportTemplate)
	handle("POST "+org+"/class-imports/preview", s.handlePreviewClassImport)
	handle("POST "+org+"/class-imports", s.handleImportClasses)
	handle("GET "+org+"/class-options", s.handleClassOptions)
	handle("GET "+org+"/classes", s.handleListClasses)
	handle("POST "+org+"/classes", s.handleCreateClass)
	handle("GET "+class, s.handleGetClass)
	handle("PATCH "+class, s.handleUpdateClass)
	handle("PUT "+class+"/schedule", s.handleSetSchedule)
	handle("POST "+class+"/end", s.handleEndClass)
	handle("POST "+class+"/sessions", s.handleAddSession)
	handle("POST "+class+"/enrollments", s.handleEnroll)
	handle("POST "+class+"/enrollments/{enrollmentId}/changes", s.handleChangeEnrollment)
	handle("GET "+org+"/sessions", s.handleListSessions)
	handle("PATCH "+session, s.handleMoveSession)
	handle("POST "+session+"/cancel", s.handleCancelSession)
	handle("POST "+org+"/session-cancellations", s.handleCancelSessions)
	handle("PUT "+session+"/teachers", s.handleSetSessionTeachers)
	handle("GET "+session+"/attendance", s.handleGetAttendance)
	handle("POST "+session+"/attendance", s.handleMarkAttendance)
	handle("PUT "+session+"/attendance/{studentId}/makeup", s.handleBookMakeup)
	handle("DELETE "+session+"/attendance/{studentId}/makeup", s.handleCancelMakeup)
	handle("DELETE "+session+"/attendance/{studentId}/dropped-makeup", s.handleDismissDropped)
	handle("GET "+org+"/owed-makeups", s.handleListOwedMakeups)
	mux.Handle("POST /v1/guardian-invitations/lookup", httpapi.Handle(s.Logger, s.handleLookupGuardianInvitation))
	handle("POST /v1/guardian-invitations/accept", s.handleAcceptGuardianInvitation)
	handle("GET /v1/children", s.handleListChildren)
	handle("GET "+org+"/children/{studentId}/sessions", s.handleListChildSessions)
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

// sendOne answers with what read finds under the ID called name in the path.
func sendOne[T any](s *Service, w http.ResponseWriter, r *http.Request, name string, permission identity.Permission,
	read func(context.Context, pgx.Tx, identity.Member, uuid.UUID) (T, error),
) error {
	id, err := pathID(r, name)
	if err != nil {
		return err
	}

	var found T

	if err := s.inOrg(r, permission, func(tx pgx.Tx, member identity.Member) error {
		found, err = read(r.Context(), tx, member, id)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, found)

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
