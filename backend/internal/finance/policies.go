package finance

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	maxAmount          = 1_000_000_000
	maxPackageSessions = 200
	maxPackageDays     = 1000
	maxCourseSessions  = 500
	maxInstallments    = 12

	dueAtStart = "START"
	dueAtEnd   = "END"

	fieldName      = "name"
	fieldAmount    = "amount"
	fieldEffective = "effective_from"

	entityPolicy = "tuition_policy"
	yearOfDays   = 366
)

type installment struct {
	Amount int64  `json:"amount"`
	DueOn  string `json:"due_on"`
}

// terms are the prices of a policy. Each method uses its own fields.
type terms struct {
	Amount           int64         `json:"amount"`
	MonthlyDue       string        `json:"monthly_due"`
	ReducesExcused   bool          `json:"excused_absence_reduces"`
	PackageSessions  int64         `json:"package_sessions"`
	PackageValidDays int           `json:"package_valid_days"`
	CourseSessions   int64         `json:"course_sessions"`
	OnLeaving        string        `json:"on_leaving"`
	Installments     []installment `json:"installments"`
}

// clean checks t and drops the fields that method does not use.
func (t terms) clean(method string) (terms, error) {
	if t.Amount <= 0 || t.Amount > maxAmount {
		return t, errInvalidAmount.On(fieldAmount)
	}

	kept := terms{Amount: t.Amount, OnLeaving: leavingNone, Installments: []installment{}}

	switch method {
	case methodMonthly:
		if t.MonthlyDue != dueAtStart && t.MonthlyDue != dueAtEnd {
			return t, httpapi.ErrInvalidRequest.On("monthly_due")
		}

		kept.MonthlyDue, kept.ReducesExcused = t.MonthlyDue, t.ReducesExcused
	case methodPackage:
		kept.PackageSessions, kept.PackageValidDays = t.PackageSessions, t.PackageValidDays

		return kept, checkPackage(t.PackageSessions, t.PackageValidDays)
	case methodCourse:
		kept.CourseSessions, kept.OnLeaving, kept.Installments = t.CourseSessions, cmp.Or(t.OnLeaving, leavingNone), t.Installments

		return kept, kept.checkCourse()
	default:
		return t, httpapi.ErrInvalidRequest.On("method")
	}

	return kept, nil
}

func checkPackage(sessions int64, validDays int) error {
	if sessions < 1 || sessions > maxPackageSessions {
		return httpapi.ErrInvalidRequest.On("package_sessions")
	}

	if validDays < 0 || validDays > maxPackageDays {
		return httpapi.ErrInvalidRequest.On("package_valid_days")
	}

	return nil
}

func (t terms) checkCourse() error {
	if t.CourseSessions < 1 || t.CourseSessions > maxCourseSessions {
		return httpapi.ErrInvalidRequest.On("course_sessions")
	}

	if !slices.Contains([]string{leavingNone, leavingRefund, leavingReserve}, t.OnLeaving) {
		return httpapi.ErrInvalidRequest.On("on_leaving")
	}

	return checkInstallments(t.Amount, t.Installments)
}

func checkInstallments(amount int64, installments []installment) error {
	if len(installments) == 0 || len(installments) > maxInstallments {
		return errInstallments
	}

	last := ""

	for _, part := range installments {
		date, err := time.Parse(time.DateOnly, part.DueOn)
		if err != nil || date.Year() < 2020 || date.Year() > 2100 {
			return errInvalidDate.On("installments")
		}

		if part.Amount <= 0 || part.Amount > amount || part.DueOn <= last {
			return errInstallments
		}

		amount, last = amount-part.Amount, part.DueOn
	}

	if amount != 0 {
		return errInstallments
	}

	return nil
}

type policyVersion struct {
	terms

	EffectiveFrom string `json:"effective_from"`

	id uuid.UUID
}

type policy struct {
	ID       uuid.UUID       `json:"id"`
	Name     string          `json:"name"`
	Method   string          `json:"method"`
	Current  policyVersion   `json:"current"`
	Upcoming []policyVersion `json:"upcoming"`

	versions []policyVersion // oldest first
}

// on returns the terms that hold on a day. The first ones also hold before they
// were entered: a center starts using the app in the middle of things.
func (p policy) on(day string) policyVersion {
	found := p.versions[0]

	for _, version := range p.versions {
		if version.EffectiveFrom <= day {
			found = version
		}
	}

	return found
}

// readPolicies lists the policies by name.
func (s *Service) readPolicies(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) ([]policy, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id, p.name, v.method, v.id, to_char(v.effective_from, 'YYYY-MM-DD'), v.amount, coalesce(v.monthly_due, ''),
			v.excused_absence_reduces, coalesce(v.package_sessions, 0), coalesce(v.package_valid_days, 0),
			coalesce(v.course_sessions, 0), v.on_leaving, coalesce(v.installments, '[]')
		FROM finance.tuition_policies p
		JOIN finance.tuition_policy_versions v ON v.organization_id = p.organization_id AND v.policy_id = p.id
		WHERE p.organization_id = $1 ORDER BY lower(p.name), p.id, v.effective_from, v.version`, orgID)
	if err != nil {
		return nil, fmt.Errorf("read tuition policies: %w", err)
	}

	policies := []policy{}

	var (
		next    policy
		version policyVersion
	)

	if _, err := pgx.ForEachRow(rows, []any{
		&next.ID, &next.Name, &next.Method, &version.id, &version.EffectiveFrom, &version.Amount, &version.MonthlyDue,
		&version.ReducesExcused, &version.PackageSessions, &version.PackageValidDays, &version.CourseSessions,
		&version.OnLeaving, &version.Installments,
	}, func() error {
		if len(policies) == 0 || policies[len(policies)-1].ID != next.ID {
			policies = append(policies, next)
		}

		last := &policies[len(policies)-1]
		last.versions = append(last.versions, version)
		version.Installments = nil // Or the next row is read into the same array.

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read tuition policies: %w", err)
	}

	today := dayOf(s.today())

	for i, found := range policies {
		policies[i].Current = found.on(today)
		policies[i].Upcoming = []policyVersion{}

		for _, version := range found.versions {
			if version.EffectiveFrom > max(today, policies[i].Current.EffectiveFrom) {
				policies[i].Upcoming = append(policies[i].Upcoming, version)
			}
		}
	}

	return policies, nil
}

func (s *Service) readPolicy(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (policy, error) {
	policies, err := s.readPolicies(ctx, tx, orgID)
	if err != nil {
		return policy{}, err
	}

	if at := slices.IndexFunc(policies, func(p policy) bool { return p.ID == id }); at >= 0 {
		return policies[at], nil
	}

	return policy{}, httpapi.ErrNotFound
}

type policyList struct {
	Policies []policy `json:"policies"`
}

func (s *Service) handleListPolicies(w http.ResponseWriter, r *http.Request) error {
	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (policyList, error) {
		policies, err := s.readPolicies(ctx, tx, member.OrganizationID)

		return policyList{policies}, err
	})
}

type policyCreation struct {
	Name   string `json:"name"`
	Method string `json:"method"`
	Terms  terms  `json:"terms"`
}

func (s *Service) handleCreatePolicy(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[policyCreation](w, r)
	if err != nil {
		return err
	}

	if request.Name, err = textinput.Name(fieldName, request.Name); err != nil {
		return err
	}

	if request.Terms, err = request.Terms.clean(request.Method); err != nil {
		return err
	}

	return answer(s, w, r, http.StatusCreated, func(ctx context.Context, tx pgx.Tx, member identity.Member) (policy, error) {
		var id uuid.UUID

		err := tx.QueryRow(ctx, `INSERT INTO finance.tuition_policies (organization_id, name) VALUES ($1, $2) RETURNING id`,
			member.OrganizationID, request.Name).Scan(&id)
		if violates(err, "one_policy_name") {
			return policy{}, errPolicyName
		}

		if err != nil {
			return policy{}, fmt.Errorf("insert tuition policy: %w", err)
		}

		if err := insertVersion(ctx, tx, member.OrganizationID, id, request.Method,
			policyVersion{terms: request.Terms, EffectiveFrom: dayOf(monthStart(s.today()))}); err != nil {
			return policy{}, err
		}

		if err := audit.Record(ctx, tx, audit.Entry{
			Action: "tuition_policy.create", EntityType: entityPolicy, EntityID: id, After: request,
		}); err != nil {
			return policy{}, err
		}

		return s.readPolicy(ctx, tx, member.OrganizationID, id)
	})
}

func insertVersion(ctx context.Context, tx pgx.Tx, orgID, policyID uuid.UUID, method string, version policyVersion) error {
	installments, err := json.Marshal(version.Installments)
	if err != nil {
		return fmt.Errorf("encode installments: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO finance.tuition_policy_versions (organization_id, policy_id, version, method, effective_from, amount,
			monthly_due, excused_absence_reduces, package_sessions, package_valid_days, course_sessions, installments, on_leaving)
		SELECT $1, $2, (SELECT coalesce(max(version), 0) + 1 FROM finance.tuition_policy_versions WHERE organization_id = $1 AND policy_id = $2),
			$3, $4, $5, nullif($6, ''), $7, nullif($8::int, 0), nullif($9::int, 0), nullif($10::int, 0),
			CASE WHEN $3 = 'COURSE' THEN $11::jsonb END, $12`,
		orgID, policyID, method, version.EffectiveFrom, version.Amount, version.MonthlyDue, version.ReducesExcused,
		version.PackageSessions, version.PackageValidDays, version.CourseSessions, installments, version.OnLeaving); err != nil {
		return fmt.Errorf("insert tuition policy version: %w", err)
	}

	return nil
}

type policyChange struct {
	Name          string `json:"name"`
	EffectiveFrom string `json:"effective_from"`
	Terms         terms  `json:"terms"`
}

func (s *Service) handleUpdatePolicy(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "policyId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[policyChange](w, r)
	if err != nil {
		return err
	}

	if request.Name, err = textinput.Name(fieldName, request.Name); err != nil {
		return err
	}

	from, err := s.parseDay(fieldEffective, request.EffectiveFrom, yearOfDays, yearOfDays)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (policy, error) {
		// Two changes at once would both become the next version.
		if _, err := tx.Exec(ctx, `SELECT FROM finance.tuition_policies WHERE organization_id = $1 AND id = $2 FOR UPDATE`,
			member.OrganizationID, id); err != nil {
			return policy{}, fmt.Errorf("lock tuition policy: %w", err)
		}

		before, err := s.readPolicy(ctx, tx, member.OrganizationID, id)
		if err != nil {
			return policy{}, err
		}

		if err := changePolicy(ctx, tx, member.OrganizationID, before, request, from); err != nil {
			return policy{}, err
		}

		return s.readPolicy(ctx, tx, member.OrganizationID, id)
	})
}

func changePolicy(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, before policy, request policyChange, from time.Time) error {
	var err error

	if request.Terms, err = request.Terms.clean(before.Method); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE finance.tuition_policies SET name = $3 WHERE organization_id = $1 AND id = $2`,
		orgID, before.ID, request.Name); err != nil {
		if violates(err, "one_policy_name") {
			return errPolicyName
		}

		return fmt.Errorf("rename tuition policy: %w", err)
	}

	if latest := before.versions[len(before.versions)-1]; !latest.equal(request.Terms) {
		// A month is charged at one price: that of its first day.
		if dayOf(from) < latest.EffectiveFrom || (before.Method == methodMonthly && from.Day() != 1) {
			return errInvalidDate.On(fieldEffective)
		}

		if err := insertVersion(ctx, tx, orgID, before.ID, before.Method,
			policyVersion{terms: request.Terms, EffectiveFrom: dayOf(from)}); err != nil {
			return err
		}
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "tuition_policy.update", EntityType: entityPolicy, EntityID: before.ID,
		Before: map[string]any{fieldName: before.Name}, After: request,
	})
}

func (t terms) equal(other terms) bool {
	return t.Amount == other.Amount && t.MonthlyDue == other.MonthlyDue && t.ReducesExcused == other.ReducesExcused &&
		t.PackageSessions == other.PackageSessions && t.PackageValidDays == other.PackageValidDays &&
		t.CourseSessions == other.CourseSessions && t.OnLeaving == other.OnLeaving && slices.Equal(t.Installments, other.Installments)
}

// takesOff reports whether the charge of a month is reduced for one more excused
// lesson, which it then counts. Those since it was issued wait for the accountant,
// who can also decline to take them off.
func (c *charge) takesOff() bool {
	if !c.calculation.ReducesExcused {
		return false
	}

	c.calculation.Excused--

	return c.declined == nil || c.calculation.Excused >= 0
}

// Settled reports which missed lessons are not owed to a student: those of a
// package stay in it, and an excused one can make a month cheaper instead.
func (s *Service) Settled(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, lessons []learning.MissedLesson) ([]bool, error) {
	policies, err := s.readPolicies(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}

	enrollments := make([]uuid.UUID, len(lessons))
	for i, lesson := range lessons {
		enrollments[i] = lesson.EnrollmentID
	}

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{enrollments: enrollments, kind: methodMonthly})
	if err != nil {
		return nil, err
	}

	type enrolledMonth struct {
		enrollment uuid.UUID
		month      string
	}

	issued := make(map[enrolledMonth]*charge, len(charges))
	for i, c := range charges {
		issued[enrolledMonth{c.enrollmentID, c.month}] = &charges[i]
	}

	settled := make([]bool, len(lessons))

	for i, lesson := range lessons {
		// The class can be charged in another way since.
		if c := issued[enrolledMonth{lesson.EnrollmentID, lesson.Month}]; c != nil {
			settled[i] = lesson.Excused && c.takesOff()

			continue
		}

		at := slices.IndexFunc(policies, func(p policy) bool { return lesson.Policy != nil && p.ID == *lesson.Policy })
		if at < 0 {
			continue
		}

		first, err := time.ParseInLocation(monthOnly, lesson.Month, vietnam)
		if err != nil {
			return nil, fmt.Errorf("read month: %w", err)
		}

		from, _ := periodOf(first, lesson.PeriodDay)
		terms := policies[at].on(dayOf(from))
		settled[i] = policies[at].Method == methodPackage || (lesson.Excused && terms.ReducesExcused)
	}

	return settled, nil
}
