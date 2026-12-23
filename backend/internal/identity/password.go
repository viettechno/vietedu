package identity

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// OWASP's recommended argon2id settings. A hash carries its own settings, so
// raising these later keeps old passwords working.
const (
	argonMemory  = 19 << 10 // KiB
	argonTime    = 2
	argonThreads = 1
	argonKey     = 32
	argonSalt    = 16

	minPassword = 8
	maxPassword = 128
	// Well above maxPassword accented letters typed with separate tone marks.
	maxPasswordBytes = 2 << 10
)

var (
	errWeakPassword = &httpapi.Error{Status: http.StatusBadRequest, Code: "weak_password", Field: fieldPassword}
	errPasswordHash = errors.New("stored password hash is malformed")
)

// commonPasswords are the first guesses of anyone, at least minPassword long.
var commonPasswords = []string{
	"12345678", "123456789", "1234567890", "87654321", "987654321", "123123123", "12341234", "11223344",
	"1q2w3e4r", "1qaz2wsx", "qwertyuiop", "qwerty123", "qwer1234", "asdfghjkl", "abcd1234", "abc12345", "abc123456",
	"a1234567", "a12345678", "aa123456", "password", "password1", "password123", "p@ssw0rd", "iloveyou",
	"matkhau123", "matkhau1", "anhyeuem", "emyeuanh", "yeuemnhieu", "vietnam123", "giaovien", "giaovien123",
}

// normalize gives an accented letter one encoding. Keyboards differ: some send
// it whole, others as a letter followed by its marks.
func normalize(password string) string { return norm.NFC.String(password) }

func checkPassword(password string) error {
	password = normalize(password)
	length := utf8.RuneCountInString(password)

	switch {
	case password == "":
		return httpapi.ErrRequired.On(fieldPassword)
	case length > maxPassword:
		return httpapi.ErrTooLong.On(fieldPassword)
	case length < minPassword, slices.Contains(commonPasswords, strings.ToLower(password)),
		strings.Count(password, password[:1]) == len(password):
		return errWeakPassword
	default:
		return nil
	}
}

// hasher runs argon2id. Each run takes 19 MiB, so only as many run at once as
// there are processors; the rest wait instead of exhausting the server's memory.
type hasher struct {
	slots chan struct{}
}

func newHasher() hasher { return hasher{slots: make(chan struct{}, runtime.GOMAXPROCS(0))} }

func (h hasher) derive(ctx context.Context, password string, salt []byte, memory, iterations uint32, threads uint8) ([]byte, error) {
	select {
	case h.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	defer func() { <-h.slots }()

	return argon2.IDKey([]byte(normalize(password)), salt, iterations, memory, threads, argonKey), nil
}

func (h hasher) hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSalt)
	_, _ = rand.Read(salt) // Never fails: crypto/rand aborts the program instead.

	key, err := h.derive(ctx, password, salt, argonMemory, argonTime, argonThreads)
	if err != nil {
		return "", err
	}

	encode := base64.RawStdEncoding.EncodeToString

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, encode(salt), encode(key)), nil
}

func (h hasher) matches(ctx context.Context, password, stored string) (bool, error) {
	var (
		memory, iterations uint32
		threads            uint8
	)

	parts := strings.Split(stored, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errPasswordHash
	}

	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false, errPasswordHash
	}

	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	want, keyErr := base64.RawStdEncoding.DecodeString(parts[5])

	if saltErr != nil || keyErr != nil {
		return false, errPasswordHash
	}

	got, err := h.derive(ctx, password, salt, memory, iterations, threads)
	if err != nil {
		return false, err
	}

	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
