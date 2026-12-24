package learning

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// weekly is a slot of a class on the days it holds: from first until last.
type weekly struct {
	id          uuid.UUID
	weekday     int
	minute      int // of the day
	duration    time.Duration
	first, last time.Time
}

// lesson is a session as far as making others is concerned.
type lesson struct {
	slotID       *uuid.UUID
	planned      time.Time // the date it was made for
	minute       *int      // of that day, or nil if no slot made it
	starts, ends time.Time
	canceled     bool
	outlived     bool // its slot no longer holds on that date
}

// missingLessons returns what slots of one class still lack, in order. A slot
// lacks a lesson on each of its days, except where
//
//   - it has one already, wherever that was moved;
//   - a lesson outlived the slot it came from, as moved, canceled and marked
//     ones do, and stands for this one. Each stands for one lesson of its date,
//     the nearest in time;
//   - the class already meets at that time.
//
// It depends on nothing else, so it can be asked again for the same days.
func missingLessons(slots []weekly, existing []lesson) []lesson {
	wanted := plannedLessons(slots, existing)

	for _, old := range existing {
		if old.outlived && old.minute != nil {
			if at := nearest(wanted, old); at >= 0 {
				wanted = slices.Delete(wanted, at, at+1)
			}
		}
	}

	missing := []lesson{}

	for _, next := range wanted {
		meets := func(other lesson) bool {
			return !other.canceled && other.starts.Before(next.ends) && next.starts.Before(other.ends)
		}
		if !slices.ContainsFunc(existing, meets) && !slices.ContainsFunc(missing, meets) {
			missing = append(missing, next)
		}
	}

	return missing
}

// plannedLessons returns a lesson for each day of each slot that has none, in order.
func plannedLessons(slots []weekly, existing []lesson) []lesson {
	wanted := []lesson{}

	for _, slot := range slots {
		for date := slot.first; !date.After(slot.last); date = dayAfter(date) {
			if int(date.Weekday()+6)%7+1 != slot.weekday || slices.ContainsFunc(existing, func(l lesson) bool {
				return l.slotID != nil && *l.slotID == slot.id && l.planned.Equal(date)
			}) {
				continue
			}

			starts := date.Add(time.Duration(slot.minute) * time.Minute)
			wanted = append(wanted, lesson{
				slotID: &slot.id, planned: date, minute: &slot.minute, starts: starts, ends: starts.Add(slot.duration),
			})
		}
	}

	slices.SortFunc(wanted, func(a, b lesson) int { return a.starts.Compare(b.starts) })

	return wanted
}

// nearest returns the index of the lesson on old's date that is closest to its
// original time, or -1.
func nearest(wanted []lesson, old lesson) int {
	found, least := -1, 0

	for i, next := range wanted {
		if away := max(*next.minute-*old.minute, *old.minute-*next.minute); next.planned.Equal(old.planned) &&
			(found < 0 || away < least) {
			found, least = i, away
		}
	}

	return found
}

// sqlMidnight turns a date column into the start of that day in Vietnam.
func sqlMidnight(column string) string {
	return column + `::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh'`
}

// extendSessions makes the lessons of every weekly schedule of an organization
// up to and including the day through. A schedule without an end has no last
// lesson, so they are made when someone first looks that far ahead.
func extendSessions(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, through time.Time) error {
	const due = `
		SELECT k.id, (SELECT min(greatest(c.valid_from, k.generated_to + 1)) FROM learning.class_schedules c
			WHERE c.organization_id = k.organization_id AND c.class_id = k.id AND coalesce(c.valid_to > k.generated_to, true))
		FROM learning.classes k
		WHERE k.organization_id = $1 AND coalesce(k.generated_to < $2, true) AND EXISTS (
			SELECT FROM learning.class_schedules c
			WHERE c.organization_id = k.organization_id AND c.class_id = k.id AND c.valid_from <= $2
			  AND coalesce(c.valid_to > k.generated_to, true))`

	// Mostly there is nothing to do, and nobody has to wait.
	var needed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (`+due+`)`, orgID, through).Scan(&needed); err != nil {
		return fmt.Errorf("find classes to extend: %w", err)
	}

	if !needed {
		return nil
	}

	if err := lockTeaching(ctx, tx, orgID); err != nil {
		return err
	}

	rows, err := tx.Query(ctx, due, orgID, through)
	if err != nil {
		return fmt.Errorf("find classes to extend: %w", err)
	}

	from := map[uuid.UUID]time.Time{}

	var (
		classID uuid.UUID
		first   time.Time
	)

	if _, err := pgx.ForEachRow(rows, []any{&classID, &first}, func() error {
		year, month, date := first.Date()
		from[classID] = time.Date(year, month, date, 0, 0, 0, 0, vietnam)

		return nil
	}); err != nil {
		return fmt.Errorf("find classes to extend: %w", err)
	}

	for classID, first := range from {
		if err := extendClass(ctx, tx, orgID, classID, first, through); err != nil {
			return err
		}
	}

	return nil
}

func extendClass(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, first, through time.Time) error {
	slots, err := readWeekly(ctx, tx, orgID, classID, first, through)
	if err != nil {
		return err
	}

	existing, err := readLessons(ctx, tx, orgID, classID, first)
	if err != nil {
		return err
	}

	var (
		slotIDs      []uuid.UUID
		planned      []time.Time
		starts, ends []time.Time
	)

	for _, next := range missingLessons(slots, existing) {
		slotIDs, planned = append(slotIDs, *next.slotID), append(planned, next.planned)
		starts, ends = append(starts, next.starts), append(ends, next.ends)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO learning.class_sessions
			(organization_id, branch_id, class_id, schedule_id, planned_date, planned_time, starts_at, ends_at)
		SELECT k.organization_id, k.branch_id, k.id, n.slot, n.planned, c.start_time, n.starts, n.ends
		FROM unnest($3::uuid[], $4::date[], $5::timestamptz[], $6::timestamptz[]) n(slot, planned, starts, ends)
		JOIN learning.classes k ON k.organization_id = $1 AND k.id = $2
		JOIN learning.class_schedules c ON c.organization_id = $1 AND c.id = n.slot`,
		orgID, classID, slotIDs, planned, starts, ends); err != nil {
		return fmt.Errorf("create sessions: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE learning.classes SET generated_to = $3 WHERE organization_id = $1 AND id = $2`,
		orgID, classID, through); err != nil {
		return fmt.Errorf("mark sessions created: %w", err)
	}

	return nil
}

// readWeekly reads the slots of a class that hold between first and through.
func readWeekly(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, first, through time.Time) ([]weekly, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, weekday, (extract(epoch FROM start_time) / 60)::int, duration_minutes,
			`+sqlMidnight("greatest(valid_from, $3::date)")+`, `+sqlMidnight("least(valid_to, $4::date)")+`
		FROM learning.class_schedules
		WHERE organization_id = $1 AND class_id = $2 AND valid_from <= $4 AND coalesce(valid_to >= $3, true)`,
		orgID, classID, first, through)
	if err != nil {
		return nil, fmt.Errorf("read weekly slots: %w", err)
	}

	slots, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (weekly, error) {
		var (
			found   weekly
			minutes int
		)

		err := row.Scan(&found.id, &found.weekday, &found.minute, &minutes, &found.first, &found.last)
		found.duration = time.Duration(minutes) * time.Minute
		found.first, found.last = found.first.In(vietnam), found.last.In(vietnam)

		return found, err
	})
	if err != nil {
		return nil, fmt.Errorf("read weekly slots: %w", err)
	}

	return slots, nil
}

// readLessons reads the sessions of a class that are planned or end after the
// start of first.
func readLessons(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, first time.Time) ([]lesson, error) {
	rows, err := tx.Query(ctx, `
		SELECT s.schedule_id, `+sqlMidnight("s.planned_date")+`, (extract(epoch FROM s.planned_time) / 60)::int,
			s.starts_at, s.ends_at, s.status = 'CANCELLED', c.id IS NULL OR coalesce(c.valid_to < s.planned_date, false)
		FROM learning.class_sessions s
		LEFT JOIN learning.class_schedules c ON c.organization_id = s.organization_id AND c.id = s.schedule_id
		WHERE s.organization_id = $1 AND s.class_id = $2 AND (s.planned_date >= $3::date OR s.ends_at > $4)
		ORDER BY s.planned_date, s.planned_time, s.id`, orgID, classID, first, first)
	if err != nil {
		return nil, fmt.Errorf("read lessons: %w", err)
	}

	lessons, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (lesson, error) {
		var found lesson

		return found, row.Scan(&found.slotID, &found.planned, &found.minute, &found.starts, &found.ends, &found.canceled, &found.outlived)
	})
	if err != nil {
		return nil, fmt.Errorf("read lessons: %w", err)
	}

	return lessons, nil
}

// reviseSessions has the lessons of a class from a day on worked out again when
// next needed. Those that exist stay, and only what is missing is added.
func reviseSessions(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, from time.Time) error {
	if _, err := tx.Exec(ctx, `
		UPDATE learning.classes SET generated_to = $3 WHERE organization_id = $1 AND id = $2 AND generated_to > $3`,
		orgID, classID, dayBefore(from)); err != nil {
		return fmt.Errorf("revise sessions: %w", err)
	}

	return nil
}
