package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"time"
)

const (
	mailjetEndpoint = "https://api.mailjet.com/v3.1/send"
	mailjetTimeout  = 10 * time.Second
	// maxMailjetAnswer is far above the size of the answer for one message.
	maxMailjetAnswer = 64 << 10
)

// Mailjet sends through the Mailjet Send API v3.1, as vietgara does.
type Mailjet struct {
	APIKey    string
	SecretKey string
	From      mail.Address // must be validated in Mailjet
	Endpoint  string       // empty = the real API; tests set their own
}

type mailjetAddress struct {
	Email string `json:"Email"`
	Name  string `json:"Name,omitempty"`
}

type mailjetMessage struct {
	From     mailjetAddress   `json:"From"`
	To       []mailjetAddress `json:"To"`
	Subject  string           `json:"Subject"`
	TextPart string           `json:"TextPart"`
	// Links carry single-use tokens: Mailjet must not rewrite or follow them.
	TrackOpens  string `json:"TrackOpens"`
	TrackClicks string `json:"TrackClicks"`
}

type mailjetRequest struct {
	Messages []mailjetMessage `json:"Messages"`
}

type mailjetAnswer struct {
	Messages []struct {
		Status string `json:"Status"`
	} `json:"Messages"`
}

// Send delivers one email. Mailjet's explanations can quote the address, so
// errors hold the HTTP status only.
func (m Mailjet) Send(ctx context.Context, email Email) error {
	ctx, cancel := context.WithTimeout(ctx, mailjetTimeout)
	defer cancel()

	body, err := json.Marshal(mailjetRequest{Messages: []mailjetMessage{{
		From:        mailjetAddress{Email: m.From.Address, Name: m.From.Name},
		To:          []mailjetAddress{{Email: email.To}},
		Subject:     email.Subject,
		TextPart:    email.Text,
		TrackOpens:  "disabled",
		TrackClicks: "disabled",
	}}})
	if err != nil {
		return fmt.Errorf("%w: %T", ErrSend, err)
	}

	endpoint := m.Endpoint
	if endpoint == "" {
		endpoint = mailjetEndpoint
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %T", ErrSend, err)
	}

	request.SetBasicAuth(m.APIKey, m.SecretKey)
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %T", ErrSend, err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: Mailjet status %d", ErrSend, response.StatusCode)
	}

	var answer mailjetAnswer
	if err := json.NewDecoder(io.LimitReader(response.Body, maxMailjetAnswer)).Decode(&answer); err != nil {
		return fmt.Errorf("%w: %T", ErrSend, err)
	}

	if len(answer.Messages) != 1 || answer.Messages[0].Status != "success" {
		return fmt.Errorf("%w: Mailjet refused the message", ErrSend)
	}

	return nil
}
