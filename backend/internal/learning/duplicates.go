package learning

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

// knownStudent is a student already stored, or an earlier row of the same file.
type knownStudent struct {
	row       int // 0 if stored
	code      string
	fullName  string
	birthDate string
	archived  bool
	phones    []string
	emails    []string
}

// knownStudents finds students that a draft could repeat.
type knownStudents struct {
	byName map[string][]*knownStudent
	byCode map[string]*knownStudent
}

// findKnown reads the stored students who share a name or a code with drafts.
func findKnown(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, drafts []studentDraft) (*knownStudents, error) {
	keys, codes := make([]string, 0, len(drafts)), make([]string, 0, len(drafts))
	for _, draft := range drafts {
		keys, codes = append(keys, textinput.Key(draft.FullName)), append(codes, draft.Code)
	}

	rows, err := tx.Query(ctx, `
		SELECT s.code, s.full_name, coalesce(to_char(s.birth_date, 'YYYY-MM-DD'), ''), s.archived_at IS NOT NULL,
			coalesce(array_agg(g.phone) FILTER (WHERE g.phone IS NOT NULL), '{}'),
			coalesce(array_agg(g.email) FILTER (WHERE g.email IS NOT NULL), '{}')
		FROM learning.students s
		LEFT JOIN learning.guardian_links l ON l.organization_id = s.organization_id AND l.student_id = s.id
		LEFT JOIN learning.guardians g ON g.organization_id = l.organization_id AND g.id = l.guardian_id
		WHERE s.organization_id = $1 AND (s.name_key = ANY ($2) OR s.code = ANY ($3))
		GROUP BY s.organization_id, s.id ORDER BY s.archived_at NULLS FIRST, s.code`, orgID, keys, codes)
	if err != nil {
		return nil, fmt.Errorf("find similar students: %w", err)
	}

	known := &knownStudents{byName: map[string][]*knownStudent{}, byCode: map[string]*knownStudent{}}

	stored, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*knownStudent, error) {
		var k knownStudent

		err := row.Scan(&k.code, &k.fullName, &k.birthDate, &k.archived, &k.phones, &k.emails)

		return &k, err
	})
	if err != nil {
		return nil, fmt.Errorf("find similar students: %w", err)
	}

	for _, k := range stored {
		known.add(k)
	}

	return known, nil
}

func (k *knownStudents) add(student *knownStudent) {
	key := textinput.Key(student.fullName)
	k.byName[key] = append(k.byName[key], student)

	if student.code != "" {
		k.byCode[student.code] = student
	}
}

func (k *knownStudents) addDraft(row int, draft studentDraft) {
	added := &knownStudent{row: row, code: draft.Code, fullName: draft.FullName, birthDate: draft.BirthDate}
	if draft.guardian.Phone != "" {
		added.phones = []string{draft.guardian.Phone}
	}

	if draft.guardian.Email != "" {
		added.emails = []string{draft.guardian.Email}
	}

	k.add(added)
}

func (k *knownStudents) withCode(code string) *knownStudent { return k.byCode[code] }

// like returns a student who may be the same person as draft: the same name
// without accents, and the same birth date or contact. With two different birth
// dates, a contact counts only if the accents are equal too: An and Ân may be
// siblings, but An twice is more likely one child whose birth date was corrected.
func (k *knownStudents) like(draft studentDraft) *knownStudent {
	for _, other := range k.byName[textinput.Key(draft.FullName)] {
		bothDates := draft.BirthDate != "" && other.birthDate != ""
		if bothDates && draft.BirthDate == other.birthDate {
			return other
		}

		if bothDates && !strings.EqualFold(draft.FullName, other.fullName) {
			continue
		}

		if contains(other.phones, draft.guardian.Phone) || contains(other.emails, draft.guardian.Email) {
			return other
		}
	}

	return nil
}

func sameName(known *knownStudent, draft studentDraft) bool {
	return textinput.Key(known.fullName) == textinput.Key(draft.FullName)
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if value != "" && v == value {
			return true
		}
	}

	return false
}
