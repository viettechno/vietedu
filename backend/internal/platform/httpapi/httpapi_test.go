package httpapi_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func TestPanicMidResponseCutsTheConnection(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(httpapi.Observe(slog.New(slog.DiscardHandler),
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("half"))
			_ = http.NewResponseController(w).Flush()

			panic("boom")
		})))
	defer server.Close()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	response, err := server.Client().Do(request)
	require.NoError(t, err)

	defer func() { _ = response.Body.Close() }()

	_, err = io.ReadAll(response.Body)
	require.Error(t, err)
}

func TestPanicBecomes500(t *testing.T) {
	t.Parallel()

	response, logs := get(t, func() error { panic("0900000000") }, "/readyz")
	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.Contains(t, logs, `"cause":"string"`)
	assert.Contains(t, logs, "httpapi_test.go", "the stack says where")
	assert.NotContains(t, logs, "0900000000", "a panic value can hold personal data")

	_, logs = get(t, func() error {
		return []error{}[len("x")] //nolint:gosec // G602: the panic is the point.
	}, "/readyz")
	assert.Contains(t, logs, "index out of range")
}

func TestPanicDropsTheUnsentBodysHeaders(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	httpapi.Observe(slog.New(slog.DiscardHandler), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "5000")
		panic("boom")
	})).ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.Empty(t, response.Header().Get("Content-Length"))
	assert.NotEmpty(t, response.Header().Get("X-Request-Id"))
}

func TestAbortHandlerPassesThrough(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	response := httptest.NewRecorder()
	handler := httpapi.Observe(slog.New(slog.NewJSONHandler(&logs, nil)),
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic(fmt.Errorf("0900000000: %w", http.ErrAbortHandler))
		}))

	assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	})
	assert.Empty(t, response.Body.String())
	assert.NotContains(t, logs.String(), `"msg":"panic"`)
}
