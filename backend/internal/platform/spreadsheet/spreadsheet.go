// Package spreadsheet writes Excel files that are lists of rows from the database.
package spreadsheet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
)

const timeout = 2 * time.Minute

// Column is one column of a sheet.
type Column struct {
	Title string
	Width float64
	// Names are what to write instead of the codes and IDs that a query returns.
	Names map[string]string
}

// Sheet is a list with its columns, in the order of what its query returns.
type Sheet struct {
	Name    string
	Columns []Column
}

// Book is a file in the making.
type Book struct {
	file         *excelize.File
	header, date int
	sheets       int
}

// Serve answers with the file that build fills, to be saved as name. Nothing
// is sent before all of it is there, so a failure is still an error.
func Serve(w http.ResponseWriter, name string, build func(*Book) error) error {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return fmt.Errorf("extend deadline: %w", err)
	}

	book, err := newBook()
	if err != nil {
		return err
	}

	// Removes the temporary files of a large book.
	defer func() { _ = book.file.Close() }()

	if err := build(book); err != nil {
		return err
	}

	var out bytes.Buffer
	if err := book.file.Write(&out); err != nil {
		return fmt.Errorf("write spreadsheet: %w", err)
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(out.Bytes())

	return nil
}

func newBook() (*Book, error) {
	file := excelize.NewFile()

	header, headerErr := file.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"0F766E"}},
	})
	format := "dd/mm/yyyy"
	date, dateErr := file.NewStyle(&excelize.Style{CustomNumFmt: &format})

	if err := errors.Join(headerErr, dateErr); err != nil {
		return nil, fmt.Errorf("make spreadsheet: %w", err)
	}

	return &Book{file: file, header: header, date: date}, nil
}

// Add writes what a query returns into a new sheet. Text stays text, whatever
// it looks like, so that a name cannot be a formula.
func (b *Book) Add(ctx context.Context, tx pgx.Tx, sheet Sheet, sql string, args ...any) error {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("read sheet %s: %w", sheet.Name, err)
	}

	defer rows.Close()

	if err := b.add(sheet, rows); err != nil {
		return fmt.Errorf("write sheet %s: %w", sheet.Name, err)
	}

	return nil
}

func (b *Book) add(sheet Sheet, rows pgx.Rows) error {
	if b.sheets == 0 {
		if err := b.file.SetSheetName("Sheet1", sheet.Name); err != nil {
			return err
		}
	} else if _, err := b.file.NewSheet(sheet.Name); err != nil {
		return err
	}

	b.sheets++

	// Goes to a temporary file when it gets large, instead of memory.
	out, err := b.file.NewStreamWriter(sheet.Name)
	if err != nil {
		return err
	}

	errs := []error{out.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})}
	cells := make([]any, len(sheet.Columns))

	for i, column := range sheet.Columns {
		cells[i] = excelize.Cell{StyleID: b.header, Value: column.Title}
		errs = append(errs, out.SetColWidth(i+1, i+1, column.Width))
	}

	if err := errors.Join(append(errs, out.SetRow("A1", cells))...); err != nil {
		return err
	}

	for line := 2; rows.Next(); line++ {
		values, err := rows.Values()
		if err != nil {
			return err
		}

		for i, value := range values {
			cells[i] = b.cell(value, sheet.Columns[i])
		}

		if err := out.SetRow(fmt.Sprintf("A%d", line), cells); err != nil {
			return err
		}
	}

	return errors.Join(rows.Err(), out.Flush())
}

func (b *Book) cell(value any, column Column) any {
	switch value := value.(type) {
	case string:
		if name, ok := column.Names[value]; ok {
			return name
		}

		return value
	case time.Time:
		return excelize.Cell{StyleID: b.date, Value: value}
	default:
		return value
	}
}
