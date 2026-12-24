package config

import "testing"

func TestLoadRejectsPlaceholderSecretInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", exampleJWTSecret)
	t.Setenv("DATABASE_DRIVER", "sqlite")
	t.Setenv("DATABASE_DSN", "")
	if _, err := Load(); err == nil {
		t.Fatal("生产环境使用示例 JWT_SECRET 应启动失败")
	}

	t.Setenv("JWT_SECRET", "production-secret-0123456789abcdef")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Driver != "sqlite" || cfg.Database.DSN == "" {
		t.Fatalf("sqlite config = %+v", cfg.Database)
	}
}

func TestLoadDefaultsForSiteAndOAuth(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", "development-secret-0123456789abcdef")
	t.Setenv("DATABASE_DRIVER", "sqlite")
	t.Setenv("DATABASE_DSN", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SiteName != "HitokotoGo" || !cfg.AllowRegistration || cfg.APIKeyRequired {
		t.Fatalf("unexpected site defaults: %+v", cfg)
	}
	if !cfg.OAuth.Enabled || cfg.OAuth.BaseURL != "https://o.1v.fit" || cfg.OAuth.AppID != "" || cfg.OAuth.AppKey != "" {
		t.Fatalf("unexpected oauth defaults: %+v", cfg.OAuth)
	}
}

func TestLoadRejectsInvalidIntervals(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", "development-secret-0123456789abcdef")
	t.Setenv("UPDATE_INTERVAL", "0s")
	t.Setenv("DATABASE_DRIVER", "sqlite")
	t.Setenv("DATABASE_DSN", "")
	if _, err := Load(); err == nil {
		t.Fatal("非正的 UPDATE_INTERVAL 应被拒绝")
	}
}
