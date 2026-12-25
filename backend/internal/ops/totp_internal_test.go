package ops

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The SHA-1 vectors of RFC 6238, cut to the six digits that apps show.
func TestTOTPVectors(t *testing.T) {
	t.Parallel()

	secret := []byte("12345678901234567890")

	for at, code := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		assert.Equal(t, code, totpCode(secret, at/totpPeriod))
	}
}

func TestMatchTOTP(t *testing.T) {
	t.Parallel()

	secret := newTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	current := now.Unix() / totpPeriod

	for step := current - 2; step <= current+2; step++ {
		found, ok := matchTOTP(secret, totpCode(secret, step), now)
		assert.Equal(t, step >= current-1 && step <= current+1, ok)

		if ok {
			assert.Equal(t, step, found)
		}
	}

	_, ok := matchTOTP(secret, "", now)
	assert.False(t, ok)
}

func TestSealedSecretBelongsToOnePerson(t *testing.T) {
	t.Parallel()

	sealer, err := newSealer(make([]byte, 32))
	require.NoError(t, err)

	_, err = newSealer(make([]byte, 31))
	require.Error(t, err)

	s := &Service{sealer: sealer}
	secret, one := newTOTPSecret(), uuid.New()
	sealed := s.seal(secret, one)
	assert.NotContains(t, string(sealed), string(secret))

	opened, err := s.unseal(sealed, one)
	require.NoError(t, err)
	assert.Equal(t, secret, opened)

	_, err = s.unseal(sealed, uuid.New())
	require.ErrorIs(t, err, errSealed)
	_, err = s.unseal(nil, one)
	require.ErrorIs(t, err, errSealed)
}
