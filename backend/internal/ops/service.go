package ops

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/viettechno/vietedu/backend/internal/finance"
	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/passwords"
	"github.com/viettechno/vietedu/backend/internal/platform/ratelimit"
)

// Permission is something a member of VietClass's staff may do. The codes are in
// ops.permissions; those that nothing here checks belong to later releases.
type Permission string

// The permissions of the pages there are so far.
const (
	StaffManage         Permission = "staff.manage"
	GroupManage         Permission = "group.manage"
	OrganizationView    Permission = "organization.view"
	OrganizationSuspend Permission = "organization.suspend"
	SupportLearning     Permission = "support.view_learning"
	SupportFinance      Permission = "support.view_finance"
	SubscriptionManage  Permission = "subscription.manage"
	AuditView           Permission = "audit.view"
)

const (
	fieldEmail       = "email"
	fieldDisplayName = "display_name"
	fieldName        = "name"
	fieldReason      = "reason"
	fieldCode        = "code"
	fieldGroups      = "group_ids"
	fieldScope       = "scope"

	sqlInsufficientPrivilege = "42501"
	sqlCheckViolation        = "23514"
	sqlForeignKeyViolation   = "23503"
	sqlUniqueViolation       = "23505"
)

var (
	errLastAdmin     = &httpapi.Error{Status: http.StatusConflict, Code: "last_admin"}
	errAccessClosed  = &httpapi.Error{Status: http.StatusForbidden, Code: "access_closed"}
	errReasonTooFew  = &httpapi.Error{Status: http.StatusBadRequest, Code: "reason_too_short", Field: fieldReason}
	errInvalidChoice = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_choice"}
)

// Options is what the service needs from outside.
type Options struct {
	DB      *db.DB // from db.OpenOps
	Logger  *slog.Logger
	Finance *finance.Service
	// PublicURL is the admin site's address, without a trailing slash.
	PublicURL string
	// TOTPKey is an AES-256 key.
	TOTPKey []byte
	// Now is time.Now outside of tests.
	Now func() time.Time
}

// Service is the server of VietClass's internal admin site.
type Service struct {
	Options

	hasher passwords.Hasher
	// decoy is checked when an email has no account, so that the answer takes as
	// long as for a wrong password.
	decoy  string
	sealer cipher.AEAD
	limits limits
}

type limits struct {
	login, loginByIP, loginByEmail *ratelimit.Limiter
	wrongCode                      *ratelimit.Limiter // per account, with the right password
	setup                          *ratelimit.Limiter // per IP
}

// New returns the service.
func New(ctx context.Context, options Options) (*Service, error) {
	if options.Now == nil {
		options.Now = time.Now
	}

	sealer, err := newSealer(options.TOTPKey)
	if err != nil {
		return nil, err
	}

	limit := func(attempts int, window time.Duration) *ratelimit.Limiter {
		return ratelimit.New(attempts, window, options.Now)
	}

	service := &Service{Options: options, hasher: passwords.NewHasher(), sealer: sealer, limits: limits{
		login:     limit(10, 15*time.Minute),
		loginByIP: limit(50, 15*time.Minute),
		// Reaching it locks the owner out too, so it only slows down guessing that
		// is spread over many addresses. The two-step code stops what gets through.
		loginByEmail: limit(200, 15*time.Minute),
		// Only someone with the password gets here, so strangers cannot use it to
		// lock anyone out. At this pace, guessing a code takes years.
		wrongCode: limit(10, time.Hour),
		setup:     limit(30, 15*time.Minute),
	}}

	service.decoy, err = service.hasher.Hash(ctx, rand.Text())

	return service, err
}

// Register adds the module's routes.
func (s *Service) Register(mux *http.ServeMux) {
	handle := func(pattern string, h handler) { mux.Handle(pattern, httpapi.Handle(s.Logger, h)) }

	handle("POST /v1/auth/login", s.handleLogin)
	handle("POST /v1/auth/logout", s.handleLogout)
	handle("POST /v1/setup/lookup", s.handleLookupSetup)
	handle("POST /v1/setup", s.handleSetup)
	handle("GET /v1/me", s.signedIn(s.handleMe))
	handle("GET /v1/staff", s.signedIn(s.handleListStaff))
	handle("POST /v1/staff", s.signedIn(s.handleCreateStaff))
	handle("PATCH /v1/staff/{staffId}", s.signedIn(s.handleUpdateStaff))
	handle("POST /v1/staff/{staffId}/setup-link", s.signedIn(s.handleNewLink))
	handle("GET /v1/groups", s.signedIn(s.handleListGroups))
	handle("POST /v1/groups", s.signedIn(s.handleCreateGroup))
	handle("PUT /v1/groups/{groupId}/members/{staffId}", s.signedIn(s.handleAddMember))
	handle("DELETE /v1/groups/{groupId}/members/{staffId}", s.signedIn(s.handleRemoveMember))
	handle("PUT /v1/groups/{groupId}/roles/{roleId}", s.signedIn(s.handleAddRole))
	handle("DELETE /v1/groups/{groupId}/roles/{roleId}", s.signedIn(s.handleRemoveRole))
	handle("GET /v1/organizations", s.signedIn(s.handleListOrganizations))
	handle("GET /v1/organizations/{organizationId}", s.signedIn(s.handleGetOrganization))
	handle("PUT /v1/organizations/{organizationId}/suspension", s.signedIn(s.handleSuspend))
	handle("GET /v1/plans", s.signedIn(s.handleListPlans))
	handle("GET /v1/subscriptions", s.signedIn(s.handleListSubscriptions))
	handle("GET /v1/organizations/{organizationId}/periods", s.signedIn(s.handleListPeriods))
	handle("POST /v1/organizations/{organizationId}/periods", s.signedIn(s.handleAddPeriod))
	handle("POST /v1/organizations/{organizationId}/periods/{periodId}/stop", s.signedIn(s.handleStopPeriod))
	handle("POST /v1/organizations/{organizationId}/support-accesses", s.signedIn(s.handleOpenAccess))
	handle("GET /v1/support-accesses/{accessId}", s.signedIn(s.handleGetAccess))
	handle("POST /v1/support-accesses/{accessId}/close", s.signedIn(s.handleCloseAccess))
	handle("GET /v1/support-accesses/{accessId}/classes", s.signedIn(s.handleSupportClasses))
	handle("GET /v1/support-accesses/{accessId}/classes/{classId}", s.signedIn(s.handleSupportClass))
	handle("GET /v1/support-accesses/{accessId}/sessions/{sessionId}", s.signedIn(s.handleSupportSession))
	handle("GET /v1/support-accesses/{accessId}/students", s.signedIn(s.handleSupportStudents))
	handle("GET /v1/support-accesses/{accessId}/students/{studentId}", s.signedIn(s.handleSupportStudent))
	handle("GET /v1/audit-logs", s.signedIn(s.handleListAudit))
}

type handler = func(http.ResponseWriter, *http.Request) error

type staffKey struct{}

// currentStaff returns who is signed in, for handlers wrapped in signedIn.
func currentStaff(ctx context.Context) staffUser {
	staff, _ := ctx.Value(staffKey{}).(staffUser)

	return staff
}

func (s *Service) signedIn(next handler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		staff, err := s.sessionStaff(r)
		if err != nil {
			return err
		}

		return next(w, r.WithContext(context.WithValue(r.Context(), staffKey{}, staff)))
	}
}

// answer runs fn in a transaction of whoever is signed in, if they have one of
// permissions, and sends what it returns once that is committed. The database
// reads the permissions anew, so losing one takes effect at the next request.
func answer[T any](s *Service, w http.ResponseWriter, r *http.Request, status int, permissions []Permission,
	fn func(ctx context.Context, tx pgx.Tx) (T, error),
) error {
	ctx := r.Context()

	var found T

	if err := s.DB.InStaff(ctx, currentStaff(ctx).ID, func(tx pgx.Tx) error {
		if err := authorize(ctx, tx, permissions...); err != nil {
			return err
		}

		var err error

		found, err = fn(ctx, tx)

		return err
	}); err != nil {
		return refusal(err)
	}

	if status == http.StatusNoContent {
		w.WriteHeader(status)
	} else {
		httpapi.WriteJSON(w, status, found)
	}

	return nil
}

// authorize refuses the staff of the transaction unless they have one of permissions.
func authorize(ctx context.Context, tx pgx.Tx, permissions ...Permission) error {
	var allowed bool
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(bool_or(ops.has_permission(ops.current_staff(), p)), false) FROM unnest($1::text[]) p`,
		permissions).Scan(&allowed); err != nil {
		return fmt.Errorf("read permissions: %w", err)
	}

	if !allowed {
		return httpapi.ErrForbidden
	}

	return nil
}

// refusal turns what the database itself refuses into an answer. The policies of
// the ops schema stop anyone from granting more than they have, and a trigger
// keeps one system administrator.
func refusal(err error) error {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)

	switch {
	case !ok:
		return err
	case pgErr.Code == sqlInsufficientPrivilege:
		return httpapi.ErrForbidden
	case pgErr.Code == sqlCheckViolation && pgErr.ConstraintName == "":
		return errLastAdmin
	case pgErr.Code == sqlForeignKeyViolation:
		return httpapi.ErrNotFound
	default:
		return err
	}
}

// violates reports whether err is the unique constraint called name.
func violates(err error, name string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)

	return ok && pgErr.Code == sqlUniqueViolation && pgErr.ConstraintName == name
}

// pathID reads a UUID from the path. A malformed one names nothing.
func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, httpapi.ErrNotFound
	}

	return id, nil
}

func (s *Service) secure() bool { return strings.HasPrefix(s.PublicURL, "https://") }

// cookieName differs from that of the centers' app: on a developer's machine
// both are on one host, and cookies do not tell ports apart.
func (s *Service) cookieName() string {
	if s.secure() {
		return "__Host-staff-session"
	}

	return "staff-session"
}

func (s *Service) setCookie(w http.ResponseWriter, token string, life time.Duration) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is off only for http://, on a developer's machine.
		Name: s.cookieName(), Value: token, Path: "/", MaxAge: int(life.Seconds()),
		Secure: s.secure(), HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}
