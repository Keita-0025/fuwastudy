package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Notifier interface {
	PushMessage(ctx context.Context, text string, imageURL string) (deliveryMode string, status string, err error)
	Mode() string
}

func NewNotifier(cfg Config) Notifier {
	if cfg.LineChannelAccessToken != "" && cfg.LineTargetID != "" {
		return &LineNotifier{
			endpoint:    "https://api.line.me/v2/bot/message/push",
			accessToken: cfg.LineChannelAccessToken,
			targetID:    cfg.LineTargetID,
			httpClient:  &http.Client{Timeout: 10 * time.Second},
		}
	}
	return &StubNotifier{}
}

type LineNotifier struct {
	endpoint    string
	accessToken string
	targetID    string
	httpClient  *http.Client
}

func (n *LineNotifier) Mode() string { return "line" }

func (n *LineNotifier) PushMessage(ctx context.Context, text string, imageURL string) (string, string, error) {
	messages := []map[string]string{
		{"type": "text", "text": text},
	}
	if isLineSupportedImageURL(imageURL) {
		messages = append(messages, map[string]string{
			"type":               "image",
			"originalContentUrl": imageURL,
			"previewImageUrl":    imageURL,
		})
	}
	payload := map[string]any{
		"to":       n.targetID,
		"messages": messages,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "line", "error", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.endpoint, bytes.NewReader(body))
	if err != nil {
		return "line", "error", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+n.accessToken)

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return "line", "error", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "line", "error", fmt.Errorf("line push failed (%d): %s", resp.StatusCode, string(respBody))
	}
	return "line", "sent", nil
}

func isLineSupportedImageURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lower, "https://") {
		return false
	}
	return strings.HasSuffix(lower, ".png") || strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg")
}

type StubNotifier struct{}

func (n *StubNotifier) Mode() string { return "preview_stub" }

func (n *StubNotifier) PushMessage(_ context.Context, _ string, _ string) (string, string, error) {
	return "preview_stub", "preview_saved", nil
}
