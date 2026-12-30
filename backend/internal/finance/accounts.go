package finance

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
)

const (
	// lessonsAhead is how far to look for the lesson a package must be paid before.
	lessonsAhead = 62
	// daysToPay is the due date when no lesson is planned.
	daysToPay = 7
)

// sessionPackage is a prepaid package of an enrollment.
type sessionPackage struct {
	balance

	enrollmentID uuid.UUID
	sessions     int64
	used         int64 // attended, also when an earlier debt was paid from it
	expiresOn    string
	charge       charge // none for an opening package
	opening      bool   // what was left of a package bought before the center used VietClass
	unitPrice    int64
	returned     int64 // sessions given back when the package was closed
	pending      bool  // money for it waits to be confirmed
}

// money returns the price that sessions of p are worth together, what it still
// costs the student, and what of that they owe. An opening package was paid elsewhere.
func (p sessionPackage) money() (price, cost, owed int64) {
	if p.opening {
		price = p.sessions * p.unitPrice

		// A lesson corrected afterwards is given back too, but not the others again.
		return price, worth(price, p.sessions-p.returned, p.sessions), 0
	}

	return p.charge.price(), p.charge.cost(), p.charge.owed()
}

// account is an enrollment with what was charged for it so far.
type account struct {
	learning.EnrollmentTuition

	policy   *policy
	packages []sessionPackage // oldest first
	over     int64            // sessions attended without a package, as a negative number
	courses  []charge
	missed   int64     // lessons of the course before they joined
	had      int64     // of a course that they left before it was charged, if some could be reserves
	reserves []reserve // that could be used for the course
	reserved int64     // lessons that were kept from before, and used for the course
}

func (a account) method() string {
	if a.policy == nil {
		return ""
	}

	return a.policy.Method
}

// left is how many sessions the student can still attend. Below zero, it is a debt.
func (a account) left() int64 {
	left := a.over

	for _, p := range a.packages {
		if !p.closed {
			left += p.left
		}
	}

	return left
}

// calculation starts the calculation of a charge made on a day.
func (a account) calculation(day string) Calculation {
	version := a.policy.on(day)
	c := Calculation{Method: a.policy.Method, Price: version.Amount, ReducesExcused: version.ReducesExcused}

	if a.Until == "" || a.Until >= day {
		c.DiscountPercent, c.DiscountAmount = a.Percent, a.Amount
	}

	return c
}

// readAccounts reads enrollments and everything charged for them but months.
func (s *Service) readAccounts(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, filter learning.EnrollmentFilter) ([]account, error) {
	// Making lessons takes learning.Lock, which everyone takes before the students.
	if err := learning.ExtendLessons(ctx, tx, orgID, s.today()); err != nil {
		return nil, err
	}

	enrollments, err := learning.EnrollmentTuitions(ctx, tx, orgID, filter)
	if err != nil {
		return nil, err
	}

	policies, err := s.readPolicies(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}

	accounts := make([]account, len(enrollments))
	byID := make(map[uuid.UUID]*account, len(enrollments))
	ids := make([]uuid.UUID, len(enrollments))

	for i, enrollment := range enrollments {
		accounts[i].EnrollmentTuition = enrollment
		byID[enrollment.EnrollmentID], ids[i] = &accounts[i], enrollment.EnrollmentID

		if id := enrollment.PolicyID(); id != nil {
			if at := slices.IndexFunc(policies, func(p policy) bool { return p.ID == *id }); at >= 0 {
				accounts[i].policy = &policies[at]
			}
		}
	}

	if err := attachCharges(ctx, tx, orgID, ids, byID); err != nil {
		return nil, err
	}

	if err := attachReserved(ctx, tx, orgID, ids, byID); err != nil {
		return nil, err
	}

	return accounts, attachMissed(ctx, tx, orgID, byID)
}

// attachMissed finds which lessons need not be paid for by those whose course is
// still to be charged: earlier ones, and those that were kept for them.
func attachMissed(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, byID map[uuid.UUID]*account) error {
	ids := []uuid.UUID{}

	for id, a := range byID {
		if a.method() == methodCourse && len(a.courses) == 0 {
			ids = append(ids, id)
		}
	}

	if len(ids) == 0 {
		return nil
	}

	missed, err := learning.LessonsMissed(ctx, tx, orgID, ids)
	if err != nil {
		return err
	}

	for id, count := range missed {
		byID[id].missed = count
	}

	students := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		students[i] = byID[id].ID
	}

	reserves, err := readReserves(ctx, tx, orgID, students)
	if err != nil {
		return err
	}

	for _, id := range ids {
		for _, kept := range reserves {
			if kept.studentID == byID[id].ID && kept.course.ID == byID[id].CourseID {
				byID[id].reserves = append(byID[id].reserves, kept)
			}
		}
	}

	return attachHad(ctx, tx, orgID, ids, byID)
}

// attachHad counts the lessons of those who came back to a course and left it
// again before the accountant charged it. Whoever never came was enrolled by
// mistake, or on the wrong day.
func attachHad(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, uncharged []uuid.UUID, byID map[uuid.UUID]*account) error {
	left := []uuid.UUID{}

	for _, id := range uncharged {
		if byID[id].Over && len(byID[id].reserves) > 0 {
			left = append(left, id)
		}
	}

	if len(left) == 0 {
		return nil
	}

	records, err := learning.AttendanceOf(ctx, tx, orgID, left)
	if err != nil {
		return err
	}

	had, err := learning.LessonsHad(ctx, tx, orgID, left)

	for _, record := range records {
		if record.Came {
			byID[record.EnrollmentID].had = had[record.EnrollmentID]
		}
	}

	return err
}

func attachCharges(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID, byID map[uuid.UUID]*account) error {
	courses, err := readCharges(ctx, tx, orgID, chargeFilter{enrollments: ids, kind: methodCourse})
	if err != nil {
		return err
	}

	for _, c := range courses {
		byID[c.enrollmentID].courses = append(byID[c.enrollmentID].courses, c)
	}

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{enrollments: ids, kind: methodPackage})
	if err != nil {
		return err
	}

	ofPackage := make(map[uuid.UUID]charge, len(charges))
	for _, c := range charges {
		ofPackage[*c.packageID] = c
	}

	rows, err := tx.Query(ctx, `
		SELECT p.id, p.enrollment_id, p.sessions, p.status = 'CLOSED', coalesce(to_char(p.expires_on, 'YYYY-MM-DD'), ''),
			coalesce(sum(l.delta), 0)::bigint, coalesce(-sum(l.delta) FILTER (WHERE l.kind NOT IN ('PURCHASE', 'OPENING', 'REFUND')), 0)::bigint,
			coalesce(-sum(l.delta) FILTER (WHERE l.kind = 'SETTLE_DEBT'), 0)::bigint, coalesce(bool_or(l.kind = 'OPENING'), false), p.unit_price,
			coalesce(-sum(l.delta) FILTER (WHERE l.kind = 'REFUND'), 0)::bigint,
			EXISTS (SELECT FROM finance.receivables r
				JOIN finance.payments m ON m.organization_id = r.organization_id AND m.student_id = r.student_id AND m.status = 'PENDING'
				WHERE r.organization_id = p.organization_id AND r.package_id = p.id AND (m.statement_id IS NULL OR EXISTS (
					SELECT FROM finance.statement_items i WHERE i.organization_id = r.organization_id
						AND i.statement_id = m.statement_id AND i.receivable_id = r.id)))
		FROM finance.session_packages p
		LEFT JOIN finance.session_ledger_entries l ON l.organization_id = p.organization_id AND l.package_id = p.id
		WHERE p.organization_id = $1 AND p.enrollment_id = ANY ($2)
		GROUP BY p.organization_id, p.id ORDER BY p.enrollment_id, p.seq`, orgID, ids)
	if err != nil {
		return fmt.Errorf("read packages: %w", err)
	}

	var next sessionPackage

	if _, err := pgx.ForEachRow(rows, []any{
		&next.id, &next.enrollmentID, &next.sessions, &next.closed, &next.expiresOn, &next.left, &next.used, &next.repaid,
		&next.opening, &next.unitPrice, &next.returned, &next.pending,
	}, func() error {
		next.charge = ofPackage[next.id]
		byID[next.enrollmentID].packages = append(byID[next.enrollmentID].packages, next)

		return nil
	}); err != nil {
		return fmt.Errorf("read packages: %w", err)
	}

	return attachOverdrawn(ctx, tx, orgID, ids, byID)
}

func attachOverdrawn(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID, byID map[uuid.UUID]*account) error {
	counts, err := countSessions(ctx, tx, `
		SELECT enrollment_id, sum(delta)::bigint FROM finance.session_ledger_entries
		WHERE organization_id = $1 AND enrollment_id = ANY ($2) AND package_id IS NULL GROUP BY 1`, orgID, ids)
	for id, over := range counts {
		byID[id].over = over
	}

	return err
}

// countSessions reads a number of sessions for each enrollment that sql finds one for.
func countSessions(ctx context.Context, tx pgx.Tx, sql string, orgID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	rows, err := tx.Query(ctx, sql, orgID, ids)
	if err != nil {
		return nil, fmt.Errorf("count sessions: %w", err)
	}

	counts := map[uuid.UUID]int64{}

	var (
		id    uuid.UUID
		count int64
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &count}, func() error {
		counts[id] = count

		return nil
	}); err != nil {
		return nil, fmt.Errorf("count sessions: %w", err)
	}

	return counts, nil
}

// Enrolled charges the first package or the whole course of new enrollments. A
// class without a policy, or a refused consent (CON-04), leaves that for later.
// So does someone who comes back to more lessons than were kept for them: they
// are meant to go on where they stopped, so the accountant looks at it first. The
// same goes for someone who joins after all lessons that the course has.
func (s *Service) Enrolled(ctx context.Context, tx pgx.Tx, member identity.Member, enrollments []uuid.UUID) error {
	accounts, err := s.readAccounts(ctx, tx, member.OrganizationID, learning.EnrollmentFilter{IDs: enrollments})
	if err != nil {
		return err
	}

	for i := range accounts {
		task, ok := s.chargeTask(accounts[i], 0)
		if !ok || accounts[i].Refused() || task.unclear() {
			continue
		}

		if waits, err := s.owesBefore(ctx, tx, member.OrganizationID, accounts[i], task); err != nil {
			return err
		} else if !waits {
			if err := s.issue(ctx, tx, member, &accounts[i], task); err != nil {
				return err
			}
		}
	}

	return nil
}

// owesBefore reports whether task would use lessons that were kept, while those
// had in another class of the course still are to be taken from them.
func (s *Service) owesBefore(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, a account, task chargeTask) (bool, error) {
	if task.Reserved == 0 {
		return false, nil
	}

	accounts, err := s.readAccounts(ctx, tx, orgID, learning.EnrollmentFilter{StudentID: &a.ID})

	return slices.ContainsFunc(accounts, func(other account) bool { return other.CourseID == a.CourseID && other.had > 0 }), err
}

// Attended makes the ledgers of sessions follow attendance.
func (s *Service) Attended(ctx context.Context, tx pgx.Tx, member identity.Member, enrollments []uuid.UUID) error {
	accounts, err := s.readAccounts(ctx, tx, member.OrganizationID, learning.EnrollmentFilter{IDs: enrollments})
	if err != nil {
		return err
	}

	return followAttendance(ctx, tx, member, accounts)
}

// followAttendance adds the lines that the ledgers of sessions lack. The caller
// holds learning.Lock.
func followAttendance(ctx context.Context, tx pgx.Tx, member identity.Member, accounts []account) error {
	byID := map[uuid.UUID]*account{}
	ids := []uuid.UUID{}

	for i := range accounts {
		if accounts[i].method() == methodPackage || len(accounts[i].packages) > 0 {
			byID[accounts[i].EnrollmentID] = &accounts[i]
			ids = append(ids, accounts[i].EnrollmentID)
		}
	}

	if len(ids) == 0 {
		return nil
	}

	followed, err := readAttended(ctx, tx, member.OrganizationID, ids, byID)
	if err != nil {
		return err
	}

	for _, id := range ids {
		if err := byID[id].follow(ctx, tx, member, followed[id]); err != nil {
			return err
		}
	}

	return nil
}

// readAttended returns the attendance of enrollments, with the packages it was
// taken from so far.
func readAttended(
	ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID, byID map[uuid.UUID]*account,
) (map[uuid.UUID][]attended, error) {
	records, err := learning.AttendanceOf(ctx, tx, orgID, ids)
	if err != nil {
		return nil, err
	}

	charged, err := readCharged(ctx, tx, orgID, ids)
	if err != nil {
		return nil, err
	}

	followed := map[uuid.UUID][]attended{}

	for _, record := range records {
		of := byID[record.EnrollmentID]
		found := attended{id: record.ID, version: record.Version}

		for _, id := range charged[record.ID] {
			found.charged = append(found.charged, slices.IndexFunc(of.packages, func(p sessionPackage) bool { return p.id == id }))
		}

		// Once an enrollment is charged in another way, new attendance takes nothing.
		found.counts = record.Came && (of.method() == methodPackage || len(found.charged) > 0)
		followed[record.EnrollmentID] = append(followed[record.EnrollmentID], found)
	}

	return followed, nil
}

// readCharged returns from which packages each attendance record took a session
// that it did not give back. uuid.Nil stands for no package.
func readCharged(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT attendance_id, coalesce(package_id, '00000000-0000-0000-0000-000000000000') FROM finance.session_ledger_entries
		WHERE organization_id = $1 AND enrollment_id = ANY ($2) AND attendance_id IS NOT NULL
		GROUP BY attendance_id, package_id HAVING sum(delta) < 0`, orgID, enrollments)
	if err != nil {
		return nil, fmt.Errorf("read sessions taken: %w", err)
	}

	charged := map[uuid.UUID][]uuid.UUID{}

	var record, of uuid.UUID

	if _, err := pgx.ForEachRow(rows, []any{&record, &of}, func() error {
		charged[record] = append(charged[record], of)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read sessions taken: %w", err)
	}

	return charged, nil
}

// follow adds the lines that the ledger of a lacks for records.
func (a *account) follow(ctx context.Context, tx pgx.Tx, member identity.Member, records []attended) error {
	ledger := sessionLedger{over: a.over}
	for _, p := range a.packages {
		ledger.packages = append(ledger.packages, p.balance)
	}

	ledger.follow(records)

	for _, line := range ledger.movements {
		if err := a.record(ctx, tx, member, line); err != nil {
			return err
		}
	}

	return a.settleStatus(ctx, tx, member.OrganizationID)
}

// record adds a line to the ledger of a.
func (a *account) record(ctx context.Context, tx pgx.Tx, member identity.Member, line movement) error {
	var (
		packageID, recordID *uuid.UUID
		// The caller holds the lock, so only lines about attendance need a key that
		// tells them from a repeated request.
		key = line.kind + ":" + uuid.NewString()
	)

	if line.record != nil {
		recordID = &line.record.id
	}

	if line.of == overdrawn {
		a.over += line.delta
	} else {
		p := &a.packages[line.of]
		packageID = &p.id
		p.add(line.delta, line.kind)

		if line.kind != entryPurchase && line.kind != entryOpening && line.kind != entryRefund {
			p.used -= line.delta
		}
	}

	if line.record != nil {
		// The same attendance can move to another package, and back.
		var moves int

		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM finance.session_ledger_entries WHERE organization_id = $1 AND enrollment_id = $2 AND attendance_id = $3`,
			member.OrganizationID, a.EnrollmentID, recordID).Scan(&moves); err != nil {
			return fmt.Errorf("count session entries: %w", err)
		}

		key = fmt.Sprintf("%s:%s:v%d:%d", line.kind, line.record.id, line.record.version, moves)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO finance.session_ledger_entries (organization_id, enrollment_id, package_id, delta, kind, attendance_id, source_key, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		member.OrganizationID, a.EnrollmentID, packageID, line.delta, line.kind, recordID, key, member.UserID); err != nil {
		return fmt.Errorf("insert session entry: %w", err)
	}

	return nil
}

// settleStatus makes the stored status of packages follow their sessions.
func (a *account) settleStatus(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `
		UPDATE finance.session_packages p SET status = n.status
		FROM (SELECT q.id, CASE WHEN sum(l.delta) > 0 THEN 'ACTIVE' ELSE 'USED_UP' END AS status
			FROM finance.session_packages q
			JOIN finance.session_ledger_entries l ON l.organization_id = q.organization_id AND l.package_id = q.id
			WHERE q.organization_id = $1 AND q.enrollment_id = $2 GROUP BY q.id) n
		WHERE p.organization_id = $1 AND p.id = n.id AND p.status NOT IN ('CLOSED', n.status)`, orgID, a.EnrollmentID); err != nil {
		return fmt.Errorf("update packages: %w", err)
	}

	return nil
}

// course completes the calculation of the course of a.
func (a account) course(c Calculation, version policyVersion) Calculation {
	c.Sessions, c.Missed, c.OnLeaving = version.CourseSessions, a.missed, version.OnLeaving
	if !a.Active() {
		// They have left by now, and pay for what they had.
		c.Missed = max(c.Missed, c.Sessions-a.had)
	}

	c.Reserved = min(sessionsIn(a.reserves), c.remaining())

	return c
}

func (a account) needsPackage(low int64) bool {
	return a.Active() && (len(a.packages) == 0 || a.left() <= low)
}

// chargeTask returns what to charge an enrollment for next, if anything: its
// course, or a package when low sessions or fewer are left.
func (s *Service) chargeTask(a account, low int64) (chargeTask, bool) {
	task := chargeTask{
		StudentName: a.StudentName, EnrollmentID: a.EnrollmentID, ClassID: a.ClassID, ClassName: a.ClassName,
		Method: a.method(), Packages: len(a.packages), SessionsLeft: a.left(),
		courseID: a.CourseID, over: a.Over,
	}

	if a.policy == nil {
		return task, false
	}

	today := dayOf(s.today())
	version, calculation := a.policy.on(today), a.calculation(today)

	switch {
	case task.Method == methodCourse && len(a.courses) == 0 && (a.Active() || a.had > 0):
		calculation = a.course(calculation, version)
		task.Reserved = calculation.Reserved
		task.parts = calculation.course(amountsOf(version.Installments))
	case task.Method == methodPackage && a.needsPackage(low):
		calculation.Sessions = version.PackageSessions
		task.parts = []Calculation{calculation.sessionPackage()}
	case task.Method == methodPackage && a.Over && task.SessionsLeft < 0:
		// They left owing sessions: charge those, and no whole package.
		calculation.Sessions = -task.SessionsLeft
		calculation.DiscountAmount = share(calculation.DiscountAmount, calculation.Sessions, version.PackageSessions)
		task.parts = []Calculation{calculation.sessionPackage()}
	default:
		return task, false
	}

	task.Sessions, task.version = calculation.charged(), version
	for _, part := range task.parts {
		task.Amount += part.Amount
	}

	return task, true
}

// unclear reports whether the accountant has to look at a new enrollment before
// its course is charged.
func (t chargeTask) unclear() bool {
	return t.Method == methodCourse && (t.parts[0].remaining() == 0 || (t.Reserved > 0 && t.Sessions > 0))
}

func amountsOf(installments []installment) []int64 {
	amounts := make([]int64, len(installments))
	for i, part := range installments {
		amounts[i] = part.Amount
	}

	return amounts
}

type chargeTask struct {
	learning.StudentName

	EnrollmentID uuid.UUID `json:"enrollment_id"`
	ClassID      uuid.UUID `json:"class_id"`
	ClassName    string    `json:"class_name"`
	Method       string    `json:"method"`
	Packages     int       `json:"packages"`
	SessionsLeft int64     `json:"sessions_left"`
	Reserved     int64     `json:"reserved"` // kept lessons that this uses
	// Waits: another task uses kept lessons of the same course first.
	Waits    bool  `json:"waits"`
	Sessions int64 `json:"sessions"`
	Amount   int64 `json:"amount"`

	version  policyVersion
	parts    []Calculation
	courseID uuid.UUID
	over     bool
}

// queue marks the tasks that have to wait for others that use the same kept
// lessons: how many are left for them is not known before. Who has left goes first.
func queue(tasks []chargeTask) {
	type course struct{ student, course uuid.UUID }

	first := map[course]int{}

	for i, task := range tasks {
		if task.Reserved == 0 {
			continue
		}

		key := course{task.ID, task.courseID}
		if at, ok := first[key]; !ok || (task.over && !tasks[at].over) {
			first[key] = i
		}
	}

	for i, task := range tasks {
		tasks[i].Waits = task.Reserved > 0 && first[course{task.ID, task.courseID}] != i
	}
}

// issue charges task, each part with a statement of its own. The caller holds
// learning.Lock, under which a was read.
func (s *Service) issue(ctx context.Context, tx pgx.Tx, member identity.Member, a *account, task chargeTask) error {
	if task.Method == methodPackage {
		return s.issuePackage(ctx, tx, member, a, task)
	}

	if err := a.useReserves(ctx, tx, member, task.parts[0].Reserved); err != nil {
		return err
	}

	for i, part := range task.parts {
		due, err := time.ParseInLocation(time.DateOnly, task.version.Installments[i].DueOn, vietnam)
		if err != nil {
			return fmt.Errorf("read due date: %w", err)
		}

		if due.Before(s.today()) {
			due = s.today()
		}

		if err := issueOne(ctx, tx, member, newCharge{
			enrollment: a.EnrollmentTuition, version: task.version.id, calculation: part,
			sourceKey: fmt.Sprintf("course:%s:%d", a.EnrollmentID, part.Installment), dueOn: due,
		}); err != nil {
			return err
		}
	}

	return nil
}

// issueOne issues a charge that does not belong to a month, and its statement.
func issueOne(ctx context.Context, tx pgx.Tx, member identity.Member, c newCharge) error {
	id, err := insertCharge(ctx, tx, member, c)
	if err != nil {
		return err
	}

	return insertStatement(ctx, tx, member, statement{
		branch: c.enrollment.BranchID, student: c.enrollment.ID, issueKey: c.sourceKey, dueOn: c.dueOn,
		items: []statementItem{{id, c.calculation.Amount}},
	})
}

func (s *Service) issuePackage(ctx context.Context, tx pgx.Tx, member identity.Member, a *account, task chargeTask) error {
	due, err := s.packageDue(ctx, tx, member.OrganizationID, a)
	if err != nil {
		return err
	}

	added := sessionPackage{enrollmentID: a.EnrollmentID, sessions: task.Sessions}

	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.session_packages (organization_id, enrollment_id, seq, policy_version_id, sessions, unit_price, expires_on)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date + nullif($8::int, 0)) RETURNING id, coalesce(to_char(expires_on, 'YYYY-MM-DD'), '')`,
		member.OrganizationID, a.EnrollmentID, len(a.packages)+1, task.version.id, task.Sessions, task.version.Amount,
		s.today(), task.version.PackageValidDays).Scan(&added.id, &added.expiresOn); err != nil {
		return fmt.Errorf("insert package: %w", err)
	}

	a.packages = append(a.packages, added)

	if err := a.record(ctx, tx, member, movement{len(a.packages) - 1, task.Sessions, entryPurchase, nil}); err != nil {
		return err
	}

	if err := issueOne(ctx, tx, member, newCharge{
		enrollment: a.EnrollmentTuition, version: task.version.id, calculation: task.parts[0],
		sourceKey: "package:" + added.id.String(), dueOn: due, packageID: &added.id,
	}); err != nil {
		return err
	}

	// Sessions attended without a package are taken from this one.
	return followAttendance(ctx, tx, member, []account{*a})
}

// packageDue is the day before the first lesson that the next package pays for.
func (s *Service) packageDue(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, a *account) (time.Time, error) {
	if err := learning.ExtendLessons(ctx, tx, orgID, s.today().AddDate(0, 0, lessonsAhead)); err != nil {
		return time.Time{}, err
	}

	lesson, err := learning.NextLesson(ctx, tx, orgID, a.EnrollmentID, max(a.left(), 0))
	if err != nil {
		return time.Time{}, err
	}

	if lesson.IsZero() {
		return s.today().AddDate(0, 0, daysToPay), nil
	}

	year, month, date := lesson.In(vietnam).Date()
	before := time.Date(year, month, date-1, 0, 0, 0, 0, vietnam)

	if before.Before(s.today()) {
		return s.today(), nil
	}

	return before, nil
}

// settlement is what is given back for lessons that a student did not have.
type settlement struct {
	learning.StudentName

	EnrollmentID uuid.UUID `json:"enrollment_id"`
	ClassID      uuid.UUID `json:"class_id"`
	ClassName    string    `json:"class_name"`
	CourseName   string    `json:"course_name"`
	Method       string    `json:"method"`
	Reason       string    `json:"reason"`
	ExpiresOn    string    `json:"expires_on"`
	Sessions     int64     `json:"sessions"`
	Had          int64     `json:"had"`
	Unused       int64     `json:"unused"`
	Amount       int64     `json:"amount"`
	OffDebt      int64     `json:"off_debt"`
	ToCredit     int64     `json:"to_credit"`

	// OnLeaving is what the policy of a course suggests.
	OnLeaving string `json:"on_leaving"`
	// Reserved counts lessons kept from before that were not had, and stay kept.
	Reserved int64 `json:"reserved"`

	packages []int // that are closed, by index
}

const (
	reasonLeft    = "LEFT"
	reasonExpired = "EXPIRED"
	reasonOpen    = "OPEN"
	// Their course goes on in another class, which charges for it.
	reasonTransferred = "TRANSFERRED"
	// The class or the course ended before they had all of its lessons.
	reasonEnded = "ENDED"
	// The center gives nothing back, but can still decide otherwise.
	reasonKept = "KEPT"
)

func (s settlement) with(amount, owed, cost int64) settlement {
	off, credit := giveBack(amount, owed, cost)
	s.Amount, s.OffDebt, s.ToCredit = s.Amount+off+credit, s.OffDebt+off, s.ToCredit+credit

	return s
}

func (s *Service) expired(on string) bool { return on != "" && on < dayOf(s.today()) }

// closable returns the packages with sessions left that would be closed now, by
// index: for someone who goes on, only expired ones if there are any.
func (s *Service) closable(a account) []int {
	var open, expired []int

	for i, p := range a.packages {
		if p.left > 0 {
			open = append(open, i)

			if s.expired(p.expiresOn) {
				expired = append(expired, i)
			}
		}
	}

	if a.Over || len(expired) == 0 {
		return open
	}

	return expired
}

// settle returns what closing the packages or the course of an enrollment gives
// back, if there is something to close. had counts the lessons of the course so far.
func (s *Service) settle(a account, had int64) (settlement, bool) {
	found := settlement{
		StudentName: a.StudentName, EnrollmentID: a.EnrollmentID, ClassID: a.ClassID, ClassName: a.ClassName,
		CourseName: a.CourseName, Reason: reasonOpen,
	}

	if a.Over {
		found.Reason = reasonLeft
	}

	for _, at := range s.closable(a) {
		p := a.packages[at]
		found.Method, found.packages = methodPackage, append(found.packages, at)

		if found.Sessions == 0 {
			found.ExpiresOn = p.expiresOn
		}

		found.Sessions += p.sessions
		found.Had += p.used
		found.Unused += p.left
		price, cost, owed := p.money()
		found = found.with(cost-worth(price, p.used, p.sessions), owed, cost)
	}

	if found.Method != "" {
		if !a.Over && s.expired(found.ExpiresOn) {
			found.Reason = reasonExpired
		}

		return found, true
	}

	return settleCourse(a, found, had)
}

// asked reports whether the center has to decide about s. Otherwise it only can:
// a class may well end a lesson early. Lessons that were kept once must not get lost.
func (s settlement) asked() bool {
	return s.Reason != reasonOpen && (s.Reserved > 0 || (s.Reason != reasonKept && s.Reason != reasonEnded))
}

// settleCourse completes found for the course of a.
func settleCourse(a account, found settlement, had int64) (settlement, bool) {
	if len(a.courses) == 0 || !a.Over || a.courses[0].settled {
		return found, false
	}

	calculation := a.courses[0].calculation

	switch {
	case !a.Withdrawn():
		found.Reason = reasonEnded
	case a.Transferred:
		found.Reason = reasonTransferred
	case calculation.OnLeaving != leavingRefund && calculation.OnLeaving != leavingReserve:
		found.Reason = reasonKept
	}

	var price, cost, owed int64

	for _, c := range a.courses {
		price, cost, owed = price+c.price(), cost+c.cost(), owed+c.owed()
	}

	found.Method, found.Sessions, found.Had = methodCourse, calculation.remaining(), had
	found.Unused = max(found.Sessions-had, 0)
	found.OnLeaving = calculation.OnLeaving
	// Lessons that were kept from before are had first: no money came back for them.
	found.Reserved = max(a.reserved-had, 0)

	// Without lessons to pay for, the cost was agreed for something else.
	if charged := calculation.remaining() - a.reserved; charged > 0 {
		found = found.with(cost-worth(price, had-a.reserved, charged), owed, cost)
	}

	return found, found.Unused > 0 || found.Amount > 0
}

// lessonsHad counts the lessons of those accounts that were charged a course.
func lessonsHad(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, accounts []account) (map[uuid.UUID]int64, error) {
	ids := []uuid.UUID{}

	for _, a := range accounts {
		if len(a.courses) > 0 && a.Over && !a.courses[0].settled {
			ids = append(ids, a.EnrollmentID)
		}
	}

	return learning.LessonsHad(ctx, tx, orgID, ids)
}

// close carries out a settlement that settle returned for a. By leaving, what a
// course cost for the unused lessons is given back, or stays: those lessons are
// then kept for later, or lost but for the ones that had been kept before.
func (a *account) close(ctx context.Context, tx pgx.Tx, member identity.Member, of settlement, leaving string) error {
	if of.Method == methodCourse {
		kept, amount := of.Reserved, of.Amount

		switch leaving {
		case leavingReserve:
			kept, amount = of.Unused, 0
		case leavingNone:
			amount = 0
		}

		reason := fmt.Sprintf("Nghỉ giữa khóa, đã học %d trên %d buổi", of.Had, of.Sessions)
		if err := a.takeOffCourse(ctx, tx, member, amount, false, reason); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE finance.receivables SET settled_at = now() WHERE organization_id = $1 AND enrollment_id = $2 AND kind = 'COURSE'`,
			member.OrganizationID, a.EnrollmentID); err != nil {
			return fmt.Errorf("close course: %w", err)
		}

		if err := a.keep(ctx, tx, member, kept); err != nil {
			return err
		}
	}

	for _, i := range of.packages {
		p := &a.packages[i]

		if err := a.giveBack(ctx, tx, member, *p); err != nil {
			return err
		}

		if err := a.closePackage(ctx, tx, member, i, entryRefund); err != nil {
			return err
		}
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "tuition.settle", EntityType: "enrollment", EntityID: a.EnrollmentID,
		After: map[string]any{"method": of.Method, "had": of.Had, "sessions": of.Sessions, fieldAmount: of.Amount, "leaving": leaving},
	})
}

// giveBack takes the unused sessions of p off what it cost.
func (a *account) giveBack(ctx context.Context, tx pgx.Tx, member identity.Member, p sessionPackage) error {
	price, cost, _ := p.money()
	amount := max(cost-worth(price, p.used, p.sessions), 0)
	reason := fmt.Sprintf("Đóng gói, đã học %d trên %d buổi", p.used, p.sessions)

	if !p.opening {
		return p.charge.apply(ctx, tx, member, change{by: -amount, reason: reason, credit: creditLeftover})
	}

	if amount == 0 {
		return nil
	}

	_, err := insertCredit(ctx, tx, member, creditEntry{student: a.ID, delta: amount, kind: creditLeftover, reason: reason})

	return err
}

// closePackage takes what is left out of a package, for good.
func (a *account) closePackage(ctx context.Context, tx pgx.Tx, member identity.Member, at int, kind string) error {
	p := &a.packages[at]

	if p.left != 0 {
		if err := a.record(ctx, tx, member, movement{at, -p.left, kind, nil}); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE finance.session_packages SET status = 'CLOSED' WHERE organization_id = $1 AND id = $2`,
		member.OrganizationID, p.id); err != nil {
		return fmt.Errorf("close package: %w", err)
	}

	p.closed = true

	return nil
}

// takeOffCourse takes amount off the installments of a, the last one first: what
// is still owed anywhere before what was paid. With reprices, the course also
// costs that much less from now on.
func (a *account) takeOffCourse(
	ctx context.Context, tx pgx.Tx, member identity.Member, amount int64, reprices bool, reason string,
) error {
	for _, available := range []func(charge) int64{charge.owed, charge.cost} {
		for i := range slices.Backward(a.courses) {
			by := min(amount, available(a.courses[i]))
			if by <= 0 {
				continue
			}

			correction := change{by: -by, reason: reason, credit: creditAdjustment}
			if reprices {
				correction.reprices = -by
			}

			if err := a.courses[i].apply(ctx, tx, member, correction); err != nil {
				return err
			}

			amount -= by
		}
	}

	return nil
}
