//go:build integration

package finance_test

import (
	"fmt"
	"maps"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// carried is what someone enters for a student as the class shows them.
func (p *person) carried(class object, name string, sessions, price int) object {
	p.app.t.Helper()

	of := p.inClass(class, name)

	return object{
		"enrollment_id": of["enrollment_id"], "sessions": sessions, "unit_price": price,
		"packages": of["packages"], "unpaid_package": of["unpaid_package"],
	}
}

func (p *person) inClass(class object, name string) object {
	p.app.t.Helper()

	for _, one := range items(p.get(fmt.Sprintf("/classes/%v/tuition", class["id"]))["enrollments"]) {
		if one["full_name"] == name {
			return one
		}
	}

	p.app.t.Fatal("not in the class: " + name)

	return nil
}

func openingPath(class object) string {
	return fmt.Sprintf("/classes/%v/opening-sessions", class["id"])
}

func (p *person) carry(class object, students ...object) object {
	p.app.t.Helper()

	return p.must(http.StatusCreated, http.MethodPost, p.org+openingPath(class), object{"students": students})
}

func (p *person) undoOpening(class object, name string) {
	p.app.t.Helper()

	of := p.inClass(class, name)
	p.post(fmt.Sprintf("/enrollments/%v/opening-sessions/%v/reversal", of["enrollment_id"], of["opening"].(object)["id"]), nil) //nolint:forcetypeassert,errcheck // A test may panic.
}

// An had 12 sessions elsewhere and 5 are left: they are used first, and nothing is owed for them.
func TestOpeningSessions(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.packages(100_000, 12))
	an := p.student("An")
	sessions := p.lessons(class, firstDays(8)...)
	enrolled := p.enroll(class, day(lastMonth(1)), an)

	// Enrolling charged a package, and a lesson was taken from it already.
	p.mark(sessions[0], an, "PRESENT")
	assert.Equal(t, []int64{11, 1, 1, 1_200_000}, numbers(p.inClass(class, "An"), "sessions_left", "attended", "packages", "unpaid_package"))

	p.carry(class, p.carried(class, "An", 5, 90_000))

	of := p.inClass(class, "An")
	assert.Equal(t, []int64{4, 1, 0}, numbers(of, "sessions_left", "attended", "unpaid_package"))
	assert.Equal(t, []int64{5, 4, 90_000}, numbers(of["opening"].(object), "sessions", "left", "unit_price")) //nolint:forcetypeassert,errcheck // A test may panic.
	assert.EqualValues(t, 0, number(p.tuition(an)["owed"]))
	assert.Empty(t, p.open(), "the parent is not asked for the package")
	assert.Zero(t, a.count("payments"), "it is not money that came in")
	a.sound()

	// Corrections of older attendance find the package it is taken from now.
	p.mark(sessions[0], an, "ABSENT")
	assert.EqualValues(t, 5, number(p.inClass(class, "An")["sessions_left"]))
	p.mark(sessions[0], an, "PRESENT")

	for _, session := range sessions[1:3] {
		p.mark(session, an, "PRESENT")
	}

	// Two left: time for a package bought here, which comes after.
	task := items(p.tasks()["to_charge"])[0]
	assert.Equal(t, []int64{2, 1_200_000}, numbers(task, "sessions_left", "amount"))
	p.post("/tuition-charges", object{"enrollments": list{
		object{"enrollment_id": enrolled["An"], "packages": task["packages"], "amount": task["amount"]},
	}})

	p.mark(sessions[3], an, "PRESENT")

	of = p.inClass(class, "An")
	assert.EqualValues(t, 13, number(of["sessions_left"]))
	assert.EqualValues(t, 1, number(of["opening"].(object)["left"])) //nolint:forcetypeassert,errcheck // A test may panic.
	a.sound()

	// Who leaves gets back what they paid for each session, there and here.
	p.withdraw(class, enrolled["An"], day(lastMonth(8)))

	settlement := items(p.tuition(an)["settlements"])[0]
	assert.Equal(t, []int64{17, 4, 13, 1_290_000, 1_200_000, 90_000},
		numbers(settlement, "sessions", "had", "unused", "amount", "off_debt", "to_credit"))

	left := p.post("/enrollments/"+enrolled["An"]+"/settlement", object{"amount": 1_290_000, "leaving": "REFUND"})
	assert.Equal(t, []int64{0, 90_000}, numbers(left, "owed", "credit"))
	assert.Nil(t, p.inClass(class, "An")["opening"])

	// A lesson they were marked for by mistake is given back too, and only that one.
	p.mark(sessions[1], an, "ABSENT")
	assert.EqualValues(t, 90_000, number(items(p.tasks()["to_settle"])[0]["amount"]))
	left = p.post("/enrollments/"+enrolled["An"]+"/settlement", object{"amount": 90_000, "leaving": "REFUND"})
	assert.EqualValues(t, 180_000, number(left["credit"]))
	assert.Empty(t, p.tasks()["to_settle"])
	a.sound()
}

// What the center charged on purpose stays when opening sessions are entered.
func TestOpeningSessionsKeepPackages(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.packages(100_000, 12))
	an, binh := p.student("An"), p.student("Bình")
	enrolled := p.enroll(class, day(lastMonth(1)), an, binh)

	// A free package is not unpaid.
	charge := items(p.tuition(binh)["charges"])[0]
	p.post(fmt.Sprintf("/charges/%v/adjustments", charge["id"]), object{"amount": -1_200_000, "reason": "Học bổng", "cost": 1_200_000})
	p.carry(class, p.carried(class, "Bình", 3, 90_000))
	assert.EqualValues(t, 15, number(p.inClass(class, "Bình")["sessions_left"]))

	// The number was wrong, and is corrected after the next package was charged.
	p.carry(class, p.carried(class, "An", 2, 90_000))
	task := items(p.tasks()["to_charge"])[0]
	p.post("/tuition-charges", object{"enrollments": list{
		object{"enrollment_id": enrolled["An"], "packages": task["packages"], "amount": task["amount"]},
	}})
	p.undoOpening(class, "An")
	p.carry(class, p.carried(class, "An", 3, 90_000))
	assert.EqualValues(t, 15, number(p.inClass(class, "An")["sessions_left"]))
	assert.EqualValues(t, 1_200_000, number(p.tuition(an)["owed"]))

	// Who has left can still be corrected, until the rest was given back.
	p.withdraw(class, enrolled["An"], days(3))
	p.undoOpening(class, "An")
	p.carry(class, p.carried(class, "An", 4, 90_000))
	p.withdraw(class, enrolled["Bình"], days(-1))
	p.undoOpening(class, "Bình")
	p.carry(class, p.carried(class, "Bình", 3, 50_000))

	task = items(p.tasks()["to_settle"])[0]
	assert.EqualValues(t, 150_000, number(task["amount"]))
	p.post("/enrollments/"+enrolled["Bình"]+"/settlement", object{"amount": 150_000, "leaving": "REFUND"})
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, openingPath(class),
		object{"students": []object{p.carried(class, "Bình", 3, 50_000)}})
	a.sound()
}

// Money that waits to be confirmed is for the package.
func TestOpeningSessionsAndPendingPayments(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.packages(100_000, 12))
	an := p.student("An")
	p.enroll(class, day(lastMonth(1)), an)

	seen := p.carried(class, "An", 1, 90_000)
	of := p.get(fmt.Sprintf("/students/%v/payments", an["id"]))
	p.must(http.StatusCreated, http.MethodPost, p.org+"/payments", object{"confirmed": false, "method": "CASH", "received_on": days(0), "payments": list{
		object{"student_id": an["id"], "statement_id": nil, "amount": 1_200_000, "revision": of["revision"]},
	}})
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, openingPath(class), object{"students": []object{seen}})
	p.carry(class, p.carried(class, "An", 1, 90_000))
	assert.EqualValues(t, 13, number(p.inClass(class, "An")["sessions_left"]))

	a.sound()
}

// A month would charge the lessons again that opening sessions were used for.
func TestOpeningSessionsKeepTheMethod(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.packages(100_000, 12))
	an := p.student("An")
	sessions := p.lessons(class, firstDays(2)...)
	p.enroll(class, day(lastMonth(1)), an)
	p.carry(class, p.carried(class, "An", 1, 90_000))

	path := fmt.Sprintf("/classes/%v/tuition", class["id"])
	monthly := object{"policy_id": p.monthly(700_000)["id"], "period_day": 1}
	p.refused(http.StatusConflict, "policy_in_use", http.MethodPut, path, monthly)
	p.mark(sessions[0], an, "PRESENT")
	p.refused(http.StatusConflict, "policy_in_use", http.MethodPut, path, monthly)
	p.undoOpening(class, "An")
	p.must(http.StatusOK, http.MethodPut, p.org+path, monthly)
	a.sound()
}

// A mistake is undone and entered again: attendance goes wherever there are sessions.
func TestOpeningSessionsUndone(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.packages(100_000, 4))
	an, binh := p.student("An"), p.student("Bình")
	sessions := p.lessons(class, firstDays(6)...)
	p.enroll(class, day(lastMonth(1)), an, binh)

	for _, session := range sessions[:3] {
		p.mark(session, an, "PRESENT")
	}

	// Two of the three lessons are covered, the third is beyond.
	p.carry(class, p.carried(class, "An", 2, 80_000))
	assert.EqualValues(t, -1, number(p.inClass(class, "An")["sessions_left"]))

	for range 2 {
		p.undoOpening(class, "An")
		assert.Equal(t, []int64{-3, 3}, numbers(p.inClass(class, "An"), "sessions_left", "attended"))
		a.sound()

		p.carry(class, p.carried(class, "An", 5, 80_000))
		assert.Equal(t, []int64{2, 3}, numbers(p.inClass(class, "An"), "sessions_left", "attended"))
		a.sound()
	}

	p.mark(sessions[1], an, "ABSENT")
	assert.Equal(t, []int64{3, 2}, numbers(p.inClass(class, "An"), "sessions_left", "attended"))

	of := p.inClass(class, "An")
	undo := fmt.Sprintf("/enrollments/%v/opening-sessions/%v/reversal", of["enrollment_id"], of["opening"].(object)["id"]) //nolint:forcetypeassert,errcheck // A test may panic.
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, undo, nil))
	assert.EqualValues(t, -2, number(p.inClass(class, "An")["sessions_left"]))

	// Bình paid for part of the package: they did want it, so it stays and comes later.
	p.pay(items(p.tuition(binh)["charges"])[0]["id"], 100_000)
	p.mark(sessions[0], binh, "PRESENT")
	p.carry(class, p.carried(class, "Bình", 3, 0))
	p.mark(sessions[1], binh, "PRESENT")

	of = p.inClass(class, "Bình")
	assert.EqualValues(t, 5, number(of["sessions_left"]))
	assert.EqualValues(t, 1, number(of["opening"].(object)["left"]), "both lessons come out of it") //nolint:forcetypeassert,errcheck // A test may panic.
	assert.EqualValues(t, 300_000, number(p.tuition(binh)["owed"]))

	// There and back, more than once.
	for range 2 {
		p.undoOpening(class, "Bình")
		assert.EqualValues(t, 2, number(p.inClass(class, "Bình")["sessions_left"]))
		p.carry(class, p.carried(class, "Bình", 3, 0))
		assert.EqualValues(t, 5, number(p.inClass(class, "Bình")["sessions_left"]))
	}

	a.sound()
}

func TestOpeningSessionsAreAddedOnce(t *testing.T) {
	t.Parallel()

	a := start(t)
	p, other := a.center("chu"), a.center("khac")
	prepaid := p.packages(100_000, 12)
	class, monthly := p.class("6A", prepaid), p.class("6B", p.monthly(500_000))
	an, binh := p.student("An"), p.student("Bình")
	p.enroll(class, day(lastMonth(1)), an, binh)
	p.enroll(monthly, day(lastMonth(1)), an)

	path := openingPath(class)
	first, second := p.carried(class, "An", 5, 100_000), p.carried(class, "Bình", 6, 100_000)
	changed := func(of object, field string, value any) object {
		copied := maps.Clone(of)
		copied[field] = value

		return copied
	}

	for _, test := range []struct {
		status int
		code   string
		of     []object
	}{
		{http.StatusBadRequest, "invalid_request", nil},
		{http.StatusBadRequest, "invalid_request", []object{first, first}},
		{http.StatusBadRequest, "invalid_request", []object{first, changed(second, "sessions", 0)}},
		{http.StatusBadRequest, "invalid_request", []object{first, changed(second, "sessions", 201)}},
		{http.StatusBadRequest, "invalid_amount", []object{first, changed(second, "unit_price", -1)}},
		{http.StatusConflict, "tuition_changed", []object{first, changed(second, "packages", 2)}},
		{http.StatusConflict, "tuition_changed", []object{first, changed(second, "unpaid_package", 0)}},
		{http.StatusNotFound, "not_found", []object{first, changed(second, "enrollment_id", an["id"])}},
	} {
		p.refused(test.status, test.code, http.MethodPost, path, object{"students": append([]object{}, test.of...)})
	}

	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, openingPath(monthly),
		object{"students": []object{p.carried(monthly, "An", 5, 1)}})
	assert.Nil(t, p.inClass(class, "An")["opening"], "all of a list or nothing")

	assert.Equal(t, map[int]int{http.StatusCreated: 1, http.StatusConflict: 4},
		p.together(http.MethodPost, path, object{"students": []object{first, second}}))
	refusal := p.must(http.StatusConflict, http.MethodPost, p.org+path, object{"students": []object{p.carried(class, "An", 5, 1)}})
	assert.Equal(t, first["enrollment_id"], refusal["field"])

	// Nothing would use the sessions up if the class were charged by month.
	p.refused(http.StatusConflict, "policy_in_use", http.MethodPut, fmt.Sprintf("/classes/%v/tuition", class["id"]),
		object{"policy_id": p.monthly(700_000)["id"], "period_day": 1})

	undo := fmt.Sprintf("/enrollments/%v/opening-sessions/%v/reversal", first["enrollment_id"], p.inClass(class, "An")["opening"].(object)["id"]) //nolint:forcetypeassert,errcheck // A test may panic.
	teacher, reception := p.hire("giaovien", "TEACHER"), p.hire("letan", "RECEPTIONIST")

	for _, one := range []*person{teacher, reception} {
		one.refused(http.StatusForbidden, "forbidden", http.MethodPost, path, object{"students": []object{first}})
		one.refused(http.StatusForbidden, "forbidden", http.MethodPost, undo, nil)
	}

	other.refused(http.StatusNotFound, "not_found", http.MethodPost, path, object{"students": []object{first}})
	other.refused(http.StatusNotFound, "not_found", http.MethodPost, undo, nil)

	parent := p.parentOf(binh, "me")
	packages := items(parent.child(binh)["packages"])
	require.Len(t, packages, 1)
	assert.EqualValues(t, 6, number(packages[0]["sessions_left"]))
	a.sound()
}
