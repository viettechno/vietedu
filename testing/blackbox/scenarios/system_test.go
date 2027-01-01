package scenarios_test

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fetch(t *testing.T, address string) (reply, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	require.NoError(t, err)

	answer, err := http.DefaultClient.Do(request)
	require.NoError(t, err)

	defer func() { _ = answer.Body.Close() }()

	body, err := io.ReadAll(answer.Body)
	require.NoError(t, err)

	return replyOf(answer), string(body)
}

// Scenario: E2E-SYS-001.
func TestTheWebServer(t *testing.T) {
	t.Parallel()

	assets := regexp.MustCompile(`/assets/[^"]+\.js`)

	for _, site := range []string{webURL, opsURL} {
		page, body := fetch(t, site+"/hoc-sinh/khong-co-trang-nay")
		assert.Equal(t, http.StatusOK, page.status, "the web app shows its own page")
		assert.Contains(t, page.header.Get("Content-Security-Policy"), "default-src 'self'")
		assert.Contains(t, page.header.Get("Content-Security-Policy"), "frame-ancestors 'none'")
		assert.Equal(t, "nosniff", page.header.Get("X-Content-Type-Options"))
		assert.Equal(t, "no-cache", page.header.Get("Cache-Control"))

		asset, _ := fetch(t, site+assets.FindString(body))
		assert.Contains(t, asset.header.Get("Content-Type"), "javascript")
		assert.Contains(t, asset.header.Get("Cache-Control"), "immutable")

		gone, _ := fetch(t, site+"/assets/cu-0000.js")
		assert.Equal(t, http.StatusNotFound, gone.status, "an old page must not get HTML for a script")

		health, _ := fetch(t, site+"/readyz")
		assert.Equal(t, http.StatusOK, health.status)
	}

	for _, path := range []string{"/healthz", "/readyz"} {
		assert.Equal(t, "ok", visitor(t).get(path).text("status"))
	}
}

// Scenario: E2E-SYS-002.
//
// Whatever a client sends, the answer says what is wrong, and never 5xx. The
// contract is checked too: no operation documents 500, so send fails on it.
func TestNonsenseIsRefused(t *testing.T) {
	t.Parallel()

	a := center(t)
	bodies := []any{
		raw(""), raw("{"), raw("null"), raw("[]"), raw(`"chữ"`), raw(`{"la": 1}`), raw(strings.Repeat("[", 10_000)),
		raw("{\"full_name\": \"a\\u0000b\", \"email\": \"\\ud800\", \"token\": 1e999}"), raw("\xff\xfe"),
	}

	for _, one := range appContract.operations {
		if one.id == "logout" {
			continue // It works without a body, and would end the scenario.
		}

		for _, id := range []string{"khong-phai-uuid", "00000000-0000-4000-8000-000000000000", url.PathEscape("' OR 1=1 --"), "%00"} {
			path := pathParameter.ReplaceAllString(strings.ReplaceAll(one.path, "{organizationId}", a.orgID), id)
			if one.method == http.MethodGet {
				answer, body := a.exchange(one.method, path+"?q=%00&page=-1&from=x&to=%ff&before=x&overdue=2", nil, nil)
				assert.Less(t, answer.status, 500, "%s %s: %s", one.id, path, body)

				continue
			}

			for _, body := range bodies {
				answer, content := a.exchange(one.method, path, body, nil)
				assert.Less(t, answer.status, 500, "%s %s %.60q: %s", one.id, path, body, content)
			}
		}
	}
}

// Scenario: E2E-ORG-008.
func TestOtherWebsitesCannotAct(t *testing.T) {
	t.Parallel()

	a := center(t)
	fromElsewhere := http.Header{"Sec-Fetch-Site": {"cross-site"}, "Origin": {"https://example.test"}}
	answer, body := a.exchange(http.MethodPost, a.org+"/students", newStudent("An"), fromElsewhere)
	assert.Equal(t, http.StatusForbidden, answer.status, "%s", body)
	assert.Zero(t, a.get("/students").number("total"))

	// The browser never tells scripts about the session, nor sends it with foreign forms.
	fresh := visitor(t)
	in, _ := fresh.exchange(http.MethodPost, "/v1/auth/login", login(a, password), nil)
	require.Len(t, in.cookies, 1)
	assert.True(t, in.cookies[0].HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, in.cookies[0].SameSite)
}
