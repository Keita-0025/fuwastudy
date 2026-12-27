package platform

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Storage interface {
	Put(ctx context.Context, key, contentType string, data []byte) (string, error)
	Get(ctx context.Context, key string) ([]byte, string, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	Mode() string
}

var validStorageSegment = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

func NewStorage(cfg Config, clock Clock) (Storage, error) {
	if clock == nil {
		clock = RealClock{}
	}
	if cfg.StorageMode == "r2" && cfg.R2Endpoint != "" && cfg.R2Bucket != "" && cfg.R2AccessKeyID != "" && cfg.R2SecretAccessKey != "" {
		return &R2Storage{
			endpoint:      strings.TrimRight(cfg.R2Endpoint, "/"),
			bucket:        cfg.R2Bucket,
			accessKeyID:   cfg.R2AccessKeyID,
			secretKey:     cfg.R2SecretAccessKey,
			publicBaseURL: cfg.R2PublicBaseURL,
			httpClient:    &http.Client{Timeout: 15 * time.Second},
			clock:         clock,
		}, nil
	}
	if err := os.MkdirAll(cfg.LocalStorageDir, 0o750); err != nil {
		return nil, fmt.Errorf("create local storage dir: %w", err)
	}
	return &LocalStorage{baseDir: cfg.LocalStorageDir}, nil
}

func SanitizeStorageKey(key string) (string, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" || strings.ContainsAny(trimmed, "?#%\\\x00") {
		return "", errors.New("invalid storage key characters")
	}
	rawSegments := strings.Split(strings.TrimPrefix(trimmed, "/"), "/")
	for _, seg := range rawSegments {
		if seg == "" || seg == "." || seg == ".." || !validStorageSegment.MatchString(seg) {
			return "", errors.New("invalid storage key segment")
		}
	}
	return strings.Join(rawSegments, "/"), nil
}

func escapeKeyPath(safeKey string) string {
	parts := strings.Split(safeKey, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func awsQueryEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

type LocalStorage struct {
	baseDir string
}

func (s *LocalStorage) Mode() string { return "local" }

func (s *LocalStorage) Put(_ context.Context, key, _ string, data []byte) (string, error) {
	safeKey, err := SanitizeStorageKey(key)
	if err != nil {
		return "", err
	}
	fullPath := filepath.Join(s.baseDir, filepath.FromSlash(safeKey))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o750); err != nil {
		return "", err
	}
	if err := os.WriteFile(fullPath, data, 0o600); err != nil {
		return "", err
	}
	return "/api/v1/assets/" + safeKey, nil
}

func (s *LocalStorage) Get(_ context.Context, key string) ([]byte, string, error) {
	safeKey, err := SanitizeStorageKey(key)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(s.baseDir)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(filepath.FromSlash(safeKey))
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 5*1024*1024))
	if err != nil {
		return nil, "", err
	}
	ct := "application/octet-stream"
	if strings.HasSuffix(safeKey, ".png") {
		ct = "image/png"
	} else if strings.HasSuffix(safeKey, ".jpg") || strings.HasSuffix(safeKey, ".jpeg") {
		ct = "image/jpeg"
	}
	return data, ct, nil
}

func (s *LocalStorage) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	safeKey, err := SanitizeStorageKey(key)
	if err != nil {
		return "", err
	}
	return "/api/v1/assets/" + safeKey, nil
}

type R2Storage struct {
	endpoint      string
	bucket        string
	accessKeyID   string
	secretKey     string
	publicBaseURL string
	httpClient    *http.Client
	clock         Clock
}

func (s *R2Storage) Mode() string { return "r2" }

func (s *R2Storage) Put(ctx context.Context, key, contentType string, data []byte) (string, error) {
	safeKey, err := SanitizeStorageKey(key)
	if err != nil {
		return "", err
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	reqURL := fmt.Sprintf("%s/%s/%s", s.endpoint, url.PathEscape(s.bucket), escapeKeyPath(safeKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, reqURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	s.signSigV4(req, data)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("r2 put failed (%d): %s", resp.StatusCode, string(body))
	}
	if s.publicBaseURL != "" {
		return s.publicBaseURL + "/" + safeKey, nil
	}
	return "/api/v1/assets/" + safeKey, nil
}

func (s *R2Storage) Get(ctx context.Context, key string) ([]byte, string, error) {
	safeKey, err := SanitizeStorageKey(key)
	if err != nil {
		return nil, "", err
	}
	reqURL := fmt.Sprintf("%s/%s/%s", s.endpoint, url.PathEscape(s.bucket), escapeKeyPath(safeKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, "", err
	}
	s.signSigV4(req, nil)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("r2 get failed (%d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
	if err != nil {
		return nil, "", err
	}
	ct := "application/octet-stream"
	if strings.HasSuffix(safeKey, ".png") {
		ct = "image/png"
	} else if strings.HasSuffix(safeKey, ".jpg") || strings.HasSuffix(safeKey, ".jpeg") {
		ct = "image/jpeg"
	}
	return data, ct, nil
}

func (s *R2Storage) PresignGet(_ context.Context, key string, ttl time.Duration) (string, error) {
	safeKey, err := SanitizeStorageKey(key)
	if err != nil {
		return "", err
	}
	parsedEndpoint, err := url.Parse(s.endpoint)
	if err != nil || parsedEndpoint.Scheme == "" || parsedEndpoint.Host == "" {
		return "", errors.New("invalid r2 endpoint")
	}

	expiresSec := int64(ttl / time.Second)
	if expiresSec < 1 {
		expiresSec = 1
	}
	if expiresSec > 3600 {
		expiresSec = 3600
	}

	now := s.clock.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	region := "auto"
	service := "s3"

	host := canonicalHost(parsedEndpoint)
	basePath := strings.TrimRight(parsedEndpoint.EscapedPath(), "/")
	canonicalURI := fmt.Sprintf("%s/%s/%s", basePath, url.PathEscape(s.bucket), escapeKeyPath(safeKey))
	credentialScope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, region, service)
	credential := fmt.Sprintf("%s/%s", s.accessKeyID, credentialScope)

	canonicalQuery := strings.Join([]string{
		"X-Amz-Algorithm=" + awsQueryEscape("AWS4-HMAC-SHA256"),
		"X-Amz-Credential=" + awsQueryEscape(credential),
		"X-Amz-Date=" + awsQueryEscape(amzDate),
		"X-Amz-Expires=" + fmt.Sprintf("%d", expiresSec),
		"X-Amz-SignedHeaders=" + awsQueryEscape("host"),
	}, "&")

	canonicalHeaders := fmt.Sprintf("host:%s\n", host)
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigV4Key(s.secretKey, dateStamp, region, service)
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	return fmt.Sprintf(
		"%s://%s%s?%s&X-Amz-Signature=%s",
		strings.ToLower(parsedEndpoint.Scheme),
		host,
		canonicalURI,
		canonicalQuery,
		signature,
	), nil
}

func canonicalHost(u *url.URL) string {
	host := strings.ToLower(u.Host)
	scheme := strings.ToLower(u.Scheme)
	if scheme == "https" && strings.HasSuffix(host, ":443") {
		return strings.TrimSuffix(host, ":443")
	}
	if scheme == "http" && strings.HasSuffix(host, ":80") {
		return strings.TrimSuffix(host, ":80")
	}
	return host
}

func (s *R2Storage) signSigV4(req *http.Request, payload []byte) {
	now := s.clock.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	region := "auto"
	service := "s3"

	payloadHash := sha256Hex(payload)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	host := req.URL.Host
	canonicalURI := req.URL.EscapedPath()
	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, region, service)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigV4Key(s.secretKey, dateStamp, region, service)
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	authHeader := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKeyID, credentialScope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", authHeader)
}

func deriveSigV4Key(secretKey, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}
