// Package textinput checks and normalizes text that people type or paste.
package textinput

import (
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const (
	// MaxEmail is the longest email address accepted.
	MaxEmail = 254
	maxName  = 100
)

// Refusals that several modules share.
var (
	ErrInvalidEmail = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_email"}
	ErrInvalidPhone = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_phone"}
)

// Name cleans the name of a person or a place.
func Name(field, text string) (string, error) { return Line(field, text, maxName) }

// Line cleans required text of at most limit characters: one line, single
// spaces, and accents composed, so that equal names are equal strings.
func Line(field, text string, limit int) (string, error) {
	if !utf8.ValidString(text) {
		return "", httpapi.ErrInvalidRequest.On(field)
	}

	line := norm.NFC.String(strings.Join(strings.Fields(text), " "))

	switch {
	case line == "":
		return "", httpapi.ErrRequired.On(field)
	case utf8.RuneCountInString(line) > limit:
		return "", httpapi.ErrTooLong.On(field)
	case strings.ContainsFunc(line, unicode.IsControl):
		return "", httpapi.ErrInvalidRequest.On(field)
	default:
		return line, nil
	}
}

// Email cleans a required email address.
func Email(field, text string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(text))
	if email == "" {
		return "", httpapi.ErrRequired.On(field)
	}

	parsed, err := mail.ParseAddress(email)
	ascii := !strings.ContainsFunc(email, func(r rune) bool { return r <= ' ' || r >= utf8.RuneSelf })
	_, domain, _ := strings.Cut(email, "@")

	if err != nil || parsed.Address != email || !ascii || len(email) > MaxEmail || !strings.Contains(domain, ".") {
		return "", ErrInvalidEmail.On(field)
	}

	return email, nil
}

var (
	phonePunctuation = strings.NewReplacer(" ", "", "\u00a0", "", ".", "", "-", "", "(", "", ")", "")
	vietnamPhone     = regexp.MustCompile(`^0[1-9][0-9]{8,9}$`)
	foreignPhone     = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
)

// Phone cleans a required phone number: 0912345678 for Vietnam, +14155550123
// for elsewhere.
func Phone(field, text string) (string, error) {
	phone := phonePunctuation.Replace(strings.TrimSpace(text))
	if phone == "" {
		return "", httpapi.ErrRequired.On(field)
	}

	if rest, ok := strings.CutPrefix(phone, "0084"); ok {
		phone = "+84" + rest
	}

	if rest, ok := strings.CutPrefix(phone, "+84"); ok {
		phone = "0" + strings.TrimPrefix(rest, "0")
	}

	// Without the plus sign, as Zalo shows it.
	if rest, ok := strings.CutPrefix(phone, "84"); ok && len(rest) == 9 {
		phone = "0" + rest
	}

	if !vietnamPhone.MatchString(phone) && !foreignPhone.MatchString(phone) {
		return "", ErrInvalidPhone.On(field)
	}

	return phone, nil
}

// Key folds case and Vietnamese accents, to search and compare names. It must
// agree with learning.name_key in the database.
func Key(text string) string {
	plain := strings.Map(func(r rune) rune {
		switch {
		case r >= 0x300 && r <= 0x36f:
			return -1
		case r == 'đ' || r == 'Đ':
			return 'd'
		default:
			return r
		}
	}, norm.NFD.String(text))

	return strings.ToLower(plain)
}
