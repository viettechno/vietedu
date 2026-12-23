package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/ratelimit"
)

type userKey struct{}

// CurrentUser returns who is signed in. It is set for every handler wrapped in
// Service.SignedIn.
func CurrentUser(ctx context.Context) User {
	user, _ := ctx.Value(userKey{}).(User)

	return user
}

// Handler answers a request, or returns an error for httpapi.Handle.
type Handler = func(http.ResponseWriter, *http.Request) error

// SignedIn refuses requests without a valid session. It says who is asking, not
// what they may do: for that, call Authorize in the transaction.
func (s *Service) SignedIn(next Handler) Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		user, err := s.sessionUser(w, r)
		if err != nil {
			return err
		}

		return next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	}
}

// Register adds the module's routes.
func (s *Service) Register(mux *http.ServeMux) {
	handle := func(pattern string, h Handler) { mux.Handle(pattern, httpapi.Handle(s.Logger, h)) }

	handle("POST /v1/auth/register", s.perIP(s.limits.register, s.handleRegister))
	handle("POST /v1/auth/login", s.handleLogin)
	handle("POST /v1/auth/logout", s.handleLogout)
	handle("POST /v1/auth/password/forgot", s.perIP(s.limits.link, s.handleForgotPassword))
	handle("POST /v1/auth/password/reset", s.perIP(s.limits.link, s.handleResetPassword))
	handle("POST /v1/auth/email/verify", s.perIP(s.limits.link, s.SignedIn(s.handleVerifyEmail)))
	handle("POST /v1/auth/email/resend", s.SignedIn(s.handleResendVerification))
	handle("GET /v1/me", s.SignedIn(s.handleMe))
	handle("POST /v1/organizations", s.SignedIn(s.handleCreateOrganization))
	handle("PATCH /v1/organizations/{organizationId}", s.SignedIn(s.handleUpdateOrganization))
	handle("GET /v1/organizations/{organizationId}/staff", s.SignedIn(s.handleListStaff))
	handle("PATCH /v1/organizations/{organizationId}/staff/{membershipId}", s.SignedIn(s.handleUpdateStaff))
	handle("POST /v1/organizations/{organizationId}/invitations", s.SignedIn(s.handleInvite))
	handle("DELETE /v1/organizations/{organizationId}/invitations/{invitationId}", s.SignedIn(s.handleRevokeInvitation))
	handle("POST /v1/invitations/lookup", s.perIP(s.limits.link, s.handleLookupInvitation))
	handle("POST /v1/invitations/accept", s.perIP(s.limits.link, s.handleAccept))
}

func (s *Service) perIP(limiter *ratelimit.Limiter, next Handler) Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		if !limiter.Allow(httpapi.ClientIP(r)) {
			return httpapi.ErrTooManyAttempts
		}

		return next(w, r)
	}
}

// cookieName has the __Host- prefix under HTTPS, so that no other subdomain can
// set the cookie. Browsers refuse the prefix over plain HTTP, as on a
// developer's machine.
func (s *Service) cookieName() string {
	if s.secure() {
		return "__Host-session"
	}

	return "session"
}

func (s *Service) secure() bool { return strings.HasPrefix(s.PublicURL, "https://") }

func (s *Service) setCookie(w http.ResponseWriter, token string, life time.Duration) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is off only for http://, on a developer's machine.
		Name: s.cookieName(), Value: token, Path: "/", MaxAge: int(life.Seconds()),
		Secure: s.secure(), HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Service) sessionUser(w http.ResponseWriter, r *http.Request) (User, error) {
	cookie, err := r.Cookie(s.cookieName())
	if err != nil {
		return User{}, httpapi.ErrUnauthenticated
	}

	user, renewed, err := s.findSession(r.Context(), cookie.Value)
	if err != nil {
		return User{}, err
	}

	if renewed {
		s.setCookie(w, cookie.Value, sessionLife)
	}

	return user, nil
}

func (s *Service) writeMe(w http.ResponseWriter, r *http.Request, status int, user User, session string) error {
	// First: the session exists, so a failure below must not lose it.
	if session != "" {
		s.setCookie(w, session, sessionLife)
	}

	memberships, err := s.memberships(r.Context(), user.ID)
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, status, me{User: user, Memberships: memberships})

	return nil
}

func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[registration](w, r)
	if err != nil {
		return err
	}

	user, session, err := s.register(r.Context(), request)
	if err != nil {
		return err
	}

	return s.writeMe(w, r, http.StatusCreated, user, session)
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}](w, r)
	if err != nil {
		return err
	}

	user, session, err := s.login(r.Context(), request.Email, request.Password, httpapi.ClientIP(r))
	if err != nil {
		return err
	}

	return s.writeMe(w, r, http.StatusOK, user, session)
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(s.cookieName()); err == nil {
		if err := s.logout(r.Context(), cookie.Value); err != nil {
			return err
		}
	}

	s.setCookie(w, "", -time.Second)
	w.WriteHeader(http.StatusNoContent)

	return nil
}

type linkToken struct {
	Token string `json:"token"`
}

func (s *Service) handleForgotPassword(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[struct {
		Email string `json:"email"`
	}](w, r)
	if err != nil {
		return err
	}

	if err := s.forgotPassword(r.Context(), request.Email); err != nil {
		return err
	}

	w.WriteHeader(http.StatusAccepted)

	return nil
}

func (s *Service) handleResetPassword(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}](w, r)
	if err != nil {
		return err
	}

	if err := s.resetPassword(r.Context(), request.Token, request.Password, httpapi.ClientIP(r)); err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}

func (s *Service) handleVerifyEmail(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[linkToken](w, r)
	if err != nil {
		return err
	}

	if err := s.verifyEmail(r.Context(), CurrentUser(r.Context()), request.Token); err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}

func (s *Service) handleResendVerification(w http.ResponseWriter, r *http.Request) error {
	if err := s.resendVerification(r.Context(), CurrentUser(r.Context())); err != nil {
		return err
	}

	w.WriteHeader(http.StatusAccepted)

	return nil
}

func (s *Service) handleMe(w http.ResponseWriter, r *http.Request) error {
	return s.writeMe(w, r, http.StatusOK, CurrentUser(r.Context()), "")
}

func (s *Service) handleCreateOrganization(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[newOrganization](w, r)
	if err != nil {
		return err
	}

	created, err := s.createOrganization(r.Context(), CurrentUser(r.Context()), request)
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusCreated, created)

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

func (s *Service) handleUpdateOrganization(w http.ResponseWriter, r *http.Request) error {
	orgID, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[organizationChange](w, r)
	if err != nil {
		return err
	}

	updated, err := s.updateOrganization(r.Context(), CurrentUser(r.Context()), orgID, request)
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, updated)

	return nil
}

func (s *Service) handleListStaff(w http.ResponseWriter, r *http.Request) error {
	orgID, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	list, err := s.listStaff(r.Context(), CurrentUser(r.Context()), orgID)
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, list)

	return nil
}

func (s *Service) handleUpdateStaff(w http.ResponseWriter, r *http.Request) error {
	orgID, orgErr := pathID(r, "organizationId")
	id, idErr := pathID(r, "membershipId")

	if err := errors.Join(orgErr, idErr); err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[staffChange](w, r)
	if err != nil {
		return err
	}

	updated, err := s.updateStaff(r.Context(), CurrentUser(r.Context()), orgID, id, request)
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, updated)

	return nil
}

func (s *Service) handleInvite(w http.ResponseWriter, r *http.Request) error {
	orgID, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[newInvitation](w, r)
	if err != nil {
		return err
	}

	created, err := s.invite(r.Context(), CurrentUser(r.Context()), orgID, request)
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusCreated, created)

	return nil
}

func (s *Service) handleRevokeInvitation(w http.ResponseWriter, r *http.Request) error {
	orgID, orgErr := pathID(r, "organizationId")
	id, idErr := pathID(r, "invitationId")

	if err := errors.Join(orgErr, idErr); err != nil {
		return err
	}

	if err := s.revokeInvitation(r.Context(), CurrentUser(r.Context()), orgID, id); err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}

func (s *Service) handleLookupInvitation(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[linkToken](w, r)
	if err != nil {
		return err
	}

	found, err := s.lookupInvitation(r.Context(), request.Token)
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, found)

	return nil
}

func (s *Service) handleAccept(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[acceptance](w, r)
	if err != nil {
		return err
	}

	var current *User

	switch user, err := s.sessionUser(w, r); {
	case err == nil:
		current = &user
	case !errors.Is(err, httpapi.ErrUnauthenticated):
		return err
	}

	user, session, err := s.accept(r.Context(), current, request)
	if err != nil {
		return err
	}

	return s.writeMe(w, r, http.StatusOK, user, session)
}
