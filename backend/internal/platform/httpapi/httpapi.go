// Package httpapi holds what every HTTP endpoint shares: health checks, request
// IDs, access logs and panic recovery.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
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

// New returns the server's handler.
func New(logger *slog.Logger, database Pinger) http.Handler {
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

	return Observe(logger, mux)
}

func writeStatus(w http.ResponseWriter, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": status})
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

// Observe adds request IDs, access logs and panic recovery to next. It logs the
// route pattern, never the URL: paths and queries can carry
// personal data.
func Observe(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := uuid.NewString()
		rec := &recorder{ResponseWriter: w}

		defer func() {
			logger.InfoContext(r.Context(), "request",
				"request_id", requestID, "method", r.Method, "route", r.Pattern,
				"status", rec.status, "duration_ms", time.Since(start).Milliseconds())
		}()

		w.Header().Set(requestIDHeader, requestID)

		defer func() {
			if cause := recover(); cause != nil {
				logger.ErrorContext(r.Context(), "panic",
					"request_id", requestID, "cause", cause, "stack", string(debug.Stack()))

				if rec.status != 0 {
					// Too late for an error status: cut the connection, so that the client
					// does not take half a response for a whole one.
					panic(http.ErrAbortHandler)
				}

				writeStatus(rec, http.StatusInternalServerError, "error")
			}
		}()

		next.ServeHTTP(rec, r)
	})
}
