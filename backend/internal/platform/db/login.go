package db

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrUnsafeLogin reports an application login that row-level security would not bind.
	ErrUnsafeLogin = errors.New("application login must not be a superuser or have BYPASSRLS")
	// ErrPasswordCharacters reports a password that scramVerifier cannot encode.
	ErrPasswordCharacters = errors.New("application password must be printable ASCII")
)

// EnsureAppLogin creates the login the application connects as, or updates its
// password, and makes it a member of vietedu_app. ownerURL must be the role that
// ran the migrations, with CREATEROLE.
func EnsureAppLogin(ctx context.Context, ownerURL, user, password string) error {
	// PostgreSQL gets a verifier, so the password itself never reaches its log.
	verifier, err := scramVerifier(password)
	if err != nil {
		return err
	}

	conn, err := pgx.Connect(ctx, ownerURL)
	if err != nil {
		return fmt.Errorf("connect to create the application login: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var unsafe bool
		if err := tx.QueryRow(ctx,
			`SELECT coalesce(bool_or(rolsuper OR rolbypassrls), false) FROM pg_roles WHERE rolname = $1`,
			user).Scan(&unsafe); err != nil {
			return err
		}

		if unsafe {
			return ErrUnsafeLogin
		}

		// DDL takes no parameters: hand the values over as settings and let
		// format() quote them.
		if _, err := tx.Exec(ctx,
			`SELECT set_config('app.login', $1, true), set_config('app.login_verifier', $2, true)`,
			user, verifier); err != nil {
			return err
		}

		_, err := tx.Exec(ctx, `DO $$
DECLARE
  login text := current_setting('app.login');
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = login) THEN
    EXECUTE format('CREATE ROLE %I', login);
  END IF;
  EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L', login, current_setting('app.login_verifier'));
  EXECUTE format('GRANT vietedu_app TO %I', login);
END $$`)

		return err
	})
	if err != nil {
		return fmt.Errorf("ensure application login: %w", err)
	}

	return nil
}

// scramVerifier encodes password the way PostgreSQL stores it (RFC 5803). ASCII
// only: other characters would need SASLprep normalization.
func scramVerifier(password string) (string, error) {
	const (
		iterations = 4096 // PostgreSQL's default scram_iterations.
		saltLength = 16
	)

	for _, char := range password {
		if char < ' ' || char > '~' {
			return "", ErrPasswordCharacters
		}
	}

	salt := make([]byte, saltLength)
	_, _ = rand.Read(salt) // Never fails: crypto/rand aborts the program instead.

	salted, err := pbkdf2.Key(sha256.New, password, salt, iterations, sha256.Size)
	if err != nil {
		return "", fmt.Errorf("derive password verifier: %w", err)
	}

	sign := func(message string) []byte {
		mac := hmac.New(sha256.New, salted)
		_, _ = mac.Write([]byte(message))

		return mac.Sum(nil)
	}
	storedKey := sha256.Sum256(sign("Client Key"))
	encode := base64.StdEncoding.EncodeToString

	return fmt.Sprintf("SCRAM-SHA-256$%d:%s$%s:%s",
		iterations, encode(salt), encode(storedKey[:]), encode(sign("Server Key"))), nil
}
