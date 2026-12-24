package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const defaultJWTSecret = "hitokotogo-development-secret-change-me-2026"

const exampleJWTSecret = "replace-with-a-random-secret-of-at-least-32-bytes"

type Config struct {
	Environment       string
	Host              string
	Port              string
	DataDir           string
	AutoUpdate        bool
	UpdateEvery       time.Duration
	Database          Database
	JWT               JWT
	SentencesURL      string
	RefreshMillis     int
	BackgroundRefresh bool
	BackgroundAPI     string
	SiteName          string
	SiteURL           string
	AllowRegistration bool
	APIKeyRequired    bool
	OAuth             OAuth
}

type OAuth struct {
	Enabled     bool
	BaseURL     string
	AppID       string
	AppKey      string
	Providers   string
	RedirectURI string
}

type Database struct {
	Driver string
	DSN    string
}

type JWT struct {
	Secret []byte
	Issuer string
	TTL    time.Duration
}

func Load() (Config, error) {
	_ = godotenv.Load()

	cfg := Config{
		Environment:   value("APP_ENV", "development"),
		Host:          value("HOST", "0.0.0.0"),
		Port:          value("PORT", "8080"),
		DataDir:       value("DATA_DIR", "data"),
		SentencesURL:  strings.TrimRight(value("SENTENCES_URL", "https://sentences-bundle.hitokoto.cn"), "/"),
		BackgroundAPI: value("BACKGROUND_API", "https://t.alcy.cc/pc"),
		SiteName:      value("SITE_NAME", "HitokotoGo"),
		SiteURL:       strings.TrimRight(value("SITE_URL", ""), "/"),
		OAuth: OAuth{
			BaseURL:     strings.TrimRight(firstValue("OAUTH_BASE_URL", "OAUTHGO_BASE_URL", "https://o.1v.fit"), "/"),
			AppID:       value("OAUTH_APPID", ""),
			AppKey:      os.Getenv("OAUTH_APPKEY"),
			Providers:   value("OAUTH_PROVIDERS", ""),
			RedirectURI: value("OAUTH_REDIRECT_URI", ""),
		},
	}

	var err error
	if cfg.AutoUpdate, err = boolValue("AUTO_UPDATE", true); err != nil {
		return Config{}, err
	}
	if cfg.AllowRegistration, err = boolValue("ALLOW_REGISTRATION", true); err != nil {
		return Config{}, err
	}
	if cfg.APIKeyRequired, err = boolValue("API_KEY_REQUIRED", false); err != nil {
		return Config{}, err
	}
	if cfg.OAuth.Enabled, err = boolValue("OAUTH_ENABLED", true); err != nil {
		return Config{}, err
	}
	if cfg.UpdateEvery, err = durationValue("UPDATE_INTERVAL", time.Hour); err != nil {
		return Config{}, err
	}
	if cfg.UpdateEvery <= 0 {
		return Config{}, fmt.Errorf("UPDATE_INTERVAL 必须大于 0")
	}
	if cfg.RefreshMillis, err = intValue("REFRESH_INTERVAL", 5000); err != nil {
		return Config{}, err
	}
	if cfg.RefreshMillis < 1 || cfg.RefreshMillis > 2147483647 {
		cfg.RefreshMillis = 5000
	}
	if cfg.BackgroundRefresh, err = boolValue("BACKGROUND_REFRESH", false); err != nil {
		return Config{}, err
	}

	cfg.Database = Database{
		Driver: strings.ToLower(value("DATABASE_DRIVER", "sqlite")),
		DSN:    os.Getenv("DATABASE_DSN"),
	}
	switch cfg.Database.Driver {
	case "sqlite":
		if cfg.Database.DSN == "" {
			cfg.Database.DSN = "data/hitokotogo.db?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
		}
	case "mysql", "postgres":
		if strings.TrimSpace(cfg.Database.DSN) == "" {
			return Config{}, fmt.Errorf("DATABASE_DRIVER=%s 时必须设置 DATABASE_DSN", cfg.Database.Driver)
		}
	default:
		return Config{}, fmt.Errorf("不支持的 DATABASE_DRIVER: %s", cfg.Database.Driver)
	}

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = defaultJWTSecret
	}
	if len(secret) < 32 {
		return Config{}, fmt.Errorf("JWT_SECRET 至少需要 32 个字节")
	}
	if cfg.Environment == "production" && (secret == defaultJWTSecret || secret == exampleJWTSecret) {
		return Config{}, fmt.Errorf("生产环境必须配置独立的 JWT_SECRET")
	}
	jwtTTL, err := durationValue("JWT_TTL", 24*time.Hour)
	if err != nil {
		return Config{}, err
	}
	if jwtTTL <= 0 {
		return Config{}, fmt.Errorf("JWT_TTL 必须大于 0")
	}
	cfg.JWT = JWT{Secret: []byte(secret), Issuer: value("JWT_ISSUER", "hitokotogo"), TTL: jwtTTL}

	return cfg, nil
}

func (c Config) Address() string { return c.Host + ":" + c.Port }

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func firstValue(keys ...string) string {
	for i := 0; i < len(keys)-1; i++ {
		if v := os.Getenv(keys[i]); v != "" {
			return v
		}
	}
	return keys[len(keys)-1]
}

func boolValue(key string, fallback bool) (bool, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s 必须是布尔值: %w", key, err)
	}
	return v, nil
}

func intValue(key string, fallback int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s 必须是整数: %w", key, err)
	}
	return v, nil
}

func durationValue(key string, fallback time.Duration) (time.Duration, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s 必须是时间间隔（如 24h）: %w", key, err)
	}
	return v, nil
}
