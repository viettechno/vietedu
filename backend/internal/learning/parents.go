package learning

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
	"github.com/viettechno/vietedu/backend/internal/subscription"
)

// A parent has an account like everyone else, but no membership. What they may
// see hangs on the guardian_links whose access is ACTIVE, one for each child.

const (
	accessInvited = "INVITED"
	accessActive  = "ACTIVE"

	// Columns of guardian_links.
	ofGuardian = "guardian_id"
	ofStudent  = "student_id"

	guardianInviteLife = 7 * day
	guardianInvitePath = "/loi-moi-phu-huynh"

	// A whole center, or many phones behind one mobile network, share an IP.
	lookupsPerHour = 400
	acceptsPerHour = 10

	fieldContact = "contact"
)

var (
	errGuardianLink = &httpapi.Error{Status: http.StatusNotFound, Code: "link_invalid"}
	// Not a plain conflict: whoever accepted may see the siblings too.
	errInvitationAccepted = &httpapi.Error{Status: http.StatusConflict, Code: "invitation_accepted"}
	errContactMismatch    = &httpapi.Error{Status: http.StatusConflict, Code: "contact_mismatch", Field: fieldContact}
)

// AuthorizeGuardian checks that userID may see student studentID as their
// parent. Call it first in every db.InOrg transaction for a parent: it reads the
// link anew, so taking access away works from their next request (PAR-04).
// Everyone else gets ErrNotFound, which does not tell whether the student exists.
func AuthorizeGuardian(ctx context.Context, tx pgx.Tx, orgID, userID, studentID uuid.UUID) error {
	var linked bool

	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM learning.guardian_links
			WHERE organization_id = $1 AND user_id = $2 AND student_id = $3 AND access_status = 'ACTIVE')`,
		orgID, userID, studentID).Scan(&linked); err != nil {
		return fmt.Errorf("read guardian access: %w", err)
	}

	if !linked {
		return httpapi.ErrNotFound
	}

	return identity.CheckOpen(ctx, tx, orgID)
}

// readAccess returns the access that a guardian has to a student.
func readAccess(ctx context.Context, tx pgx.Tx, orgID, studentID, guardianID uuid.UUID) (string, error) {
	var access string

	err := tx.QueryRow(ctx, `
		SELECT access_status FROM learning.guardian_links
		WHERE organization_id = $1 AND student_id = $2 AND guardian_id = $3`, orgID, studentID, guardianID).Scan(&access)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpapi.ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("read guardian access: %w", err)
	}

	return access, nil
}

type guardianInvitation struct {
	Link      string    `json:"link"`
	ExpiresAt time.Time `json:"expires_at"`
	Students  []string  `json:"students"`
}

func (s *Service) handleInviteGuardian(w http.ResponseWriter, r *http.Request) error {
	studentID, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	guardianID, err := pathID(r, "guardianId")
	if err != nil {
		return err
	}

	link, hash := s.Accounts.NewLink(guardianInvitePath)
	created := guardianInvitation{Link: link, ExpiresAt: s.Now().Add(guardianInviteLife).UTC(), Students: []string{}}

	if err := s.inOrg(r, identity.StudentManage, func(tx pgx.Tx, member identity.Member) error {
		if err := s.Plans.CheckFeature(r.Context(), tx, member.OrganizationID, subscription.ParentAccounts); err != nil {
			return err
		}

		ids, err := inviteGuardian(r.Context(), tx, member.OrganizationID, studentID, guardianID, hash, created.ExpiresAt)
		if err != nil {
			return err
		}

		names, err := StudentNames(r.Context(), tx, member.OrganizationID, ids)
		for _, name := range names {
			created.Students = append(created.Students, name.FullName)
		}

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusCreated, created)

	return nil
}

// inviteGuardian makes one link for a student and for the siblings who share the
// guardian, and returns them. A sibling whose access was taken away stays out:
// that was a decision about that child. The link before this one is replaced.
func inviteGuardian(
	ctx context.Context, tx pgx.Tx, orgID, studentID, guardianID uuid.UUID, hash []byte, expires time.Time,
) ([]uuid.UUID, error) {
	// Accepting takes it too, so that access given meanwhile is not lost.
	if err := lockStudentList(ctx, tx, orgID); err != nil {
		return nil, err
	}

	access, err := readAccess(ctx, tx, orgID, studentID, guardianID)
	if err != nil {
		return nil, err
	}

	if access == accessActive {
		return nil, httpapi.ErrConflict
	}

	// So that the link before this one ends for everyone, also for who is not on the new one.
	if err := withdrawInvitations(ctx, tx, orgID, ofGuardian, guardianID); err != nil {
		return nil, err
	}

	return changeAccess(ctx, tx, "student.guardian_invite", `
		UPDATE learning.guardian_links l SET access_status = 'INVITED', invite_token_hash = $4, invite_expires_at = $5
		FROM learning.students v
		WHERE l.organization_id = $1 AND l.guardian_id = $2 AND v.organization_id = l.organization_id AND v.id = l.student_id
		  AND (l.student_id = $3 OR (l.access_status = 'NONE' AND v.archived_at IS NULL))
		RETURNING l.student_id, l.guardian_id`, orgID, guardianID, studentID, hash, expires)
}

// changeAccess runs an update that returns the student and the guardian of each
// link it changed, records all of them, and returns the students.
func changeAccess(ctx context.Context, tx pgx.Tx, action, sql string, args ...any) ([]uuid.UUID, error) {
	type link struct{ student, guardian uuid.UUID }

	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("change guardian access: %w", err)
	}

	links, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (link, error) {
		var changed link

		return changed, row.Scan(&changed.student, &changed.guardian)
	})
	if err != nil {
		return nil, fmt.Errorf("change guardian access: %w", err)
	}

	students := make([]uuid.UUID, len(links))

	for i, changed := range links {
		students[i] = changed.student

		if err := guardianAudit(ctx, tx, action, changed.student, changed.guardian); err != nil {
			return nil, err
		}
	}

	return students, nil
}

// withdrawInvitations ends the links that wait for a guardian, for every child
// on them, or those that wait for a student, whichever column says. A child whose
// access was taken away before goes back to that.
func withdrawInvitations(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, column string, id uuid.UUID) error {
	_, err := changeAccess(ctx, tx, "student.guardian_withdraw", `
		UPDATE learning.guardian_links SET invite_token_hash = NULL, invite_expires_at = NULL,
			access_status = CASE WHEN access_revoked_at IS NULL THEN 'NONE' ELSE 'REVOKED' END
		WHERE organization_id = $1 AND `+column+` = $2 AND access_status = 'INVITED'
		RETURNING student_id, guardian_id`, orgID, id)

	return err
}

// withdrawFromLinks takes a student who leaves off the link that a guardian may
// still accept for a sibling.
func withdrawFromLinks(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID) error {
	if err := lockStudentList(ctx, tx, orgID); err != nil {
		return err
	}

	return withdrawInvitations(ctx, tx, orgID, ofStudent, studentID)
}

// endAccount takes a student away from the account that a guardian uses. The
// same account may have accepted the link of another contact of the student too,
// so it ends for all of them.
func endAccount(ctx context.Context, tx pgx.Tx, orgID, studentID, guardianID uuid.UUID) error {
	_, err := changeAccess(ctx, tx, "student.guardian_revoke", `
		UPDATE learning.guardian_links SET access_status = 'REVOKED', access_revoked_at = now(), user_id = NULL
		WHERE organization_id = $1 AND student_id = $2 AND access_status = 'ACTIVE' AND user_id = (
			SELECT user_id FROM learning.guardian_links
			WHERE organization_id = $1 AND student_id = $2 AND guardian_id = $3 AND access_status = 'ACTIVE')
		RETURNING student_id, guardian_id`, orgID, studentID, guardianID)

	return err
}

// changeGuardianAccess answers a request to end an invitation or an access. The
// two are apart so that staff who withdraw a link learn that someone accepted it
// in the meantime, for its other children as well, instead of ending only one.
func (s *Service) changeGuardianAccess(w http.ResponseWriter, r *http.Request,
	change func(tx pgx.Tx, orgID, studentID, guardianID uuid.UUID, access string) error,
) error {
	guardianID, err := pathID(r, "guardianId")
	if err != nil {
		return err
	}

	return s.changeStudent(w, r, http.StatusOK, func(tx pgx.Tx, member identity.Member, studentID uuid.UUID) error {
		if err := lockStudentList(r.Context(), tx, member.OrganizationID); err != nil {
			return err
		}

		access, err := readAccess(r.Context(), tx, member.OrganizationID, studentID, guardianID)
		if err != nil {
			return err
		}

		return change(tx, member.OrganizationID, studentID, guardianID, access)
	})
}

func (s *Service) handleWithdrawInvitation(w http.ResponseWriter, r *http.Request) error {
	return s.changeGuardianAccess(w, r, func(tx pgx.Tx, orgID, _, guardianID uuid.UUID, access string) error {
		if access == accessActive {
			return errInvitationAccepted
		}

		return withdrawInvitations(r.Context(), tx, orgID, ofGuardian, guardianID)
	})
}

func (s *Service) handleRevokeAccess(w http.ResponseWriter, r *http.Request) error {
	return s.changeGuardianAccess(w, r, func(tx pgx.Tx, orgID, studentID, guardianID uuid.UUID, access string) error {
		if access == accessInvited {
			return httpapi.ErrConflict
		}

		return endAccount(r.Context(), tx, orgID, studentID, guardianID)
	})
}

type guardianToken struct {
	Token   string `json:"token"`
	Contact string `json:"contact"`
}

type invitingPlace struct {
	OrganizationName string `json:"organization_name"`

	id uuid.UUID
}

func (s *Service) findGuardianInvitation(ctx context.Context, hash []byte) (invitingPlace, error) {
	var found invitingPlace

	err := s.DB.Unscoped(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT organization_id, organization_name FROM learning.find_guardian_invitation($1)`, hash).
			Scan(&found.id, &found.OrganizationName)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return found, errGuardianLink
	}

	if err != nil {
		return found, fmt.Errorf("find guardian invitation: %w", err)
	}

	return found, nil
}

func (s *Service) handleLookupGuardianInvitation(w http.ResponseWriter, r *http.Request) error {
	if !s.lookups.Allow(httpapi.ClientIP(r)) {
		return httpapi.ErrTooManyAttempts
	}

	request, err := httpapi.ReadJSON[struct {
		Token string `json:"token"`
	}](w, r)
	if err != nil {
		return err
	}

	found, err := s.findGuardianInvitation(r.Context(), identity.HashToken(request.Token))
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, found)

	return nil
}

func cleanContact(text string) (string, error) {
	if strings.Contains(text, "@") {
		return textinput.Email(fieldContact, text)
	}

	return textinput.Phone(fieldContact, text)
}

func (s *Service) handleAcceptGuardianInvitation(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[guardianToken](w, r)
	if err != nil {
		return err
	}

	contact, err := cleanContact(request.Contact)
	if err != nil {
		return err
	}

	ctx, userID, hash := r.Context(), identity.CurrentUser(r.Context()).ID, identity.HashToken(request.Token)

	place, err := s.findGuardianInvitation(ctx, hash)
	if err != nil {
		return err
	}

	// Whoever got hold of a link must not be able to try one number after another.
	if !s.accepts.Allow("user "+userID.String()) || !s.accepts.Allow("link "+string(hash)) {
		return httpapi.ErrTooManyAttempts
	}

	if err := s.DB.InOrg(ctx, place.id, userID, func(tx pgx.Tx) error {
		return s.acceptGuardianInvitation(ctx, tx, place.id, userID, hash, contact)
	}); err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}

// acceptGuardianInvitation spends a link. Holding it is not enough, as it can be
// forwarded: the parent also names the phone number or email the center has.
func (s *Service) acceptGuardianInvitation(
	ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID, hash []byte, contact string,
) error {
	if err := lockStudentList(ctx, tx, orgID); err != nil {
		return err
	}

	// Again, because the link was found before the lock.
	const open = `l.organization_id = $1 AND l.invite_token_hash = $2 AND l.access_status = 'INVITED' AND l.invite_expires_at > $3`

	var matches bool

	err := tx.QueryRow(ctx, `
		SELECT coalesce(g.phone = $4, false) OR coalesce(lower(g.email) = $4, false) FROM learning.guardian_links l
		JOIN learning.guardians g ON g.organization_id = l.organization_id AND g.id = l.guardian_id
		WHERE `+open+` LIMIT 1`, orgID, hash, s.Now(), contact).Scan(&matches)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return errGuardianLink
	case err != nil:
		return fmt.Errorf("read guardian invitation: %w", err)
	case !matches:
		return errContactMismatch
	}

	_, err = changeAccess(ctx, tx, "student.guardian_accept", `
		UPDATE learning.guardian_links l SET access_status = 'ACTIVE', user_id = $4,
			invite_token_hash = NULL, invite_expires_at = NULL, access_revoked_at = NULL
		WHERE `+open+` RETURNING l.student_id, l.guardian_id`, orgID, hash, s.Now(), userID)

	return err
}

type child struct {
	ID       uuid.UUID `json:"student_id"`
	FullName string    `json:"full_name"`
}

// childPlace is an organization where a parent has children.
type childPlace struct {
	ID        uuid.UUID `json:"organization_id"`
	Name      string    `json:"organization_name"`
	Suspended bool      `json:"suspended"`
	Students  []child   `json:"students"`
}

func (s *Service) handleListChildren(w http.ResponseWriter, r *http.Request) error {
	places, err := s.listChildren(r.Context(), identity.CurrentUser(r.Context()).ID)
	if err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"places": places})

	return nil
}

func (s *Service) listChildren(ctx context.Context, userID uuid.UUID) ([]childPlace, error) {
	places := []childPlace{}

	// Without an organization, the database shows someone their own links only.
	if err := s.DB.InUser(ctx, userID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT organization_id FROM learning.guardian_links WHERE user_id = $1 AND access_status = 'ACTIVE'`, userID)
		if err != nil {
			return fmt.Errorf("find places of children: %w", err)
		}

		places, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (childPlace, error) {
			place := childPlace{Students: []child{}}

			return place, row.Scan(&place.ID)
		})
		if err != nil {
			return fmt.Errorf("find places of children: %w", err)
		}

		return nil
	}); err != nil {
		return nil, err
	}

	for i := range places {
		if err := s.DB.InOrg(ctx, places[i].ID, userID, func(tx pgx.Tx) error {
			return places[i].read(ctx, tx, userID)
		}); err != nil {
			return nil, err
		}
	}

	// Access may have been taken away in between.
	places = slices.DeleteFunc(places, func(place childPlace) bool { return !place.Suspended && len(place.Students) == 0 })
	slices.SortFunc(places, func(a, b childPlace) int {
		return strings.Compare(textinput.Key(a.Name)+a.ID.String(), textinput.Key(b.Name)+b.ID.String())
	})

	return places, nil
}

func (p *childPlace) read(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	var err error
	if p.Name, err = identity.OrganizationName(ctx, tx, p.ID); err != nil {
		return err
	}

	err = identity.CheckOpen(ctx, tx, p.ID)
	if errors.Is(err, identity.ErrSuspended) {
		p.Suspended = true

		return nil
	}

	if err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `
		SELECT v.id, v.full_name FROM learning.students v
		WHERE v.organization_id = $1 AND EXISTS (SELECT FROM learning.guardian_links l
			WHERE l.organization_id = v.organization_id AND l.student_id = v.id AND l.user_id = $2 AND l.access_status = 'ACTIVE')
		ORDER BY substring(v.name_key FROM '[^ ]+$'), v.name_key, v.id`, p.ID, userID)
	if err != nil {
		return fmt.Errorf("list children: %w", err)
	}

	if p.Students, err = pgx.CollectRows(rows, pgx.RowToStructByPos[child]); err != nil {
		return fmt.Errorf("list children: %w", err)
	}

	return nil
}

// childSession is a lesson as a parent sees it: without the reason it was
// canceled for, who marked it, or anything about other students.
type childSession struct {
	ID              uuid.UUID     `json:"id"`
	ClassName       string        `json:"class_name"`
	Date            string        `json:"date"`
	StartTime       string        `json:"start_time"`
	DurationMinutes int           `json:"duration_minutes"`
	PlannedDate     string        `json:"planned_date"`
	Canceled        bool          `json:"canceled"`
	Attendance      string        `json:"attendance"`
	Makeup          *makeup       `json:"makeup"`
	MakeupFor       *missedLesson `json:"makeup_for"`
}

func (s *Service) handleListChildSessions(w http.ResponseWriter, r *http.Request) error {
	orgID, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	studentID, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	from, to, err := s.readDays(r)
	if err != nil {
		return err
	}

	ctx, userID := r.Context(), identity.CurrentUser(r.Context()).ID

	var sessions []childSession

	if err := s.DB.InOrg(ctx, orgID, userID, func(tx pgx.Tx) error {
		if err := AuthorizeGuardian(ctx, tx, orgID, userID, studentID); err != nil {
			return err
		}

		if err := extendSessions(ctx, tx, orgID, to); err != nil {
			return err
		}

		sessions, err = readChildSessions(ctx, tx, orgID, studentID, from, to)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"sessions": sessions})

	return nil
}

func readChildSessions(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID, from, to time.Time) ([]childSession, error) {
	rows, err := tx.Query(ctx, `
		SELECT s.id, k.name, to_char(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD'),
			to_char(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'HH24:MI'),
			(extract(epoch FROM s.ends_at - s.starts_at) / 60)::int, to_char(s.planned_date, 'YYYY-MM-DD'),
			s.status = 'CANCELLED', coalesce(a.status, 'NOT_MARKED'), `+makeupOf+`, `+missedBy+`
		FROM learning.students v
		JOIN learning.class_sessions s ON s.organization_id = v.organization_id AND NOT s.retired
		JOIN learning.classes k ON k.organization_id = s.organization_id AND k.id = s.class_id
		LEFT JOIN learning.attendance_records a ON a.organization_id = s.organization_id AND a.session_id = s.id AND a.student_id = v.id
		WHERE v.organization_id = $1 AND v.id = $2 AND s.starts_at >= $3 AND s.starts_at < $4
		  AND (a.status <> 'NOT_MARKED' OR a.makeup_for_session_id IS NOT NULL OR EXISTS (
			SELECT FROM learning.enrollments e WHERE e.organization_id = s.organization_id AND e.class_id = s.class_id
			  AND e.student_id = v.id AND `+attendsOn(sessionDay)+`))
		ORDER BY s.starts_at, lower(k.name), s.id`, orgID, studentID, from, dayAfter(to))
	if err != nil {
		return nil, fmt.Errorf("list lessons of a child: %w", err)
	}

	sessions, err := pgx.CollectRows(rows, pgx.RowToStructByPos[childSession])
	if err != nil {
		return nil, fmt.Errorf("list lessons of a child: %w", err)
	}

	return sessions, nil
}
