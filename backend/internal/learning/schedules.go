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
		if err := setSchedule(r.Context(), tx, member.OrganizationID, id, plan, s.today()); err != nil {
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

// notMarked holds for a session s that never had attendance.
const notMarked = `NOT EXISTS (SELECT FROM learning.attendance_records a
	WHERE a.organization_id = s.organization_id AND a.session_id = s.id)`

// retired cancels a planned session that would be deleted, but whose attendance
// was taken back or in which someone was to make up for another: that history
// stays. Without a slot and a time of its own, it does not stand for a lesson of
// the next schedule. Nobody missed it: the schedule has others instead.
const retired = `status = 'CANCELLED', retired = true, cancel_reason = 'Lịch học đã đổi', schedule_id = NULL, planned_time = NULL`

// dropping deletes the sessions s that condition selects, with who was to teach them.
func dropping(condition string) string {
	return `WITH dropped AS (DELETE FROM learning.class_sessions ` + condition + ` RETURNING s.organization_id, s.id)
		DELETE FROM learning.session_teachers t USING dropped d WHERE t.organization_id = d.organization_id AND t.session_id = d.id`
}

// setSchedule makes plan the weekly schedule of a class from plan.from on. The
// caller has locked the class.
//
// Slots that stay the same keep their sessions. Of the others, sessions from
// that day on are dropped, unless someone moved, canceled or marked them.
func setSchedule(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, plan schedulePlan, now time.Time) error {
	// Lessons that have begun by now must exist, or they could not be kept.
	if err := extendSessions(ctx, tx, orgID, now); err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `
		SELECT id, weekday, to_char(start_time, 'HH24:MI'), duration_minutes, valid_from FROM learning.class_schedules
		WHERE organization_id = $1 AND class_id = $2 AND coalesce(valid_to >= $3, true)
		ORDER BY id`, orgID, classID, plan.from)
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

	return reviseSessions(ctx, tx, orgID, classID, plan.from)
}

// keepSlot applies the days of plan to a slot that is in it.
func keepSlot(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, plan schedulePlan) error {
	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_schedules SET valid_from = $3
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
		UPDATE learning.class_schedules SET valid_to = $3
		WHERE organization_id = $1 AND id = $2`, orgID, id, last); err != nil {
		return fmt.Errorf("trim schedule: %w", err)
	}

	return nil
}

// dropUntouched deletes the sessions of a slot planned after last that are
// still as the slot made them. Today's stay once they have begun: a change that
// applies from today is made after them.
func dropUntouched(ctx context.Context, tx pgx.Tx, orgID, slotID uuid.UUID, last time.Time) error {
	const untouched = `
		c.organization_id = $1 AND c.id = $2 AND s.organization_id = c.organization_id AND s.schedule_id = c.id
		  AND s.planned_date > $3 AND s.status = 'SCHEDULED'
		  AND s.starts_at = (s.planned_date + c.start_time) AT TIME ZONE 'Asia/Ho_Chi_Minh'
		  AND s.ends_at = s.starts_at + make_interval(mins => c.duration_minutes)
		  AND (s.planned_date <> ` + sqlToday + ` OR s.starts_at > now())`

	if _, err := tx.Exec(ctx, dropping(`s USING learning.class_schedules c WHERE `+untouched+` AND `+notMarked),
		orgID, slotID, last); err != nil {
		return fmt.Errorf("drop planned sessions: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE learning.class_sessions s SET `+retired+` FROM learning.class_schedules c WHERE `+untouched,
		orgID, slotID, last); err != nil {
		return fmt.Errorf("cancel planned sessions: %w", err)
	}

	return freeMootMakeups(ctx, tx, orgID)
}
