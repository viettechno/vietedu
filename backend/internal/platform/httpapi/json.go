package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// maxBody is far above any request so far; file uploads will need their own limit.
const maxBody = 64 << 10

// Error is a refusal the client can act on. It is also the response body: Code
// is one of the codes in api/openapi.yaml.
type Error struct {
	Status int    `json:"-"`
	Code   string `json:"code"`
	Field  string `json:"field,omitempty"`
	// Limit is the most there may be of something, and Used how many there are.
	Limit int `json:"limit,omitempty"`
	Used  int `json:"used,omitempty"`
}

func (e *Error) Error() string { return e.Code }

// Is lets errors.Is ignore the field.
func (e *Error) Is(target error) bool {
	other, ok := errors.AsType[*Error](target)

	return ok && other.Code == e.Code
}

// On returns the same error about one field of the request.
func (e *Error) On(field string) *Error {
	named := *e
	named.Field = field

	return &named
}

// Errors any module can answer with.
var (
	ErrInvalidRequest  = &Error{Status: http.StatusBadRequest, Code: "invalid_request"}
	ErrRequired        = &Error{Status: http.StatusBadRequest, Code: "required"}
	ErrTooLong         = &Error{Status: http.StatusBadRequest, Code: "too_long"}
	ErrUnauthenticated = &Error{Status: http.StatusUnauthorized, Code: "unauthenticated"}
	ErrForbidden       = &Error{Status: http.StatusForbidden, Code: "forbidden"}
	ErrNotFound        = &Error{Status: http.StatusNotFound, Code: "not_found"}
	ErrConflict        = &Error{Status: http.StatusConflict, Code: "conflict"}
	ErrTooManyAttempts = &Error{Status: http.StatusTooManyRequests, Code: "too_many_attempts"}
	ErrInternal        = &Error{Status: http.StatusInternalServerError, Code: "internal"}
)

// Handle adapts a handler that returns an error. An *Error is sent to the
// client; any other error is logged and hidden behind a 500.
func Handle(logger *slog.Logger, handler func(http.ResponseWriter, *http.Request) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := handler(w, r)
		if err == nil {
			return
		}

		if r.Context().Err() != nil {
			return // The client left; nobody reads an answer, and nothing is wrong.
		}

		refusal, ok := errors.AsType[*Error](err)
		if !ok {
			refusal = ErrInternal

			logger.ErrorContext(r.Context(), "request failed",
				"request_id", RequestID(r.Context()), "error", LogSafe(err))
		}

		WriteJSON(w, refusal.Status, refusal)
	})
}

// LogSafe describes err for the log. PostgreSQL's message can quote the values
// of the statement, so only its code and constraint are kept.
func LogSafe(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return fmt.Sprintf("SQLSTATE %s, table %q, constraint %q", pgErr.Code, pgErr.TableName, pgErr.ConstraintName)
	}

	return err.Error()
}

// WriteJSON sends body. Answers hold personal data, so nothing may cache them.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// ReadJSON decodes the request's body into a T.
func ReadJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var body T

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&body); err != nil {
		return body, ErrInvalidRequest
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return body, ErrInvalidRequest
	}

	return body, nil
}

// ClientIP returns who sent the request, for rate limits. Caddy is the only way
// in and writes the last X-Forwarded-For entry itself; earlier ones are the
// client's own claim. An IPv6 client owns a whole /64, so that is what counts.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
		entries := strings.Split(values[len(values)-1], ",")
		host = strings.TrimSpace(entries[len(entries)-1])
	}

	addr, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}

	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		network, _ := addr.Prefix(64)

		return network.String()
	}

	return addr.String()
}
