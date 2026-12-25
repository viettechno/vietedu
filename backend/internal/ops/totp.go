package ops

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // G505: RFC 6238 as authenticator apps implement it; HMAC does not need collision resistance.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"
	"rsc.io/qr"
)

const (
	totpSecretLength = 20 // what RFC 4226 recommends
	totpPeriod       = 30
	totpDigits       = 6
	totpModulo       = 1_000_000
	// A phone's clock may be one period off either way.
	totpDrift = 1

	totpIssuer = "Viettechno Edu noi bo"
	qrScale    = 6
)

var errSealed = errors.New("stored two-step secret cannot be decrypted: was STAFF_TOTP_KEY changed?")

func newTOTPSecret() []byte {
	secret := make([]byte, totpSecretLength)
	_, _ = rand.Read(secret) // Never fails: crypto/rand aborts the program instead.

	return secret
}

// totpCode is the code of a period, per RFC 6238.
func totpCode(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	number := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff

	return fmt.Sprintf("%0*d", totpDigits, number%totpModulo)
}

// matchTOTP returns the period that code belongs to, if it is one of those
// around now.
func matchTOTP(secret []byte, code string, now time.Time) (int64, bool) {
	current := now.Unix() / totpPeriod

	for step := current - totpDrift; step <= current+totpDrift; step++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, step)), []byte(code)) == 1 {
			return step, true
		}
	}

	return 0, false
}

func showSecret(secret []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
}

// totpImage is the QR code that authenticator apps scan, as a PNG.
func totpImage(secret []byte, email string) ([]byte, error) {
	address := url.URL{
		Scheme: "otpauth", Host: "totp", Path: "/" + totpIssuer + ":" + email,
		// Not url.Values: some apps show its plus signs as they are.
		RawQuery: "secret=" + showSecret(secret) + "&issuer=" + url.PathEscape(totpIssuer),
	}

	code, err := qr.Encode(address.String(), qr.M)
	if err != nil {
		return nil, fmt.Errorf("encode QR code: %w", err)
	}

	code.Scale = qrScale

	return code.PNG(), nil
}

// seal encrypts a two-step secret for one member of staff: put into the row of
// another one, it does not open.
func (s *Service) seal(secret []byte, staffID uuid.UUID) []byte {
	nonce := make([]byte, s.sealer.NonceSize())
	_, _ = rand.Read(nonce)

	return s.sealer.Seal(nonce, nonce, secret, staffID[:])
}

func (s *Service) unseal(sealed []byte, staffID uuid.UUID) ([]byte, error) {
	size := s.sealer.NonceSize()
	if len(sealed) < size {
		return nil, errSealed
	}

	secret, err := s.sealer.Open(nil, sealed[:size], sealed[size:], staffID[:])
	if err != nil {
		return nil, errSealed
	}

	return secret, nil
}

func newSealer(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("two-step key: %w", err)
	}

	return cipher.NewGCM(block)
}
