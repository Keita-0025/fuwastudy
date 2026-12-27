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
