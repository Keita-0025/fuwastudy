package platform

import (
	"os"
	"strings"
)

type Config struct {
	Port                         string
	DatabaseURL                  string
	StorageMode                  string
	LocalStorageDir              string
	R2Endpoint                   string
	R2Bucket                     string
	R2AccessKeyID                string
	R2SecretAccessKey            string
	R2PublicBaseURL              string
	LineChannelAccessToken       string
	LineTargetID                 string
	PublicBaseURL                string
	ContentDir                   string
	WebDistDir                   string
	InternalJobSecret            string
	CloudSchedulerAudience       string
	CloudSchedulerServiceAccount string
	CookieSecure                 bool
	DevMode                      bool
	BootstrapEmail               string
	BootstrapPassword            string
	BootstrapParentPIN           string
	BootstrapChildName           string
}

func LoadConfig() Config {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	devEnv := strings.ToLower(strings.TrimSpace(os.Getenv("FUWASTUDY_DEV_MODE")))
	devMode := devEnv == "true" || (devEnv == "" && dbURL == "" && os.Getenv("K_SERVICE") == "")

	publicBaseURL := strings.TrimRight(envOr("PUBLIC_BASE_URL", "http://localhost:8080"), "/")
	cookieSecureEnv := strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SECURE")))
	cookieSecure := !devMode || strings.HasPrefix(publicBaseURL, "https://")
	switch cookieSecureEnv {
	case "true":
		cookieSecure = true
	case "false":
		cookieSecure = false
	}

	storageMode := strings.TrimSpace(os.Getenv("STORAGE_MODE"))
	if storageMode == "" {
		if os.Getenv("R2_ENDPOINT") != "" && os.Getenv("R2_BUCKET") != "" {
			storageMode = "r2"
		} else {
			storageMode = "local"
		}
	}

	return Config{
		Port:                         envOr("PORT", "8080"),
		DatabaseURL:                  dbURL,
		StorageMode:                  storageMode,
		LocalStorageDir:              envOr("LOCAL_STORAGE_DIR", ".data/storage"),
		R2Endpoint:                   strings.TrimSpace(os.Getenv("R2_ENDPOINT")),
		R2Bucket:                     strings.TrimSpace(os.Getenv("R2_BUCKET")),
		R2AccessKeyID:                strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID")),
		R2SecretAccessKey:            strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY")),
		R2PublicBaseURL:              strings.TrimRight(strings.TrimSpace(os.Getenv("R2_PUBLIC_BASE_URL")), "/"),
		LineChannelAccessToken:       strings.TrimSpace(os.Getenv("LINE_CHANNEL_ACCESS_TOKEN")),
		LineTargetID:                 strings.TrimSpace(os.Getenv("LINE_TARGET_ID")),
		PublicBaseURL:                publicBaseURL,
		ContentDir:                   envOr("CONTENT_DIR", "../../content"),
		WebDistDir:                   strings.TrimSpace(os.Getenv("WEB_DIST_DIR")),
		InternalJobSecret:            strings.TrimSpace(os.Getenv("INTERNAL_JOB_SECRET")),
		CloudSchedulerAudience:       strings.TrimSpace(os.Getenv("CLOUD_SCHEDULER_AUDIENCE")),
		CloudSchedulerServiceAccount: strings.TrimSpace(os.Getenv("CLOUD_SCHEDULER_SERVICE_ACCOUNT")),
		CookieSecure:                 cookieSecure,
		DevMode:                      devMode,
		BootstrapEmail:               strings.TrimSpace(os.Getenv("BOOTSTRAP_FAMILY_EMAIL")),
		BootstrapPassword:            strings.TrimSpace(os.Getenv("BOOTSTRAP_FAMILY_PASSWORD")),
		BootstrapParentPIN:           strings.TrimSpace(os.Getenv("BOOTSTRAP_PARENT_PIN")),
		BootstrapChildName:           envOr("BOOTSTRAP_CHILD_NAME", "ひまり"),
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
