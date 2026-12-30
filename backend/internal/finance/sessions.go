package finance

import (
	"slices"

	"github.com/google/uuid"
)

// overdrawn stands for sessions attended beyond the packages: a debt that the
// next package pays. In the ledger they have no package.
const overdrawn = -1

const (
	entryPurchase = "PURCHASE"
	entryOpening  = "OPENING"
	entryAttend   = "ATTEND"
	entryReverse  = "REVERSE"
	entrySettle   = "SETTLE_DEBT"
	entryRefund   = "REFUND"
)

// balance is a package as far as its sessions are concerned.
type balance struct {
	id     uuid.UUID
	closed bool
	left   int64
	repaid int64 // sessions of it that paid for ones attended beyond the packages
}

func (b *balance) add(delta int64, kind string) {
	b.left += delta

	if kind == entrySettle {
		b.repaid -= delta
	}
}

// attended is an attendance record of an enrollment.
type attended struct {
	id      uuid.UUID
	version int
	counts  bool // present or late, also in a make-up lesson
	// charged holds the packages it was taken from so far, by index, or overdrawn.
	charged []int
}

// movement is a line to add to the ledger of sessions.
type movement struct {
	of     int // index of the package, or overdrawn
	delta  int64
	kind   string
	record *attended
}

// sessionLedger works out which lines the ledger of one enrollment lacks.
type sessionLedger struct {
	packages  []balance // oldest first
	over      int64     // the sum of lines without a package
	movements []movement
}

func (l *sessionLedger) move(of int, delta int64, kind string, record *attended) {
	if of == overdrawn {
		l.over += delta
	} else {
		l.packages[of].add(delta, kind)
	}

	l.movements = append(l.movements, movement{of, delta, kind, record})
}

// open returns the oldest package with a session left, or overdrawn.
func (l *sessionLedger) open() int {
	return slices.IndexFunc(l.packages, func(p balance) bool { return !p.closed && p.left > 0 })
}

// follow makes the ledger match attendance: one session for each record that
// counts, and a reversing line for each that no longer does. What it did before
// is not repeated. Then packages pay what was overdrawn.
func (l *sessionLedger) follow(records []attended) {
	for i := range records {
		record := &records[i]
		if !record.counts {
			for _, of := range record.charged {
				l.move(of, 1, entryReverse, record)
			}
		}
	}

	for i := range records {
		if record := &records[i]; record.counts && len(record.charged) == 0 {
			l.move(l.open(), -1, entryAttend, record)
		}
	}

	for of := l.open(); l.over < 0 && of != overdrawn; of = l.open() {
		paid := min(-l.over, l.packages[of].left)
		l.move(overdrawn, paid, entrySettle, nil)
		l.move(of, -paid, entrySettle, nil)
	}

	// A session was taken back after a package had paid for it: it returns there.
	for of := len(l.packages) - 1; of >= 0 && l.over > 0; of-- {
		if back := min(l.over, l.packages[of].repaid); back > 0 {
			l.move(overdrawn, -back, entrySettle, nil)
			l.move(of, back, entrySettle, nil)
		}
	}
}
