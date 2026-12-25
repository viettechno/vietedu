package notify_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/notify"
)

func mailjet(t *testing.T, handler http.HandlerFunc) notify.Mailjet {
	t.Helper()

	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)

	return notify.Mailjet{
		APIKey: "key", SecretKey: "secret", Endpoint: api.URL,
		From: mail.Address{Name: "Viettechno Edu", Address: "no-reply@example.test"},
	}
}

func TestMailjet(t *testing.T) {
	t.Parallel()

	mailer := mailjet(t, func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		assert.Equal(t, "key", user)
		assert.Equal(t, "secret", password)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.JSONEq(t, `{"Messages":[{
			"From":{"Email":"no-reply@example.test","Name":"Viettechno Edu"},
			"To":[{"Email":"nguoi@example.test"}],
			"Subject":"Lời mời","TextPart":"Chào bạn",
			"TrackOpens":"disabled","TrackClicks":"disabled"
		}]}`, string(body))

		_, _ = io.WriteString(w, `{"Messages":[{"Status":"success"}]}`)
	})

	require.NoError(t, mailer.Send(t.Context(), notify.Email{
		To: "nguoi@example.test", Subject: "Lời mời", Text: "Chào bạn",
	}))
}

func TestMailjetErrorsLeaveOutTheAddress(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"wrong key":       {http.StatusUnauthorized, `{"ErrorMessage":"nguoi@example.test"}`, "401"},
		"refused message": {http.StatusOK, `{"Messages":[{"Status":"error","Errors":[{"ErrorMessage":"nguoi@example.test"}]}]}`, "refused"},
		"empty answer":    {http.StatusOK, `{}`, "refused"},
		"not JSON":        {http.StatusOK, `nguoi@example.test`, "SyntaxError"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := mailjet(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(answer.status)
				_, _ = io.WriteString(w, answer.body)
			}).Send(t.Context(), notify.Email{To: "nguoi@example.test"})
			require.ErrorIs(t, err, notify.ErrSend)
			assert.Contains(t, err.Error(), answer.want)
			assert.NotContains(t, err.Error(), "nguoi")
		})
	}
}
