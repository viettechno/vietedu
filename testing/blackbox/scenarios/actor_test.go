package scenarios_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	password = "mat khau du dai" //nolint:gosec // G101: only for tests.
	excel    = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

	// Codes of errors that many scenarios expect.
	forbidden     = "forbidden"
	notFound      = "not_found"
	invalid       = "invalid_request"
	required      = "required"
	linkInvalid   = "link_invalid"
	unauthorized  = "unauthenticated"
	tuitionMoved  = "tuition_changed"
	consentNo     = "consent_refused"
	accessClosed  = "access_closed"
	cancelReason  = "Cô giáo ốm"
	supportReason = "Khách báo điểm danh sai"
)

// actor is one person with a browser: cookies, an address of their own, and
// the organization they work in.
type actor struct {
	t      *testing.T
	client *http.Client
	site   string
	api    *contract
	ip     string

	name, email string
	orgID, org  string // org is the path of the organization
}

// upload is a file sent as it is.
type upload []byte

// raw is a body that is not made by the suite's own JSON encoder.
type raw string

// address gives everyone their own IP address, because the server limits how
// often one address may try. It reads the last entry of X-Forwarded-For, which
// Caddy writes in production.
func address() string {
	return fmt.Sprintf("10.%d.%d.%d", rand.IntN(256), rand.IntN(256), 1+rand.IntN(254)) //nolint:gosec // G404: not a secret.
}

// unique makes an email that no earlier run used. The TLD .test never belongs to anybody.
func unique(name string) string {
	return fmt.Sprintf("%s.%08x@example.test", name, rand.Uint32()) //nolint:gosec // G404: not a secret.
}

var phones atomic.Uint32

// phone gives every parent another number, as in a real center.
func phone() string { return fmt.Sprintf("09%08d", phones.Add(1)) }

func visitor(t *testing.T) *actor {
	t.Helper()

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)

	return &actor{t: t, client: &http.Client{Jar: jar, Timeout: time.Minute}, site: apiURL, api: appContract, ip: address()}
}

func (a *actor) url(path string) string {
	if strings.HasPrefix(path, "/v1/") {
		return path
	}

	return a.org + path
}

// send returns the status and body, after checking both against the contract. A
// path that does not start with /v1/ is inside the actor's organization.
func (a *actor) send(method, path string, body any) (int, []byte) {
	a.t.Helper()

	path = a.url(path)
	answer, content := a.exchange(method, path, body, nil)
	a.api.check(a.t, method, path, answer, content)

	return answer.status, content
}

// reply is an answer whose body was read already.
type reply struct {
	status  int
	header  http.Header
	cookies []*http.Cookie
}

func replyOf(answer *http.Response) reply {
	return reply{status: answer.StatusCode, header: answer.Header, cookies: answer.Cookies()}
}

func (a *actor) exchange(method, path string, body any, headers http.Header) (reply, []byte) {
	a.t.Helper()

	var (
		sent        []byte
		contentType = jsonType
		err         error
	)

	switch given := body.(type) {
	case nil:
		contentType = ""
	case upload:
		sent, contentType = given, excel
	case raw:
		sent = []byte(given)
	default:
		sent, err = json.Marshal(body)
		require.NoError(a.t, err)
	}

	request, err := http.NewRequestWithContext(context.WithoutCancel(a.t.Context()), method, a.site+path, bytes.NewReader(sent))
	require.NoError(a.t, err)
	request.Header.Set("X-Forwarded-For", a.ip)

	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	maps.Copy(request.Header, headers)

	answer, err := a.client.Do(request)
	require.NoError(a.t, err)

	defer func() { _ = answer.Body.Close() }()

	content, err := io.ReadAll(answer.Body)
	require.NoError(a.t, err)

	return replyOf(answer), content
}

func (a *actor) must(status int, method, path string, body any) object {
	a.t.Helper()

	got, answer := a.send(method, path, body)
	require.Equal(a.t, status, got, "%s %s: %s", method, path, answer)

	return decode(answer)
}

// refused checks the status and the code, which the web app turns into a message.
func (a *actor) refused(status int, code, method, path string, body any) object {
	a.t.Helper()

	answer := a.must(status, method, path, body)
	assert.Equal(a.t, code, answer.text("code"), "%s %s", method, path)

	return answer
}

func (a *actor) get(path string) object {
	a.t.Helper()

	return a.must(http.StatusOK, http.MethodGet, path, nil)
}

func (a *actor) post(path string, body any) object {
	a.t.Helper()

	return a.must(http.StatusOK, http.MethodPost, path, body)
}

func (a *actor) create(path string, body any) object {
	a.t.Helper()

	return a.must(http.StatusCreated, http.MethodPost, path, body)
}

func (a *actor) put(path string, body any) object {
	a.t.Helper()

	return a.must(http.StatusOK, http.MethodPut, path, body)
}

func (a *actor) patch(path string, body any) object {
	a.t.Helper()

	return a.must(http.StatusOK, http.MethodPatch, path, body)
}

func (a *actor) remove(path string) object {
	a.t.Helper()

	return a.must(http.StatusOK, http.MethodDelete, path, nil)
}

func (a *actor) done(method, path string, body any) {
	a.t.Helper()
	a.must(http.StatusNoContent, method, path, body)
}

// together sends the same request five times at once and counts the answers.
func (a *actor) together(method, path string, body any) map[int]int {
	a.t.Helper()

	var (
		group sync.WaitGroup
		mu    sync.Mutex
	)

	statuses := map[int]int{}

	for range 5 {
		group.Go(func() {
			status, _ := a.send(method, path, body)

			mu.Lock()
			defer mu.Unlock()

			statuses[status]++
		})
	}

	group.Wait()

	return statuses
}

func tokenOf(link string) string {
	_, token, _ := strings.Cut(link, "#")

	return token
}

// lastMail waits for the latest email to an address whose subject has a text.
func lastMail(t *testing.T, to, subject string) string {
	t.Helper()

	read := func(path string) object {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, mailpitURL+path, nil)
		require.NoError(t, err)

		answer, err := http.DefaultClient.Do(request)
		require.NoError(t, err)

		defer func() { _ = answer.Body.Close() }()

		content, err := io.ReadAll(answer.Body)
		require.NoError(t, err)

		return decode(content)
	}

	for range 100 {
		for _, message := range read("/api/v1/search?query=to:" + to).items("messages") {
			if strings.Contains(message.text("Subject"), subject) {
				return read("/api/v1/message/" + message.text("ID")).text("Text")
			}
		}

		time.Sleep(100 * time.Millisecond) //nolint:forbidigo // Mail has no event to wait for.
	}

	t.Fatalf("no email %q to %s", subject, to)

	return ""
}

// mailToken returns the token of the link in an email.
func mailToken(t *testing.T, to, subject string) string {
	t.Helper()

	for line := range strings.Lines(lastMail(t, to, subject)) {
		if strings.Contains(line, "http") && strings.Contains(line, "#") {
			return strings.TrimSpace(tokenOf(line))
		}
	}

	t.Fatalf("no link in the email %q to %s", subject, to)

	return ""
}
