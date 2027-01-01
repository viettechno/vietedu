package scenarios_test

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // G505: RFC 6238.
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The people who run the service sign in on another site, with a two-step code.

const (
	adminGroup   = "Quản trị hệ thống"
	supportGroup = "Hỗ trợ khách hàng"
)

// Setting an account up is limited to a few times per address and quarter of an
// hour, so all scenarios share these two.
var shared struct {
	mu             sync.Mutex
	admin, support *actor
}

func staffVisitor(t *testing.T) *actor {
	t.Helper()

	a := visitor(t)
	a.site, a.api = opsURL, opsContract

	return a
}

// as is the same person in another scenario.
func (a *actor) as(t *testing.T) *actor {
	t.Helper()

	same := *a
	same.t = t

	return &same
}

func administrator(t *testing.T) *actor {
	t.Helper()
	shared.mu.Lock()
	defer shared.mu.Unlock()

	if shared.admin == nil {
		require.NotEmpty(t, createAdmin, "BLACKBOX_CREATE_ADMIN is not set; `make blackbox-test` sets it")

		words := append(strings.Fields(createAdmin), unique("quantri"), "Quản trị")
		output, err := exec.CommandContext(t.Context(), words[0], words[1:]...).Output() //nolint:gosec // G204: set by whoever runs the suite.
		require.NoError(t, err)

		at := strings.Index(string(output), opsURL+"/thiet-lap#")
		require.GreaterOrEqual(t, at, 0, "no link in the output")
		admin, _ := setUp(t, strings.Fields(string(output)[at:])[0])

		// Those of earlier runs, so that there is one administrator, as on the first day.
		for _, other := range admin.get("/v1/staff").items("staff") {
			if other["is_self"] != true && other.text("status") == "ACTIVE" {
				admin.patch("/v1/staff/"+other.text("id"), object{"disabled": true})
			}
		}

		shared.admin = admin
	}

	return shared.admin.as(t)
}

func support(t *testing.T) *actor {
	t.Helper()

	admin := administrator(t)

	shared.mu.Lock()
	defer shared.mu.Unlock()

	if shared.support == nil {
		shared.support, _ = setUp(t, admin.staff("Mai", supportGroup).text("link"))
	}

	return shared.support.as(t)
}

// staff adds a colleague and returns the answer, with the link to set the account up.
func (a *actor) staff(name string, groups ...string) object {
	a.t.Helper()

	ids := list{}
	for _, group := range groups {
		ids = append(ids, a.group(group)["id"])
	}

	return a.create("/v1/staff", object{"email": unique("noibo"), "display_name": name, "group_ids": ids})
}

func (a *actor) group(name string) object {
	a.t.Helper()

	return where(a.get("/v1/groups").items("groups"), "name", name)
}

// setUp opens the link that a new member of staff gets, and returns the secret of their two-step codes.
func setUp(t *testing.T, link string) (who *actor, secret string) {
	t.Helper()

	who = staffVisitor(t)
	shown := who.post("/v1/setup/lookup", object{"token": tokenOf(link)})
	who.name, who.email, secret = shown.text("display_name"), shown.text("email"), shown.text("secret")
	who.post("/v1/setup", object{"token": tokenOf(link), "password": password, "code": codeOf(t, secret, 0)})

	return who, secret
}

// codeOf is what an authenticator app shows, now or some periods later.
func codeOf(t *testing.T, secret string, later int64) string {
	t.Helper()

	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	require.NoError(t, err)

	mac := hmac.New(sha1.New, key)
	require.NoError(t, binary.Write(mac, binary.BigEndian, time.Now().Unix()/30+later))
	sum := mac.Sum(nil)

	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff%1_000_000)
}

// looking opens the data of a center for support, and returns the path of that access.
func (a *actor) looking(orgID, scope string) string {
	a.t.Helper()

	return "/v1/support-accesses/" + a.create("/v1/organizations/"+orgID+"/support-accesses",
		object{"scope": scope, "reason": supportReason}).text("id")
}

func (a *actor) closed(path string) {
	a.t.Helper()
	a.refused(http.StatusForbidden, accessClosed, http.MethodGet, path, nil)
}
