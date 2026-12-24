package finance //nolint:testpackage // The formulas are not exported.

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// The examples of PRD section 6.4. Changing an expected amount takes a business
// reason and someone who approves it (AGENTS.md).
func TestMonth(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		of   Calculation
		want int64
	}{
		"whole month":             {Calculation{Price: 800_000, Lessons: 8, Attends: 8}, 800_000},
		"TUI-02 joined midway":    {Calculation{Price: 800_000, Lessons: 8, Attends: 5}, 500_000},
		"rounded once":            {Calculation{Price: 1_000_000, Lessons: 12, Attends: 5}, 417_000},
		"half rounds up":          {Calculation{Price: 1_001_000, Lessons: 2, Attends: 1}, 501_000},
		"whole fee not rounded":   {Calculation{Price: 799_500, Lessons: 8, Attends: 8}, 799_500},
		"rounding never adds":     {Calculation{Price: 1_600, Lessons: 100, Attends: 99}, 1_600},
		"absence is not reduced":  {Calculation{Price: 800_000, Lessons: 8, Attends: 8, Excused: 1}, 800_000},
		"absence is reduced":      {Calculation{Price: 800_000, Lessons: 8, Attends: 8, Excused: 1, ReducesExcused: true}, 700_000},
		"every lesson excused":    {Calculation{Price: 800_000, Lessons: 2, Attends: 2, Excused: 2, ReducesExcused: true}, 0},
		"percent off":             {Calculation{Price: 800_000, Lessons: 8, Attends: 8, DiscountPercent: 10}, 720_000},
		"percent off, joined":     {Calculation{Price: 800_000, Lessons: 8, Attends: 5, DiscountPercent: 15}, 425_000},
		"amount off, joined":      {Calculation{Price: 800_000, Lessons: 8, Attends: 5, DiscountAmount: 100_000}, 438_000},
		"amount above the fee":    {Calculation{Price: 800_000, Lessons: 8, Attends: 8, DiscountAmount: 900_000}, 0},
		"free":                    {Calculation{Price: 800_000, Lessons: 8, Attends: 8, DiscountPercent: 100}, 0},
		"no lessons":              {Calculation{Price: 800_000}, 0},
		"largest amounts are fit": {Calculation{Price: maxAmount, Lessons: 1000, Attends: 500, DiscountPercent: 1}, maxAmount / 2 / 100 * 99},
	} {
		assert.Equal(t, test.want, test.of.month().Amount, name)
	}
}

func TestPackage(t *testing.T) {
	t.Parallel()

	assert.EqualValues(t, 1_800_000, Calculation{Price: 150_000, Sessions: 12}.sessionPackage().Amount, "TUI-03")
	assert.EqualValues(t, 466_500, Calculation{Price: 155_500, Sessions: 3}.sessionPackage().Amount, "nothing was divided")
	assert.EqualValues(t, 1_620_000, Calculation{Price: 150_000, Sessions: 12, DiscountPercent: 10}.sessionPackage().Amount)
}

func TestCourse(t *testing.T) {
	t.Parallel()

	amounts := func(of Calculation, installments ...int64) []int64 {
		found := []int64{}
		for _, part := range of.course(installments) {
			found = append(found, part.Amount)
		}

		return found
	}

	assert.Equal(t, []int64{1_500_000, 1_500_000}, amounts(Calculation{Price: 3_000_000, Sessions: 24}, 1_500_000, 1_500_000), "TUI-04")
	assert.Equal(t, []int64{950_000, 950_000, 950_000},
		amounts(Calculation{Price: 3_000_000, Sessions: 24, DiscountPercent: 5}, 1_000_000, 1_000_000, 1_000_000))
	assert.Equal(t, []int64{333_000, 334_000, 333_000},
		amounts(Calculation{Price: 1_200_000, Sessions: 24, DiscountAmount: 200_000}, 400_000, 400_000, 400_000), "the parts add up")
	assert.Equal(t, []int64{1_125_000, 1_125_000},
		amounts(Calculation{Price: 3_000_000, Sessions: 24, Missed: 6}, 1_500_000, 1_500_000), "joined after 6 of 24")
	assert.Equal(t, []int64{500_000}, amounts(Calculation{Price: 3_000_000, Sessions: 24, Missed: 6, Reserved: 14}, 3_000_000), "14 kept")
	assert.Equal(t, []int64{0, 0}, amounts(Calculation{Price: 3_000_000, Sessions: 24, Missed: 30}, 1_500_000, 1_500_000))
}

func TestLeaving(t *testing.T) {
	t.Parallel()

	assert.EqualValues(t, 750_000, worth(1_800_000, 5, 12), "PKG-03: 1.050.000 goes back")
	assert.EqualValues(t, 1_250_000, worth(3_000_000, 10, 24), "a course left after 10 of 24")
	assert.EqualValues(t, 3_000_000, worth(3_000_000, 25, 24))
	assert.Zero(t, worth(3_000_000, 0, 24))

	for name, test := range map[string]struct{ amount, owed, cost, off, credit int64 }{
		"paid in full":     {1_050_000, 0, 1_800_000, 0, 1_050_000},
		"nothing paid":     {1_050_000, 1_800_000, 1_800_000, 1_050_000, 0},
		"partly paid":      {1_050_000, 300_000, 1_800_000, 300_000, 750_000},
		"was made cheaper": {100_000, 0, 0, 0, 0},
		"nothing to give":  {-5, 10, 10, 0, 0},
	} {
		off, credit := giveBack(test.amount, test.owed, test.cost)
		assert.Equal(t, []int64{test.off, test.credit}, []int64{off, credit}, name)
	}
}

func TestSessionLedger(t *testing.T) {
	t.Parallel()

	present := func(n int) []attended {
		records := make([]attended, n)
		for i := range records {
			records[i] = attended{id: uuid.New(), counts: true}
		}

		return records
	}
	of := func(over int64, left ...int64) *sessionLedger {
		ledger := &sessionLedger{over: over}
		for _, n := range left {
			ledger.packages = append(ledger.packages, balance{left: n})
		}

		return ledger
	}
	state := func(ledger *sessionLedger) []int64 {
		found := []int64{ledger.over}
		for _, p := range ledger.packages {
			found = append(found, p.left)
		}

		return found
	}

	// PKG-01: present and late take a session, an absence does not.
	ledger := of(0, 12)
	ledger.follow(append(present(6), attended{}, attended{}))
	assert.Equal(t, []int64{0, 6}, state(ledger))

	// The oldest package goes first, and the last sessions are owed.
	ledger = of(0, 1, 2)
	ledger.follow(present(5))
	assert.Equal(t, []int64{-2, 0, 0}, state(ledger))

	// PKG-04: the next package pays what was overdrawn.
	ledger = of(-1, 0, 12)
	ledger.follow(nil)
	assert.Equal(t, []int64{0, 0, 11}, state(ledger))
	assert.Len(t, ledger.movements, 2)

	// PKG-02: a corrected record gives back what it took, and only once.
	ledger = of(0, 0, 11)
	ledger.follow([]attended{{charged: []int{0}}, {counts: true, charged: []int{1}}})
	assert.Equal(t, []int64{0, 1, 11}, state(ledger))
	assert.Len(t, ledger.movements, 1)

	// It was owed, then paid by a package, and turns out never to have happened.
	// The session returns to the package that paid, not to an older one.
	ledger = of(0, 0, 11)
	ledger.packages[1].repaid = 1
	ledger.follow([]attended{{charged: []int{overdrawn}}})
	assert.Equal(t, []int64{0, 0, 12}, state(ledger))

	// A closed package takes no new session, but gets back its own.
	ledger = of(0, 0)
	ledger.packages[0].closed = true
	ledger.follow(append(present(1), attended{charged: []int{0}}))
	assert.Equal(t, []int64{-1, 1}, state(ledger))
}

func TestPeriod(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		month, day int
		from, to   string
	}{
		"calendar month":      {1, 1, "2027-01-01", "2027-01-31"},
		"from the 20th":       {1, 20, "2027-01-20", "2027-02-19"},
		"into a short month":  {1, 31, "2027-01-31", "2027-02-27"},
		"from a short month":  {2, 31, "2027-02-28", "2027-03-30"},
		"over the end a year": {12, 15, "2027-12-15", "2028-01-14"},
	} {
		from, to := periodOf(time.Date(2027, time.Month(test.month), 1, 0, 0, 0, 0, vietnam), test.day)
		assert.Equal(t, []string{test.from, test.to}, []string{dayOf(from), dayOf(to)}, name)
	}
}
