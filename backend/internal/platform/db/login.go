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

const (
	appRole = "vietedu_app"
	opsRole = "vietedu_ops"
)

var (
	// ErrUnsafeLogin reports an application login that row-level security or the
	// append-only grants would not bind, or that belongs to both the server for
	// centers and VietClass's admin site.
	ErrUnsafeLogin = errors.New("application login must not be a superuser, have BYPASSRLS, own the schemas or belong to both vietedu_app and vietedu_ops")
	// ErrPasswordCharacters reports a password that scramVerifier cannot encode.
	ErrPasswordCharacters = errors.New("application password must be printable ASCII")
)

// loginIsUnsafe reports whether login $1 can act as a superuser, a BYPASSRLS
// role, the owner of the schemas or role $2, which is that of the other server.
// VietClass staff must open a support access instead of choosing an organization.
// An unknown login is safe: it is not there yet.
const loginIsUnsafe = `SELECT EXISTS (
	SELECT FROM pg_roles login
	JOIN pg_roles held ON pg_has_role(login.oid, held.oid, 'MEMBER')
	WHERE login.rolname = $1
	  AND (held.rolsuper OR held.rolbypassrls OR held.rolname = $2
	       OR held.oid IN (SELECT nspowner FROM pg_namespace WHERE nspname = 'identity')))`

// refuseUnsafeLogin rejects a new connection whose login escapes the database's
// own safeguards, for example when DATABASE_URL is set to the schema owner.
func refuseUnsafeLogin(forbiddenRole string) func(context.Context, *pgx.Conn) error {
	return func(ctx context.Context, conn *pgx.Conn) error {
		var unsafe bool
		if err := conn.QueryRow(ctx, loginIsUnsafe, conn.Config().User, forbiddenRole).Scan(&unsafe); err != nil {
			return fmt.Errorf("check the application login: %w", err)
		}

		if unsafe {
			return ErrUnsafeLogin
		}

		return nil
	}
}

// EnsureAppLogin creates the login the application connects as, or updates its
// password, and makes it a member of vietedu_app. ownerURL must be the role that
// ran the migrations, with CREATEROLE.
func EnsureAppLogin(ctx context.Context, ownerURL, user, password string) error {
	return ensureLogin(ctx, ownerURL, user, password, appRole, opsRole)
}

// EnsureOpsLogin is EnsureAppLogin for the login of VietClass's admin site, a
// member of vietedu_ops.
func EnsureOpsLogin(ctx context.Context, ownerURL, user, password string) error {
	return ensureLogin(ctx, ownerURL, user, password, opsRole, appRole)
}

func ensureLogin(ctx context.Context, ownerURL, user, password, role, forbiddenRole string) error {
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
		// Two servers may start together, and PostgreSQL fails concurrent changes to
		// one role instead of queueing them.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('vietedu.app_login'))`); err != nil {
			return err
		}

		var unsafe bool
		if err := tx.QueryRow(ctx, loginIsUnsafe, user, forbiddenRole).Scan(&unsafe); err != nil {
			return err
		}

		if unsafe {
			return ErrUnsafeLogin
		}

		// DDL takes no parameters: hand the values over as settings and let
		// format() quote them.
		if _, err := tx.Exec(ctx,
			`SELECT set_config('app.login', $1, true), set_config('app.login_verifier', $2, true), set_config('app.login_role', $3, true)`,
			user, verifier, role); err != nil {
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
  EXECUTE format('GRANT %I TO %I', current_setting('app.login_role'), login);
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
