package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

var uuidHeaderPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

const maxLineImageURLLength = 2000

type Notifier interface {
	PushMessage(ctx context.Context, text string, imageURL string, retryKey string) (deliveryMode string, status string, err error)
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

func NewLineNotifierWithEndpoint(endpoint, accessToken, targetID string, httpClient *http.Client) *LineNotifier {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &LineNotifier{
		endpoint:    endpoint,
		accessToken: accessToken,
		targetID:    targetID,
		httpClient:  httpClient,
	}
}

func (n *LineNotifier) Mode() string { return "line" }

func (n *LineNotifier) PushMessage(ctx context.Context, text string, imageURL string, retryKey string) (string, string, error) {
	trimmedKey := strings.TrimSpace(retryKey)
	if trimmedKey != "" && !uuidHeaderPattern.MatchString(trimmedKey) {
		return "line", "error", fmt.Errorf("invalid X-Line-Retry-Key format")
	}

	messages := []map[string]string{
		{"type": "text", "text": text},
	}
	if safeImageURL, ok := normalizeLineImageURL(imageURL); ok {
		messages = append(messages, map[string]string{
			"type":               "image",
			"originalContentUrl": safeImageURL,
			"previewImageUrl":    safeImageURL,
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
	if trimmedKey != "" {
		req.Header.Set("X-Line-Retry-Key", trimmedKey)
	}

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return "line", "error", err
	}
	defer func() { _ = resp.Body.Close() }()
	// LINE Messaging API returns 409 Conflict when an identical X-Line-Retry-Key was already accepted.
	if trimmedKey != "" && resp.StatusCode == http.StatusConflict {
		return "line", "sent", nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "line", "error", fmt.Errorf("line push failed (%d): %s", resp.StatusCode, string(respBody))
	}
	return "line", "sent", nil
}

func normalizeLineImageURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxLineImageURLLength {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return "", false
	}
	lowerPath := strings.ToLower(u.Path)
	base := path.Base(lowerPath)
	for _, ext := range []string{".png", ".jpg", ".jpeg"} {
		if strings.HasSuffix(base, ext) && len(base) > len(ext) {
			return trimmed, true
		}
	}
	return "", false
}

type StubNotifier struct{}

func (n *StubNotifier) Mode() string { return "preview_stub" }

func (n *StubNotifier) PushMessage(_ context.Context, _ string, _ string, _ string) (string, string, error) {
	return "preview_stub", "preview_saved", nil
}
