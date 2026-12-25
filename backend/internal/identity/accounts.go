package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/passwords"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	// A session is extended while it is in use, so teachers stay signed in.
	sessionLife  = 30 * 24 * time.Hour
	sessionRenew = sessionLife / 2

	resetLife  = time.Hour
	verifyLife = 3 * 24 * time.Hour

	purposeVerify = "VERIFY_EMAIL"
	purposeReset  = "RESET_PASSWORD"
)

var (
	errWrongCredentials = &httpapi.Error{Status: http.StatusUnauthorized, Code: "wrong_credentials"}
	errEmailTaken       = &httpapi.Error{Status: http.StatusConflict, Code: "email_taken", Field: fieldEmail}
	errLinkInvalid      = &httpapi.Error{Status: http.StatusNotFound, Code: "link_invalid"}
	errEmailUnavailable = &httpapi.Error{Status: http.StatusServiceUnavailable, Code: "email_unavailable"}
)

// User is a signed-in person.
type User struct {
	ID            uuid.UUID `json:"id"`
	Email         string    `json:"email"`
	DisplayName   string    `json:"display_name"`
	EmailVerified bool      `json:"email_verified"`
}

// Membership is an organization a user works in, as the client sees it.
type Membership struct {
	OrganizationID   uuid.UUID    `json:"organization_id"`
	OrganizationName string       `json:"organization_name"`
	OrganizationKind string       `json:"organization_kind"`
	Suspended        bool         `json:"suspended"`
	Role             Role         `json:"role"`
	Permissions      []Permission `json:"permissions"`
}

type me struct {
	User        User         `json:"user"`
	Memberships []Membership `json:"memberships"`
}

type registration struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func (r *registration) clean() error {
	var err error

	if r.DisplayName, err = textinput.Name(fieldDisplayName, r.DisplayName); err != nil {
		return err
	}

	if r.Email, err = textinput.Email(fieldEmail, r.Email); err != nil {
		return err
	}

	if strings.EqualFold(r.Password, r.Email) {
		return passwords.ErrWeak
	}

	return passwords.Check(r.Password)
}

func (s *Service) register(ctx context.Context, request registration) (User, string, error) {
	if err := request.clean(); err != nil {
		return User{}, "", err
	}

	passwordHash, err := s.hasher.Hash(ctx, request.Password)
	if err != nil {
		return User{}, "", err
	}

	user := User{ID: uuid.New(), Email: request.Email, DisplayName: request.DisplayName}

	var session string

	err = s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		if err := insertUser(ctx, tx, user, passwordHash); err != nil {
			return err
		}

		session, err = s.startSession(ctx, tx, user.ID)

		return err
	})
	if err != nil {
		return User{}, "", err
	}

	if s.Mailer != nil && s.limits.email.Allow("verify "+user.Email) {
		s.background(ctx, "verification email", func(ctx context.Context) error { return s.sendVerification(ctx, user) })
	}

	return user, session, nil
}

func insertUser(ctx context.Context, tx pgx.Tx, user User, passwordHash string) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO identity.users (id, email, display_name, password_hash) VALUES ($1, $2, $3, $4)`,
		user.ID, user.Email, user.DisplayName, passwordHash)
	if violates(err, "users_email") {
		return errEmailTaken
	}

	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}

	return nil
}

func (s *Service) startSession(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (string, error) {
	token, hash := NewToken()

	if _, err := tx.Exec(ctx,
		`INSERT INTO identity.auth_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash, userID, s.Now().Add(sessionLife)); err != nil {
		return "", fmt.Errorf("start session: %w", err)
	}

	return token, nil
}

func (s *Service) login(ctx context.Context, email, password, ip string) (User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	key := loginKey(ip, email)

	if !s.limits.loginByIP.Allow(ip) {
		return User{}, "", httpapi.ErrTooManyAttempts
	}

	// Before the limits below, which keep the email in memory.
	if len(email) > textinput.MaxEmail || len(password) > passwords.MaxBytes || strings.ContainsRune(email, 0) {
		return User{}, "", errWrongCredentials
	}

	if !s.limits.login.Allow(key) || !s.limits.loginByEmail.Allow(email) {
		return User{}, "", httpapi.ErrTooManyAttempts
	}

	user, stored, err := s.checkCredentials(ctx, email, password)
	if err != nil {
		return User{}, "", err
	}

	s.limits.login.Reset(key)

	var session string

	err = s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		// A password reset in the meantime ends sessions; this one must not outlive it.
		var unchanged bool
		if err := tx.QueryRow(ctx, `
			SELECT password_hash = $2 AND disabled_at IS NULL FROM identity.users WHERE id = $1 FOR NO KEY UPDATE`,
			user.ID, stored).Scan(&unchanged); err != nil {
			return fmt.Errorf("recheck password: %w", err)
		}

		if !unchanged {
			return errWrongCredentials
		}

		session, err = s.startSession(ctx, tx, user.ID)

		return err
	})
	if err != nil {
		return User{}, "", err
	}

	return user, session, nil
}

func loginKey(ip, email string) string { return ip + " " + email }

// checkCredentials returns the user and the stored hash that password matched.
func (s *Service) checkCredentials(ctx context.Context, email, password string) (User, string, error) {
	var (
		user   User
		stored *string
	)

	err := s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, email, display_name, email_verified_at IS NOT NULL, password_hash
			FROM identity.users WHERE lower(email) = $1 AND disabled_at IS NULL`, email).
			Scan(&user.ID, &user.Email, &user.DisplayName, &user.EmailVerified, &stored)
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", fmt.Errorf("find user: %w", err)
	}

	known := stored != nil
	if !known {
		stored = &s.decoy
	}

	matches, err := s.hasher.Matches(ctx, password, *stored)
	if err != nil {
		return User{}, "", err
	}

	if !known || !matches {
		return User{}, "", errWrongCredentials
	}

	return user, *stored, nil
}

// findSession returns the user of a session token, and whether the session was
// extended and so its cookie must be too.
func (s *Service) findSession(ctx context.Context, token string) (User, bool, error) {
	var (
		user    User
		expires time.Time
		renewed bool
	)

	err := s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT u.id, coalesce(u.email, ''), u.display_name, u.email_verified_at IS NOT NULL, a.expires_at
			FROM identity.auth_sessions a JOIN identity.users u ON u.id = a.user_id
			WHERE a.token_hash = $1 AND a.revoked_at IS NULL AND a.expires_at > $2 AND u.disabled_at IS NULL`,
			HashToken(token), s.Now()).
			Scan(&user.ID, &user.Email, &user.DisplayName, &user.EmailVerified, &expires); err != nil {
			return err
		}

		if expires.Sub(s.Now()) > sessionRenew {
			return nil
		}

		renewed = true
		_, err := tx.Exec(ctx, `UPDATE identity.auth_sessions SET expires_at = $2 WHERE token_hash = $1`,
			HashToken(token), s.Now().Add(sessionLife))

		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, httpapi.ErrUnauthenticated
	}

	if err != nil {
		return User{}, false, fmt.Errorf("find session: %w", err)
	}

	return user, renewed, nil
}

func (s *Service) logout(ctx context.Context, token string) error {
	return s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE identity.auth_sessions SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`,
			HashToken(token))

		return err
	})
}

func (s *Service) memberships(ctx context.Context, userID uuid.UUID) ([]Membership, error) {
	var list []Membership

	err := s.DB.InUser(ctx, userID, func(tx pgx.Tx) error {
		var err error

		list, err = readMemberships(ctx, tx, userID)

		return err
	})

	return list, err
}

// readMemberships lists the user's active memberships that the transaction's
// scope can see: all of them in db.InUser, one in db.InOrg.
func readMemberships(ctx context.Context, tx pgx.Tx, userID uuid.UUID) ([]Membership, error) {
	rows, err := tx.Query(ctx, `
		SELECT o.id, o.name, o.kind, o.suspended_at IS NOT NULL, m.role, `+permissionsOf+`
		FROM identity.memberships m JOIN identity.organizations o ON o.id = m.organization_id
		WHERE m.user_id = $1 AND m.status = 'ACTIVE' ORDER BY o.name, o.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list memberships: %w", err)
	}

	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Membership])
	if err != nil {
		return nil, fmt.Errorf("list memberships: %w", err)
	}

	return list, nil
}

// forgotPassword answers the same, and as fast, whether or not the email has an
// account: looking it up is part of the background task.
func (s *Service) forgotPassword(ctx context.Context, email string) error {
	email, err := textinput.Email(fieldEmail, email)
	if err != nil {
		return err
	}

	if s.Mailer == nil {
		return errEmailUnavailable
	}

	if !s.limits.email.Allow("reset " + email) {
		return httpapi.ErrTooManyAttempts
	}

	s.background(ctx, "password reset email", func(ctx context.Context) error {
		var user User

		err := s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `
				SELECT id, email, display_name FROM identity.users WHERE lower(email) = $1 AND disabled_at IS NULL`,
				email).Scan(&user.ID, &user.Email, &user.DisplayName)
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("find user: %w", err)
		}

		token, err := s.newEmailToken(ctx, user.ID, purposeReset, resetLife)
		if err != nil {
			return err
		}

		return s.send(ctx, resetEmail(user, s.link("/dat-lai-mat-khau", token)))
	})

	return nil
}

func (s *Service) newEmailToken(ctx context.Context, userID uuid.UUID, purpose string, life time.Duration) (string, error) {
	token, hash := NewToken()

	err := s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO identity.email_tokens (token_hash, user_id, purpose, created_at, expires_at)
			VALUES ($1, $2, $3, $4, $5)`, hash, userID, purpose, s.Now(), s.Now().Add(life))

		return err
	})
	if err != nil {
		return "", fmt.Errorf("store email token: %w", err)
	}

	return token, nil
}

// useEmailToken spends a link once and returns whose it is.
func (s *Service) useEmailToken(ctx context.Context, tx pgx.Tx, token, purpose string) (uuid.UUID, error) {
	var userID uuid.UUID

	err := tx.QueryRow(ctx, `
		UPDATE identity.email_tokens SET used_at = $3
		WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3 RETURNING user_id`,
		HashToken(token), purpose, s.Now()).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errLinkInvalid
	}

	if err != nil {
		return uuid.Nil, fmt.Errorf("use email token: %w", err)
	}

	return userID, nil
}

func (s *Service) resetPassword(ctx context.Context, token, password, ip string) error {
	if err := passwords.Check(password); err != nil {
		return err
	}

	passwordHash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return err
	}

	var email string

	err = s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		userID, err := s.useEmailToken(ctx, tx, token, purposeReset)
		if err != nil {
			return err
		}

		// The link reached the mailbox, so it proves the address as well.
		if err := tx.QueryRow(ctx, `
			UPDATE identity.users SET password_hash = $2, email_verified_at = coalesce(email_verified_at, $3)
			WHERE id = $1 RETURNING email`, userID, passwordHash, s.Now()).Scan(&email); err != nil {
			return fmt.Errorf("change password: %w", err)
		}

		if strings.EqualFold(password, email) {
			return passwords.ErrWeak // Rolls back, so the link still works.
		}

		// Whoever knew the old password, or holds an older link, is out.
		if _, err := tx.Exec(ctx,
			`UPDATE identity.auth_sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`,
			userID, s.Now()); err != nil {
			return fmt.Errorf("end sessions: %w", err)
		}

		if _, err := tx.Exec(ctx,
			`UPDATE identity.email_tokens SET used_at = $3 WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`,
			userID, purposeReset, s.Now()); err != nil {
			return fmt.Errorf("end other links: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	// Guessing the old password is often what led here.
	s.limits.login.Reset(loginKey(ip, strings.ToLower(email)))

	return nil
}

func (s *Service) sendVerification(ctx context.Context, user User) error {
	token, err := s.newEmailToken(ctx, user.ID, purposeVerify, verifyLife)
	if err != nil {
		return err
	}

	return s.send(ctx, verificationEmail(user, s.link("/xac-minh-email", token)))
}

func (s *Service) resendVerification(ctx context.Context, user User) error {
	if user.EmailVerified {
		return nil
	}

	if s.Mailer == nil {
		return errEmailUnavailable
	}

	if !s.limits.email.Allow("verify " + user.Email) {
		return httpapi.ErrTooManyAttempts
	}

	s.background(ctx, "verification email", func(ctx context.Context) error { return s.sendVerification(ctx, user) })

	return nil
}

// verifyEmail needs user to be signed in to the account of the link. Otherwise
// the mailbox's owner could confirm an account that someone else made with their
// address and still holds the password of.
func (s *Service) verifyEmail(ctx context.Context, user User, token string) error {
	return s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		userID, err := s.useEmailToken(ctx, tx, token, purposeVerify)
		if err != nil {
			return err
		}

		if userID != user.ID {
			return errWrongAccount // Rolls back, so the link still works.
		}

		_, err = tx.Exec(ctx, `
			UPDATE identity.users SET email_verified_at = coalesce(email_verified_at, $2) WHERE id = $1`, userID, s.Now())

		return err
	})
}
