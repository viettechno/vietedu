// Package httpapi holds what every HTTP endpoint shares: health checks, request
// IDs, access logs, panic recovery, cross-site protection, JSON and errors.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/google/uuid"
)

const (
	requestIDHeader = "X-Request-ID"
	readyTimeout    = 2 * time.Second
)

// Pinger is a dependency the server cannot work without.
type Pinger interface {
	Ping(ctx context.Context) error
}

// New returns the server's handler. Each register adds a module's routes.
func New(logger *slog.Logger, database Pinger, register ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeStatus(w, http.StatusOK, "ok")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		if err := database.Ping(ctx); err != nil {
			logger.ErrorContext(ctx, "database is not ready", "error", err)
			writeStatus(w, http.StatusServiceUnavailable, "unavailable")

			return
		}

		writeStatus(w, http.StatusOK, "ok")
	})

	for _, add := range register {
		add(mux)
	}

	// The session is a cookie, so another site's page must not be able to use it.
	sameSite := http.NewCrossOriginProtection()
	sameSite.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusForbidden, ErrForbidden)
	}))

	return Observe(logger, sameSite.Handler(mux))
}

func writeStatus(w http.ResponseWriter, code int, status string) {
	WriteJSON(w, code, map[string]string{"status": status})
}

type requestIDKey struct{}

// RequestID returns the ID of the request being served, or "" outside of one.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)

	return id
}

type recorder struct {
	http.ResponseWriter

	status int
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}

	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}

	return r.ResponseWriter.Write(body)
}

// Unwrap lets http.ResponseController reach the original writer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// panicCause describes a panic without its value, which can hold personal data.
// Only the runtime's own errors, such as a nil dereference, are given in full.
func panicCause(cause any) string {
	if err, ok := cause.(runtime.Error); ok {
		return err.Error()
	}

	return fmt.Sprintf("%T", cause)
}

// Observe adds request IDs, access logs and panic recovery to next. It logs the
// route pattern, never the URL: paths and queries can carry
// personal data.
func Observe(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := uuid.NewString()
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, requestID))
		rec := &recorder{ResponseWriter: w}

		defer func() {
			logger.InfoContext(r.Context(), "request",
				"request_id", requestID, "method", r.Method, "route", r.Pattern,
				"status", rec.status, "duration_ms", time.Since(start).Milliseconds())
		}()

		w.Header().Set(requestIDHeader, requestID)

		defer func() {
			if cause := recover(); cause != nil {
				if err, ok := cause.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					// Not cause itself: net/http logs anything but this exact value.
					panic(http.ErrAbortHandler)
				}

				logger.ErrorContext(r.Context(), "panic",
					"request_id", requestID, "cause", panicCause(cause), "stack", string(debug.Stack()))

				if rec.status != 0 {
					// Too late for an error status: cut the connection, so that the client
					// does not take half a response for a whole one.
					panic(http.ErrAbortHandler)
				}

				// They describe the body the handler never sent.
				for _, name := range []string{"Content-Length", "Content-Encoding", "ETag", "Last-Modified", "Cache-Control"} {
					w.Header().Del(name)
				}

				WriteJSON(rec, http.StatusInternalServerError, ErrInternal)
			}
		}()

		next.ServeHTTP(rec, r)
	})
}
