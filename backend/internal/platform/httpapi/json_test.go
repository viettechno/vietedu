package httpapi_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

func TestHandleHidesUnexpectedErrors(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	serve := func(err error) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		httpapi.Handle(slog.New(slog.NewJSONHandler(&logs, nil)), func(http.ResponseWriter, *http.Request) error {
			return err
		}).ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

		return response
	}

	response := serve(httpapi.ErrRequired.On("name"))
	assert.Equal(t, http.StatusBadRequest, response.Code)
	assert.JSONEq(t, `{"code":"required","field":"name"}`, response.Body.String())
	assert.Empty(t, logs.String())

	response = serve(&pgconn.PgError{Code: "22P02", Message: "bad value 0900000000"})
	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.JSONEq(t, `{"code":"internal"}`, response.Body.String())
	assert.Contains(t, logs.String(), "22P02")
	assert.NotContains(t, logs.String(), "0900000000")
}

func TestHandleIgnoresClientsThatLeft(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	httpapi.Handle(slog.New(slog.NewJSONHandler(&logs, nil)), func(_ http.ResponseWriter, r *http.Request) error {
		return r.Context().Err()
	}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
	assert.Empty(t, logs.String())
}

func TestReadJSON(t *testing.T) {
	t.Parallel()

	type body struct {
		Name string `json:"name"`
	}

	read := func(text string) (body, error) {
		return httpapi.ReadJSON[body](httptest.NewRecorder(),
			httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(text)))
	}

	got, err := read(`{"name":"A"}`)
	require.NoError(t, err)
	assert.Equal(t, "A", got.Name)

	for name, text := range map[string]string{
		"empty": "", "unknown field": `{"nam":"A"}`, "two values": `{}{}`,
		"too large": `{"name":"` + strings.Repeat("a", 70<<10) + `"}`,
	} {
		_, err := read(text)
		require.ErrorIs(t, err, httpapi.ErrInvalidRequest, name)
	}
}

func TestOtherSitesCannotUseTheSession(t *testing.T) {
	t.Parallel()

	handler := httpapi.New(slog.New(slog.DiscardHandler), nil, func(mux *http.ServeMux) {
		mux.HandleFunc("POST /v1/x", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	})

	for site, want := range map[string]int{"same-origin": http.StatusNoContent, "cross-site": http.StatusForbidden} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/x", nil)
		request.Header.Set("Sec-Fetch-Site", site)

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, want, response.Code, site)
	}
}

func TestClientIP(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ remote, forwarded, want string }{
		{"192.0.2.1:1234", "", "192.0.2.1"},
		{"10.0.0.2:1234", "203.0.113.9", "203.0.113.9"},
		{"10.0.0.2:1234", "1.1.1.1, 203.0.113.9", "203.0.113.9"},
		{"[2001:db8:1:2:3::4]:1234", "", "2001:db8:1:2::/64"},
		{"10.0.0.2:1234", "nonsense", "unknown"},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		request.RemoteAddr = test.remote

		if test.forwarded != "" {
			request.Header.Set("X-Forwarded-For", test.forwarded)
		}

		assert.Equal(t, test.want, httpapi.ClientIP(request))
	}
}
