package httpapi_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

type ping func() error

func (p ping) Ping(context.Context) error { return p() }

func get(t *testing.T, database ping, target string) (*httptest.ResponseRecorder, string) {
	t.Helper()

	var logs bytes.Buffer

	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	httpapi.New(slog.New(slog.NewJSONHandler(&logs, nil)), database).ServeHTTP(response, request)

	return response, logs.String()
}

func TestHealth(t *testing.T) {
	t.Parallel()

	up := ping(func() error { return nil })
	down := ping(func() error { return assert.AnError })

	response, _ := get(t, down, "/healthz")
	assert.Equal(t, http.StatusOK, response.Code, "the process is alive even without a database")
	assert.NotEmpty(t, response.Header().Get("X-Request-Id"))

	response, _ = get(t, up, "/readyz")
	assert.Equal(t, http.StatusOK, response.Code)
	assert.JSONEq(t, `{"status":"ok"}`, response.Body.String())

	response, _ = get(t, down, "/readyz")
	assert.Equal(t, http.StatusServiceUnavailable, response.Code)
	assert.NotContains(t, response.Body.String(), assert.AnError.Error())
}

func TestLogsLeaveOutTheURL(t *testing.T) {
	t.Parallel()

	_, logs := get(t, nil, "/healthz?phone=0900000000")
	assert.Contains(t, logs, "GET /healthz")
	assert.NotContains(t, logs, "0900000000")
}

func TestPanicBecomes500(t *testing.T) {
	t.Parallel()

	response, logs := get(t, func() error { panic("boom") }, "/readyz")
	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.Contains(t, logs, "boom")
}
