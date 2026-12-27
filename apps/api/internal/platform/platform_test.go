package platform_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
)

func TestSanitizeStorageKeyRejectsQueryInjectionAndTraversal(t *testing.T) {
	badKeys := []string{
		"",
		"..",
		"../secret.png",
		"handwriting/c1/../../etc/passwd",
		"?list-type=2",
		"handwriting/c1/a.png?list-type=2",
		"handwriting/c1/a.png#frag",
		"handwriting/c1/%3Flist-type=2",
		"handwriting\\c1\\a.png",
	}
	for _, k := range badKeys {
		if _, err := platform.SanitizeStorageKey(k); err == nil {
			t.Errorf("expected key %q to be rejected", k)
		}
	}

	okKey, err := platform.SanitizeStorageKey("handwriting/child_1/hw_abc123.png")
	if err != nil || okKey != "handwriting/child_1/hw_abc123.png" {
		t.Fatalf("expected valid key, got %q err=%v", okKey, err)
	}
}

func TestLocalStoragePutAndGet(t *testing.T) {
	ctx := context.Background()
	clk := &platform.FixedClock{Current: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)}
	st, err := platform.NewStorage(platform.Config{
		StorageMode:     "local",
		LocalStorageDir: t.TempDir(),
	}, clk)
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}
	urlPath, err := st.Put(ctx, "handwriting/c1/test.png", "image/png", []byte("pngdata"))
	if err != nil || urlPath != "/api/v1/assets/handwriting/c1/test.png" {
		t.Fatalf("Put failed: url=%s err=%v", urlPath, err)
	}
	got, ct, err := st.Get(ctx, "handwriting/c1/test.png")
	if err != nil || string(got) != "pngdata" || ct != "image/png" {
		t.Fatalf("Get mismatch: data=%q ct=%s err=%v", got, ct, err)
	}
}

func TestR2StorageSigV4AndNoQueryInjection(t *testing.T) {
	var seenAuth, seenPath, seenQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		seenPath = r.URL.Path
		seenQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer ts.Close()

	clk := &platform.FixedClock{Current: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)}
	st, err := platform.NewStorage(platform.Config{
		StorageMode:       "r2",
		R2Endpoint:        ts.URL,
		R2Bucket:          "fuwa-bucket",
		R2AccessKeyID:     "ak_test",
		R2SecretAccessKey: "sk_test",
		R2PublicBaseURL:   "https://cdn.example.com",
	}, clk)
	if err != nil {
		t.Fatalf("NewStorage r2 failed: %v", err)
	}

	if _, _, err := st.Get(context.Background(), "?list-type=2"); err == nil {
		t.Fatal("expected query injection key to be rejected before reaching R2")
	}

	pubURL, err := st.Put(context.Background(), "handwriting/c1/a.png", "image/png", []byte("img"))
	if err != nil {
		t.Fatalf("R2 Put failed: %v", err)
	}
	if pubURL != "https://cdn.example.com/handwriting/c1/a.png" {
		t.Errorf("unexpected public URL: %s", pubURL)
	}
	if !strings.HasPrefix(seenAuth, "AWS4-HMAC-SHA256 Credential=ak_test/20261220/auto/s3/aws4_request") {
		t.Errorf("unexpected SigV4 header: %s", seenAuth)
	}
	if seenPath != "/fuwa-bucket/handwriting/c1/a.png" || seenQuery != "" {
		t.Errorf("unexpected path/query: path=%q query=%q", seenPath, seenQuery)
	}
}

func TestCryptoRandomBoundsAndFormats(t *testing.T) {
	rng := platform.CryptoRandom{}
	if got := rng.Intn(0); got != 0 {
		t.Fatalf("Intn(0) = %d, want 0", got)
	}
	if got := rng.Intn(1); got != 0 {
		t.Fatalf("Intn(1) = %d, want 0", got)
	}
	for range 20 {
		v := rng.Intn(10)
		if v < 0 || v >= 10 {
			t.Fatalf("Intn(10) out of range: %d", v)
		}
	}
	b, err := rng.Bytes(16)
	if err != nil || len(b) != 16 {
		t.Fatalf("Bytes(16) failed: len=%d err=%v", len(b), err)
	}
	id := rng.NewID("sess")
	if !strings.HasPrefix(id, "sess_") || len(id) != len("sess_")+16 {
		t.Fatalf("unexpected NewID format: %q", id)
	}
	digits := rng.Digits(4)
	if len(digits) != 4 {
		t.Fatalf("unexpected Digits(4): %q", digits)
	}
	for _, ch := range digits {
		if ch < '0' || ch > '9' {
			t.Fatalf("non-digit character in %q", digits)
		}
	}
}

func TestR2PresignGetSigV4AndTTLClamp(t *testing.T) {
	clk := &platform.FixedClock{Current: time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)}
	st, err := platform.NewStorage(platform.Config{
		StorageMode:       "r2",
		R2Endpoint:        "https://acct123.r2.cloudflarestorage.com",
		R2Bucket:          "fuwa-private",
		R2AccessKeyID:     "ak_test_key",
		R2SecretAccessKey: "sk_test_secret",
	}, clk)
	if err != nil {
		t.Fatalf("NewStorage r2 failed: %v", err)
	}

	if _, err := st.PresignGet(context.Background(), "../escape.png", 10*time.Minute); err == nil {
		t.Fatal("expected invalid storage key to be rejected")
	}

	signed, err := st.PresignGet(context.Background(), "handwriting/c1/hw_1.png", 30*time.Minute)
	if err != nil {
		t.Fatalf("PresignGet failed: %v", err)
	}
	if !strings.HasPrefix(signed, "https://acct123.r2.cloudflarestorage.com/fuwa-private/handwriting/c1/hw_1.png?") {
		t.Fatalf("unexpected presigned base url: %s", signed)
	}
	for _, wantPart := range []string{
		"X-Amz-Algorithm=AWS4-HMAC-SHA256",
		"X-Amz-Credential=ak_test_key%2F20261220%2Fauto%2Fs3%2Faws4_request",
		"X-Amz-Date=20261220T093000Z",
		"X-Amz-Expires=1800",
		"X-Amz-SignedHeaders=host",
		"X-Amz-Signature=",
	} {
		if !strings.Contains(signed, wantPart) {
			t.Errorf("presigned URL missing %q: %s", wantPart, signed)
		}
	}

	upperPortSt, err := platform.NewStorage(platform.Config{
		StorageMode:       "r2",
		R2Endpoint:        "HTTPS://ACCT123.R2.CLOUDFLARESTORAGE.COM:443",
		R2Bucket:          "fuwa-private",
		R2AccessKeyID:     "ak_test_key",
		R2SecretAccessKey: "sk_test_secret",
	}, clk)
	if err != nil {
		t.Fatalf("NewStorage normalized host failed: %v", err)
	}
	normalizedSigned, err := upperPortSt.PresignGet(context.Background(), "handwriting/c1/hw_1.png", 30*time.Minute)
	if err != nil || normalizedSigned != signed {
		t.Fatalf("expected uppercase/:443 endpoint to produce identical canonical signature:\ngot:  %s\nwant: %s\nerr=%v", normalizedSigned, signed, err)
	}

	sigParts := strings.Split(signed, "X-Amz-Signature=")
	if len(sigParts) != 2 || len(sigParts[1]) != 64 {
		t.Fatalf("expected 64-hex SigV4 signature, got %q", signed)
	}

	minSigned, err := st.PresignGet(context.Background(), "handwriting/c1/hw_1.png", 0)
	if err != nil || !strings.Contains(minSigned, "X-Amz-Expires=1&") {
		t.Fatalf("expected TTL <1s to clamp to 1, got %q err=%v", minSigned, err)
	}
	maxSigned, err := st.PresignGet(context.Background(), "handwriting/c1/hw_1.png", 48*time.Hour)
	if err != nil || !strings.Contains(maxSigned, "X-Amz-Expires=3600&") {
		t.Fatalf("expected TTL >3600s to clamp to 3600, got %q err=%v", maxSigned, err)
	}

	localSt, err := platform.NewStorage(platform.Config{
		StorageMode:     "local",
		LocalStorageDir: t.TempDir(),
	}, clk)
	if err != nil {
		t.Fatalf("NewStorage local failed: %v", err)
	}
	localURL, err := localSt.PresignGet(context.Background(), "handwriting/c1/hw_1.png", 30*time.Minute)
	if err != nil || localURL != "/api/v1/assets/handwriting/c1/hw_1.png" {
		t.Fatalf("LocalStorage.PresignGet = %q err=%v", localURL, err)
	}
}

func TestLineNotifierSupportsPresignedImageURLAndRetryKey(t *testing.T) {
	var gotRetryKey string
	var gotBody string
	var statusCode = http.StatusOK
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRetryKey = r.Header.Get("X-Line-Retry-Key")
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.WriteHeader(statusCode)
	}))
	defer ts.Close()

	notifier := platform.NewLineNotifierWithEndpoint(ts.URL, "tok_test", "group_test", ts.Client())
	presignedImg := "  https://acct123.r2.cloudflarestorage.com/fuwa-private/handwriting/c1/hw_1.png?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Signature=abcdef  "
	mode, status, err := notifier.PushMessage(context.Background(), "きょうのがんばり", presignedImg, "11111111-2222-4333-8444-555555555555")
	if err != nil || mode != "line" || status != "sent" {
		t.Fatalf("PushMessage failed: mode=%q status=%q err=%v", mode, status, err)
	}
	if gotRetryKey != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("X-Line-Retry-Key = %q, want UUID", gotRetryKey)
	}
	if !strings.Contains(gotBody, `"type":"image"`) || strings.Contains(gotBody, `"  https://`) || !strings.Contains(gotBody, `X-Amz-Signature=abcdef`) {
		t.Fatalf("expected trimmed presigned HTTPS png to be attached as image message, body=%s", gotBody)
	}

	if _, _, err := notifier.PushMessage(context.Background(), "bad key", "", "not-a-uuid"); err == nil {
		t.Fatal("expected invalid X-Line-Retry-Key format to be rejected")
	}

	statusCode = http.StatusConflict
	mode, status, err = notifier.PushMessage(context.Background(), "retry duplicate", "", "11111111-2222-4333-8444-555555555555")
	if err != nil || mode != "line" || status != "sent" {
		t.Fatalf("expected 409 Conflict with X-Line-Retry-Key to succeed idempotently, got mode=%q status=%q err=%v", mode, status, err)
	}
	if _, _, err := notifier.PushMessage(context.Background(), "conflict without key", "", ""); err == nil {
		t.Fatal("expected 409 Conflict without X-Line-Retry-Key to remain an error")
	}

	statusCode = http.StatusOK
	for _, badURL := range []string{
		"/api/v1/assets/handwriting/c1/hw_1.png",
		"http://example.com/handwriting/c1/hw_1.png",
		"https://example.com/handwriting/c1/hw_1.svg?X-Amz-Signature=abc",
		"https://example.com/handwriting/c1/hw_1.png.html",
		"https://:443/a.png",
		"https://user:pass@example.com/a.png",
		"https://example.com/a.png#frag",
		"https://example.com/.png",
	} {
		gotRetryKey = "stale"
		gotBody = ""
		if _, _, err := notifier.PushMessage(context.Background(), "text only", badURL, ""); err != nil {
			t.Fatalf("PushMessage with %q failed: %v", badURL, err)
		}
		if gotRetryKey != "" {
			t.Fatalf("expected empty X-Line-Retry-Key when omitted, got %q", gotRetryKey)
		}
		if strings.Contains(gotBody, `"type":"image"`) {
			t.Fatalf("unsupported URL %q must not be attached as LINE image: %s", badURL, gotBody)
		}
	}
}
