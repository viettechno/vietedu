package learning

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	maxCalendar     = 42 * day // the first and the last day included
	maxCancelReason = 200
	maxCanceled     = 1000 // at once
	sessionPlanned  = "SCHEDULED"

	fieldReason     = "reason"
	fieldSessionIDs = "session_ids"
	entitySession   = "class_session"
)

var (
	errSessionOverlap  = &httpapi.Error{Status: http.StatusConflict, Code: "session_overlap"}
	errSessionsChanged = &httpapi.Error{Status: http.StatusConflict, Code: "sessions_changed"}
)

type session struct {
	ID              uuid.UUID `json:"id"`
	ClassID         uuid.UUID `json:"class_id"`
	ClassName       string    `json:"class_name"`
	Teachers        []string  `json:"teachers"`
	Date            string    `json:"date"`
	StartTime       string    `json:"start_time"`
	DurationMinutes int       `json:"duration_minutes"`
	PlannedDate     string    `json:"planned_date"`
	Status          string    `json:"status"`
	CancelReason    string    `json:"cancel_reason"`
	Unmarked        int       `json:"unmarked"`
	Retired         bool      `json:"retired"`
}

type sessionFilter struct {
	from, to  time.Time
	classID   *uuid.UUID
	sessionID *uuid.UUID // alone: the dates do not matter then
}

func readSessions(ctx context.Context, tx pgx.Tx, member identity.Member, filter sessionFilter) ([]session, error) {
	rows, err := tx.Query(ctx, `
		SELECT s.id, s.class_id, k.name, to_char(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD'),
			to_char(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'HH24:MI'),
			(extract(epoch FROM s.ends_at - s.starts_at) / 60)::int, to_char(s.planned_date, 'YYYY-MM-DD'), s.status,
			coalesce(s.cancel_reason, ''), `+unmarked+`, s.retired
		FROM learning.class_sessions s
		JOIN `+visibleClasses+` k ON k.organization_id = s.organization_id AND k.id = s.class_id
		WHERE CASE WHEN $6::uuid IS NULL
			THEN s.starts_at >= $3 AND s.starts_at < $4 AND ($5::uuid IS NULL OR s.class_id = $5) ELSE s.id = $6 END
		ORDER BY s.starts_at, lower(k.name), s.id`,
		member.OrganizationID, taughtClasses(member), filter.from, dayAfter(filter.to), filter.classID, filter.sessionID)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}

	sessions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (session, error) {
		found := session{Teachers: []string{}}
		err := row.Scan(&found.ID, &found.ClassID, &found.ClassName, &found.Date, &found.StartTime, &found.DurationMinutes,
			&found.PlannedDate, &found.Status, &found.CancelReason, &found.Unmarked, &found.Retired)

		return found, err
	})
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}

	teachers, err := readTeachers(ctx, tx, member.OrganizationID)
	if err != nil {
		return nil, err
	}

	taught, err := readTaught(ctx, tx, member.OrganizationID, sessions)
	if err != nil {
		return nil, err
	}

	for i := range sessions {
		if sessions[i].Status == sessionDone {
			sessions[i].Teachers = append(sessions[i].Teachers, taught[sessions[i].ID]...)

			continue
		}

		for _, teacher := range teachers[sessions[i].ClassID] {
			sessions[i].Teachers = append(sessions[i].Teachers, teacher.DisplayName)
		}
	}

	return sessions, nil
}

// readTaught returns the names of who taught the completed ones of sessions,
// main teachers first.
func readTaught(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, sessions []session) (map[uuid.UUID][]string, error) {
	done := []uuid.UUID{}

	for _, found := range sessions {
		if found.Status == sessionDone {
			done = append(done, found.ID)
		}
	}

	names := map[uuid.UUID][]string{}
	if len(done) == 0 {
		return names, nil
	}

	colleagues, err := identity.Colleagues(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}

	called := make(map[uuid.UUID]string, len(colleagues))
	for _, colleague := range colleagues {
		called[colleague.MembershipID] = colleague.DisplayName
	}

	rows, err := tx.Query(ctx, `
		SELECT session_id, membership_id FROM learning.session_teachers
		WHERE organization_id = $1 AND session_id = ANY ($2) ORDER BY role <> 'MAIN', membership_id`, orgID, done)
	if err != nil {
		return nil, fmt.Errorf("list session teachers: %w", err)
	}

	var sessionID, membershipID uuid.UUID

	if _, err := pgx.ForEachRow(rows, []any{&sessionID, &membershipID}, func() error {
		names[sessionID] = append(names[sessionID], called[membershipID])

		return nil
	}); err != nil {
		return nil, fmt.Errorf("list session teachers: %w", err)
	}

	return names, nil
}

func readSession(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID) (session, error) {
	found, err := readSessions(ctx, tx, member, sessionFilter{sessionID: &id})
	if err != nil {
		return session{}, err
	}

	if len(found) == 0 {
		return session{}, httpapi.ErrNotFound
	}

	return found[0], nil
}

// readDays reads the days of a calendar, both included.
func (s *Service) readDays(r *http.Request) (from, to time.Time, err error) {
	query := r.URL.Query()

	if from, err = s.nearDate(fieldFrom, query.Get(fieldFrom)); err != nil {
		return from, to, err
	}

	if to, err = s.nearDate(fieldTo, query.Get(fieldTo)); err != nil {
		return from, to, err
	}

	if to.Before(from) || to.Sub(from) >= maxCalendar {
		return from, to, errInvalidDate.On(fieldTo)
	}

	return from, to, nil
}

func (s *Service) readSessionFilter(r *http.Request) (sessionFilter, error) {
	from, to, err := s.readDays(r)
	if err != nil {
		return sessionFilter{}, err
	}

	filter := sessionFilter{from: from, to: to}

	if value := r.URL.Query().Get("class_id"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil {
			return sessionFilter{}, httpapi.ErrInvalidRequest.On("class_id")
		}

		filter.classID = &id
	}

	return filter, nil
}

func (s *Service) handleListSessions(w http.ResponseWriter, r *http.Request) error {
	filter, err := s.readSessionFilter(r)
	if err != nil {
		return err
	}

	var sessions []session

	if err := s.inOrg(r, identity.ClassViewOwn, func(tx pgx.Tx, member identity.Member) error {
		if err := extendSessions(r.Context(), tx, member.OrganizationID, filter.to); err != nil {
			return err
		}

		sessions, err = readSessions(r.Context(), tx, member, filter)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"sessions": sessions})

	return nil
}

type sessionTime struct {
	Date            string `json:"date"`
	StartTime       string `json:"start_time"`
	DurationMinutes int    `json:"duration_minutes"`
}

// sessionSpan is a checked sessionTime.
type sessionSpan struct{ date, starts, ends time.Time }

func (s *Service) readSessionTime(w http.ResponseWriter, r *http.Request) (sessionTime, sessionSpan, error) {
	request, err := httpapi.ReadJSON[sessionTime](w, r)
	if err != nil {
		return request, sessionSpan{}, err
	}

	date, err := s.nearDate("date", request.Date)
	if err != nil {
		return request, sessionSpan{}, err
	}

	minute, ok := minuteOfDay(request.StartTime)
	if !ok {
		return request, sessionSpan{}, httpapi.ErrInvalidRequest.On(fieldStartTime)
	}

	if request.DurationMinutes < minMinutes || request.DurationMinutes > maxMinutes {
		return request, sessionSpan{}, httpapi.ErrInvalidRequest.On(fieldMinutes)
	}

	starts := date.Add(time.Duration(minute) * time.Minute)

	return request, sessionSpan{date, starts, starts.Add(time.Duration(request.DurationMinutes) * time.Minute)}, nil
}

// checkFree refuses a time at which the class already has another session. The
// caller has locked the class.
func checkFree(ctx context.Context, tx pgx.Tx, orgID, classID, except uuid.UUID, span sessionSpan) error {
	// The sessions around that time may not have been made yet, also those of the
	// next day, if this one runs past midnight.
	if err := extendSessions(ctx, tx, orgID, span.ends); err != nil {
		return err
	}

	var taken bool

	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM learning.class_sessions
			WHERE organization_id = $1 AND class_id = $2 AND id <> $3 AND status <> 'CANCELLED'
			  AND starts_at < $5 AND ends_at > $4)`, orgID, classID, except, span.starts, span.ends).Scan(&taken); err != nil {
		return fmt.Errorf("check for other sessions: %w", err)
	}

	if taken {
		return errSessionOverlap
	}

	return nil
}

func (s *Service) handleAddSession(w http.ResponseWriter, r *http.Request) error {
	classID, err := pathID(r, "classId")
	if err != nil {
		return err
	}

	request, span, err := s.readSessionTime(w, r)
	if err != nil {
		return err
	}

	var added session

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		ctx, orgID := r.Context(), member.OrganizationID

		if err := lockClasses(ctx, tx, orgID, classID); err != nil {
			return err
		}

		if err := checkFree(ctx, tx, orgID, classID, uuid.Nil, span); err != nil {
			return err
		}

		var id uuid.UUID

		if err := tx.QueryRow(ctx, `
			INSERT INTO learning.class_sessions (organization_id, branch_id, class_id, planned_date, starts_at, ends_at)
			SELECT organization_id, branch_id, id, $3, $4, $5 FROM learning.classes WHERE organization_id = $1 AND id = $2
			RETURNING id`, orgID, classID, span.date, span.starts, span.ends).Scan(&id); err != nil {
			return fmt.Errorf("insert session: %w", err)
		}

		if err := audit.Record(ctx, tx, audit.Entry{
			Action: "session.create", EntityType: entitySession, EntityID: id, After: request,
		}); err != nil {
			return err
		}

		added, err = readSession(ctx, tx, member, id)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusCreated, added)

	return nil
}

// changeSession answers a request that changes the session in the path: it runs change if the session is still to come and sends the
// result.
func (s *Service) changeSession(w http.ResponseWriter, r *http.Request,
	change func(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, before session) error,
) error {
	id, err := pathID(r, "sessionId")
	if err != nil {
		return err
	}

	var changed session

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		ctx := r.Context()

		if err := lockTeaching(ctx, tx, member.OrganizationID); err != nil {
			return err
		}

		var (
			classID uuid.UUID
			starts  time.Time
		)

		err := tx.QueryRow(ctx, `SELECT class_id, starts_at FROM learning.class_sessions WHERE organization_id = $1 AND id = $2`,
			member.OrganizationID, id).Scan(&classID, &starts)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("find session: %w", err)
		}

		if err := checkActive(ctx, tx, member.OrganizationID, classID); err != nil {
			return err
		}

		before, err := readSession(ctx, tx, member, id)
		if err != nil {
			return err
		}

		if before.Status != sessionPlanned {
			return httpapi.ErrConflict
		}

		if err := change(ctx, tx, member.OrganizationID, before); err != nil {
			return err
		}

		// The time it leaves can be that of a weekly lesson, also of one that
		// begins the evening before.
		if err := reviseSessions(ctx, tx, member.OrganizationID, classID, dayBefore(starts.In(vietnam))); err != nil {
			return err
		}

		changed, err = readSession(ctx, tx, member, id)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, changed)

	return nil
}

func (s *Service) handleMoveSession(w http.ResponseWriter, r *http.Request) error {
	request, span, err := s.readSessionTime(w, r)
	if err != nil {
		return err
	}

	return s.changeSession(w, r, func(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, before session) error {
		if err := checkFree(ctx, tx, orgID, before.ClassID, before.ID, span); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE learning.class_sessions SET starts_at = $3, ends_at = $4 WHERE organization_id = $1 AND id = $2`,
			orgID, before.ID, span.starts, span.ends); err != nil {
			return fmt.Errorf("move session: %w", err)
		}

		// Whoever has the class on the new day teaches it.
		if _, err := tx.Exec(ctx, `DELETE FROM learning.session_teachers WHERE organization_id = $1 AND session_id = $2`,
			orgID, before.ID); err != nil {
			return fmt.Errorf("clear session teachers: %w", err)
		}

		if err := freeMootMakeups(ctx, tx, orgID); err != nil {
			return err
		}

		return audit.Record(ctx, tx, audit.Entry{
			Action: "session.move", EntityType: entitySession, EntityID: before.ID,
			Before: sessionTime{before.Date, before.StartTime, before.DurationMinutes}, After: request,
		})
	})
}

type cancellation struct {
	Reason string `json:"reason"`
}

func (s *Service) handleCancelSession(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[cancellation](w, r)
	if err != nil {
		return err
	}

	reason, err := textinput.Line(fieldReason, request.Reason, maxCancelReason)
	if err != nil {
		return err
	}

	return s.changeSession(w, r, func(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, before session) error {
		return cancelSessions(ctx, tx, orgID, []uuid.UUID{before.ID}, reason)
	})
}

// cancelSessions cancels planned sessions. The caller has checked them, and has
// the lessons of their classes revised after that.
func cancelSessions(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID, reason string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_sessions SET status = 'CANCELLED', cancel_reason = $3
		WHERE organization_id = $1 AND id = ANY ($2)`, orgID, ids, reason); err != nil {
		return fmt.Errorf("cancel sessions: %w", err)
	}

	if err := freeMootMakeups(ctx, tx, orgID); err != nil {
		return err
	}

	for _, id := range ids {
		// The reason can name someone, and stays with the session.
		if err := audit.Record(ctx, tx, audit.Entry{
			Action: "session.cancel", EntityType: entitySession, EntityID: id,
		}); err != nil {
			return err
		}
	}

	return nil
}

type bulkCancellation struct {
	SessionIDs []uuid.UUID `json:"session_ids"`
	Reason     string      `json:"reason"`
}

func (c *bulkCancellation) clean() error {
	if len(c.SessionIDs) == 0 {
		return httpapi.ErrRequired.On(fieldSessionIDs)
	}

	if len(c.SessionIDs) > maxCanceled {
		return httpapi.ErrInvalidRequest.On(fieldSessionIDs)
	}

	slices.SortFunc(c.SessionIDs, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	c.SessionIDs = slices.Compact(c.SessionIDs)

	var err error

	c.Reason, err = textinput.Line(fieldReason, c.Reason, maxCancelReason)

	return err
}

// handleCancelSessions cancels the sessions that someone saw in a list, as for a
// holiday, or none if one of them is no longer planned.
func (s *Service) handleCancelSessions(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[bulkCancellation](w, r)
	if err != nil {
		return err
	}

	if err := request.clean(); err != nil {
		return err
	}

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		ctx, orgID := r.Context(), member.OrganizationID

		if err := lockTeaching(ctx, tx, orgID); err != nil {
			return err
		}

		first, err := firstPlanned(ctx, tx, orgID, request.SessionIDs)
		if err != nil {
			return err
		}

		if err := checkActive(ctx, tx, orgID, slices.Collect(maps.Keys(first))...); err != nil {
			return err
		}

		if err := cancelSessions(ctx, tx, orgID, request.SessionIDs, request.Reason); err != nil {
			return err
		}

		for classID, starts := range first {
			// As in changeSession.
			if err := reviseSessions(ctx, tx, orgID, classID, dayBefore(starts.In(vietnam))); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]int{"canceled": len(request.SessionIDs)})

	return nil
}

// firstPlanned returns when the first of these sessions begins, by class. All of
// them have to be planned still.
func firstPlanned(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	rows, err := tx.Query(ctx, `
		SELECT class_id, min(starts_at), count(*) FROM learning.class_sessions
		WHERE organization_id = $1 AND id = ANY ($2) AND status = 'SCHEDULED' GROUP BY class_id`, orgID, ids)
	if err != nil {
		return nil, fmt.Errorf("find sessions: %w", err)
	}

	first := map[uuid.UUID]time.Time{}
	planned := 0

	var (
		classID uuid.UUID
		starts  time.Time
		count   int
	)

	if _, err := pgx.ForEachRow(rows, []any{&classID, &starts, &count}, func() error {
		first[classID] = starts
		planned += count

		return nil
	}); err != nil {
		return nil, fmt.Errorf("find sessions: %w", err)
	}

	if planned != len(ids) {
		return nil, errSessionsChanged
	}

	return first, nil
}
