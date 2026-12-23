package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/viettechno/vietedu/backend/internal/notify"
	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/ratelimit"
)

const (
	fieldEmail       = "email"
	fieldPassword    = "password"
	fieldDisplayName = "display_name"
	fieldName        = "name"
	fieldKind        = "kind"
	fieldRole        = "role"
	fieldStatus      = "status"

	maxEmail = 254
	maxName  = 100

	taskTimeout  = 2 * time.Minute
	sendAttempts = 3
)

// Options is what the service needs from outside.
type Options struct {
	DB     *db.DB
	Logger *slog.Logger
	// Mailer is nil while no email provider is configured. Invitations then only
	// go out as links, and a forgotten password cannot be reset.
	Mailer notify.Mailer
	// PublicURL is the web app's address, without a trailing slash.
	PublicURL string
	// Now is time.Now outside of tests.
	Now func() time.Time
}

// Service signs people in and manages organizations and their staff.
type Service struct {
	Options

	hasher hasher
	// decoy is checked when an email has no account, so that the answer takes as
	// long as for a wrong password.
	decoy  string
	limits limits
	tasks  sync.WaitGroup
}

type limits struct {
	login, loginByIP, loginByEmail *ratelimit.Limiter
	register, link                 *ratelimit.Limiter // per IP
	email                          *ratelimit.Limiter // per kind of email and address
	organizations, invitations     *ratelimit.Limiter // per user
}

// New returns the service. Call Wait before exiting.
func New(ctx context.Context, options Options) (*Service, error) {
	if options.Now == nil {
		options.Now = time.Now
	}

	limit := func(attempts int, window time.Duration) *ratelimit.Limiter {
		return ratelimit.New(attempts, window, options.Now)
	}

	service := &Service{Options: options, hasher: newHasher(), limits: limits{
		login: limit(10, 15*time.Minute),
		// A whole center, or many phones behind one mobile network, share an IP.
		loginByIP: limit(200, 15*time.Minute),
		// High, because reaching it locks the owner out too: it takes over 100
		// addresses, and only slows down guessing that is spread that widely.
		loginByEmail:  limit(1000, 15*time.Minute),
		register:      limit(30, time.Hour),
		link:          limit(100, 15*time.Minute),
		email:         limit(5, time.Hour),
		organizations: limit(10, time.Hour),
		invitations:   limit(50, time.Hour),
	}}

	decoy, err := service.hasher.hash(ctx, rand.Text())
	if err != nil {
		return nil, err
	}

	service.decoy = decoy

	return service, nil
}

// Wait blocks until the work that requests left behind, such as emails, is done
// or ctx ends. It reports whether all of it was done.
func (s *Service) Wait(ctx context.Context) bool {
	done := make(chan struct{})

	go func() {
		s.tasks.Wait()
		close(done)
	}()

	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	}
}

// background runs task after the request is answered. It is lost if the process
// dies, so use it only for what the user can ask for again.
func (s *Service) background(ctx context.Context, name string, task func(context.Context) error) {
	s.tasks.Go(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskTimeout)
		defer cancel()

		if err := task(ctx); err != nil {
			s.Logger.ErrorContext(ctx, "background task failed",
				"task", name, "request_id", httpapi.RequestID(ctx), "error", httpapi.LogSafe(err))
		}
	})
}

func (s *Service) send(ctx context.Context, email notify.Email) error {
	var err error

	for attempt := range sendAttempts {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt) * time.Second):
			case <-ctx.Done():
				return err
			}
		}

		if err = s.Mailer.Send(ctx, email); err == nil {
			return nil
		}
	}

	return err
}

// newToken returns a secret for a cookie or a link, and the hash to store.
func newToken() (string, []byte) {
	secret := make([]byte, sha256.Size)
	_, _ = rand.Read(secret) // Never fails: crypto/rand aborts the program instead.
	token := base64.RawURLEncoding.EncodeToString(secret)

	return token, hashToken(token)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))

	return sum[:]
}

// link puts the token behind #, which browsers never send: it stays out of
// server logs and Referer headers.
func (s *Service) link(path, token string) string { return s.PublicURL + path + "#" + token }

func cleanEmail(text string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(text))
	if email == "" {
		return "", httpapi.ErrRequired.On(fieldEmail)
	}

	parsed, err := mail.ParseAddress(email)
	ascii := !strings.ContainsFunc(email, func(r rune) bool { return r <= ' ' || r >= utf8.RuneSelf })
	_, domain, _ := strings.Cut(email, "@")

	if err != nil || parsed.Address != email || !ascii || len(email) > maxEmail || !strings.Contains(domain, ".") {
		return "", errInvalidEmail
	}

	return email, nil
}

func cleanName(field, text string) (string, error) {
	name := strings.Join(strings.Fields(text), " ")

	switch {
	case name == "":
		return "", httpapi.ErrRequired.On(field)
	case utf8.RuneCountInString(name) > maxName:
		return "", httpapi.ErrTooLong.On(field)
	case !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl):
		return "", httpapi.ErrInvalidRequest.On(field)
	default:
		return name, nil
	}
}

// violates reports whether err is the unique constraint called name.
func violates(err error, name string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)

	return ok && pgErr.Code == "23505" && pgErr.ConstraintName == name
}
