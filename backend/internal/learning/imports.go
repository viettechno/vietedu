package learning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/imports"
)

const (
	maxFile        = 2 << 20
	filesAtOnce    = 2
	uploadsPerHour = 60
	// Longer than the server's usual limit: an answer lost after the import was
	// stored would look like a failure.
	importTimeout = 2 * time.Minute

	xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

	rowReady     = "READY"
	rowDuplicate = "DUPLICATE"
	rowError     = "ERROR"
)

var (
	errFileTooLarge    = &httpapi.Error{Status: http.StatusRequestEntityTooLarge, Code: "file_too_large"}
	errAlreadyImported = &httpapi.Error{Status: http.StatusConflict, Code: "already_imported"}
	errNothingToImport = &httpapi.Error{Status: http.StatusConflict, Code: "nothing_to_import"}
)

type cellError struct {
	Column string `json:"column"`
	Code   string `json:"code"`
}

type duplicateOf struct {
	Row      int    `json:"row,omitempty"`
	Code     string `json:"code,omitempty"`
	FullName string `json:"full_name"`
	Archived bool   `json:"archived,omitempty"`
	Certain  bool   `json:"certain"`
}

type importRow struct {
	Row          int          `json:"row"`
	Status       string       `json:"status"`
	FullName     string       `json:"full_name"`
	BirthDate    string       `json:"birth_date"`
	GuardianName string       `json:"guardian_name"`
	Phone        string       `json:"phone"`
	Email        string       `json:"email"`
	Consent      bool         `json:"consent"`
	Errors       []cellError  `json:"errors"`
	DuplicateOf  *duplicateOf `json:"duplicate_of,omitempty"`

	draft studentDraft
}

type importPreview struct {
	AlreadyImported bool        `json:"already_imported"`
	Rows            []importRow `json:"rows"`
}

type importResult struct {
	Added             int `json:"added"`
	DuplicatesSkipped int `json:"duplicates_skipped"`
	ErrorsSkipped     int `json:"errors_skipped"`
}

func (s *Service) handleImportTemplate(w http.ResponseWriter, _ *http.Request) error {
	return sendTemplate(w, studentList, "mau-nhap-hoc-sinh.xlsx")
}

func sendTemplate(w http.ResponseWriter, list *importList, name string) error {
	var file bytes.Buffer
	if err := list.writeTemplate(&file); err != nil {
		return err
	}

	w.Header().Set("Content-Type", xlsxType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	_, _ = w.Write(file.Bytes())

	return nil
}

// upload is a file that was read and whose rows were checked by themselves.
type upload struct {
	sum  []byte
	rows []importRow
}

func (s *Service) readUpload(w http.ResponseWriter, r *http.Request) (upload, error) {
	content, sheet, err := s.readList(w, r, identity.StudentManage, studentList)
	if err != nil {
		return upload{}, err
	}

	sum := sha256.Sum256(content)
	read := upload{sum: sum[:], rows: make([]importRow, 0, len(sheet))}

	for _, row := range sheet {
		read.rows = append(read.rows, s.checkRow(row))
	}

	return read, nil
}

// readList reads the list in the uploaded file, for members with permission.
func (s *Service) readList(w http.ResponseWriter, r *http.Request, permission identity.Permission, list *importList) ([]byte, []sheetRow, error) {
	// Before reading anything: only members who may import can make the server
	// work on a file. The import itself checks again, in its own transaction.
	if err := s.inOrg(r, permission, func(pgx.Tx, identity.Member) error { return nil }); err != nil {
		return nil, nil, err
	}

	if !s.uploads.Allow(identity.CurrentUser(r.Context()).ID.String()) {
		return nil, nil, httpapi.ErrTooManyAttempts
	}

	deadline, control := time.Now().Add(importTimeout), http.NewResponseController(w)
	if err := errors.Join(control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline)); err != nil {
		return nil, nil, fmt.Errorf("extend deadline: %w", err)
	}

	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFile))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return nil, nil, errFileTooLarge
		}

		return nil, nil, httpapi.ErrInvalidRequest
	}

	select {
	case s.reading <- struct{}{}:
		defer func() { <-s.reading }()
	case <-r.Context().Done():
		return nil, nil, r.Context().Err()
	}

	rows, err := list.read(r.Context(), bytes.NewReader(content))
	if err != nil {
		return nil, nil, err
	}

	return content, rows, nil
}

// checkRow checks what a row says by itself, and collects every error in it.
func (s *Service) checkRow(row sheetRow) importRow {
	checked := importRow{Row: row.number, Status: rowReady, Errors: []cellError{}}
	cell := func(field string) string { return row.cells[field] }
	report := func(err error) {
		if refusal, ok := errors.AsType[*httpapi.Error](err); ok &&
			!slices.ContainsFunc(checked.Errors, func(e cellError) bool { return e.Column == refusal.Field }) {
			checked.Errors = append(checked.Errors, cellError{Column: refusal.Field, Code: refusal.Code})
			checked.Status = rowError
		}
	}

	student := studentInput{
		FullName: cell(fieldFullName), Code: cell(fieldCode), BirthDate: cell(fieldBirthDate), Address: cell(fieldAddress),
	}
	contact := guardianInput{FullName: cell(fieldGuardianName), Phone: cell(fieldPhone), Email: cell(fieldEmail)}

	var known bool
	if contact.Relation, known = choice(cell(fieldRelation), relationChoices); !known {
		report(errInvalidChoice.On(fieldRelation))

		contact.Relation = relationOther
	}

	// clean stops at the first error; blank out each bad cell to find the next.
	student = cleanAll(student, s.clean, report, map[string]func(*studentInput){
		fieldFullName:  func(i *studentInput) { i.FullName = "?" },
		fieldCode:      func(i *studentInput) { i.Code = "" },
		fieldBirthDate: func(i *studentInput) { i.BirthDate = "" },
		fieldAddress:   func(i *studentInput) { i.Address = "" },
	})
	contact = cleanAll(contact, guardianInput.clean, report, map[string]func(*guardianInput){
		fieldGuardianName: func(i *guardianInput) { i.FullName = "?" },
		fieldPhone:        func(i *guardianInput) { i.Phone = "0900000000" },
		fieldEmail:        func(i *guardianInput) { i.Email = "" },
	})

	checked.draft = studentDraft{studentInput: student, guardian: contact}
	checked.draft.consent = s.checkRowConsent(row, contact.Relation, report)

	checked.FullName, checked.BirthDate = student.FullName, student.BirthDate
	checked.GuardianName, checked.Phone, checked.Email = contact.FullName, contact.Phone, contact.Email
	checked.Consent = checked.draft.consent != nil

	// Show what the file says where it was refused.
	for _, wrong := range checked.Errors {
		switch wrong.Column {
		case fieldFullName:
			checked.FullName = cell(fieldFullName)
		case fieldBirthDate:
			checked.BirthDate = cell(fieldBirthDate)
		case fieldGuardianName:
			checked.GuardianName = cell(fieldGuardianName)
		case fieldPhone:
			checked.Phone = cell(fieldPhone)
		case fieldEmail:
			checked.Email = cell(fieldEmail)
		}
	}

	return checked
}

// cleanAll runs clean until it passes, reporting each refusal and replacing the
// refused field by a value that passes.
func cleanAll[T any](input T, clean func(T) (T, error), report func(error), replace map[string]func(*T)) T {
	for range len(replace) + 1 {
		cleaned, err := clean(input)
		if err == nil {
			return cleaned
		}

		report(err)

		refusal, ok := errors.AsType[*httpapi.Error](err)
		if !ok || replace[refusal.Field] == nil {
			return input
		}

		replace[refusal.Field](&input)
	}

	return input
}

// checkRowConsent returns the consent that a row declares, or nil.
func (s *Service) checkRowConsent(row sheetRow, relation string, report func(error)) *consentInput {
	required := func(field string) string {
		if row.cells[field] == "" {
			report(httpapi.ErrRequired.On(field))
		}

		return row.cells[field]
	}

	declared := required(fieldConsent)
	if declared == "" {
		return nil
	}

	answer, ok := choice(declared, consentChoices)
	if !ok {
		report(errInvalidChoice.On(fieldConsent))
	}

	if answer != answerYes {
		return nil
	}

	if relation == relationOther {
		report(errConsentParent.On(fieldRelation))
	}

	method, ok := choice(required(fieldConsentMethod), methodChoices)
	if !ok {
		report(errInvalidChoice.On(fieldConsentMethod))
	}

	input := consentInput{
		Decision: consentGranted, Method: method, DecidedOn: required(fieldConsentDate),
		EvidenceNote: required(fieldEvidence), FormVersion: consentFormVersion,
	}

	if _, err := s.parseDate(fieldConsentDate, input.DecidedOn); err != nil {
		report(err)
	}

	cleaned, err := s.cleanConsent(input)
	if refusal, ok := errors.AsType[*httpapi.Error](err); ok && refusal.Field == "evidence_note" {
		report(refusal.On(fieldEvidence))
	}

	return &cleaned
}

// compare marks the rows that repeat a stored student or an earlier row.
func compare(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, rows []importRow) error {
	drafts := make([]studentDraft, 0, len(rows))

	for _, row := range rows {
		if row.Status == rowReady {
			drafts = append(drafts, row.draft)
		}
	}

	known, err := findKnown(ctx, tx, orgID, drafts)
	if err != nil {
		return err
	}

	for i := range rows {
		row := &rows[i]
		if row.Status != rowReady {
			continue
		}

		other, sameCode := known.like(row.draft), known.withCode(row.draft.Code)

		switch {
		case sameCode != nil && sameCode.row == 0 && sameName(sameCode, row.draft):
			row.mark(sameCode, true)
		case sameCode != nil:
			row.Status = rowError
			row.Errors = append(row.Errors, cellError{Column: fieldCode, Code: errCodeTaken.Code})
		default:
			if other != nil {
				row.mark(other, false)
			}

			known.addDraft(row.Row, row.draft)
		}
	}

	return nil
}

func (r *importRow) mark(other *knownStudent, certain bool) {
	r.Status = rowDuplicate
	r.DuplicateOf = &duplicateOf{
		Row: other.row, Code: other.code, FullName: other.fullName, Archived: other.archived, Certain: certain,
	}
}

func (s *Service) handlePreviewImport(w http.ResponseWriter, r *http.Request) error {
	file, err := s.readUpload(w, r)
	if err != nil {
		return err
	}

	preview := importPreview{Rows: file.rows}

	if err := s.inOrg(r, identity.StudentManage, func(tx pgx.Tx, member identity.Member) error {
		if preview.AlreadyImported, err = imports.Done(r.Context(), tx, file.sum); err != nil {
			return err
		}

		return compare(r.Context(), tx, member.OrganizationID, preview.Rows)
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, preview)

	return nil
}

func readRowNumbers(text string) (map[int]bool, error) {
	numbers := map[int]bool{}
	if text == "" {
		return numbers, nil
	}

	for part := range strings.SplitSeq(text, ",") {
		number, err := strconv.Atoi(part)
		if err != nil || len(numbers) == maxImportRows {
			return nil, httpapi.ErrInvalidRequest.On("add_duplicates")
		}

		numbers[number] = true
	}

	return numbers, nil
}

func (s *Service) handleImport(w http.ResponseWriter, r *http.Request) error {
	wanted, err := readRowNumbers(r.URL.Query().Get("add_duplicates"))
	if err != nil {
		return err
	}

	file, err := s.readUpload(w, r)
	if err != nil {
		return err
	}

	var result importResult

	if err := s.inOrg(r, identity.StudentManage, func(tx pgx.Tx, member identity.Member) error {
		result, err = s.importStudents(r.Context(), tx, member, file, wanted)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusCreated, result)

	return nil
}

// choose returns the students to add and their rows. The result counts the others.
func choose(all []importRow, wanted map[int]bool) (drafts []studentDraft, rows []int, result importResult) {
	for _, row := range all {
		switch {
		case row.Status == rowError:
			result.ErrorsSkipped++
		case row.Status == rowDuplicate && (row.DuplicateOf.Certain || !wanted[row.Row]):
			result.DuplicatesSkipped++
		default:
			drafts, rows = append(drafts, row.draft), append(rows, row.Row)
		}
	}

	return drafts, rows, result
}

func (s *Service) importStudents(ctx context.Context, tx pgx.Tx, member identity.Member, file upload, wanted map[int]bool) (importResult, error) {
	if err := lockStudentList(ctx, tx, member.OrganizationID); err != nil {
		return importResult{}, err
	}

	done, err := imports.Done(ctx, tx, file.sum)
	if err != nil {
		return importResult{}, err
	}

	if done {
		return importResult{}, errAlreadyImported
	}

	if err := compare(ctx, tx, member.OrganizationID, file.rows); err != nil {
		return importResult{}, err
	}

	drafts, rows, result := choose(file.rows, wanted)
	if len(drafts) == 0 {
		return importResult{}, errNothingToImport
	}

	// A skipped row keeps its code, for when it is corrected and imported again.
	reserved := make([]string, 0, len(file.rows))
	for _, row := range file.rows {
		reserved = append(reserved, row.draft.Code)
	}

	ids, err := s.addStudents(ctx, tx, member, drafts, reserved)
	if err != nil {
		return importResult{}, err
	}

	students := make(map[int]uuid.UUID, len(ids))
	for i, id := range ids {
		students[rows[i]] = id
	}

	batch, err := imports.Record(ctx, tx, file.sum, students)
	if err != nil {
		return importResult{}, err
	}

	result.Added = len(ids)

	return result, audit.Record(ctx, tx, audit.Entry{
		Action: "student.import", EntityType: "import_batch", EntityID: batch, After: result,
	})
}
