package passwords_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/platform/passwords"
)

func TestPasswordHash(t *testing.T) {
	t.Parallel()

	first, err := passwords.NewHasher().Hash(t.Context(), "mật khẩu")
	require.NoError(t, err)

	second, err := passwords.NewHasher().Hash(t.Context(), "mật khẩu")
	require.NoError(t, err)
	assert.NotEqual(t, first, second, "salted")

	matches, err := passwords.NewHasher().Matches(t.Context(), "mật khẩu", first)
	require.NoError(t, err)
	assert.True(t, matches)

	matches, err = passwords.NewHasher().Matches(t.Context(), "ma\u0323\u0302t kha\u0302\u0309u", first)
	require.NoError(t, err)
	assert.True(t, matches, "typed with separate tone marks")

	matches, err = passwords.NewHasher().Matches(t.Context(), "mat khau", first)
	require.NoError(t, err)
	assert.False(t, matches)

	// The reference vector of the argon2 command line, with other settings.
	matches, err = passwords.NewHasher().Matches(t.Context(), "password",
		"$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc")
	require.NoError(t, err)
	assert.True(t, matches)

	_, err = passwords.NewHasher().Matches(t.Context(), "x", "plain")
	require.Error(t, err)
}

func TestCheckPassword(t *testing.T) {
	t.Parallel()

	require.NoError(t, passwords.Check("mật khẩu"))

	for _, weak := range []string{"", "ngắn", "12345678", "MatKhau123", "zzzzzzzzzz"} {
		require.Error(t, passwords.Check(weak), weak)
	}
}
