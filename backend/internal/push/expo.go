package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ExpoSender delivers through the Expo push service, which fans out to APNs
// and FCM. It keeps the client free of native notification modules: the app
// registers an Expo push token and the server posts to one HTTP endpoint.
// Swapping in direct APNs/FCM later means implementing Sender, nothing else.
type ExpoSender struct {
	URL    string
	Client *http.Client
}

// DefaultExpoURL is the documented Expo push endpoint.
const DefaultExpoURL = "https://exp.host/--/api/v2/push/send"

func NewExpoSender(client *http.Client) *ExpoSender {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &ExpoSender{URL: DefaultExpoURL, Client: client}
}

type expoMessage struct {
	To    string            `json:"to"`
	Title string            `json:"title,omitempty"`
	Body  string            `json:"body,omitempty"`
	Data  map[string]string `json:"data,omitempty"`
	Sound string            `json:"sound,omitempty"`
}

type expoResponse struct {
	Data []struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"data"`
}

func (s *ExpoSender) Send(ctx context.Context, tokens []string, msg Message) error {
	if len(tokens) == 0 {
		return ErrNoTokens
	}
	payload := make([]expoMessage, 0, len(tokens))
	for _, token := range tokens {
		payload = append(payload, expoMessage{
			To:    token,
			Title: msg.Title,
			Body:  msg.Body,
			Data:  msg.Data,
			Sound: "default",
		})
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode push payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build push request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("send push request: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("push service returned %d: %s", resp.StatusCode, string(raw))
	}

	var decoded expoResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		// A 2xx with an unparseable body still means the service accepted it;
		// do not retry on a response we cannot read.
		return nil
	}
	for _, result := range decoded.Data {
		if result.Status == "error" {
			return fmt.Errorf("push service rejected a message: %s", result.Message)
		}
	}
	return nil
}
