package notify_test

import (
	"bufio"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/notify"
)

// server is a mail server that takes one message, or refuses every recipient.
func server(t *testing.T, refuse bool) (string, <-chan string) {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	received := make(chan string, 1)

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		reader := bufio.NewReader(conn)
		reply := func(text string) { _, _ = io.WriteString(conn, text+"\r\n") }

		reply("220 test")

		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}

			switch {
			case refuse && strings.HasPrefix(line, "RCPT"):
				reply("550 no such user nguoi@example.test")
			case strings.HasPrefix(line, "DATA"):
				reply("354 go on")

				var text strings.Builder

				for {
					line, err := reader.ReadString('\n')
					if err != nil || line == ".\r\n" {
						break
					}

					text.WriteString(line)
				}

				received <- text.String()

				reply("250 ok")
			default:
				reply("250 ok")
			}
		}
	}()

	return listener.Addr().String(), received
}

func TestSMTP(t *testing.T) {
	t.Parallel()

	addr, received := server(t, false)
	mailer := notify.SMTP{Addr: addr, From: mail.Address{Name: "Viettechno Edu", Address: "no-reply@example.test"}}
	require.NoError(t, mailer.Send(t.Context(), notify.Email{
		To: "nguoi@example.test", Subject: "Lời mời\r\nBcc: x@example.test", Text: "Chào bạn\n",
	}))

	message, err := mail.ReadMessage(strings.NewReader(<-received))
	require.NoError(t, err)
	assert.Empty(t, message.Header.Get("Bcc"), "a line break cannot add a header")

	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Contains(t, subject, "Lời mời")

	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	require.NoError(t, err)
	assert.Contains(t, string(body), "Chào bạn")
}

func TestSMTPErrorsLeaveOutTheAddress(t *testing.T) {
	t.Parallel()

	addr, _ := server(t, true)
	err := notify.SMTP{Addr: addr, From: mail.Address{Address: "a@example.test"}}.Send(t.Context(), notify.Email{To: "nguoi@example.test"})
	require.ErrorIs(t, err, notify.ErrSend)
	assert.Contains(t, err.Error(), "550")
	assert.NotContains(t, err.Error(), "nguoi")
}
