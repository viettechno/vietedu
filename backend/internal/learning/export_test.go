package learning

import (
	"context"
	"io"
)

// WriteTemplate and WriteClassTemplate expose the import templates to tests.
var (
	WriteTemplate      = studentList.writeTemplate
	WriteClassTemplate = classList.writeTemplate
)

// MaxFile is the largest file accepted.
const MaxFile = maxFile

// ReadCells returns what an import reads from a file: row numbers and cells.
func ReadCells(file io.Reader) (map[int]map[string]string, error) {
	return readCellsOf(studentList, file)
}

// ReadClassCells is ReadCells for an import of classes.
func ReadClassCells(file io.Reader) (map[int]map[string]string, error) {
	return readCellsOf(classList, file)
}

func readCellsOf(list *importList, file io.Reader) (map[int]map[string]string, error) {
	rows, err := list.read(context.Background(), file)
	cells := map[int]map[string]string{}

	for _, row := range rows {
		cells[row.number] = row.cells
	}

	return cells, err
}

// Lesson is a weekly lesson as ReadSchedule returns it.
type Lesson = slot

// ReadSchedule exposes how a schedule cell is read.
var ReadSchedule = readSchedule
