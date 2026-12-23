package learning

import "io"

// WriteTemplate exposes the import template to tests.
var WriteTemplate = writeTemplate

// MaxFile is the largest file accepted.
const MaxFile = maxFile

// ReadCells returns what an import reads from a file: row numbers and cells.
func ReadCells(file io.Reader) (map[int]map[string]string, error) {
	rows, err := readSheet(file)
	cells := map[int]map[string]string{}

	for _, row := range rows {
		cells[row.number] = row.cells
	}

	return cells, err
}
