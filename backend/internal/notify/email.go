package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"time"
)

const sendTimeout = 20 * time.Second

// ErrSend reports an email the server did not take. It never holds the address.
var ErrSend = errors.New("email not sent")

// Email is a plain-text message to one person.
type Email struct {
	To      string
	Subject string
	Text    string
}

// Mailer sends emails. The provider is not chosen yet, so callers must not
// depend on more than this.
type Mailer interface {
	Send(ctx context.Context, email Email) error
}

// SMTP sends through a mail server: Mailpit on a developer's machine.
type SMTP struct {
	Addr     string // host:port, plain or STARTTLS
	Username string // empty = no login
	Password string
	From     string // "Name <address>"
}

// Send delivers one email. A login needs STARTTLS unless the server is local.
func (s SMTP) Send(ctx context.Context, email Email) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	if err := s.send(ctx, email); err != nil {
		// A server's answer can quote the address: keep its code only.
		if refused, ok := errors.AsType[*textproto.Error](err); ok {
			return fmt.Errorf("%w: SMTP code %d", ErrSend, refused.Code)
		}

		return fmt.Errorf("%w: %T", ErrSend, err)
	}

	return nil
}

func (s SMTP) send(ctx context.Context, email Email) error {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return err
	}

	host, _, err := net.SplitHostPort(s.Addr)
	if err != nil {
		return err
	}

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return err
	}

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return errors.Join(err, conn.Close())
	}
	defer func() { _ = client.Close() }()

	if err := s.signIn(client, host); err != nil {
		return err
	}

	if err := client.Mail(from.Address); err != nil {
		return err
	}

	if err := client.Rcpt(email.To); err != nil {
		return err
	}

	body, err := client.Data()
	if err != nil {
		return err
	}

	if _, err := body.Write(message(from, email)); err != nil {
		return err
	}

	if err := body.Close(); err != nil {
		return err
	}

	// The server already took the message: an error now must not send it twice.
	_ = client.Quit()

	return nil
}

func (s SMTP) signIn(client *smtp.Client, host string) error {
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}

	if s.Username == "" {
		return nil
	}

	return client.Auth(smtp.PlainAuth("", s.Username, s.Password, host))
}

func message(from *mail.Address, email Email) []byte {
	var out bytes.Buffer

	// Encoding the subject also keeps a line break in it from adding a header.
	fmt.Fprintf(&out, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n",
		from, (&mail.Address{Address: email.To}).String(),
		mime.QEncoding.Encode("utf-8", email.Subject), time.Now().Format(time.RFC1123Z))
	out.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\n")

	body := quotedprintable.NewWriter(&out)
	_, _ = body.Write([]byte(email.Text)) // A bytes.Buffer never fails.
	_ = body.Close()

	return out.Bytes()
}
