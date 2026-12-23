package textinput_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

func TestName(t *testing.T) {
	t.Parallel()

	name, err := textinput.Name("name", "  Nguye\u0302\u0303n \n An ")
	require.NoError(t, err)
	assert.Equal(t, "Nguy\u1ec5n An", name, "composed, single spaces")

	for text, want := range map[string]error{
		" ": httpapi.ErrRequired, "a\x00b": httpapi.ErrInvalidRequest, "\xff": httpapi.ErrInvalidRequest,
	} {
		_, err := textinput.Name("name", text)
		require.ErrorIs(t, err, want, "%q", text)
	}
}

func TestPhone(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"0912 345.678": "0912345678", "+84 912-345-678": "0912345678", "84912345678": "0912345678",
		"0084912345678": "0912345678", "+84 (0)912345678": "0912345678", "02812345678": "02812345678",
		"+1 415 555 0123": "+14155550123",
	} {
		got, err := textinput.Phone("phone", text)
		require.NoError(t, err, text)
		assert.Equal(t, want, got)
	}

	for _, text := range []string{"912345678", "0912", "09123456789012", "không có", "+0912345678", "0912345678 / 0987654321"} {
		_, err := textinput.Phone("phone", text)
		require.ErrorIs(t, err, textinput.ErrInvalidPhone, text)
	}
}

func TestKey(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "dang thi hoa", textinput.Key("Đặng Thị Hoà"))
	assert.Equal(t, textinput.Key("Hoà"), textinput.Key("HÒA"))
}
