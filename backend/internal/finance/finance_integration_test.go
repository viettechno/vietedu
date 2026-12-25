//go:build integration

package finance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/finance"
	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const password = "mat khau du dai" //nolint:gosec // G101: only for tests.

type (
	object = map[string]any
	list   = []any
)

var ict = time.FixedZone("ICT", 7*60*60)

func today() time.Time {
	year, month, date := time.Now().In(ict).Date()

	return time.Date(year, month, date, 0, 0, 0, 0, ict)
}

func day(date time.Time) string { return date.Format(time.DateOnly) }

// days from today.
func days(count int) string { return day(today().AddDate(0, 0, count)) }

// lastMonth is a day of the month before this one, which is over.
func lastMonth(date int) time.Time {
	now := today()

	return time.Date(now.Year(), now.Month()-1, date, 0, 0, 0, 0, ict)
}

func monthOf(date time.Time) string { return date.Format("2006-01") }

type app struct {
	t     *testing.T
	url   string
	owner *pgx.Conn // past row-level security
}

func start(t *testing.T) *app {
	t.Helper()

	pg := pgtest.StartMigrated(t)
	a := &app{t: t, owner: pg.Owner(t)}
	logger, database := slog.New(slog.DiscardHandler), pg.App(t)

	accounts, err := identity.New(t.Context(), identity.Options{DB: database, Logger: logger, PublicURL: "http://app.test"})
	require.NoError(t, err)

	money := finance.New(finance.Options{DB: database, Logger: logger, Accounts: accounts})
	classes := learning.New(learning.Options{DB: database, Logger: logger, Accounts: accounts, Billing: money})
	server := httptest.NewServer(httpapi.New(logger, database, accounts.Register, classes.Register, money.Register))
	t.Cleanup(server.Close)

	a.url = server.URL

	return a
}

func (a *app) scan(into any, sql string, args ...any) {
	a.t.Helper()
	require.NoError(a.t, a.owner.QueryRow(a.t.Context(), sql, args...).Scan(into))
}

func (a *app) exec(sql string, args ...any) {
	a.t.Helper()

	_, err := a.owner.Exec(a.t.Context(), sql, args...)
	require.NoError(a.t, err)
}

func (a *app) count(table string) int {
	a.t.Helper()

	var found int

	a.scan(&found, `SELECT count(*) FROM finance.`+table)

	return found
}

// person is someone signed in, working in one organization.
type person struct {
	app    *app
	client *http.Client
	org    string // path
	orgID  string
}

func (a *app) register(name string) *person {
	a.t.Helper()

	jar, err := cookiejar.New(nil)
	require.NoError(a.t, err)

	p := &person{app: a, client: &http.Client{Jar: jar}}
	p.must(http.StatusCreated, http.MethodPost, "/v1/auth/register",
		object{"email": name + "@example.test", "password": password, "display_name": name})

	return p
}

func (a *app) center(owner string) *person {
	a.t.Helper()

	p := a.register(owner)
	p.orgID = text(p.must(http.StatusCreated, http.MethodPost, "/v1/organizations", object{"kind": "CENTER", "name": owner})["organization_id"])
	p.org = "/v1/organizations/" + p.orgID

	return p
}

func (p *person) hire(name, role string) *person {
	p.app.t.Helper()

	hired := p.app.register(name)
	hired.org, hired.orgID = p.org, p.orgID

	p.app.exec(`INSERT INTO identity.memberships (organization_id, user_id, role)
		SELECT $1, id, $2 FROM identity.users WHERE email = $3`, p.orgID, role, name+"@example.test")

	return hired
}

func (p *person) send(method, path string, body any) (int, []byte) {
	p.app.t.Helper()

	encoded, err := json.Marshal(body)
	require.NoError(p.app.t, err)

	request, err := http.NewRequestWithContext(p.app.t.Context(), method, p.app.url+path, bytes.NewReader(encoded))
	require.NoError(p.app.t, err)

	response, err := p.client.Do(request)
	require.NoError(p.app.t, err)

	defer func() { _ = response.Body.Close() }()

	answer, err := io.ReadAll(response.Body)
	require.NoError(p.app.t, err)

	return response.StatusCode, answer
}

func (p *person) must(status int, method, path string, body any) object {
	p.app.t.Helper()

	got, answer := p.send(method, path, body)
	require.Equal(p.app.t, status, got, "%s %s: %s", method, path, answer)

	decoded := object{}
	require.NoError(p.app.t, json.Unmarshal(answer, &decoded))

	return decoded
}

func (p *person) get(path string) object {
	p.app.t.Helper()

	return p.must(http.StatusOK, http.MethodGet, p.org+path, nil)
}

func (p *person) post(path string, body any) object {
	p.app.t.Helper()

	return p.must(http.StatusOK, http.MethodPost, p.org+path, body)
}

func (p *person) put(path string, body any) object {
	p.app.t.Helper()

	return p.must(http.StatusOK, http.MethodPut, p.org+path, body)
}

func (p *person) refused(status int, code, method, path string, body any) {
	p.app.t.Helper()
	assert.Equal(p.app.t, code, p.must(status, method, p.org+path, body)["code"], "%s %s", method, path)
}

func text(value any) string { return fmt.Sprint(value) }

// number reads an amount, which JSON holds as a float.
func number(value any) int64 {
	return int64(value.(float64)) //nolint:forcetypeassert,errcheck // A test may panic.
}

func numbers(from object, fields ...string) []int64 {
	found := make([]int64, len(fields))
	for i, field := range fields {
		found[i] = number(from[field])
	}

	return found
}

func items(value any) []object {
	found := []object{}
	for _, item := range value.(list) { //nolint:forcetypeassert,errcheck // A test may panic.
		found = append(found, item.(object)) //nolint:forcetypeassert,errcheck // A test may panic.
	}

	return found
}

func (p *person) student(name string) object {
	p.app.t.Helper()

	return p.must(http.StatusCreated, http.MethodPost, p.org+"/students", object{
		"full_name": name, "guardian": object{"full_name": "Mẹ " + name, "relation": "MOTHER", "phone": "0911111111", "email": ""},
	})
}

func (p *person) consent(student object, decision string) {
	p.app.t.Helper()
	p.must(http.StatusCreated, http.MethodPost, fmt.Sprintf("%s/students/%v/consents", p.org, student["id"]), object{
		"guardian_id": items(student["guardians"])[0]["id"], "decision": decision, "method": "PAPER", "decided_on": days(0),
		"evidence_note": "Tủ hồ sơ", "form_version": 1,
	})
}

func (p *person) policy(method string, terms object) object {
	p.app.t.Helper()

	return p.must(http.StatusCreated, http.MethodPost, p.org+"/tuition-policies",
		object{"name": "Cách tính " + time.Now().String(), "method": method, "terms": terms})
}

func (p *person) monthly(amount int, extra ...string) object {
	p.app.t.Helper()

	terms := object{"amount": amount, "monthly_due": "START"}
	for _, field := range extra {
		terms[field] = true
	}

	return p.policy("MONTHLY", terms)
}

func (p *person) packages(price, sessions int) object {
	p.app.t.Helper()

	return p.policy("PACKAGE", object{"amount": price, "package_sessions": sessions})
}

// class has no schedule: tests add the lessons they need.
func (p *person) class(name string, policy object) object {
	p.app.t.Helper()

	class := p.must(http.StatusCreated, http.MethodPost, p.org+"/classes", object{"name": name, "subject": "Toán", "teachers": list{}})
	if policy != nil {
		p.put(fmt.Sprintf("/classes/%v/tuition", class["id"]), object{"policy_id": policy["id"], "period_day": 1})
	}

	return class
}

// lesson adds a lesson of the weekly schedule, from 18:00 to 19:30, and returns its ID.
func (p *person) lesson(class object, date time.Time) string {
	p.app.t.Helper()

	var id string

	p.app.scan(&id, `
		INSERT INTO learning.class_sessions (organization_id, branch_id, class_id, planned_date, planned_time, starts_at, ends_at)
		SELECT organization_id, branch_id, id, $2::date, '18:00', $2::date + interval '11 hours', $2::date + interval '12.5 hours'
		FROM learning.classes WHERE id = $1 RETURNING id::text`, class["id"], day(date))

	return id
}

func (p *person) lessons(class object, dates ...time.Time) []string {
	p.app.t.Helper()

	ids := make([]string, len(dates))
	for i, date := range dates {
		ids[i] = p.lesson(class, date)
	}

	return ids
}

// firstDays returns the first days of the last month.
func firstDays(count int) []time.Time {
	dates := make([]time.Time, count)
	for i := range dates {
		dates[i] = lastMonth(i + 1)
	}

	return dates
}

func (p *person) cancel(session string) {
	p.app.t.Helper()
	p.app.exec(`UPDATE learning.class_sessions SET status = 'CANCELLED', cancel_reason = 'Mất điện' WHERE id = $1`, session)
}

// enroll returns the IDs of the enrollments, by the name of the student.
func (p *person) enroll(class object, from string, students ...object) map[string]string {
	p.app.t.Helper()

	ids := list{}
	for _, student := range students {
		ids = append(ids, student["id"])
	}

	found := map[string]string{}
	changed := p.must(http.StatusCreated, http.MethodPost, fmt.Sprintf("%s/classes/%v/enrollments", p.org, class["id"]),
		object{"student_ids": ids, "starts_on": from})

	for _, enrollment := range items(changed["enrollments"]) {
		found[text(enrollment["full_name"])] = text(enrollment["id"])
	}

	return found
}

func (p *person) withdraw(class object, enrollment, on string) {
	p.app.t.Helper()
	p.post(fmt.Sprintf("/classes/%v/enrollments/%s/changes", class["id"], enrollment), object{"action": "WITHDRAW", "on": on})
}

// mark marks a student, whatever they were marked before.
func (p *person) mark(session string, student object, status string) {
	p.app.t.Helper()

	path := "/sessions/" + session + "/attendance"
	for _, on := range items(p.get(path)["students"]) {
		if on["student_id"] == student["id"] {
			p.post(path, object{"reason": "Sửa", "marks": list{
				object{"student_id": student["id"], "status": status, "version": on["version"]},
			}})
		}
	}
}

func (p *person) tuition(student object) object {
	p.app.t.Helper()

	return p.get(fmt.Sprintf("/students/%v/tuition", student["id"]))
}

func (p *person) month(month string) object {
	p.app.t.Helper()

	return p.get("/tuition-months/" + month)
}

func (p *person) issue(month string, excluded ...string) object {
	p.app.t.Helper()

	return p.post("/tuition-months/"+month+"/issue",
		object{"revision": p.month(month)["revision"], "due_on": days(7), "excluded": append([]string{}, excluded...)})
}

// lines lists a month as "name amount state".
func lines(month object) []string {
	found := []string{}

	for _, line := range items(month["lines"]) {
		calculation := line["calculation"].(object) //nolint:forcetypeassert,errcheck // A test may panic.
		found = append(found, fmt.Sprintf("%v %d %v", line["full_name"], number(calculation["amount"]), line["state"]))
	}

	return found
}

func (p *person) tasks() object {
	p.app.t.Helper()

	return p.get("/tuition-tasks")
}

// pay confirms money for the latest statement that a charge is on.
func (p *person) pay(charge any, amount int) {
	p.app.t.Helper()

	var student, statement string

	p.app.scan(&student, `SELECT student_id::text FROM finance.receivables WHERE id = $1`, charge)
	p.app.scan(&statement, `
		SELECT s.id::text FROM finance.tuition_statements s JOIN finance.statement_items i ON i.statement_id = s.id
		WHERE i.receivable_id = $1 ORDER BY s.issued_at DESC, s.id DESC LIMIT 1`, charge)
	p.record(true, p.line(student, statement, amount))
}

// sound checks that stored totals match the lines they are made of.
func (a *app) sound() {
	a.t.Helper()

	var wrong int

	a.scan(&wrong, `
		SELECT count(*) FROM finance.receivables r WHERE adjusted_amount <>
			(SELECT coalesce(sum(amount), 0) FROM finance.adjustments x WHERE x.receivable_id = r.id)`)
	assert.Zero(a.t, wrong, "adjusted amounts")
	a.scan(&wrong, `
		SELECT count(*) FROM finance.session_packages p WHERE status <> 'CLOSED' AND (status = 'ACTIVE') <>
			((SELECT coalesce(sum(delta), 0) FROM finance.session_ledger_entries l WHERE l.package_id = p.id) > 0)`)
	assert.Zero(a.t, wrong, "status of packages")
	a.scan(&wrong, `SELECT count(*) FROM finance.receivable_mismatches`)
	assert.Zero(a.t, wrong, "paid amounts")
	a.scan(&wrong, `
		SELECT count(*) FROM finance.payments p WHERE CASE WHEN status = 'CONFIRMED' THEN amount ELSE 0 END <>
			(SELECT coalesce(sum(amount), 0) FROM finance.payment_allocations x WHERE x.payment_id = p.id)
			+ (SELECT coalesce(sum(delta), 0) FROM finance.student_credit_entries x WHERE x.payment_id = p.id)`)
	assert.Zero(a.t, wrong, "where payments went")
	a.scan(&wrong, `SELECT count(*) FROM (SELECT FROM finance.student_credit_entries GROUP BY student_id HAVING sum(delta) < 0) x`)
	assert.Zero(a.t, wrong, "credit below zero")
}

// together sends the same request several times at once and counts the answers.
func (p *person) together(method, path string, body any) map[int]int {
	p.app.t.Helper()

	var (
		group sync.WaitGroup
		mu    sync.Mutex
	)

	statuses := map[int]int{}

	for range 5 {
		group.Go(func() {
			status, _ := p.send(method, p.org+path, body)

			mu.Lock()
			defer mu.Unlock()

			statuses[status]++
		})
	}

	group.Wait()

	return statuses
}

func TestPolicies(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	path := "/tuition-policies"
	create := func(name, method string, terms object) object {
		return object{"name": name, "method": method, "terms": terms}
	}

	made := p.must(http.StatusCreated, http.MethodPost, p.org+path, create("Tháng", "MONTHLY", object{"amount": 800_000, "monthly_due": "START"}))

	for code, body := range map[string]object{
		"invalid_amount":  create("A", "PACKAGE", object{"amount": 0, "package_sessions": 12}),
		"invalid_request": create("A", "MONTHLY", object{"amount": 1000}),
		"required":        create(" ", "PACKAGE", object{"amount": 1000, "package_sessions": 12}),
		"installments_mismatch": create("A", "COURSE", object{
			"amount": 1000, "course_sessions": 10, "installments": list{object{"amount": 900, "due_on": days(1)}},
		}),
	} {
		p.refused(http.StatusBadRequest, code, http.MethodPost, path, body)
	}

	p.refused(http.StatusConflict, "policy_name_taken", http.MethodPost, path, create("THÁNG", "PACKAGE", object{"amount": 1000, "package_sessions": 12}))

	// A new price holds from a month on; until then the old one does.
	next := day(today().AddDate(0, 1, 1-today().Day()))
	terms := object{"amount": 900_000, "monthly_due": "START"}
	one := fmt.Sprintf("%s/%v", path, made["id"])
	changed := p.put(one, object{"name": "Tháng", "effective_from": next, "terms": terms})
	assert.EqualValues(t, 800_000, number(changed["current"].(object)["amount"])) //nolint:forcetypeassert,errcheck // A test may panic.
	require.Len(t, items(changed["upcoming"]), 1)
	assert.EqualValues(t, 900_000, number(items(changed["upcoming"])[0]["amount"]))

	// The same terms again only rename.
	renamed := p.put(one, object{"name": "Theo tháng", "effective_from": next, "terms": terms})
	assert.Equal(t, "Theo tháng", renamed["name"])
	assert.Len(t, items(renamed["upcoming"]), 1)

	terms["amount"] = 950_000
	p.refused(http.StatusBadRequest, "invalid_date", http.MethodPut, one, object{"name": "A", "effective_from": day(lastMonth(1)), "terms": terms})
	p.refused(http.StatusNotFound, "not_found", http.MethodPut, path+"/"+p.orgID, object{"name": "A", "effective_from": next, "terms": terms})
	assert.Equal(t, "Theo tháng", items(p.get(path)["policies"])[0]["name"])
}

// TUI-01, TUI-02 and the formula for a month.
func TestMonth(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.monthly(800_000))
	an, binh, chi := p.student("An"), p.student("Bình"), p.student("Chi")
	month := monthOf(lastMonth(1))

	p.lessons(class, firstDays(8)...)
	enrolled := p.enroll(class, day(lastMonth(1)), an, chi)
	p.enroll(class, day(lastMonth(5)), binh)
	p.put("/enrollments/"+enrolled["Chi"]+"/tuition",
		object{"policy_id": nil, "discount_percent": 10, "discount_amount": 0, "discount_reason": "Anh em", "discount_until": ""})

	draft := p.month(month)
	assert.Equal(t, []string{"An 800000 READY", "Bình 400000 READY", "Chi 720000 READY"}, lines(draft))
	assert.EqualValues(t, 8, number(items(draft["classes"])[0]["unmarked"]), "nobody was marked")
	assert.Zero(t, a.count("receivables"), "a draft writes nothing")

	path := "/tuition-months/" + month + "/issue"
	body := object{"revision": draft["revision"], "due_on": days(7), "excluded": list{enrolled["Chi"]}}
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, path, object{"revision": "x", "due_on": days(7), "excluded": list{}})
	p.refused(http.StatusBadRequest, "invalid_date", http.MethodPost, path, object{"revision": "x", "due_on": days(-1), "excluded": list{}})

	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, path, body))
	assert.Equal(t, 2, a.count("receivables"))
	assert.Equal(t, 2, a.count("tuition_statements"))

	after := p.month(month)
	assert.Equal(t, []string{"Chi 720000 READY"}, lines(after), "left for later")
	assert.Equal(t, []int64{2, 1_200_000}, numbers(after, "issued_count", "issued_amount"))

	p.issue(month)
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, path,
		object{"revision": p.month(month)["revision"], "due_on": days(7), "excluded": list{}})
	assert.Equal(t, 3, a.count("receivables"))

	of := p.tuition(binh)
	charge := items(of["charges"])[0]
	assert.Equal(t, []int64{400_000, 400_000, 0, 400_000}, numbers(charge, "original", "cost", "paid", "owed"))
	assert.Equal(t, []any{month, "6A", days(7), false}, []any{charge["month"], charge["class_name"], charge["due_on"], charge["overdue"]})
	assert.Equal(t, []int64{8, 4}, numbers(charge["calculation"].(object), "lessons", "attends")) //nolint:forcetypeassert,errcheck // A test may panic.
	assert.Regexp(t, `^VC[A-Z2-9]{10}$`, items(of["statements"])[0]["ref_code"])

	p.refused(http.StatusBadRequest, "invalid_date", http.MethodGet, "/tuition-months/2020-01", nil)
	a.sound()
}

// One student has one statement a month, with what they owe from before.
func TestOneStatementForAllClasses(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	policy := p.monthly(500_000)
	toan, van := p.class("Toán", policy), p.class("Văn", policy)
	an := p.student("An")
	before := time.Date(lastMonth(1).Year(), lastMonth(1).Month()-1, 1, 0, 0, 0, 0, ict)

	p.lessons(toan, before, lastMonth(1))
	p.lessons(van, lastMonth(2))
	p.enroll(toan, day(before), an)
	p.enroll(van, day(lastMonth(1)), an)

	p.issue(monthOf(before))
	p.issue(monthOf(lastMonth(1)))

	statements := items(p.tuition(an)["statements"])
	require.Len(t, statements, 2)
	assert.Equal(t, []int64{1_500_000, 1_500_000}, numbers(statements[0], "amount", "owed"))
	assert.Len(t, statements[0]["charges"], 3)
	assert.EqualValues(t, 1_500_000, number(p.tuition(an)["owed"]), "an old debt on a new statement is not owed twice")
}

// TUI-05: a new price or discount never changes what was issued.
func TestIssuedPricesStay(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	policy := p.monthly(800_000)
	class := p.class("6A", policy)
	an := p.student("An")
	p.lessons(class, firstDays(4)...)
	enrolled := p.enroll(class, day(lastMonth(1)), an)
	p.issue(monthOf(lastMonth(1)))

	p.put(fmt.Sprintf("/tuition-policies/%v", policy["id"]), object{
		"name": "Mới", "effective_from": day(today().AddDate(0, 0, 1-today().Day())), "terms": object{"amount": 900_000, "monthly_due": "START"},
	})
	p.put("/enrollments/"+enrolled["An"]+"/tuition",
		object{"policy_id": nil, "discount_percent": 0, "discount_amount": 100_000, "discount_reason": "Khó khăn", "discount_until": ""})

	assert.EqualValues(t, 800_000, number(p.tuition(an)["owed"]))
	assert.Empty(t, p.tasks()["changed"])
}

// A class that opens in the middle of a month is charged from that day to the
// same day of the next month.
func TestMonthFromTheOpeningDay(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	policy := p.monthly(800_000)
	class := p.class("6A", nil)
	before := lastMonth(1).AddDate(0, -1, 0)
	opened := before.AddDate(0, 0, 19)
	an, binh := p.student("An"), p.student("Bình")

	// Two lessons in the month it opens, two in the next, and one that begins the next period.
	p.lessons(class, opened, before.AddDate(0, 0, 24), lastMonth(5), lastMonth(19), lastMonth(20))
	p.enroll(class, day(opened), an)
	p.enroll(class, day(lastMonth(1)), binh)

	path := fmt.Sprintf("/classes/%v/tuition", class["id"])
	assert.Equal(t, day(opened), p.get(path)["first_lesson"])
	p.refused(http.StatusBadRequest, "invalid_request", http.MethodPut, path, object{"policy_id": policy["id"], "period_day": 32})
	p.put(path, object{"policy_id": policy["id"], "period_day": 20})

	month := p.month(monthOf(before))
	assert.Equal(t, []string{"An 800000 READY", "Bình 400000 READY"}, lines(month))

	calculation := items(month["lines"])[0]["calculation"].(object) //nolint:forcetypeassert,errcheck // A test may panic.
	assert.Equal(t, []any{day(opened), day(lastMonth(19))}, []any{calculation["from"], calculation["to"]})
	assert.Equal(t, []string{"An 800000 READY", "Bình 800000 READY"}, lines(p.month(monthOf(lastMonth(1)))))

	p.issue(monthOf(before))
	assert.Empty(t, p.tasks()["changed"])
	p.refused(http.StatusConflict, "policy_in_use", http.MethodPut, path, object{"policy_id": policy["id"], "period_day": 1})
	a.sound()
}

// ATT-03 and the lessons that the center cancels.
func TestCorrections(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.monthly(800_000, "excused_absence_reduces"))
	an := p.student("An")
	month := monthOf(lastMonth(1))
	sessions := p.lessons(class, firstDays(8)...)
	p.enroll(class, day(lastMonth(1)), an)

	// A canceled lesson is made up, so nobody pays less, before or after that.
	binh := p.student("Bình")
	p.enroll(class, day(lastMonth(5)), binh)
	p.cancel(sessions[7])
	assert.Equal(t, []string{"An 800000 READY", "Bình 400000 READY"}, lines(p.month(month)))
	p.app.exec(`UPDATE learning.class_sessions SET planned_time = NULL WHERE id = $1`, p.lesson(class, lastMonth(20)))
	assert.Equal(t, []string{"An 800000 READY", "Bình 400000 READY"}, lines(p.month(month)))
	p.issue(month)

	charge := items(p.tuition(an)["charges"])[0]
	recalculate := fmt.Sprintf("/charges/%v/recalculation", charge["id"])
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, recalculate, object{"amount": 800_000, "apply": true})

	// Paid, and then a lesson turns out to be excused: 7 of 8.
	p.pay(charge["id"], 800_000)
	p.mark(sessions[0], an, "EXCUSED")

	changed := items(p.tasks()["changed"])
	require.Len(t, changed, 1)
	assert.EqualValues(t, 700_000, number(changed[0]["after"].(object)["amount"])) //nolint:forcetypeassert,errcheck // A test may panic.
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, recalculate, object{"amount": 1, "apply": true})

	of := p.post(recalculate, object{"amount": 700_000, "apply": true})
	assert.Equal(t, []int64{0, 100_000}, numbers(of, "owed", "credit"))
	charge = items(of["charges"])[0]
	assert.Equal(t, []int64{800_000, 700_000, 700_000}, numbers(charge, "original", "cost", "paid"))
	assert.EqualValues(t, -100_000, number(items(charge["adjustments"])[0]["amount"]))
	assert.Empty(t, p.tasks()["changed"])

	// Another change, which the center does not follow.
	p.mark(sessions[1], an, "EXCUSED")
	of = p.post(recalculate, object{"amount": 600_000, "apply": false})
	assert.Equal(t, []int64{0, 100_000}, numbers(of, "owed", "credit"))
	assert.Empty(t, p.tasks()["changed"])

	// So that lesson is owed instead, and the one that was taken off is not.
	owing := items(p.get("/owed-makeups")["students"])
	require.Len(t, owing, 1)
	require.Len(t, items(owing[0]["lessons"]), 1)
	assert.Equal(t, sessions[1], items(owing[0]["lessons"])[0]["session_id"])

	// Back again: they came both times. What was kept does not add up to more than the fee.
	p.mark(sessions[0], an, "PRESENT")
	p.mark(sessions[1], an, "PRESENT")
	of = p.post(recalculate, object{"amount": 800_000, "apply": true})
	assert.Equal(t, []int64{100_000, 100_000}, numbers(of, "owed", "credit"))
	assert.EqualValues(t, 800_000, number(items(of["charges"])[0]["cost"]))

	// Another canceled lesson changes nothing either.
	p.cancel(sessions[6])
	assert.Empty(t, p.tasks()["changed"])
	a.sound()
}

func TestAdjustments(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.monthly(500_000))
	an := p.student("An")
	p.lessons(class, lastMonth(1))
	p.enroll(class, day(lastMonth(1)), an)
	p.issue(monthOf(lastMonth(1)))

	path := fmt.Sprintf("/charges/%v/adjustments", items(p.tuition(an)["charges"])[0]["id"])
	adjust := func(amount, cost int) object { return object{"amount": amount, "cost": cost, "reason": "Hỗ trợ"} }

	p.refused(http.StatusBadRequest, "invalid_amount", http.MethodPost, path, adjust(0, 500_000))
	p.refused(http.StatusBadRequest, "invalid_amount", http.MethodPost, path, adjust(-500_001, 500_000))
	p.refused(http.StatusBadRequest, "required", http.MethodPost, path, object{"amount": -1, "cost": 500_000, "reason": " "})
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, path, adjust(-100_000, 500_000)))
	assert.EqualValues(t, 400_000, number(p.tuition(an)["owed"]))

	debts := p.get("/debts")
	assert.Equal(t, []int64{400_000, 0, 0}, numbers(debts, "owed", "overdue", "credit"))
	assert.Equal(t, days(7), items(debts["students"])[0]["due_on"])
	assert.Empty(t, p.get("/debts?overdue=true")["students"])

	a.exec(`UPDATE finance.receivables SET due_on = current_date - 3`)
	assert.EqualValues(t, 400_000, number(p.get("/debts?overdue=true")["overdue"]))

	// Partly paid: what is taken off beyond the debt becomes credit.
	p.pay(items(p.tuition(an)["charges"])[0]["id"], 300_000)
	of := p.post(path, adjust(-250_000, 400_000))
	assert.Equal(t, []int64{0, 0, 150_000}, numbers(of, "owed", "overdue", "credit"))
	a.sound()
}

// PKG-01 to PKG-05.
func TestPackages(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.packages(100_000, 3))
	an := p.student("An")
	sessions := p.lessons(class, firstDays(6)...)
	next := p.lesson(class, today().AddDate(0, 0, 9))
	enrolled := p.enroll(class, day(lastMonth(1)), an)

	// PKG-01: charged before the first lesson, without anyone asking.
	of := p.tuition(an)
	assert.EqualValues(t, 300_000, number(of["owed"]))
	assert.EqualValues(t, 3, number(items(of["enrollments"])[0]["sessions_left"]))
	assert.Equal(t, days(8), items(of["charges"])[0]["due_on"], "the day before the next lesson")
	assert.Len(t, items(of["statements"]), 1)
	assert.Empty(t, p.tasks()["to_charge"])

	left := func() int64 {
		return number(items(p.tuition(an)["enrollments"])[0]["sessions_left"])
	}

	// PKG-03: absences take nothing, excused or not. PKG-02: the same mark again neither.
	p.mark(sessions[0], an, "PRESENT")
	p.mark(sessions[0], an, "PRESENT")
	p.mark(sessions[1], an, "ABSENT")
	p.mark(sessions[2], an, "EXCUSED")
	assert.EqualValues(t, 2, left())

	// PKG-05: two left. The next package is one click, and two clicks are not two packages.
	tasks := items(p.tasks()["to_charge"])
	require.Len(t, tasks, 1)
	assert.Equal(t, []int64{1, 2, 3, 300_000}, numbers(tasks[0], "packages", "sessions_left", "sessions", "amount"))

	// Being late takes a session, and a correction gives it back.
	p.mark(sessions[1], an, "LATE")
	assert.EqualValues(t, 1, left())
	p.mark(sessions[0], an, "ABSENT")
	assert.EqualValues(t, 2, left())

	// PKG-04: beyond the package is a debt that the next one pays.
	for _, session := range []string{sessions[0], sessions[2], sessions[3], sessions[4]} {
		p.mark(session, an, "PRESENT")
	}

	assert.EqualValues(t, -2, left())

	body := object{"enrollments": list{object{"enrollment_id": enrolled["An"], "packages": 1, "amount": 300_000}}}
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, "/tuition-charges", body))
	assert.EqualValues(t, 1, left())
	assert.Equal(t, 2, a.count("session_packages"))
	assert.EqualValues(t, 600_000, number(p.tuition(an)["owed"]))

	// Taking back a session that the second package paid for returns it.
	p.mark(sessions[4], an, "ABSENT")
	assert.EqualValues(t, 2, left())

	require.NotEmpty(t, next)
	a.sound()
}

// TUI-10: they come back at lesson 11 and pay nothing.
func TestComingBack(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	course := p.policy("COURSE", object{
		"amount": 3_000_000, "course_sessions": 24, "installments": list{object{"amount": 3_000_000, "due_on": days(20)}},
	})
	first, second := p.class("Khóa cũ", course), p.class("Khóa mới", course)
	an := p.student("An")

	p.lessons(first, firstDays(10)...)
	p.lessons(second, firstDays(10)...)

	old := p.enroll(first, day(lastMonth(1)), an)["An"]
	p.withdraw(first, old, days(-1))
	p.post("/enrollments/"+old+"/settlement", object{"amount": 1_750_000, "leaving": "RESERVE"})
	p.enroll(second, days(0), an)

	of := p.tuition(an)
	assert.EqualValues(t, 3_000_000, number(of["owed"]), "only the first course")
	assert.Empty(t, of["reserved"])
	assert.Empty(t, p.tasks()["to_charge"])
	a.sound()
}

// TUI-09 and TUI-11: lessons that were not had can be kept, and are used in another class of the course.
func TestReservedLessons(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	course := p.policy("COURSE", object{
		"amount": 3_000_000, "course_sessions": 24, "on_leaving": "RESERVE",
		"installments": list{object{"amount": 3_000_000, "due_on": days(20)}},
	})
	first, second := p.class("Lớp 1", course), p.class("Lớp 2", course)
	third := p.class("Lớp 3", course)
	an := p.student("An")
	p.lessons(first, firstDays(10)...)
	p.lessons(second, firstDays(6)...)

	settle := func(enrollment string, amount int, leaving string) object {
		return p.post("/enrollments/"+enrollment+"/settlement", object{"amount": amount, "leaving": leaving})
	}

	old := p.enroll(first, day(lastMonth(1)), an)["An"]
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, "/enrollments/"+old+"/settlement", object{"amount": 0, "leaving": "RESERVE"})
	p.withdraw(first, old, days(-1))

	task := items(p.tasks()["to_settle"])[0]
	assert.Equal(t, "RESERVE", task["on_leaving"])
	assert.Equal(t, []int64{24, 10, 14}, numbers(task, "sessions", "had", "unused"))
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4},
		p.together(http.MethodPost, "/enrollments/"+old+"/settlement", object{"amount": 1_750_000, "leaving": "RESERVE"}))
	assert.Empty(t, p.tasks()["to_settle"])

	of := p.tuition(an)
	assert.EqualValues(t, 3_000_000, number(of["owed"]), "what they owe stays")
	assert.EqualValues(t, 14, number(items(of["reserved"])[0]["sessions"]))

	// 18 lessons remain in the second class, and 14 were kept. The other 4 wait for the accountant.
	again := p.enroll(second, days(0), an)["An"]
	of = p.tuition(an)
	assert.EqualValues(t, 3_000_000, number(of["owed"]))
	assert.NotEmpty(t, of["reserved"])
	assert.Equal(t, []int64{14, 4, 500_000}, numbers(items(p.tasks()["to_charge"])[0], "reserved", "sessions", "amount"))
	p.post("/tuition-charges", object{"enrollments": list{object{"enrollment_id": again, "packages": 0, "amount": 500_000}}})
	of = p.tuition(an)
	assert.EqualValues(t, 3_500_000, number(of["owed"]))
	assert.Empty(t, of["reserved"])

	// They leave that one after none of them, and take money back for the four. The 14 stay kept.
	a.exec(`UPDATE learning.enrollments SET starts_on = current_date - 5 WHERE id = $1`, again)
	p.withdraw(second, again, days(-1))
	task = items(p.tasks()["to_settle"])[0]
	assert.Equal(t, []int64{18, 0, 18, 500_000}, numbers(task, "sessions", "had", "unused", "amount"))

	of = settle(again, 500_000, "REFUND")
	assert.EqualValues(t, 3_000_000, number(of["owed"]))
	assert.EqualValues(t, 14, number(items(of["reserved"])[0]["sessions"]))

	// Going on where they can costs nothing. More was kept than the third class has: the rest stays.
	p.lessons(third, firstDays(20)...)
	p.enroll(third, days(0), an)
	of = p.tuition(an)
	assert.EqualValues(t, 3_000_000, number(of["owed"]))
	assert.EqualValues(t, 10, number(items(of["reserved"])[0]["sessions"]))
	assert.Empty(t, p.tasks()["to_charge"])
	a.sound()
}

// Kept lessons also cover a course that was charged in full before they were kept.
func TestReservedLessonsAfterwards(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	course := p.policy("COURSE", object{
		"amount": 3_000_000, "course_sessions": 24, "installments": list{
			object{"amount": 2_000_000, "due_on": days(1)}, object{"amount": 1_000_000, "due_on": days(20)},
		},
	})
	first, second, third := p.class("Lớp 1", course), p.class("Lớp 2", course), p.class("Lớp 3", course)
	other := p.class("Lớp khác", course)
	p.must(http.StatusOK, http.MethodPatch, fmt.Sprintf("%s/classes/%v", p.org, other["id"]), object{"subject": "Toán", "course": "Toán 9"})
	an := p.student("An")
	p.lessons(first, firstDays(10)...)
	p.lessons(second, firstDays(6)...)
	p.lessons(third, firstDays(8)...)

	old := p.enroll(first, day(lastMonth(1)), an)["An"]
	p.withdraw(first, old, days(-1))
	p.enroll(other, days(0), an)
	again := p.enroll(second, days(0), an)["An"]
	assert.EqualValues(t, 3_000_000+3_000_000+2_250_000, number(p.tuition(an)["owed"]))

	// 14 of the 18 lessons of the second class are covered. The other course is not.
	of := p.post("/enrollments/"+old+"/settlement", object{"amount": 1_750_000, "leaving": "RESERVE"})
	assert.EqualValues(t, 3_000_000+3_000_000+500_000, number(of["owed"]))
	assert.Empty(t, of["reserved"])

	// They move to the third class, which charges its 16 lessons. What was kept moves along, and is not given back in money.
	p.post(fmt.Sprintf("/classes/%v/enrollments/%s/changes", second["id"], again),
		object{"action": "TRANSFER", "on": days(1), "to_class_id": third["id"]})
	a.exec(`UPDATE learning.enrollments SET starts_on = starts_on - 1, ends_on = ends_on - 1 WHERE id = $1`, again)

	task := items(p.tasks()["to_settle"])[0]
	assert.Equal(t, "TRANSFERRED", task["reason"])
	assert.Equal(t, []int64{18, 0, 18, 500_000}, numbers(task, "sessions", "had", "unused", "amount"))

	path := "/enrollments/" + again + "/settlement"
	p.refused(http.StatusBadRequest, "invalid_request", http.MethodPost, path, object{"amount": 500_000, "leaving": "RESERVE"})
	of = p.post(path, object{"amount": 500_000, "leaving": "REFUND"})
	assert.EqualValues(t, 3_000_000+3_000_000+250_000, number(of["owed"]), "2 of 16 lessons")
	assert.Empty(t, of["reserved"])
	a.sound()
}

// What was kept is neither lost nor used twice, however they go on.
func TestReservedLessonsStay(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	course := p.policy("COURSE", object{
		"amount": 2_400_000, "course_sessions": 24, "installments": list{object{"amount": 2_400_000, "due_on": days(20)}},
	})
	first, second, third := p.class("Lớp 1", course), p.class("Lớp 2", course), p.class("Lớp 3", course)
	an, binh := p.student("An"), p.student("Bình")
	p.lessons(first, firstDays(10)...)
	p.lessons(second, firstDays(10)...)
	sessions := p.lessons(third, firstDays(6)...)

	reserve := func(student object) {
		old := p.enroll(first, day(lastMonth(1)), student)[text(student["full_name"])]
		p.withdraw(first, old, days(-1))
		p.post("/enrollments/"+old+"/settlement", object{"amount": 1_400_000, "leaving": "RESERVE"})
	}

	// An uses all 14 and leaves again: the policy gives nothing back, but those lessons are asked about.
	reserve(an)
	again := p.enroll(second, days(0), an)["An"]
	assert.Empty(t, p.tuition(an)["reserved"])
	a.exec(`UPDATE learning.enrollments SET starts_on = current_date - 5 WHERE id = $1`, again)
	p.withdraw(second, again, days(-1))

	task := items(p.tasks()["to_settle"])[0]
	assert.Equal(t, []int64{14, 0, 14, 0}, numbers(task, "sessions", "had", "unused", "amount"))
	p.post("/enrollments/"+again+"/settlement", object{"amount": 0, "leaving": "NONE"})
	assert.EqualValues(t, 14, number(items(p.tuition(an)["reserved"])[0]["sessions"]))

	// Bình starts earlier, which waits, and leaves after 6 lessons before anyone looked at it.
	reserve(binh)
	waiting := p.enroll(third, day(lastMonth(1)), binh)["Bình"]
	assert.Equal(t, []int64{14, 10}, numbers(items(p.tasks()["to_charge"])[0], "reserved", "sessions"))
	p.withdraw(third, waiting, days(-1))
	assert.Empty(t, p.tasks()["to_charge"], "they never came")
	p.mark(sessions[5], binh, "PRESENT")

	// Where they come back to next waits until those six are taken off.
	p.enroll(second, days(0), binh)
	assert.Empty(t, p.tuition(binh)["charges"].([]any)[1:], "only the first course") //nolint:errcheck,forcetypeassert // A test may panic.

	for _, task := range items(p.tasks()["to_charge"]) {
		assert.Equal(t, task["class_name"] != "Lớp 3", task["waits"])
	}

	at := slices.IndexFunc(items(p.tasks()["to_charge"]), func(task object) bool { return task["waits"] == false })
	assert.Equal(t, []int64{6, 0, 0}, numbers(items(p.tasks()["to_charge"])[at], "reserved", "sessions", "amount"))
	p.post("/tuition-charges", object{"enrollments": list{object{"enrollment_id": waiting, "packages": 0, "amount": 0}}})
	assert.EqualValues(t, 8, number(items(p.tuition(binh)["reserved"])[0]["sessions"]))
	assert.Equal(t, []int64{8, 6, 600_000}, numbers(items(p.tasks()["to_charge"])[0], "reserved", "sessions", "amount"))
	a.sound()
}

// A pause does not keep a course from using what was kept elsewhere.
func TestReservedLessonsInAPause(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	course := p.policy("COURSE", object{
		"amount": 2_400_000, "course_sessions": 24, "installments": list{object{"amount": 2_400_000, "due_on": days(20)}},
	})
	first, second := p.class("Lớp 1", course), p.class("Lớp 2", course)
	an := p.student("An")
	p.lessons(first, firstDays(10)...)

	old := p.enroll(first, day(lastMonth(1)), an)["An"]
	paused := p.enroll(second, days(0), an)["An"]
	p.post(fmt.Sprintf("/classes/%v/enrollments/%s/changes", second["id"], paused), object{"action": "PAUSE", "on": days(0)})
	p.withdraw(first, old, days(-1))
	of := p.post("/enrollments/"+old+"/settlement", object{"amount": 1_400_000, "leaving": "RESERVE"})
	assert.EqualValues(t, 2_400_000+1_000_000, number(of["owed"]))
	assert.Empty(t, of["reserved"])
	a.sound()
}

// Ending a class early, joining after its last lesson, and a transfer that is refused.
func TestCoursesThatEndOtherwise(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	course := p.policy("COURSE", object{
		"amount": 1_000_000, "course_sessions": 10, "on_leaving": "RESERVE",
		"installments": list{object{"amount": 1_000_000, "due_on": days(20)}},
	})
	short, full, picky := p.class("Lớp ngắn", course), p.class("Lớp đủ", course), p.class("Lớp duyệt", course)
	an, binh, chi := p.student("An"), p.student("Bình"), p.student("Chi")
	p.lessons(short, firstDays(4)...)
	p.lessons(full, firstDays(10)...)

	enrolled := p.enroll(short, day(lastMonth(1)), an, chi)

	// All ten lessons were before Bình came. Whether they pay is up to the accountant.
	p.enroll(full, days(0), binh)
	assert.Equal(t, []int64{0, 0}, numbers(items(p.tasks()["to_charge"])[0], "sessions", "amount"))
	assert.Empty(t, p.tuition(binh)["charges"])

	// Chi wants to go to a class that does not take them: the course was left, not moved.
	p.must(http.StatusOK, http.MethodPatch, fmt.Sprintf("%s/classes/%v", p.org, picky["id"]), object{"needs_approval": true})
	p.post(fmt.Sprintf("/classes/%v/enrollments/%s/changes", short["id"], enrolled["Chi"]),
		object{"action": "TRANSFER", "on": days(0), "to_class_id": picky["id"]})
	assert.Equal(t, "LEFT", items(p.tasks()["to_settle"])[0]["reason"])

	// The class ends after four lessons. An can keep the other six, but nobody is asked to.
	a.exec(`UPDATE learning.enrollments SET status = 'COMPLETED', ends_on = current_date - 1 WHERE id = $1`, enrolled["An"])
	require.Len(t, items(p.tasks()["to_settle"]), 1)
	task := items(p.tuition(an)["settlements"])[0]
	assert.Equal(t, "ENDED", task["reason"])
	assert.Equal(t, []int64{10, 4, 6, 600_000}, numbers(task, "sessions", "had", "unused", "amount"))
	p.post("/enrollments/"+enrolled["An"]+"/settlement", object{"amount": 600_000, "leaving": "RESERVE"})
	assert.EqualValues(t, 6, number(items(p.tuition(an)["reserved"])[0]["sessions"]))
	a.sound()
}

// What was agreed for a month stays when its lessons go away and come back.
func TestAgreedPriceStays(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.monthly(800_000))
	an := p.student("An")
	month := monthOf(lastMonth(1))

	p.lessons(class, firstDays(8)...)
	enrolled := p.enroll(class, day(lastMonth(1)), an)["An"]
	p.issue(month)

	charge := text(items(p.tuition(an)["charges"])[0]["id"])
	p.post("/charges/"+charge+"/adjustments", object{"amount": -300_000, "reason": "Đã hứa", "cost": 800_000})

	recalculate := func(starts, amount int) int64 {
		a.exec(`UPDATE learning.enrollments SET starts_on = $2 WHERE id = $1`, enrolled, lastMonth(starts))

		return number(p.post("/charges/"+charge+"/recalculation", object{"amount": amount, "apply": true})["owed"])
	}

	assert.EqualValues(t, 0, recalculate(8, 100_000))
	assert.EqualValues(t, 100_000, recalculate(5, 400_000))
	assert.EqualValues(t, 500_000, recalculate(1, 800_000))

	// Agreeing on something else begins from there.
	assert.EqualValues(t, 0, recalculate(8, 100_000))
	p.post("/charges/"+charge+"/adjustments", object{"amount": 50_000, "reason": "Tài liệu", "cost": 0})
	assert.EqualValues(t, 150_000, recalculate(7, 200_000))
	a.sound()
}

// Closing an expired package leaves the next one open.
func TestExpiredPackage(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.policy("PACKAGE", object{"amount": 100_000, "package_sessions": 2, "package_valid_days": 30}))
	an := p.student("An")
	enrolled := p.enroll(class, day(lastMonth(1)), an)
	p.post("/tuition-charges", object{"enrollments": list{object{"enrollment_id": enrolled["An"], "packages": 1, "amount": 200_000}}})
	assert.Empty(t, p.tasks()["to_settle"])

	a.exec(`UPDATE finance.session_packages SET expires_on = current_date - 3 WHERE seq = 1`)

	task := items(p.tasks()["to_settle"])[0]
	assert.Equal(t, "EXPIRED", task["reason"])
	assert.Equal(t, []int64{2, 0, 200_000}, numbers(task, "sessions", "had", "amount"))

	of := p.post("/enrollments/"+enrolled["An"]+"/settlement", object{"amount": 200_000, "leaving": "REFUND"})
	assert.EqualValues(t, 200_000, number(of["owed"]))
	assert.EqualValues(t, 2, number(items(of["enrollments"])[0]["sessions_left"]))
	assert.Empty(t, p.tasks()["to_settle"])
	a.sound()
}

// A month that was issued stays as it was when its lessons are planned again,
// and who has left stays charged as before.
func TestChangesAroundIssuedMonths(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.monthly(800_000))
	an, binh := p.student("An"), p.student("Bình")
	path := fmt.Sprintf("/classes/%v", class["id"])
	next := today().AddDate(0, 1, 1-today().Day())
	weekly := func(weekday int) object {
		return object{"from": day(next), "to": "", "slots": list{object{"weekday": weekday, "start_time": "18:00", "duration_minutes": 90}}}
	}

	p.put(path+"/schedule", weekly(1))
	p.enroll(class, day(next), an)
	p.issue(monthOf(next))
	p.put(path+"/schedule", weekly(3))
	assert.Empty(t, p.tasks()["changed"], "the new lessons are not planned until someone looks")

	// Bình was here last month and left halfway, after a lesson that was canceled.
	month := lastMonth(1)
	sessions := p.lessons(class, firstDays(8)...)
	enrolled := p.enroll(class, day(month), binh)
	p.cancel(sessions[3])
	p.withdraw(class, enrolled["Bình"], day(lastMonth(4)))
	assert.Equal(t, []string{"Bình 300000 READY"}, lines(p.month(monthOf(month))), "3 of 8, not made up for them")

	other := p.monthly(900_000)
	p.put(path+"/tuition", object{"policy_id": other["id"], "period_day": 1})
	assert.Equal(t, []string{"Bình 300000 READY"}, lines(p.month(monthOf(month))), "at the price when they left")
}

// A lesson that is made up in another class is one of the student's own class.
func TestMakeups(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	monthly, prepaid := p.class("6A", p.monthly(800_000, "excused_absence_reduces")), p.class("6B", p.packages(100_000, 12))
	an, binh := p.student("An"), p.student("Bình")
	month := monthOf(lastMonth(1))

	sessions := p.lessons(monthly, firstDays(8)...)
	others := p.lessons(prepaid, lastMonth(10), lastMonth(11))
	p.enroll(monthly, day(lastMonth(1)), an)
	p.enroll(prepaid, day(lastMonth(1)), binh)

	book := func(missed string, student object, in string) {
		p.put("/sessions/"+missed+"/attendance/"+text(student["id"])+"/makeup", object{"session_id": in})
	}

	p.mark(sessions[0], an, "EXCUSED")
	assert.Contains(t, lines(p.month(month))[0], "An 700000")
	book(sessions[0], an, others[0])
	assert.Contains(t, lines(p.month(month))[0], "An 800000", "made up, so not taken off")
	p.mark(others[0], an, "PRESENT")
	assert.Contains(t, lines(p.month(month))[0], "An 800000")

	// Bình has a session taken for the lesson that they made up, and none for the one they missed.
	p.mark(others[1], binh, "ABSENT")
	book(others[1], binh, sessions[7])
	p.mark(sessions[7], binh, "PRESENT")
	assert.EqualValues(t, 11, number(items(p.tuition(binh)["enrollments"])[0]["sessions_left"]))
	assert.Empty(t, p.tuition(an)["enrollments"])
	a.sound()
}

// A missed lesson is either made up for or taken off, and a package keeps it.
func TestOwedMakeups(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.student("An")
	classes := map[string]object{
		"giảm": p.class("giảm", p.monthly(800_000, "excused_absence_reduces")), "không giảm": p.class("không giảm", p.monthly(800_000)),
		"gói": p.class("gói", p.packages(100_000, 12)), "chưa có": p.class("chưa có", nil),
	}

	for _, class := range classes {
		sessions := p.lessons(class, lastMonth(1), lastMonth(2))
		p.enroll(class, day(lastMonth(1)), an)
		p.mark(sessions[0], an, "EXCUSED")
		p.cancel(sessions[1])
	}

	owed := map[string]int{}

	for _, student := range items(p.get("/owed-makeups")["students"]) {
		for _, lesson := range items(student["lessons"]) {
			owed[text(lesson["class_name"])]++
		}
	}

	assert.Equal(t, map[string]int{"giảm": 1, "không giảm": 2, "chưa có": 2}, owed)

	// What was taken off stays so when the class is charged in another way later.
	p.issue(monthOf(lastMonth(1)))
	p.put(fmt.Sprintf("/classes/%v/tuition", classes["giảm"]["id"]), object{"policy_id": p.monthly(700_000)["id"], "period_day": 1})

	lessons := 0
	for _, student := range items(p.get("/owed-makeups")["students"]) {
		lessons += len(items(student["lessons"]))
	}

	assert.Equal(t, 5, lessons)
}

// Leaving gives back the sessions not used, at the price paid for them.
func TestLeavingWithSessionsLeft(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.packages(100_000, 12))
	an, binh := p.student("An"), p.student("Bình")
	sessions := p.lessons(class, firstDays(5)...)
	enrolled := p.enroll(class, day(lastMonth(1)), an, binh)

	for _, session := range sessions {
		p.mark(session, an, "PRESENT")
		p.mark(session, binh, "PRESENT")
	}

	assert.Empty(t, p.tasks()["to_settle"])
	assert.Equal(t, "OPEN", items(p.tuition(an)["settlements"])[0]["reason"])

	p.pay(items(p.tuition(an)["charges"])[0]["id"], 1_200_000)
	p.withdraw(class, enrolled["An"], days(-1))
	p.withdraw(class, enrolled["Bình"], days(-1))

	tasks := items(p.tasks()["to_settle"])
	require.Len(t, tasks, 2)
	assert.Equal(t, []int64{12, 5, 700_000, 0, 700_000}, numbers(tasks[0], "sessions", "had", "amount", "off_debt", "to_credit"))
	assert.Equal(t, []int64{12, 5, 700_000, 700_000, 0}, numbers(tasks[1], "sessions", "had", "amount", "off_debt", "to_credit"))

	path := "/enrollments/" + enrolled["An"] + "/settlement"
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, path, object{"amount": 1, "leaving": "REFUND"})
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, path, object{"amount": 700_000, "leaving": "REFUND"}))
	assert.Equal(t, []int64{0, 700_000}, numbers(p.tuition(an), "owed", "credit"))

	of := p.post("/enrollments/"+enrolled["Bình"]+"/settlement", object{"amount": 700_000, "leaving": "REFUND"})
	assert.Equal(t, []int64{500_000, 0}, numbers(of, "owed", "credit"))

	// A lesson they were marked for by mistake can still be given back.
	p.mark(sessions[0], an, "ABSENT")
	assert.EqualValues(t, 100_000, number(items(p.tasks()["to_settle"])[0]["amount"]))
	of = p.post(path, object{"amount": 100_000, "leaving": "REFUND"})
	assert.EqualValues(t, 800_000, number(of["credit"]))
	a.sound()
}

// Who leaves owing sessions is charged those, and not a whole package.
func TestLeavingWithSessionsOwed(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.packages(100_000, 1))
	an := p.student("An")
	sessions := p.lessons(class, firstDays(3)...)
	enrolled := p.enroll(class, day(lastMonth(1)), an)

	for _, session := range sessions {
		p.mark(session, an, "PRESENT")
	}

	p.withdraw(class, enrolled["An"], days(-1))

	task := items(p.tasks()["to_charge"])[0]
	assert.Equal(t, []int64{-2, 2, 200_000}, numbers(task, "sessions_left", "sessions", "amount"))

	// A discount for a whole package counts for the part that is charged: here two of one.
	discount := object{"policy_id": nil, "discount_percent": 0, "discount_amount": 30_000, "discount_reason": "x", "discount_until": ""}
	p.put("/enrollments/"+enrolled["An"]+"/tuition", discount)
	assert.EqualValues(t, 170_000, number(items(p.tasks()["to_charge"])[0]["amount"]))

	discount["discount_amount"], discount["discount_reason"] = 0, ""
	p.put("/enrollments/"+enrolled["An"]+"/tuition", discount)

	left := p.post("/tuition-charges", object{"enrollments": list{object{"enrollment_id": enrolled["An"], "packages": 1, "amount": 200_000}}})
	assert.Empty(t, left["to_charge"])
	assert.Empty(t, left["to_settle"])
	assert.EqualValues(t, 300_000, number(p.tuition(an)["owed"]))
	a.sound()
}

// Who joins late pays for the lessons that remain, and who leaves gets nothing
// back unless the center chose so.
func TestCourseInPart(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("Luyện thi", p.policy("COURSE", object{
		"amount": 3_000_000, "course_sessions": 24, "installments": list{object{"amount": 3_000_000, "due_on": days(20)}},
	}))
	an := p.student("An")
	p.lessons(class, firstDays(10)...)
	enrolled := p.enroll(class, day(lastMonth(7)), an)

	of := p.tuition(an)
	assert.EqualValues(t, 2_250_000, number(of["owed"]), "18 of 24")

	// Four of the 18 lessons took place. Nobody is asked to give anything back, but they can.
	p.withdraw(class, enrolled["An"], days(-1))
	assert.Empty(t, p.tasks()["to_settle"])

	of = p.tuition(an)
	assert.EqualValues(t, 2_250_000, number(of["owed"]))
	assert.Equal(t, "KEPT", items(of["settlements"])[0]["reason"])
	of = p.post("/enrollments/"+enrolled["An"]+"/settlement", object{"amount": 1_750_000, "leaving": "REFUND"})
	assert.EqualValues(t, 500_000, number(of["owed"]))
	assert.Empty(t, of["settlements"])

	// Charging more afterwards gives nothing back again.
	charge := items(of["charges"])[0]
	of = p.post(fmt.Sprintf("/charges/%v/adjustments", charge["id"]), object{"amount": 100_000, "cost": 500_000, "reason": "Tài liệu"})
	assert.EqualValues(t, 600_000, number(of["owed"]))
	assert.Empty(t, of["settlements"])
}

// Who joins on a day that nobody has looked at yet, and who moves to another class.
func TestCourseTransfer(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	course := p.policy("COURSE", object{
		"amount": 3_000_000, "course_sessions": 24, "installments": list{object{"amount": 3_000_000, "due_on": days(20)}},
	})

	slots := []object{}
	for weekday := 1; weekday <= 7; weekday++ {
		slots = append(slots, object{"weekday": weekday, "start_time": "18:00", "duration_minutes": 90})
	}

	later := p.class("Lớp tối", course)
	p.put(fmt.Sprintf("/classes/%v/schedule", later["id"]), object{"from": days(90), "to": "", "slots": slots})

	class := p.class("Lớp chiều", course)
	an, binh := p.student("An"), p.student("Bình")
	p.lessons(class, firstDays(10)...)
	p.enroll(later, days(96), binh)
	assert.EqualValues(t, 2_250_000, number(p.tuition(binh)["owed"]), "after 6 of 24 lessons")

	enrolled := p.enroll(class, day(lastMonth(1)), an)
	p.lessons(later, firstDays(10)...)
	p.post(fmt.Sprintf("/classes/%v/enrollments/%s/changes", class["id"], enrolled["An"]),
		object{"action": "TRANSFER", "on": days(0), "to_class_id": later["id"]})
	assert.EqualValues(t, 3_000_000+1_750_000, number(p.tuition(an)["owed"]))

	tasks := items(p.tasks()["to_settle"])
	require.Len(t, tasks, 1)
	assert.Equal(t, []int64{10, 1_750_000}, numbers(tasks[0], "had", "amount"))
	p.post("/enrollments/"+enrolled["An"]+"/settlement", object{"amount": 1_750_000, "leaving": "REFUND"})
	assert.EqualValues(t, 3_000_000, number(p.tuition(an)["owed"]))
	a.sound()
}

// TUI-04 and leaving a course that gives back what is left.
func TestCourse(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("Luyện thi", p.policy("COURSE", object{"amount": 3_000_000, "course_sessions": 24, "on_leaving": "REFUND", "installments": list{
		object{"amount": 1_000_000, "due_on": days(-10)}, object{"amount": 2_000_000, "due_on": days(20)},
	}}))
	an := p.student("An")
	p.lessons(class, firstDays(10)...)
	enrolled := p.enroll(class, day(lastMonth(1)), an)

	of := p.tuition(an)
	charges := items(of["charges"])
	require.Len(t, charges, 2)
	assert.Len(t, items(of["statements"]), 2)
	assert.EqualValues(t, 3_000_000, number(of["owed"]))
	assert.ElementsMatch(t, []any{days(0), days(20)}, []any{charges[0]["due_on"], charges[1]["due_on"]}, "not in the past")
	assert.Empty(t, of["settlements"])

	for _, charge := range charges {
		if charge["due_on"] == days(0) {
			p.pay(charge["id"], 1_000_000)
		}
	}

	// Ten of 24 lessons took place: 1.250.000 is due, of which 1.000.000 was paid.
	p.withdraw(class, enrolled["An"], days(-1))
	of = p.post("/enrollments/"+enrolled["An"]+"/settlement", object{"amount": 1_750_000, "leaving": "REFUND"})
	assert.Equal(t, []int64{250_000, 0}, numbers(of, "owed", "credit"))
	assert.Empty(t, p.tasks()["to_settle"])
	a.sound()
}

// CON-03 and CON-04.
func TestRefusedConsentStopsCharges(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	month := monthOf(lastMonth(1))
	monthly, prepaid := p.class("6A", p.monthly(500_000)), p.class("6B", p.packages(100_000, 12))
	an, binh := p.student("An"), p.student("Bình")
	p.consent(an, "DECLINED")

	p.lessons(monthly, lastMonth(1))
	p.enroll(monthly, day(lastMonth(1)), an, binh)
	enrolled := p.enroll(prepaid, day(lastMonth(1)), an, binh)

	assert.Equal(t, []string{"An 500000 REFUSED", "Bình 500000 READY"}, lines(p.month(month)))
	p.issue(month)
	assert.Zero(t, number(p.tuition(an)["owed"]))
	assert.EqualValues(t, 1_700_000, number(p.tuition(binh)["owed"]), "no answer only warns")

	body := object{"enrollments": list{object{"enrollment_id": enrolled["An"], "packages": 0, "amount": 1_200_000}}}
	p.refused(http.StatusConflict, "consent_refused", http.MethodPost, "/tuition-charges", body)

	// What was issued before stays, and can be corrected.
	p.consent(binh, "DECLINED")
	assert.EqualValues(t, 1_700_000, number(p.tuition(binh)["owed"]))
	p.post(fmt.Sprintf("/charges/%v/adjustments", items(p.tuition(binh)["charges"])[0]["id"]),
		object{"amount": -1000, "cost": number(items(p.tuition(binh)["charges"])[0]["cost"]), "reason": "x"})

	p.consent(an, "GRANTED")
	p.post("/tuition-charges", body)
	assert.EqualValues(t, 1_200_000, number(p.tuition(an)["owed"]))
}

func TestMethodStaysOnceCharged(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	monthly, prepaid := p.monthly(500_000), p.packages(100_000, 2)
	class := p.class("6A", nil)
	an := p.student("An")
	sessions := p.lessons(class, lastMonth(1))
	enrolled := p.enroll(class, day(lastMonth(1)), an)
	p.mark(sessions[0], an, "PRESENT")

	month := p.month(monthOf(lastMonth(1)))
	assert.Empty(t, month["lines"])
	assert.EqualValues(t, 1, number(items(month["classes"])[0]["no_policy"]))

	// The lesson they already had counts once packages are chosen.
	path := fmt.Sprintf("/classes/%v/tuition", class["id"])
	chosen := p.put(path, object{"policy_id": prepaid["id"], "period_day": 1})
	assert.EqualValues(t, -1, number(items(chosen["enrollments"])[0]["sessions_left"]))

	p.put(path, object{"policy_id": monthly["id"], "period_day": 1})
	p.issue(monthOf(lastMonth(1)))
	p.refused(http.StatusConflict, "policy_in_use", http.MethodPut, path, object{"policy_id": prepaid["id"], "period_day": 1})
	p.refused(http.StatusConflict, "policy_in_use", http.MethodPut, "/enrollments/"+enrolled["An"]+"/tuition",
		object{"policy_id": prepaid["id"], "discount_percent": 0, "discount_amount": 0, "discount_reason": "", "discount_until": ""})
	p.put(path, object{"policy_id": p.monthly(600_000)["id"], "period_day": 1})

	for code, discount := range map[string]object{
		"required":        {"policy_id": nil, "discount_percent": 10, "discount_amount": 0, "discount_reason": "", "discount_until": ""},
		"invalid_request": {"policy_id": nil, "discount_percent": 10, "discount_amount": 1, "discount_reason": "x", "discount_until": ""},
		"invalid_amount":  {"policy_id": nil, "discount_percent": 0, "discount_amount": -1, "discount_reason": "x", "discount_until": ""},
	} {
		p.refused(http.StatusBadRequest, code, http.MethodPut, "/enrollments/"+enrolled["An"]+"/tuition", discount)
	}
}

// Only who manages tuition sees it, and only that of their organization.
func TestWhoManagesTuition(t *testing.T) {
	t.Parallel()

	a := start(t)
	p, other := a.center("chu"), a.center("khac")
	policy := p.packages(100_000, 12)
	class := p.class("6A", policy)
	an := p.student("An")
	enrolled := p.enroll(class, days(0), an)
	charge := items(p.tuition(an)["charges"])[0]
	discount := object{"policy_id": nil, "discount_percent": 0, "discount_amount": 0, "discount_reason": "", "discount_until": ""}

	requests := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/tuition-policies", nil},
		{http.MethodPost, "/tuition-policies", object{"name": "A", "method": "PACKAGE", "terms": object{"amount": 1, "package_sessions": 1}}},
		{http.MethodPut, fmt.Sprintf("/tuition-policies/%v", policy["id"]), object{
			"name": "A", "effective_from": days(0), "terms": object{"amount": 1, "package_sessions": 1},
		}},
		{http.MethodGet, fmt.Sprintf("/classes/%v/tuition", class["id"]), nil},
		{http.MethodPut, fmt.Sprintf("/classes/%v/tuition", class["id"]), object{"policy_id": nil, "period_day": 1}},
		{http.MethodPut, "/enrollments/" + enrolled["An"] + "/tuition", discount},
		{http.MethodPost, "/enrollments/" + enrolled["An"] + "/settlement", object{"amount": 1_200_000, "leaving": "REFUND"}},
		{http.MethodGet, "/tuition-tasks", nil},
		{http.MethodPost, "/tuition-charges", object{"enrollments": list{object{"enrollment_id": enrolled["An"], "packages": 1, "amount": 1}}}},
		{http.MethodGet, "/tuition-months/" + monthOf(today()), nil},
		{http.MethodPost, "/tuition-months/" + monthOf(today()) + "/issue", object{"revision": "", "due_on": days(0), "excluded": list{}}},
		{http.MethodPost, fmt.Sprintf("/charges/%v/recalculation", charge["id"]), object{"amount": 1, "apply": true}},
		{http.MethodPost, fmt.Sprintf("/charges/%v/adjustments", charge["id"]), object{"amount": -1, "cost": 1_200_000, "reason": "x"}},
		{http.MethodGet, "/debts", nil},
		{http.MethodGet, fmt.Sprintf("/students/%v/tuition", an["id"]), nil},
		{http.MethodGet, "/opening-debts", nil},
		{http.MethodPost, "/opening-debts", opening(days(0), oldDebt(an, 1, ""))},
	}

	for _, role := range []string{"TEACHER", "RECEPTIONIST"} {
		hired := p.hire(strings.ToLower(role), role)

		for _, request := range requests {
			hired.refused(http.StatusForbidden, "forbidden", request.method, request.path, request.body)
		}
	}

	for _, request := range requests {
		status, _ := other.send(request.method, p.org+request.path, request.body)
		assert.Equal(t, http.StatusNotFound, status, "%s %s from outside", request.method, request.path)
	}

	// Neither do they find something of another organization in their own.
	for _, at := range []int{2, 3, 4, 5, 6, 8, 11, 12, 14, 16} {
		other.refused(http.StatusNotFound, "not_found", requests[at].method, requests[at].path, requests[at].body)
	}

	assert.EqualValues(t, 1_200_000, number(p.hire("ketoan", "ACCOUNTANT").tuition(an)["owed"]))

	// A receptionist does not manage tuition, but whom they enroll is charged by the rule.
	binh := p.student("Bình")
	receptionist := p.hire("letan", "RECEPTIONIST")
	receptionist.enroll(class, days(0), binh)
	assert.EqualValues(t, 1_200_000, number(p.tuition(binh)["owed"]))
}
