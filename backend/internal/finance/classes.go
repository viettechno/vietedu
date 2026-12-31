package finance

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const maxReason = 200

type enrollmentTuition struct {
	learning.StudentName
	learning.Discount

	EnrollmentID uuid.UUID  `json:"enrollment_id"`
	Status       string     `json:"status"`
	Over         bool       `json:"over"`
	PolicyID     *uuid.UUID `json:"policy_id"`
	Method       string     `json:"method"`
	Packages     int        `json:"packages"`
	SessionsLeft int64      `json:"sessions_left"`
	Attended     int64      `json:"attended"` // sessions that opening sessions would be used for
	// UnpaidPackage is what is owed for the package that opening sessions would replace.
	UnpaidPackage int64            `json:"unpaid_package"`
	Opening       *openingSessions `json:"opening"`
	CanCarry      bool             `json:"can_carry"`
}

type classTuition struct {
	learning.ClassTuition

	Enrollments []enrollmentTuition `json:"enrollments"`
}

func (s *Service) readClass(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID) (classTuition, error) {
	class := classTuition{Enrollments: []enrollmentTuition{}}

	// The first lesson may not have been planned yet.
	if err := learning.ExtendLessons(ctx, tx, orgID, s.today().AddDate(0, 0, lessonsAhead)); err != nil {
		return class, err
	}

	var err error
	if class.ClassTuition, err = learning.TuitionOfClass(ctx, tx, orgID, classID); err != nil {
		return class, err
	}

	accounts, err := s.readAccounts(ctx, tx, orgID, learning.EnrollmentFilter{ClassID: &classID})
	if err != nil {
		return class, err
	}

	for _, a := range accounts {
		class.Enrollments = append(class.Enrollments, enrollmentTuition{
			StudentName: a.StudentName, Discount: a.Discount, EnrollmentID: a.EnrollmentID, Status: a.Status, Over: a.Over,
			PolicyID: a.OwnPolicy, Method: a.method(), Packages: len(a.packages), SessionsLeft: a.left(),
			Attended: a.attended(), UnpaidPackage: a.unpaidPackage(), Opening: a.openingSessions(), CanCarry: a.canCarry(),
		})
	}

	return class, nil
}

func (s *Service) handleGetClass(w http.ResponseWriter, r *http.Request) error {
	classID, err := pathID(r, "classId")
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (classTuition, error) {
		return s.readClass(ctx, tx, member.OrganizationID, classID)
	})
}

type classChange struct {
	PolicyID  *uuid.UUID `json:"policy_id"`
	PeriodDay int        `json:"period_day"`
}

const lastDayOfMonth = 31

func (s *Service) handleSetClass(w http.ResponseWriter, r *http.Request) error {
	classID, err := pathID(r, "classId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[classChange](w, r)
	if err != nil {
		return err
	}

	if request.PeriodDay < 1 || request.PeriodDay > lastDayOfMonth {
		return httpapi.ErrInvalidRequest.On("period_day")
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (classTuition, error) {
		if err := learning.Lock(ctx, tx, member.OrganizationID); err != nil {
			return classTuition{}, err
		}

		if err := s.setClass(ctx, tx, member, classID, request); err != nil {
			return classTuition{}, err
		}

		return s.readClass(ctx, tx, member.OrganizationID, classID)
	})
}

func (s *Service) setClass(ctx context.Context, tx pgx.Tx, member identity.Member, classID uuid.UUID, request classChange) error {
	orgID := member.OrganizationID

	before, err := learning.TuitionOfClass(ctx, tx, orgID, classID)
	if err != nil {
		return err
	}

	enrollments, err := learning.EnrollmentTuitions(ctx, tx, orgID, learning.EnrollmentFilter{ClassID: &classID})
	if err != nil {
		return err
	}

	all, affected := []uuid.UUID{}, []uuid.UUID{}

	for _, enrollment := range enrollments {
		all = append(all, enrollment.EnrollmentID)

		// Someone with a policy of their own, or who has left, is not affected.
		if enrollment.OwnPolicy == nil && !enrollment.Over {
			affected = append(affected, enrollment.EnrollmentID)
		}
	}

	if err := pinPolicy(ctx, tx, orgID, before.PolicyID, request.PolicyID, enrollments); err != nil {
		return err
	}

	if err := s.allowPolicy(ctx, tx, orgID, request.PolicyID, affected); err != nil {
		return err
	}

	// Other months than those issued would overlap them, or leave days out.
	if request.PeriodDay != before.PeriodDay {
		if err := refuseIssued(ctx, tx, orgID, all); err != nil {
			return err
		}
	}

	if err := learning.SetClassTuition(ctx, tx, orgID, classID, request.PolicyID, request.PeriodDay); err != nil {
		return err
	}

	if err := audit.Record(ctx, tx, audit.Entry{
		Action: "class.tuition", EntityType: "class", EntityID: classID,
		Before: classChange{before.PolicyID, before.PeriodDay}, After: request,
	}); err != nil {
		return err
	}

	// Lessons they already had count towards the first package.
	return s.Attended(ctx, tx, member, affected)
}

// pinPolicy makes those who have left keep the policy they were charged by when
// their class gets another one.
func pinPolicy(
	ctx context.Context, tx pgx.Tx, orgID uuid.UUID, before, after *uuid.UUID, enrollments []learning.EnrollmentTuition,
) error {
	if before == nil || (after != nil && *after == *before) {
		return nil
	}

	for _, e := range enrollments {
		if e.OwnPolicy != nil || !e.Over {
			continue
		}

		if err := learning.SetEnrollmentTuition(ctx, tx, orgID, e.EnrollmentID, before, e.Discount); err != nil {
			return err
		}
	}

	return nil
}

// refuseIssued returns errPolicyInUse if a month of enrollments was issued.
func refuseIssued(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) error {
	issued, err := readCharges(ctx, tx, orgID, chargeFilter{enrollments: enrollments, kind: methodMonthly})
	if err == nil && len(issued) > 0 {
		return errPolicyInUse
	}

	return err
}

// allowPolicy refuses a policy that charges enrollments in another way than they
// were charged so far: a month and a package would both pay for the same lesson.
func (s *Service) allowPolicy(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, id *uuid.UUID, enrollments []uuid.UUID) error {
	method := ""

	if id != nil {
		chosen, err := s.readPolicy(ctx, tx, orgID, *id)
		if err != nil {
			return err
		}

		method = chosen.Method
	}

	if method != methodPackage {
		if err := refuseOpening(ctx, tx, orgID, enrollments); err != nil {
			return err
		}
	}

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{enrollments: enrollments})
	if err != nil {
		return err
	}

	for _, c := range charges {
		if c.kind != method && c.cost() > 0 {
			return errPolicyInUse
		}
	}

	return nil
}

type enrollmentChange struct {
	learning.Discount

	PolicyID *uuid.UUID `json:"policy_id"`
}

func cleanDiscount(d learning.Discount) (learning.Discount, error) {
	if d.Percent == 0 && d.Amount == 0 {
		return learning.Discount{}, nil
	}

	if d.Percent < 0 || d.Percent > percent || (d.Percent > 0 && d.Amount != 0) {
		return d, httpapi.ErrInvalidRequest.On("discount_percent")
	}

	if d.Amount < 0 || d.Amount > maxAmount {
		return d, errInvalidAmount.On("discount_amount")
	}

	if d.Until != "" {
		if _, err := time.Parse(time.DateOnly, d.Until); err != nil {
			return d, errInvalidDate.On("discount_until")
		}
	}

	var err error

	d.Reason, err = textinput.Line("discount_reason", d.Reason, maxReason)

	return d, err
}

func (s *Service) handleSetEnrollment(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "enrollmentId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[enrollmentChange](w, r)
	if err != nil {
		return err
	}

	if request.Discount, err = cleanDiscount(request.Discount); err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (classTuition, error) {
		orgID := member.OrganizationID

		a, err := s.lockAccount(ctx, tx, orgID, id)
		if err != nil {
			return classTuition{}, err
		}

		if err := refuseErased(ctx, tx, orgID, a.ID); err != nil {
			return classTuition{}, err
		}

		applies := request.PolicyID
		if applies == nil {
			applies = a.ClassPolicy
		}

		if err := s.allowPolicy(ctx, tx, orgID, applies, []uuid.UUID{id}); err != nil {
			return classTuition{}, err
		}

		if err := learning.SetEnrollmentTuition(ctx, tx, orgID, id, request.PolicyID, request.Discount); err != nil {
			return classTuition{}, err
		}

		// The reason may say something about the family: it stays with the enrollment.
		if err := audit.Record(ctx, tx, audit.Entry{
			Action: "enrollment.tuition", EntityType: entityEnrollment, EntityID: id,
			Before: termsOfEnrollment(a.OwnPolicy, a.Discount), After: termsOfEnrollment(request.PolicyID, request.Discount),
		}); err != nil {
			return classTuition{}, err
		}

		if err := s.Attended(ctx, tx, member, []uuid.UUID{id}); err != nil {
			return classTuition{}, err
		}

		return s.readClass(ctx, tx, orgID, a.ClassID)
	})
}

func termsOfEnrollment(policy *uuid.UUID, d learning.Discount) map[string]any {
	return map[string]any{
		"policy_id": policy, "discount_percent": d.Percent, "discount_amount": d.Amount, "discount_until": d.Until,
	}
}

// lockAccount takes learning.Lock and reads one enrollment.
func (s *Service) lockAccount(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (account, error) {
	if err := learning.Lock(ctx, tx, orgID); err != nil {
		return account{}, err
	}

	accounts, err := s.readAccounts(ctx, tx, orgID, learning.EnrollmentFilter{IDs: []uuid.UUID{id}})
	if err != nil {
		return account{}, err
	}

	if len(accounts) == 0 {
		return account{}, httpapi.ErrNotFound
	}

	return accounts[0], nil
}
