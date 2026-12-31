// Package imports remembers which files were imported into an organization, so
// that the same file cannot be imported twice.
package imports

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Done reports whether the organization of tx already imported the file with
// this SHA-256.
func Done(ctx context.Context, tx pgx.Tx, sum []byte) (bool, error) {
	var done bool

	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM platform.import_batches
			WHERE organization_id = platform.current_org() AND file_sha256 = $1 AND status = 'COMMITTED')`, sum).Scan(&done)
	if err != nil {
		return false, fmt.Errorf("find import: %w", err)
	}

	return done, nil
}

// Record remembers an imported file and which student each of its rows became.
// The rows' contents are not kept: they would be a second copy of personal data.
func Record(ctx context.Context, tx pgx.Tx, sum []byte, students map[int]uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID

	err := tx.QueryRow(ctx, `
		INSERT INTO platform.import_batches (organization_id, file_sha256, status, created_by)
		VALUES (platform.current_org(), $1, 'COMMITTED', platform.current_user_id()) RETURNING id`, sum).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("record import: %w", err)
	}

	rows, ids := make([]int, 0, len(students)), make([]uuid.UUID, 0, len(students))
	for row, student := range students {
		rows, ids = append(rows, row), append(ids, student)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO platform.import_rows (organization_id, batch_id, row_number, data, student_id)
		SELECT platform.current_org(), $1, r, '{}', s FROM unnest($2::int[], $3::uuid[]) t(r, s)`, id, rows, ids); err != nil {
		return uuid.Nil, fmt.Errorf("record imported rows: %w", err)
	}

	return id, nil
}

// Forget leaves out which rows a student came from, before the student is deleted.
func Forget(ctx context.Context, tx pgx.Tx, student uuid.UUID) error {
	if _, err := tx.Exec(ctx, `
		UPDATE platform.import_rows SET student_id = NULL
		WHERE organization_id = platform.current_org() AND student_id = $1`, student); err != nil {
		return fmt.Errorf("forget imported student: %w", err)
	}

	return nil
}
