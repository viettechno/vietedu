package finance

// The formulas of PRD section 6.4. They are pure: no database and no clock.
// Amounts are whole đồng.

const (
	methodMonthly = "MONTHLY"
	methodPackage = "PACKAGE"
	methodCourse  = "COURSE"

	percent = 100
	// roundTo is what the result of a division is rounded to, once, at the end.
	roundTo = 1000
)

// Calculation is what an amount was computed from. It is stored with the charge,
// so that the amount can be explained, and computed again when lessons change
// without picking up a price or a discount that changed since.
type Calculation struct {
	Method string `json:"method"`
	// Price is the fee of a month, of one session of a package, or of a whole course.
	Price           int64 `json:"price"`
	DiscountPercent int64 `json:"discount_percent"`
	DiscountAmount  int64 `json:"discount_amount"` // off a month, a package or a course

	// Of a month: its first and last day, the lessons of the class, how many of
	// them the student has, and how many of those are excused absences.
	From           string `json:"from"`
	To             string `json:"to"`
	Lessons        int64  `json:"lessons"`
	Attends        int64  `json:"attends"`
	Excused        int64  `json:"excused"`
	ReducesExcused bool   `json:"reduces_excused"`

	Sessions int64 `json:"sessions"` // of a package or a course
	// Of a course: the lessons before the student joined, and those kept from an
	// earlier class of the course. Neither are charged.
	Missed   int64 `json:"missed"`
	Reserved int64 `json:"reserved"`
	// OnLeaving is what the center does with the lessons that someone who leaves
	// did not have.
	OnLeaving string `json:"on_leaving"`

	// Which installment of a course this is, counted from 1.
	Installment  int64 `json:"installment"`
	Installments int64 `json:"installments"`

	Note string `json:"note"` // of an opening debt: what it is for

	Amount int64 `json:"amount"`
}

// share returns amount × part ÷ whole, rounded half up. All of it is not rounded.
func share(amount, part, whole int64) int64 {
	switch {
	case part <= 0 || whole <= 0:
		return 0
	case part >= whole:
		return amount
	default:
		return min(amount, (2*amount*part+roundTo*whole)/(2*roundTo*whole)*roundTo)
	}
}

// discounted returns part ÷ whole of amount after the discount.
func (c Calculation) discounted(amount, part, whole int64) int64 {
	return share(max(amount-c.DiscountAmount, 0), part*(percent-c.DiscountPercent), whole*percent)
}

// month fills in the amount of a month: the fee for the lessons that count,
// out of those of the class.
func (c Calculation) month() Calculation {
	counted := c.Attends
	if c.ReducesExcused {
		counted -= c.Excused
	}

	c.Amount = c.discounted(c.Price, counted, c.Lessons)

	return c
}

// sessionPackage fills in the amount of a prepaid package.
func (c Calculation) sessionPackage() Calculation {
	c.Amount = c.discounted(c.Price*c.Sessions, 1, 1)

	return c
}

// remaining is how many lessons of a course there are for the student.
func (c Calculation) remaining() int64 { return max(c.Sessions-c.Missed, 0) }

// charged is how many of those they pay for.
func (c Calculation) charged() int64 { return max(c.remaining()-c.Reserved, 0) }

// course returns one calculation for each installment. Together they are exactly
// the discounted price of the lessons to pay for, however that divides.
func (c Calculation) course(installments []int64) []Calculation {
	total := c.discounted(c.Price, c.charged(), c.Sessions)
	parts := make([]Calculation, 0, len(installments))

	var due, charged int64

	for i, installment := range installments {
		due += installment

		part := c
		part.Installment, part.Installments = int64(i+1), int64(len(installments))
		part.Amount = share(total, due, c.Price) - charged
		charged += part.Amount
		parts = append(parts, part)
	}

	return parts
}

// worth is what the sessions someone had are worth, out of a package or a
// course that cost price. The rest is given back when they leave.
func worth(price, had, sessions int64) int64 { return share(price, had, sessions) }

// What a center does with the unused part of a course.
const (
	leavingNone    = "NONE"
	leavingRefund  = "REFUND"
	leavingReserve = "RESERVE"
)

// giveBack splits what is taken off a charge: first off what is still owed, and
// the rest, which was paid, goes to the credit of the student. It never exceeds
// what the charge still costs them.
func giveBack(amount, owed, cost int64) (off, credit int64) {
	amount = max(min(amount, cost), 0)
	off = min(amount, owed)

	return off, amount - off
}
