package finance

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const (
	entityEnrollment = "enrollment"
	maxCharges       = 300
)

type tasks struct {
	ToCharge []chargeTask    `json:"to_charge"`
	ToSettle []settlement    `json:"to_settle"`
	Changed  []changedCharge `json:"changed"`
}

func (s *Service) readTasks(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (tasks, error) {
	found := tasks{ToCharge: []chargeTask{}, ToSettle: []settlement{}}

	if err := s.extendMonths(ctx, tx, orgID); err != nil {
		return found, err
	}

	accounts, err := s.readAccounts(ctx, tx, orgID, learning.EnrollmentFilter{})
	if err != nil {
		return found, err
	}

	low, err := identity.PackageLowThreshold(ctx, tx, orgID)
	if err != nil {
		return found, err
	}

	had, err := lessonsHad(ctx, tx, orgID, accounts)
	if err != nil {
		return found, err
	}

	for _, a := range accounts {
		if task, ok := s.chargeTask(a, low); ok {
			found.ToCharge = append(found.ToCharge, task)
		}

		if task, ok := s.settle(a, had[a.EnrollmentID]); ok && task.asked() {
			found.ToSettle = append(found.ToSettle, task)
		}
	}

	queue(found.ToCharge)

	found.Changed, err = s.readChanges(ctx, tx, orgID, accounts)

	return found, err
}

func (s *Service) handleListTasks(w http.ResponseWriter, r *http.Request) error {
	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (tasks, error) {
		return s.readTasks(ctx, tx, member.OrganizationID)
	})
}

type chargesRequest struct {
	Enrollments []struct {
		EnrollmentID uuid.UUID `json:"enrollment_id"`
		Packages     int       `json:"packages"`
		Amount       int64     `json:"amount"`
	} `json:"enrollments"`
}

func (s *Service) handleCreateCharges(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[chargesRequest](w, r)
	if err != nil {
		return err
	}

	ids := make([]uuid.UUID, len(request.Enrollments))
	asked := map[uuid.UUID]chargeTask{}

	for i, one := range request.Enrollments {
		ids[i] = one.EnrollmentID
		asked[one.EnrollmentID] = chargeTask{Packages: one.Packages, Amount: one.Amount}
	}

	if len(ids) == 0 || len(ids) > maxCharges || len(asked) != len(ids) {
		return httpapi.ErrInvalidRequest.On("enrollments")
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (tasks, error) {
		if err := s.chargeSeen(ctx, tx, member, ids, asked); err != nil {
			return tasks{}, err
		}

		return s.readTasks(ctx, tx, member.OrganizationID)
	})
}

// chargeSeen issues the tasks of enrollments, if they still are what someone saw.
func (s *Service) chargeSeen(
	ctx context.Context, tx pgx.Tx, member identity.Member, ids []uuid.UUID, seen map[uuid.UUID]chargeTask,
) error {
	if err := learning.Lock(ctx, tx, member.OrganizationID); err != nil {
		return err
	}

	accounts, err := s.readAccounts(ctx, tx, member.OrganizationID, learning.EnrollmentFilter{IDs: ids})
	if err != nil {
		return err
	}

	if len(accounts) != len(ids) {
		return httpapi.ErrNotFound
	}

	low, err := identity.PackageLowThreshold(ctx, tx, member.OrganizationID)
	if err != nil {
		return err
	}

	for i := range accounts {
		before := seen[accounts[i].EnrollmentID]

		task, ok := s.chargeTask(accounts[i], low)
		if !ok || task.Packages != before.Packages || task.Amount != before.Amount {
			return errChanged
		}

		if task.Refused() {
			return errConsentRefused
		}

		if err := s.issue(ctx, tx, member, &accounts[i], task); err != nil {
			return err
		}
	}

	return nil
}

// allows reports whether s can be closed by leaving. Packages always give back
// what is left, and so does a course that goes on in another class.
func (s settlement) allows(leaving string) bool {
	switch leaving {
	case leavingRefund:
		return true
	case leavingNone:
		return s.Method == methodCourse && s.Reason != reasonTransferred
	case leavingReserve:
		return s.Method == methodCourse && s.Reason != reasonTransferred && s.Unused > 0
	default:
		return false
	}
}

type settleRequest struct {
	Amount  int64  `json:"amount"`
	Leaving string `json:"leaving"`
}

func (s *Service) handleSettle(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "enrollmentId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[settleRequest](w, r)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (studentTuition, error) {
		a, err := s.lockAccount(ctx, tx, member.OrganizationID, id)
		if err != nil {
			return studentTuition{}, err
		}

		had, err := lessonsHad(ctx, tx, member.OrganizationID, []account{a})
		if err != nil {
			return studentTuition{}, err
		}

		task, ok := s.settle(a, had[id])
		if !ok || task.Amount != request.Amount {
			return studentTuition{}, errChanged
		}

		if !task.allows(request.Leaving) {
			return studentTuition{}, httpapi.ErrInvalidRequest.On("leaving")
		}

		if err := a.close(ctx, tx, member, task, request.Leaving); err != nil {
			return studentTuition{}, err
		}

		if err := s.applyReserves(ctx, tx, member, a); err != nil {
			return studentTuition{}, err
		}

		return s.readStudent(ctx, tx, member.OrganizationID, a.ID)
	})
}
