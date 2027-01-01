package scenarios_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func login(a *actor, password string) object {
	return object{"email": a.email, "password": password}
}

// Scenario: E2E-IAM-001.
func TestRegisterAndOpenACenter(t *testing.T) {
	t.Parallel()

	a := register(t, "Cô Lan")
	me := a.get("/v1/me")
	assert.Equal(t, "Cô Lan", me.obj("user").text("display_name"))
	assert.Equal(t, false, me.obj("user")["email_verified"])
	assert.Empty(t, me.items("memberships"))

	a.open("CENTER", "Trung tâm Sao Mai")

	membership := a.get("/v1/me").items("memberships")[0]
	assert.Equal(t, []string{"Trung tâm Sao Mai", "CENTER", "OWNER"},
		[]string{membership.text("organization_name"), membership.text("organization_kind"), membership.text("role")})
}

// Scenario: E2E-IAM-002.
func TestSignInAndOut(t *testing.T) {
	t.Parallel()

	a := register(t, "Cô Lan")
	other := visitor(t)
	other.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", login(a, "sai mat khau"))
	other.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login",
		object{"email": unique("khong-co"), "password": password})
	other.post("/v1/auth/login", login(a, password))

	// The cookie is worthless after signing out, also for whoever copied it. The other device stays.
	site, err := url.Parse(other.site)
	require.NoError(t, err)

	copied := other.client.Jar.Cookies(site)
	require.NotEmpty(t, copied)
	other.done(http.MethodPost, "/v1/auth/logout", nil)
	assert.Empty(t, other.client.Jar.Cookies(site))
	other.client.Jar.SetCookies(site, copied)
	other.refused(http.StatusUnauthorized, unauthorized, http.MethodGet, "/v1/me", nil)
	a.get("/v1/me")
}

// Scenario: E2E-IAM-003.
func TestVerifyEmail(t *testing.T) {
	t.Parallel()

	a := register(t, "Cô Lan")
	link := object{"token": mailToken(t, a.email, "Xác minh email")}
	visitor(t).refused(http.StatusUnauthorized, unauthorized, http.MethodPost, "/v1/auth/email/verify", link)
	register(t, "Thầy Minh").refused(http.StatusConflict, "wrong_account", http.MethodPost, "/v1/auth/email/verify", link)
	a.done(http.MethodPost, "/v1/auth/email/verify", link)
	assert.Equal(t, true, a.get("/v1/me").obj("user")["email_verified"])
}

// Scenario: E2E-IAM-004.
func TestForgottenPassword(t *testing.T) {
	t.Parallel()

	const fresh = "mat khau moi hon"

	a := register(t, "Cô Lan")
	reader := visitor(t)
	reader.must(http.StatusAccepted, http.MethodPost, "/v1/auth/password/forgot", object{"email": a.email})

	token := mailToken(t, a.email, "Đặt lại mật khẩu")
	reset := object{"token": token, "password": fresh}
	reader.refused(http.StatusBadRequest, "weak_password", http.MethodPost, "/v1/auth/password/reset", object{"token": token, "password": "12345678"})
	reader.done(http.MethodPost, "/v1/auth/password/reset", reset)

	a.refused(http.StatusUnauthorized, unauthorized, http.MethodGet, "/v1/me", nil)
	reader.refused(http.StatusNotFound, linkInvalid, http.MethodPost, "/v1/auth/password/reset", reset)
	reader.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", login(a, password))
	reader.post("/v1/auth/login", login(a, fresh))
}

// Scenario: E2E-IAM-005.
func TestForgottenPasswordDoesNotTellWhoHasAnAccount(t *testing.T) {
	t.Parallel()

	known, a := register(t, "Cô Lan"), visitor(t)
	first, body := a.send(http.MethodPost, "/v1/auth/password/forgot", object{"email": known.email})
	second, other := a.send(http.MethodPost, "/v1/auth/password/forgot", object{"email": unique("khong-co")})
	assert.Equal(t, first, second)
	assert.Equal(t, body, other)
}

// Scenario: E2E-IAM-006.
func TestRegisterRefusesBadInput(t *testing.T) {
	t.Parallel()

	known, a := register(t, "Cô Lan"), visitor(t)
	form := func(email, password, name string) object {
		return object{"email": email, "password": password, "display_name": name}
	}

	a.refused(http.StatusConflict, "email_taken", http.MethodPost, "/v1/auth/register", form(known.email, password, "Khác"))
	a.refused(http.StatusBadRequest, "invalid_email", http.MethodPost, "/v1/auth/register", form("khong-phai-email", password, "Lan"))
	a.refused(http.StatusBadRequest, "weak_password", http.MethodPost, "/v1/auth/register", form(unique("a"), "ngan", "Lan"))
	a.refused(http.StatusBadRequest, "weak_password", http.MethodPost, "/v1/auth/register", form(unique("a"), "password", "Lan"))
	a.refused(http.StatusBadRequest, required, http.MethodPost, "/v1/auth/register", form(unique("a"), password, " "))
	a.refused(http.StatusUnauthorized, unauthorized, http.MethodGet, "/v1/me", nil)
}

// Scenario: E2E-IAM-007.
func TestPasswordsCannotBeGuessed(t *testing.T) {
	t.Parallel()

	a, guesser := register(t, "Cô Lan"), visitor(t)
	for range 10 {
		guesser.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", login(a, "doan mo"))
	}

	guesser.refused(http.StatusTooManyRequests, "too_many_attempts", http.MethodPost, "/v1/auth/login", login(a, password))

	// The owner, elsewhere, is not locked out.
	visitor(t).post("/v1/auth/login", login(a, password))
}
