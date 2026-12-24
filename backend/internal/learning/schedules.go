package learning

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const (
	maxSlots       = 14
	minMinutes     = 15
	maxMinutes     = 480
	minutesInADay  = 24 * 60
	minutesInAWeek = 7 * minutesInADay

	fieldSlots     = "slots"
	fieldStartTime = "start_time"
	fieldMinutes   = "duration_minutes"
)

var errOverlappingSlots = &httpapi.Error{Status: http.StatusBadRequest, Code: "overlapping_slots", Field: fieldSlots}

// slot is a weekly lesson. Weekday 1 is Monday, as in ISO 8601.
type slot struct {
	Weekday         int    `json:"weekday"`
	StartTime       string `json:"start_time"`
	DurationMinutes int    `json:"duration_minutes"`
}

type scheduledSlot struct {
	slot

	ValidFrom string `json:"valid_from"`
	ValidTo   string `json:"valid_to"`
}

type scheduleInput struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Slots []slot `json:"slots"`
}

// schedulePlan is a checked schedule. Without a last day it goes on.
type schedulePlan struct {
	from  time.Time
	to    *time.Time
	slots []slot
}

// minuteOfDay reads a time such as 18:30.
func minuteOfDay(text string) (int, bool) {
	at, err := time.Parse(timeOfDay, text)

	return at.Hour()*60 + at.Minute(), err == nil && len(text) == len(timeOfDay)
}

func (s *Service) cleanSchedule(input scheduleInput) (schedulePlan, error) {
	from, err := s.nearDate(fieldFrom, input.From)
	if err != nil {
		return schedulePlan{}, err
	}

	plan := schedulePlan{from: from, slots: input.Slots}

	if input.To != "" {
		to, err := time.ParseInLocation(time.DateOnly, input.To, vietnam)
		if err != nil || to.Before(from) {
			return schedulePlan{}, errInvalidDate.On(fieldTo)
		}

		plan.to = &to
	}

	return plan, checkSlots(input.Slots)
}

func checkSlots(slots []slot) error {
	if len(slots) > maxSlots {
		return httpapi.ErrInvalidRequest.On(fieldSlots)
	}

	type span struct{ start, end int } // minutes since Monday

	spans := make([]span, 0, len(slots)+1)

	for _, slot := range slots {
		minute, ok := minuteOfDay(slot.StartTime)
		if !ok || slot.Weekday < 1 || slot.Weekday > 7 ||
			slot.DurationMinutes < minMinutes || slot.DurationMinutes > maxMinutes {
			return httpapi.ErrInvalidRequest.On(fieldSlots)
		}

		start := (slot.Weekday-1)*minutesInADay + minute
		spans = append(spans, span{start, start + slot.DurationMinutes})
	}

	if len(spans) == 0 {
		return nil
	}

	slices.SortFunc(spans, func(a, b span) int { return a.start - b.start })
	// The last lesson of a week can run into the first one of the next.
	spans = append(spans, span{start: spans[0].start + minutesInAWeek})

	for i := range spans[1:] {
		if spans[i+1].start < spans[i].end {
			return errOverlappingSlots
		}
	}

	return nil
}

// attachSchedules fills in the weekly slots that are not over yet.
func attachSchedules(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, classes map[uuid.UUID]*classSummary) error {
	rows, err := tx.Query(ctx, `
		SELECT class_id, weekday, to_char(start_time, 'HH24:MI'), duration_minutes,
			to_char(valid_from, 'YYYY-MM-DD'), coalesce(to_char(valid_to, 'YYYY-MM-DD'), '')
		FROM learning.class_schedules
		WHERE organization_id = $1 AND coalesce(valid_to >= `+sqlToday+`, true)
		ORDER BY valid_from > `+sqlToday+`, weekday, start_time, valid_from`, orgID)
	if err != nil {
		return fmt.Errorf("list schedules: %w", err)
	}

	var (
		classID uuid.UUID
		found   scheduledSlot
	)

	if _, err := pgx.ForEachRow(rows,
		[]any{&classID, &found.Weekday, &found.StartTime, &found.DurationMinutes, &found.ValidFrom, &found.ValidTo},
		func() error {
			if class := classes[classID]; class != nil {
				class.Schedule = append(class.Schedule, found)
			}

			return nil
		}); err != nil {
		return fmt.Errorf("list schedules: %w", err)
	}

	return nil
}

func (s *Service) handleSetSchedule(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[scheduleInput](w, r)
	if err != nil {
		return err
	}

	plan, err := s.cleanSchedule(request)
	if err != nil {
		return err
	}

	return s.changeClass(w, r, identity.ClassManage, http.StatusOK, func(tx pgx.Tx, member identity.Member, id uuid.UUID) error {
		if err := setSchedule(r.Context(), tx, member.OrganizationID, id, plan); err != nil {
			return err
		}

		return audit.Record(r.Context(), tx, audit.Entry{
			Action: "class.schedule", EntityType: entityClass, EntityID: id, After: request,
		})
	})
}

type storedSlot struct {
	slot

	id        uuid.UUID
	validFrom time.Time
}

// notMarked holds for a session s without attendance.
const notMarked = `NOT EXISTS (SELECT FROM learning.attendance_records a
	WHERE a.organization_id = s.organization_id AND a.session_id = s.id)`

// setSchedule makes plan the weekly schedule of a class from plan.from on. The
// caller has locked the class.
//
// Slots that stay the same keep their sessions. Of the others, sessions from
// that day on are dropped, unless someone moved, canceled or marked them.
func setSchedule(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, plan schedulePlan) error {
	// In the order of extendSessions, so that the two never wait for each other.
	rows, err := tx.Query(ctx, `
		SELECT id, weekday, to_char(start_time, 'HH24:MI'), duration_minutes, valid_from FROM learning.class_schedules
		WHERE organization_id = $1 AND class_id = $2 AND coalesce(valid_to >= $3, true)
		ORDER BY id FOR UPDATE`, orgID, classID, plan.from)
	if err != nil {
		return fmt.Errorf("read schedule: %w", err)
	}

	stored, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (storedSlot, error) {
		var found storedSlot

		err := row.Scan(&found.id, &found.Weekday, &found.StartTime, &found.DurationMinutes, &found.validFrom)

		return found, err
	})
	if err != nil {
		return fmt.Errorf("read schedule: %w", err)
	}

	missing := slices.Clone(plan.slots)

	for _, old := range stored {
		if at := slices.Index(missing, old.slot); at >= 0 {
			missing = slices.Delete(missing, at, at+1)
			err = keepSlot(ctx, tx, orgID, old.id, plan)
		} else {
			err = dropSlot(ctx, tx, orgID, old, plan.from)
		}

		if err != nil {
			return err
		}
	}

	for _, slot := range missing {
		if _, err := tx.Exec(ctx, `
			INSERT INTO learning.class_schedules
				(organization_id, class_id, weekday, start_time, duration_minutes, valid_from, valid_to)
			VALUES ($1, $2, $3, $4::text::time, $5, $6, $7)`,
			orgID, classID, slot.Weekday, slot.StartTime, slot.DurationMinutes, plan.from, plan.to); err != nil {
			return fmt.Errorf("insert schedule: %w", err)
		}
	}

	return nil
}

// keepSlot applies the days of plan to a slot that is in it. If the plan starts
// earlier, the sessions before are still to be made.
func keepSlot(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, plan schedulePlan) error {
	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_schedules SET valid_from = $3, generated_to = NULL
		WHERE organization_id = $1 AND id = $2 AND valid_from > $3`, orgID, id, plan.from); err != nil {
		return fmt.Errorf("start schedule earlier: %w", err)
	}

	if plan.to != nil {
		return trimSlot(ctx, tx, orgID, id, *plan.to)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_schedules SET valid_to = NULL WHERE organization_id = $1 AND id = $2`, orgID, id); err != nil {
		return fmt.Errorf("extend schedule: %w", err)
	}

	return nil
}

func dropSlot(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, old storedSlot, from time.Time) error {
	last := dayBefore(from)
	// A date column has no zone, so compare it as text.
	if old.validFrom.Format(time.DateOnly) <= last.Format(time.DateOnly) {
		return trimSlot(ctx, tx, orgID, old.id, last)
	}

	if err := dropUntouched(ctx, tx, orgID, old.id, last); err != nil {
		return err
	}

	// What is left was moved, canceled or marked, and stays without a schedule.
	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_sessions SET schedule_id = NULL WHERE organization_id = $1 AND schedule_id = $2`, orgID, old.id); err != nil {
		return fmt.Errorf("detach sessions: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`DELETE FROM learning.class_schedules WHERE organization_id = $1 AND id = $2`, orgID, old.id); err != nil {
		return fmt.Errorf("delete schedule: %w", err)
	}

	return nil
}

// trimSlot makes last the last day of a slot, which can also be later than before.
func trimSlot(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, last time.Time) error {
	if err := dropUntouched(ctx, tx, orgID, id, last); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_schedules SET valid_to = $3,
			generated_to = CASE WHEN generated_to > $3 THEN $3 ELSE generated_to END
		WHERE organization_id = $1 AND id = $2`, orgID, id, last); err != nil {
		return fmt.Errorf("trim schedule: %w", err)
	}

	return nil
}

// dropUntouched deletes the sessions of a slot planned after last that are
// still as the slot made them. Today's stay once they have begun: a change that
// applies from today is made after them.
func dropUntouched(ctx context.Context, tx pgx.Tx, orgID, slotID uuid.UUID, last time.Time) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM learning.class_sessions s USING learning.class_schedules c
		WHERE c.organization_id = $1 AND c.id = $2 AND s.organization_id = c.organization_id AND s.schedule_id = c.id
		  AND s.planned_date > $3 AND s.status = 'SCHEDULED'
		  AND s.starts_at = (s.planned_date + c.start_time) AT TIME ZONE 'Asia/Ho_Chi_Minh'
		  AND s.ends_at = s.starts_at + make_interval(mins => c.duration_minutes)
		  AND (s.planned_date <> `+sqlToday+` OR s.starts_at > now()) AND `+notMarked, orgID, slotID, last); err != nil {
		return fmt.Errorf("drop planned sessions: %w", err)
	}

	return nil
}

// extendSessions creates the sessions of every weekly schedule up to and
// including through. Schedules without an end have no last session, so sessions
// are made when someone first looks that far ahead.
func extendSessions(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, through time.Time) error {
	rows, err := tx.Query(ctx, `
		SELECT id, class_id, valid_from FROM learning.class_schedules
		WHERE organization_id = $1 AND valid_from <= $2 AND coalesce(generated_to < least($2, valid_to), true)
		ORDER BY id FOR NO KEY UPDATE`, orgID, through)
	if err != nil {
		return fmt.Errorf("find schedules to extend: %w", err)
	}

	due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dueSlot])
	if err != nil {
		return fmt.Errorf("find schedules to extend: %w", err)
	}

	for _, batch := range inTurn(due) {
		if err := createSessions(ctx, tx, orgID, batch, through); err != nil {
			return err
		}
	}

	return nil
}

type dueSlot struct {
	ID        uuid.UUID
	ClassID   uuid.UUID
	ValidFrom time.Time
}

// inTurn splits slots into batches, so that successive schedules of a class are
// in different ones: the sessions of a later one must see those of an earlier one.
func inTurn(due []dueSlot) [][]uuid.UUID {
	slices.SortStableFunc(due, func(a, b dueSlot) int { return a.ValidFrom.Compare(b.ValidFrom) })

	type turn struct {
		from  time.Time
		batch int
	}

	last, batches := map[uuid.UUID]turn{}, [][]uuid.UUID{}

	for _, slot := range due {
		mine, seen := last[slot.ClassID]

		switch {
		case !seen:
			mine = turn{slot.ValidFrom, 0}
		case !mine.from.Equal(slot.ValidFrom):
			mine = turn{slot.ValidFrom, mine.batch + 1}
		}

		last[slot.ClassID] = mine

		if mine.batch == len(batches) {
			batches = append(batches, nil)
		}

		batches[mine.batch] = append(batches[mine.batch], slot.ID)
	}

	return batches
}

// createSessions makes the missing sessions of slots, except where
//
//   - the slot already has one for the date, wherever it was moved;
//   - a session outlived the slot it came from, as moved, canceled and marked
//     ones do, and stands for this lesson: of the newer slots on its planned
//     date, this one is the nearest in time;
//   - the class already meets at that time. reviseSessions makes up for these
//     once the other session goes.
func createSessions(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, slots []uuid.UUID, through time.Time) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO learning.class_sessions
			(organization_id, branch_id, class_id, schedule_id, planned_date, planned_time, starts_at, ends_at)
		SELECT c.organization_id, k.branch_id, c.class_id, c.id, d.planned, c.start_time, d.starts_at,
			d.starts_at + make_interval(mins => c.duration_minutes)
		FROM learning.class_schedules c
		JOIN learning.classes k ON k.organization_id = c.organization_id AND k.id = c.class_id
		CROSS JOIN LATERAL (
			SELECT g::date AS planned, (g::date + c.start_time) AT TIME ZONE 'Asia/Ho_Chi_Minh' AS starts_at
			FROM generate_series(greatest(c.generated_to + 1, c.valid_from)::timestamp,
				least($3::date, c.valid_to)::timestamp, '1 day') g
			WHERE extract(isodow FROM g) = c.weekday) d
		WHERE c.organization_id = $1 AND c.id = ANY ($2)
		  AND NOT EXISTS (
			SELECT FROM learning.class_sessions s
			LEFT JOIN learning.class_schedules o ON o.organization_id = s.organization_id AND o.id = s.schedule_id
			WHERE s.organization_id = c.organization_id AND s.class_id = c.class_id AND s.planned_date = d.planned
			  AND s.planned_time IS NOT NULL AND (o.id IS NULL OR o.valid_to < s.planned_date)
			  AND c.id = (
				SELECT n.id FROM learning.class_schedules n
				WHERE n.organization_id = c.organization_id AND n.class_id = c.class_id AND n.weekday = c.weekday
				  AND n.id > s.id AND n.valid_from <= d.planned AND coalesce(n.valid_to >= d.planned, true)
				ORDER BY abs(extract(epoch FROM n.start_time - s.planned_time)), n.id LIMIT 1))
		  AND NOT EXISTS (
			SELECT FROM learning.class_sessions s
			WHERE s.organization_id = c.organization_id AND s.class_id = c.class_id AND s.status <> 'CANCELLED'
			  AND s.starts_at < d.starts_at + make_interval(mins => c.duration_minutes) AND s.ends_at > d.starts_at)
		ON CONFLICT (organization_id, schedule_id, planned_date) DO NOTHING`, orgID, slots, through); err != nil {
		return fmt.Errorf("create sessions: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_schedules SET generated_to = least($3::date, valid_to)
		WHERE organization_id = $1 AND id = ANY ($2)`, orgID, slots, through); err != nil {
		return fmt.Errorf("mark sessions created: %w", err)
	}

	return nil
}

// reviseSessions has the sessions of a class from a date such as 2027-01-05 on
// made again when next needed. Those that exist stay; only what was left out
// because another session was in the way is added.
func reviseSessions(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, from string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_schedules SET generated_to = $3::text::date - 1
		WHERE organization_id = $1 AND class_id = $2 AND generated_to >= $3::text::date`, orgID, classID, from); err != nil {
		return fmt.Errorf("revise sessions: %w", err)
	}

	return nil
}
