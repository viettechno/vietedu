package finance

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// This file is about the sessions that a student had left of a package they
// bought before the center used VietClass. They become a package that comes before
// all others and has no charge, because the money was received elsewhere. What
// they left unpaid there is an opening debt.

// openingSessions is such a package, unless it was undone or given back.
type openingSessions struct {
	ID        uuid.UUID `json:"id"`
	Sessions  int64     `json:"sessions"`
	Left      int64     `json:"left"`
	UnitPrice int64     `json:"unit_price"`
}

func (p sessionPackage) isOpening() bool { return p.opening && !p.closed }

func (a account) openingSessions() *openingSessions {
	at := slices.IndexFunc(a.packages, sessionPackage.isOpening)
	if at < 0 {
		return nil
	}

	p := a.packages[at]

	return &openingSessions{p.id, p.sessions, p.left, p.unitPrice}
}

// canCarry reports whether opening sessions can be entered. For someone who has
// left, only to correct those that were undone.
func (a account) canCarry() bool {
	if a.method() != methodPackage || a.openingSessions() != nil {
		return false
	}

	undone, returned := false, false

	for _, p := range a.packages {
		if p.opening {
			undone, returned = undone || p.returned == 0, returned || p.returned > 0
		}
	}

	return !a.Over || undone && !returned
}

// attended counts the sessions that opening sessions would be used for: those
// taken from open packages, or beyond them.
func (a account) attended() int64 {
	count := -a.over
	for _, p := range a.packages {
		if !p.closed {
			count += p.used
		}
	}

	return count
}

// replaceable returns the package that opening sessions take the place of, or -1.
// Enrolling charges a first package at once, which is wrong for someone who still
// has sessions. A package that was paid, also when that
// is not confirmed yet, or is free stays, and so does one that was
// charged by hand since opening sessions were first entered.
func (a account) replaceable() int {
	found := -1

	for i, p := range a.packages {
		switch {
		case p.opening:
			return -1
		case p.closed:
		case found >= 0 || p.pending || p.charge.paid > 0 || p.charge.owed() <= 0:
			return -1
		default:
			found = i
		}
	}

	return found
}

func (a account) unpaidPackage() int64 {
	if at := a.replaceable(); at >= 0 {
		return a.packages[at].charge.owed()
	}

	return 0
}

// refuseOpening returns errPolicyInUse if one of enrollments has opening sessions.
// As for a package bought here, also when they are used up: a month would charge
// the same lessons again.
func refuseOpening(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) error {
	var found bool

	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT FROM finance.session_packages p
			JOIN finance.session_ledger_entries l ON l.organization_id = p.organization_id AND l.package_id = p.id AND l.kind = 'OPENING'
			WHERE p.organization_id = $1 AND p.enrollment_id = ANY ($2) AND p.status <> 'CLOSED')`, orgID, enrollments).
		Scan(&found); err != nil {
		return fmt.Errorf("find opening sessions: %w", err)
	}

	if found {
		return errPolicyInUse
	}

	return nil
}

type openingSessionsRequest struct {
	Students []openingSessionsOf `json:"students"`
}

type openingSessionsOf struct {
	EnrollmentID uuid.UUID `json:"enrollment_id"`
	Sessions     int64     `json:"sessions"`
	UnitPrice    int64     `json:"unit_price"`
	// What the user has seen: another package may have been charged or paid since.
	Packages      int   `json:"packages"`
	UnpaidPackage int64 `json:"unpaid_package"`
}

// check says what is wrong on the ID of the enrollment, to find it in a long list.
func (r openingSessionsRequest) check() error {
	if len(r.Students) == 0 || len(r.Students) > maxCharges {
		return httpapi.ErrInvalidRequest.On("students")
	}

	seen := map[uuid.UUID]bool{}

	for _, one := range r.Students {
		if seen[one.EnrollmentID] || one.Sessions < 1 || one.Sessions > maxPackageSessions {
			return httpapi.ErrInvalidRequest.On(one.EnrollmentID.String())
		}

		// The price may be unknown, or the lessons were a gift: then nothing is given back.
		if one.UnitPrice < 0 || one.UnitPrice > maxAmount {
			return errInvalidAmount.On(one.EnrollmentID.String())
		}

		seen[one.EnrollmentID] = true
	}

	return nil
}

func (s *Service) handleAddOpeningSessions(w http.ResponseWriter, r *http.Request) error {
	classID, err := pathID(r, "classId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[openingSessionsRequest](w, r)
	if err != nil {
		return err
	}

	if err := request.check(); err != nil {
		return err
	}

	return answer(s, w, r, http.StatusCreated, func(ctx context.Context, tx pgx.Tx, member identity.Member) (classTuition, error) {
		if err := s.addOpeningSessions(ctx, tx, member, classID, request.Students); err != nil {
			return classTuition{}, err
		}

		return s.readClass(ctx, tx, member.OrganizationID, classID)
	})
}

// addOpeningSessions adds the sessions of every student, or none if one of them
// is not as the user saw them.
func (s *Service) addOpeningSessions(
	ctx context.Context, tx pgx.Tx, member identity.Member, classID uuid.UUID, students []openingSessionsOf,
) error {
	if err := learning.Lock(ctx, tx, member.OrganizationID); err != nil {
		return err
	}

	accounts, err := s.readAccounts(ctx, tx, member.OrganizationID, learning.EnrollmentFilter{ClassID: &classID})
	if err != nil {
		return err
	}

	ids := make([]uuid.UUID, len(students))

	for i, one := range students {
		ids[i] = one.EnrollmentID

		at := slices.IndexFunc(accounts, func(a account) bool { return a.EnrollmentID == one.EnrollmentID })
		if at < 0 {
			return httpapi.ErrNotFound
		}

		a := &accounts[at]
		if !a.canCarry() || len(a.packages) != one.Packages || a.unpaidPackage() != one.UnpaidPackage {
			return errChanged.On(one.EnrollmentID.String())
		}

		if err := s.addOpening(ctx, tx, member, a, one); err != nil {
			return err
		}
	}

	// What they attended so far is taken from the new package first.
	return s.Attended(ctx, tx, member, ids)
}

func (s *Service) addOpening(ctx context.Context, tx pgx.Tx, member identity.Member, a *account, of openingSessionsOf) error {
	replaced := a.replaceable()

	for at := range a.packages {
		if a.packages[at].closed {
			continue
		}

		if err := a.release(ctx, tx, member, at); err != nil {
			return err
		}
	}

	if replaced >= 0 {
		charge := &a.packages[replaced].charge

		if err := charge.apply(ctx, tx, member, change{
			by: -charge.cost(), reason: "Thay bằng số buổi còn lại ở nơi cũ", credit: creditAdjustment,
		}); err != nil {
			return err
		}

		if err := a.closePackage(ctx, tx, member, replaced, entryRefund); err != nil {
			return err
		}
	}

	var id uuid.UUID

	// Packages are used by seq, which starts from 1 for those bought here.
	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.session_packages (organization_id, enrollment_id, seq, policy_version_id, sessions, unit_price)
		SELECT $1, $2, least(min(seq), 1) - 1, $3, $4, $5 FROM finance.session_packages WHERE organization_id = $1 AND enrollment_id = $2
		RETURNING id`,
		member.OrganizationID, a.EnrollmentID, a.policy.on(dayOf(s.today())).id, of.Sessions, of.UnitPrice).Scan(&id); err != nil {
		return fmt.Errorf("insert opening package: %w", err)
	}

	a.packages = append(a.packages, sessionPackage{
		id: id, enrollmentID: a.EnrollmentID, sessions: of.Sessions, opening: true, unitPrice: of.UnitPrice,
	})

	if err := a.record(ctx, tx, member, movement{len(a.packages) - 1, of.Sessions, entryOpening, nil}); err != nil {
		return err
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "tuition.opening_sessions", EntityType: entityEnrollment, EntityID: a.EnrollmentID,
		After: map[string]any{"package_id": id, "sessions": of.Sessions, "unit_price": of.UnitPrice},
	})
}

// release puts the sessions that were attended back into a package. They wait to
// be taken again, from the oldest package that has any.
func (a *account) release(ctx context.Context, tx pgx.Tx, member identity.Member, at int) error {
	records, err := readAttended(ctx, tx, member.OrganizationID, []uuid.UUID{a.EnrollmentID}, map[uuid.UUID]*account{a.EnrollmentID: a})
	if err != nil {
		return err
	}

	for i, record := range records[a.EnrollmentID] {
		if !slices.Contains(record.charged, at) {
			continue
		}

		if err := a.record(ctx, tx, member, movement{at, 1, entryReverse, &records[a.EnrollmentID][i]}); err != nil {
			return err
		}
	}

	if paid := a.packages[at].repaid; paid > 0 {
		for _, line := range []movement{{at, paid, entrySettle, nil}, {overdrawn, -paid, entrySettle, nil}} {
			if err := a.record(ctx, tx, member, line); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Service) handleReverseOpeningSessions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "enrollmentId")
	if err != nil {
		return err
	}

	packageID, err := pathID(r, "packageId")
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (classTuition, error) {
		a, err := s.lockAccount(ctx, tx, member.OrganizationID, id)
		if err != nil {
			return classTuition{}, err
		}

		at := slices.IndexFunc(a.packages, func(p sessionPackage) bool { return p.id == packageID && p.opening })
		if at < 0 {
			return classTuition{}, httpapi.ErrNotFound
		}

		if a.packages[at].closed {
			return classTuition{}, errChanged
		}

		if err := a.release(ctx, tx, member, at); err != nil {
			return classTuition{}, err
		}

		if err := a.closePackage(ctx, tx, member, at, entryOpening); err != nil {
			return classTuition{}, err
		}

		if err := audit.Record(ctx, tx, audit.Entry{
			Action: "tuition.opening_sessions_reverse", EntityType: entityEnrollment, EntityID: id,
			Before: map[string]any{"package_id": packageID, "sessions": a.packages[at].sessions, "unit_price": a.packages[at].unitPrice},
		}); err != nil {
			return classTuition{}, err
		}

		if err := s.Attended(ctx, tx, member, []uuid.UUID{id}); err != nil {
			return classTuition{}, err
		}

		return s.readClass(ctx, tx, member.OrganizationID, a.ClassID)
	})
}
