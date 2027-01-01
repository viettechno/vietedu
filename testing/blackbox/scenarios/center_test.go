package scenarios_test

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

// Everything a scenario needs first is made through the API, as a center would.

func register(t *testing.T, name string) *actor {
	t.Helper()

	a := visitor(t)
	a.name, a.email = name, unique("nguoi")
	a.create("/v1/auth/register", object{"email": a.email, "password": password, "display_name": name})

	return a
}

func (a *actor) open(kind, name string) *actor {
	a.t.Helper()
	a.enter(a.create("/v1/organizations", object{"kind": kind, "name": name}).text("organization_id"))

	return a
}

func (a *actor) enter(orgID string) {
	a.orgID, a.org = orgID, "/v1/organizations/"+orgID
}

func center(t *testing.T) *actor {
	t.Helper()

	return register(t, "Cô Chủ").open("CENTER", "Trung tâm Sao Mai")
}

// hire invites someone and accepts the invitation as them.
func (a *actor) hire(name, role string) *actor {
	a.t.Helper()

	hired := visitor(a.t)
	hired.name, hired.email = name, unique("nhanvien")
	link := a.create("/invitations", object{"email": hired.email, "role": role}).text("link")
	hired.post("/v1/invitations/accept", object{"token": tokenOf(link), "display_name": name, "password": password})
	hired.enter(a.orgID)

	return hired
}

// membership is how the organization refers to someone who works there.
func (a *actor) membership(of *actor) string {
	a.t.Helper()

	return where(a.get("/staff").items("members"), "email", of.email).text("id")
}

func (a *actor) teaches(of *actor, role string) object {
	a.t.Helper()

	return object{"membership_id": a.membership(of), "role": role}
}

func newStudent(name string) object {
	return object{"full_name": name, "guardian": object{"full_name": "Mẹ " + name, "relation": "MOTHER", "phone": phone(), "email": ""}}
}

func (a *actor) student(name string) object {
	a.t.Helper()

	return a.create("/students", newStudent(name))
}

func consent(student object, decision string) object {
	return object{
		"guardian_id": student.items("guardians")[0]["id"], "decision": decision, "method": "PAPER",
		"decided_on": days(0), "evidence_note": "Tủ hồ sơ", "form_version": 2,
	}
}

func (a *actor) answer(student object, decision string) {
	a.t.Helper()
	a.create("/students/"+student.text("id")+"/consents", consent(student, decision))
}

// daily is a schedule with a lesson from 18:00 to 19:30 every day of a period.
func daily(from, to time.Time) object {
	slots := list{}
	for weekday := 1; weekday <= 7; weekday++ {
		slots = append(slots, slot(weekday, "18:00"))
	}

	return object{"from": day(from), "to": day(to), "slots": slots}
}

func slot(weekday int, start string) object {
	return object{"weekday": weekday, "start_time": start, "duration_minutes": 90}
}

// weekly is a schedule with one lesson a week, on the weekday of the first day.
func weekly(from time.Time, start string) object {
	return object{"from": day(from), "to": "", "slots": list{slot(weekdayOf(from), start)}}
}

func weekdayOf(date time.Time) int { return (int(date.Weekday())+6)%7 + 1 }

// class creates a class. schedule and policy may be nil.
func (a *actor) class(name string, schedule, policy object, teachers ...object) object {
	a.t.Helper()

	body := object{"name": name, "subject": "Toán", "teachers": append([]object{}, teachers...)}
	if schedule != nil {
		body["schedule"] = schedule
	}

	class := a.create("/classes", body)
	if policy != nil {
		a.put("/classes/"+class.text("id")+"/tuition", object{"policy_id": policy["id"], "period_day": 1})
	}

	return class
}

// pastClass is a class with a lesson on each of the first days of the last month.
func (a *actor) pastClass(name string, lessons int, policy object, teachers ...object) object {
	a.t.Helper()

	return a.class(name, daily(lastMonth(1), lastMonth(lessons)), policy, teachers...)
}

// lessons returns the lessons of a class in the order of time.
func (a *actor) lessons(class object, from, to time.Time) []object {
	a.t.Helper()

	return a.get("/sessions?from=" + day(from) + "&to=" + day(to) + "&class_id=" + class.text("id")).items("sessions")
}

func (a *actor) pastLessons(class object) []string {
	a.t.Helper()

	return column(a.lessons(class, lastMonth(1), lastMonth(28)), "id")
}

// enroll returns the ID of the enrollment.
func (a *actor) enroll(class, student object, from string) string {
	a.t.Helper()

	changed := a.create("/classes/"+class.text("id")+"/enrollments", object{"student_ids": list{student["id"]}, "starts_on": from})

	return where(changed.items("enrollments"), "student_id", student["id"]).text("id")
}

func (a *actor) change(class object, enrollment, action, on string) object {
	a.t.Helper()

	body := object{"action": action}
	if on != "" {
		body["on"] = on
	}

	return a.post("/classes/"+class.text("id")+"/enrollments/"+enrollment+"/changes", body)
}

func sheetOf(lesson string) string { return "/sessions/" + lesson + "/attendance" }

func (a *actor) attendance(lesson string, student object) object {
	a.t.Helper()

	return where(a.get(sheetOf(lesson)).items("students"), "student_id", student["id"])
}

func marking(reason string, student object, status string, version int) object {
	return object{"reason": reason, "marks": list{object{"student_id": student["id"], "status": status, "version": version}}}
}

// mark marks a student, whatever they were marked before.
func (a *actor) mark(lesson string, student object, status string) {
	a.t.Helper()
	a.post(sheetOf(lesson), marking("Ghi nhầm", student, status, a.attendance(lesson, student).number("version")))
}

func (a *actor) markAll(lessons []string, student object, status string) {
	a.t.Helper()

	for _, lesson := range lessons {
		a.mark(lesson, student, status)
	}
}

func (a *actor) policy(name, method string, terms object) object {
	a.t.Helper()

	return a.create("/tuition-policies", object{"name": name, "method": method, "terms": terms})
}

func (a *actor) monthly(amount int) object {
	a.t.Helper()

	return a.policy("Theo tháng", "MONTHLY", object{"amount": amount, "monthly_due": "START"})
}

func (a *actor) packages(price, sessions int) object {
	a.t.Helper()

	return a.policy("Gói buổi", "PACKAGE", object{"amount": price, "package_sessions": sessions})
}

// course costs 3,000,000 for 24 lessons, as in the PRD.
func (a *actor) course(onLeaving string) object {
	a.t.Helper()

	return a.policy("Theo khóa "+onLeaving, "COURSE", object{
		"amount": 3_000_000, "course_sessions": 24, "on_leaving": onLeaving,
		"installments": list{object{"amount": 3_000_000, "due_on": days(20)}},
	})
}

func (a *actor) tuition(student object) object {
	a.t.Helper()

	return a.get("/students/" + student.text("id") + "/tuition")
}

func (a *actor) month(date time.Time) object {
	a.t.Helper()

	return a.get("/tuition-months/" + monthOf(date))
}

func issuing(draft object) object {
	return object{"revision": draft["revision"], "due_on": days(7), "excluded": list{}}
}

func (a *actor) issue(date time.Time) object {
	a.t.Helper()

	return a.post("/tuition-months/"+monthOf(date)+"/issue", issuing(a.month(date)))
}

// lineOf is what a month charges a student.
func lineOf(month object, name string) int {
	return where(month.items("lines"), "full_name", name).obj("calculation").number("amount")
}

func (a *actor) payments(student object) object {
	a.t.Helper()

	return a.get("/students/" + student.text("id") + "/payments")
}

func (a *actor) statement(student object) object {
	a.t.Helper()

	return where(a.get("/open-statements").items("statements"), "student_id", student["id"])
}

// receiving is a form for money that came in for a statement, or for none.
func (a *actor) receiving(confirmed bool, student object, statement any, amount int) object {
	a.t.Helper()

	return object{
		"confirmed": confirmed, "method": "BANK_TRANSFER", "received_on": days(0),
		"payments": list{object{
			"student_id": student["id"], "statement_id": statement, "amount": amount, "revision": a.payments(student)["revision"],
		}},
	}
}

func (a *actor) receive(confirmed bool, student object, amount int) object {
	a.t.Helper()

	var statement any
	if open := a.statement(student); open != nil {
		statement = open["id"]
	}

	return a.create("/payments", a.receiving(confirmed, student, statement, amount)).items("payments")[0]
}

func (a *actor) decide(payment object, action string) object {
	a.t.Helper()

	return a.post("/payments/"+payment.text("id")+"/decision", object{"action": action, "reason": "Nhầm"})
}

// owing is a student who owes 500,000 for the last month.
func (a *actor) owing(name string) object {
	a.t.Helper()

	student := a.student(name)
	class := a.class("Lớp của "+name, daily(lastMonth(1), lastMonth(4)), a.policy("Tháng của "+name, "MONTHLY",
		object{"amount": 500_000, "monthly_due": "START"}))
	a.enroll(class, student, day(lastMonth(1)))
	a.issue(lastMonth(1))

	return student
}

// parentLink is a link for the first contact of a student.
func (a *actor) parentLink(student object) string {
	a.t.Helper()

	return tokenOf(a.create(contactOf(student)+"/invitation", nil).text("link"))
}

func contactOf(student object) string {
	return "/students/" + student.text("id") + "/guardians/" + student.items("guardians")[0].text("id")
}

func phoneOf(student object) string { return student.items("guardians")[0].text("phone") }

// parentOf is a new account that sees a student.
func (a *actor) parentOf(student object) *actor {
	a.t.Helper()

	parent := register(a.t, "Phụ huynh")
	parent.enter(a.orgID)
	parent.done(http.MethodPost, "/v1/guardian-invitations/accept",
		object{"token": a.parentLink(student), "contact": phoneOf(student)})

	return parent
}

// children lists whom a parent sees, as "place: name".
func (a *actor) children() []string {
	a.t.Helper()

	seen := []string{}

	for _, place := range a.get("/v1/children").items("places") {
		for _, child := range place.items("students") {
			seen = append(seen, place.text("organization_name")+": "+child.text("full_name"))
		}
	}

	slices.Sort(seen)

	return seen
}

func (a *actor) child(student object) string { return "/children/" + student.text("id") }
