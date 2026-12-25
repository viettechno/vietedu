package ops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/passwords"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	// A working day. Sessions are not extended: these accounts open the data of
	// every center.
	sessionLife = 12 * time.Hour
	linkLife    = 3 * 24 * time.Hour
	setupPath   = "/thiet-lap"
)

var (
	errWrongCredentials = &httpapi.Error{Status: http.StatusUnauthorized, Code: "wrong_credentials"}
	// errCodeRefused is answered as errWrongCredentials; only the log tells that the
	// password was right. It must not match errWrongCredentials.
	errCodeRefused = errors.New("two-step code refused")
	errWrongCode   = &httpapi.Error{Status: http.StatusBadRequest, Code: "wrong_code", Field: fieldCode}
	errLinkInvalid = &httpapi.Error{Status: http.StatusNotFound, Code: "link_invalid"}
)

// staffUser is a signed-in member of VietClass's staff.
type staffUser struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
}

type me struct {
	Staff       staffUser       `json:"staff"`
	Permissions []Permission    `json:"permissions"`
	Accesses    []supportAccess `json:"accesses"`
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}](w, r)
	if err != nil {
		return err
	}

	staffID, session, err := s.login(r.Context(), request.Email, request.Password, cleanCode(request.Code), httpapi.ClientIP(r))
	if err != nil {
		return err
	}

	return s.writeMe(w, r, staffID, session)
}

// cleanCode drops the space that authenticator apps show in the middle.
func cleanCode(code string) string { return strings.Join(strings.Fields(code), "") }

// credentials is what someone has to know and hold to sign in.
type credentials struct {
	staffID uuid.UUID
	hash    *string
	sealed  []byte
}

// login answers every failure alike, and does not say which of the three was wrong.
func (s *Service) login(ctx context.Context, email, password, code, ip string) (uuid.UUID, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	if !s.limits.loginByIP.Allow(ip) {
		return uuid.Nil, "", httpapi.ErrTooManyAttempts
	}

	// Before the limits below, which keep the email in memory.
	if len(email) > textinput.MaxEmail || len(password) > passwords.MaxBytes || strings.ContainsRune(email, 0) {
		return uuid.Nil, "", errWrongCredentials
	}

	key := ip + " " + email
	if !s.limits.login.Allow(key) || !s.limits.loginByEmail.Allow(email) {
		return uuid.Nil, "", httpapi.ErrTooManyAttempts
	}

	staffID, session, err := s.openSession(ctx, email, password, code)
	codeRefused := errors.Is(err, errCodeRefused)

	if codeRefused || errors.Is(err, errWrongCredentials) {
		if failed := s.recordFailure(ctx, staffID, codeRefused); failed != nil {
			return uuid.Nil, "", failed
		}

		return uuid.Nil, "", errWrongCredentials
	}

	if err != nil {
		return uuid.Nil, "", err
	}

	s.limits.login.Reset(key)
	s.limits.wrongCode.Reset(staffID.String())

	return staffID, session, nil
}

// openSession checks who it is and starts their session. The staff ID is set, if
// there is one, even when something is wrong.
func (s *Service) openSession(ctx context.Context, email, password, code string) (uuid.UUID, string, error) {
	known, step, err := s.checkCredentials(ctx, email, password, code)
	if err != nil {
		return known.staffID, "", err
	}

	var session string

	err = s.DB.InStaff(ctx, known.staffID, func(tx pgx.Tx) error {
		// Everything is checked again under a lock on the row: a code works once, and
		// a session must not outlive a reset or a lockout that happens meanwhile.
		tag, err := tx.Exec(ctx, `
			UPDATE ops.staff_users SET totp_last_step = $4
			WHERE id = $1 AND password_hash = $2 AND totp_secret_encrypted = $3 AND disabled_at IS NULL
			  AND coalesce(totp_last_step < $4, true)`, known.staffID, known.hash, known.sealed, step)
		if err != nil {
			return fmt.Errorf("use two-step code: %w", err)
		}

		if tag.RowsAffected() == 0 {
			return errCodeRefused
		}

		session, err = s.startSession(ctx, tx, known.staffID)

		return err
	})

	return known.staffID, session, err
}

// checkCredentials returns the period of the two-step code when all is right.
// The staff ID is set, if there is one, even when something is wrong.
func (s *Service) checkCredentials(ctx context.Context, email, password, code string) (credentials, int64, error) {
	var found credentials

	err := s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, password_hash, totp_secret_encrypted FROM ops.staff_users
			WHERE lower(email) = $1 AND disabled_at IS NULL`, email).Scan(&found.staffID, &found.hash, &found.sealed)
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return found, 0, fmt.Errorf("find staff: %w", err)
	}

	stored := &s.decoy
	usable := found.hash != nil && found.sealed != nil

	if usable {
		stored = found.hash
	}

	matches, err := s.hasher.Matches(ctx, password, *stored)
	if err != nil {
		return found, 0, err
	}

	if !usable || !matches {
		return found, 0, errWrongCredentials
	}

	// The answer does not tell that this limit was reached: it would confirm the password.
	if !s.limits.wrongCode.Allow(found.staffID.String()) {
		return found, 0, errCodeRefused
	}

	secret, err := s.unseal(found.sealed, found.staffID)
	if err != nil {
		return found, 0, err
	}

	step, ok := matchTOTP(secret, code, s.Now())
	if !ok {
		return found, 0, errCodeRefused
	}

	return found, step, nil
}

// recordFailure logs a failed sign-in, for an unknown email too, so that the
// time it takes does not tell which emails have an account. A right password with
// a wrong code is worth a look: somebody else may know the password.
func (s *Service) recordFailure(ctx context.Context, staffID uuid.UUID, passwordRight bool) error {
	e := entry{action: "staff.login_failed", details: map[string]any{"password_right": passwordRight}}
	if staffID != uuid.Nil {
		e.entityType, e.entity = entityStaff, &staffID
	}

	return s.DB.Unscoped(ctx, func(tx pgx.Tx) error { return record(ctx, tx, e) })
}

func (s *Service) startSession(ctx context.Context, tx pgx.Tx, staffID uuid.UUID) (string, error) {
	token, hash := identity.NewToken()

	if _, err := tx.Exec(ctx, `INSERT INTO ops.staff_sessions (token_hash, staff_id, expires_at) VALUES ($1, $2, $3)`,
		hash, staffID, s.Now().Add(sessionLife)); err != nil {
		return "", fmt.Errorf("start staff session: %w", err)
	}

	return token, record(ctx, tx, entry{action: "staff.login"})
}

func (s *Service) sessionStaff(r *http.Request) (staffUser, error) {
	cookie, err := r.Cookie(s.cookieName())
	if err != nil {
		return staffUser{}, httpapi.ErrUnauthenticated
	}

	var staff staffUser

	err = s.DB.Unscoped(r.Context(), func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `
			SELECT u.id, u.email, u.display_name FROM ops.staff_sessions a JOIN ops.staff_users u ON u.id = a.staff_id
			WHERE a.token_hash = $1 AND a.revoked_at IS NULL AND a.expires_at > $2 AND u.disabled_at IS NULL`,
			identity.HashToken(cookie.Value), s.Now()).Scan(&staff.ID, &staff.Email, &staff.DisplayName)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return staffUser{}, httpapi.ErrUnauthenticated
	}

	if err != nil {
		return staffUser{}, fmt.Errorf("find staff session: %w", err)
	}

	return staff, nil
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) error {
	staff, err := s.sessionStaff(r)

	switch {
	case err == nil:
		cookie, _ := r.Cookie(s.cookieName())

		if err := s.DB.InStaff(r.Context(), staff.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(r.Context(), `UPDATE ops.staff_sessions SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`,
				identity.HashToken(cookie.Value))

			return err
		}); err != nil {
			return fmt.Errorf("end staff session: %w", err)
		}
	case !errors.Is(err, httpapi.ErrUnauthenticated):
		return err
	}

	s.setCookie(w, "", -time.Second)
	w.WriteHeader(http.StatusNoContent)

	return nil
}

func (s *Service) handleMe(w http.ResponseWriter, r *http.Request) error {
	return s.writeMe(w, r, currentStaff(r.Context()).ID, "")
}

func (s *Service) writeMe(w http.ResponseWriter, r *http.Request, staffID uuid.UUID, session string) error {
	// First: the session exists, so a failure below must not lose it.
	if session != "" {
		s.setCookie(w, session, sessionLife)
	}

	ctx := r.Context()
	view := me{}

	if err := s.DB.InStaff(ctx, staffID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT id, email, display_name, ARRAY(SELECT code FROM ops.permissions WHERE ops.has_permission(u.id, code) ORDER BY 1)
			FROM ops.staff_users u WHERE id = $1`, staffID).
			Scan(&view.Staff.ID, &view.Staff.Email, &view.Staff.DisplayName, &view.Permissions); err != nil {
			return fmt.Errorf("read staff: %w", err)
		}

		var err error

		view.Accesses, err = openAccesses(ctx, tx, nil)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, view)

	return nil
}

// lockStaff makes changes of one person's links and login wait for each other, so
// that two links made at once do not both work. NO KEY lets others log what this
// person does meanwhile; otherwise two people changing each other would deadlock.
func lockStaff(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT FROM ops.staff_users WHERE id = $1 FOR NO KEY UPDATE`, id); err != nil {
		return fmt.Errorf("lock staff: %w", err)
	}

	return nil
}

func endLinks(ctx context.Context, tx pgx.Tx, staffID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `UPDATE ops.staff_links SET ended_at = now() WHERE staff_id = $1 AND ended_at IS NULL`,
		staffID); err != nil {
		return fmt.Errorf("end setup links: %w", err)
	}

	return nil
}

// newLink replaces the setup links of a member of staff with a new one, in a
// transaction whose actor may manage them, and which has locked an existing one.
func (s *Service) newLink(ctx context.Context, tx pgx.Tx, staffID uuid.UUID) (setupLink, error) {
	if err := endLinks(ctx, tx, staffID); err != nil {
		return setupLink{}, err
	}

	token, hash := identity.NewToken()
	expires := s.Now().Add(linkLife)

	if _, err := tx.Exec(ctx, `
		INSERT INTO ops.staff_links (token_hash, staff_id, created_by, expires_at) VALUES ($1, $2, ops.current_staff(), $3)`,
		hash, staffID, expires); err != nil {
		return setupLink{}, fmt.Errorf("insert setup link: %w", err)
	}

	return setupLink{Link: setupURL(s.PublicURL, token), ExpiresAt: expires}, nil
}

// setupURL puts the token behind #, which browsers never send: it stays out of
// server logs and Referer headers.
func setupURL(site, token string) string { return site + setupPath + "#" + token }

type setupLink struct {
	Link      string    `json:"link"`
	ExpiresAt time.Time `json:"expires_at"`
}

// pendingSetup is a setup link that still works, and whose it is.
type pendingSetup struct {
	staffID            uuid.UUID
	email, displayName string
	sealed             []byte
}

// mayStillSetUp holds for a setup link l whose creator could make it now.
const mayStillSetUp = `(l.created_by IS NULL
	OR (ops.has_permission(l.created_by, 'staff.manage') AND ops.covers_staff(l.created_by, l.staff_id)))`

// findSetup returns errLinkInvalid for a link that was used or replaced, has
// expired, or whose creator could not make it any more: whoever made a link for a
// newcomer must not get into the account once it has more permissions than their own.
func (s *Service) findSetup(ctx context.Context, token string) (pendingSetup, error) {
	var found pendingSetup

	err := s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT u.id, u.email, u.display_name, l.totp_secret_encrypted
			FROM ops.staff_links l JOIN ops.staff_users u ON u.id = l.staff_id
			WHERE l.token_hash = $1 AND l.ended_at IS NULL AND l.expires_at > $2 AND u.disabled_at IS NULL AND `+mayStillSetUp,
			identity.HashToken(token), s.Now()).Scan(&found.staffID, &found.email, &found.displayName, &found.sealed)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return found, errLinkInvalid
	}

	if err != nil {
		return found, fmt.Errorf("find setup link: %w", err)
	}

	return found, nil
}

type setupPreview struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Secret      string `json:"secret"`
	QRImage     []byte `json:"qr_png"` // JSON holds it as base64
}

// handleLookupSetup makes a new two-step secret each time. If whoever made the
// link opens it too, the secret they saw is not the one that gets confirmed.
func (s *Service) handleLookupSetup(w http.ResponseWriter, r *http.Request) error {
	request, err := s.readSetup(w, r)
	if err != nil {
		return err
	}

	ctx := r.Context()

	found, err := s.findSetup(ctx, request.Token)
	if err != nil {
		return err
	}

	secret := newTOTPSecret()

	image, err := totpImage(secret, found.email)
	if err != nil {
		return err
	}

	if err := s.DB.InStaff(ctx, found.staffID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE ops.staff_links SET totp_secret_encrypted = $2 WHERE token_hash = $1 AND ended_at IS NULL`,
			identity.HashToken(request.Token), s.seal(secret, found.staffID))

		return err
	}); err != nil {
		return fmt.Errorf("store two-step secret: %w", err)
	}

	httpapi.WriteJSON(w, http.StatusOK, setupPreview{found.email, found.displayName, showSecret(secret), image})

	return nil
}

type setupRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (s *Service) readSetup(w http.ResponseWriter, r *http.Request) (setupRequest, error) {
	if !s.limits.setup.Allow(httpapi.ClientIP(r)) {
		return setupRequest{}, httpapi.ErrTooManyAttempts
	}

	return httpapi.ReadJSON[setupRequest](w, r)
}

func (s *Service) handleSetup(w http.ResponseWriter, r *http.Request) error {
	request, err := s.readSetup(w, r)
	if err != nil {
		return err
	}

	ctx := r.Context()

	found, err := s.findSetup(ctx, request.Token)
	if err != nil {
		return err
	}

	if strings.EqualFold(request.Password, found.email) {
		return passwords.ErrWeak
	}

	if err := passwords.Check(request.Password); err != nil {
		return err
	}

	if found.sealed == nil {
		return errWrongCode
	}

	secret, err := s.unseal(found.sealed, found.staffID)
	if err != nil {
		return err
	}

	step, ok := matchTOTP(secret, cleanCode(request.Code), s.Now())
	if !ok {
		return errWrongCode
	}

	hash, err := s.hasher.Hash(ctx, request.Password)
	if err != nil {
		return err
	}

	session, err := s.finishSetup(ctx, found, identity.HashToken(request.Token), hash, step)
	if err != nil {
		return err
	}

	s.limits.wrongCode.Reset(found.staffID.String())

	return s.writeMe(w, r, found.staffID, session)
}

func (s *Service) finishSetup(ctx context.Context, found pendingSetup, token []byte, hash string, step int64) (string, error) {
	var session string

	err := s.DB.InStaff(ctx, found.staffID, func(tx pgx.Tx) error {
		if err := lockStaff(ctx, tx, found.staffID); err != nil {
			return err
		}

		// The secret too: if the link was opened again meanwhile, the code is for an old one.
		// And hashing the password took a while, so its creator is checked again.
		tag, err := tx.Exec(ctx, `
			UPDATE ops.staff_links l SET ended_at = now()
			WHERE token_hash = $1 AND ended_at IS NULL AND totp_secret_encrypted = $2 AND `+mayStillSetUp, token, found.sealed)
		if err != nil {
			return fmt.Errorf("use setup link: %w", err)
		}

		if tag.RowsAffected() == 0 {
			return errLinkInvalid
		}

		if err := endLinks(ctx, tx, found.staffID); err != nil {
			return err
		}

		// Whoever knew the old password, or holds the old phone, is out.
		if _, err := tx.Exec(ctx, `UPDATE ops.staff_sessions SET revoked_at = now() WHERE staff_id = $1 AND revoked_at IS NULL`,
			found.staffID); err != nil {
			return fmt.Errorf("end staff sessions: %w", err)
		}

		if tag, err = tx.Exec(ctx, `
			UPDATE ops.staff_users SET password_hash = $2, totp_secret_encrypted = $3, totp_confirmed_at = now(), totp_last_step = $4
			WHERE id = $1 AND disabled_at IS NULL`, found.staffID, hash, found.sealed, step); err != nil {
			return fmt.Errorf("store staff credentials: %w", err)
		}

		if tag.RowsAffected() == 0 {
			return errLinkInvalid
		}

		if err := record(ctx, tx, entry{action: "staff.setup", entityType: entityStaff, entity: &found.staffID}); err != nil {
			return err
		}

		session, err = s.startSession(ctx, tx, found.staffID)

		return err
	})

	return session, err
}
