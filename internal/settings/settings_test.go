package settings

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"HitokotoGo/internal/config"
	"HitokotoGo/internal/model"
	"HitokotoGo/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTestService(t *testing.T, cfg config.Config, db *gorm.DB) *Service {
	t.Helper()
	service := New(cfg, repository.NewSettings(db))
	if err := service.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return service
}

func TestServiceValidatesPersistsAndReloadsSettings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "settings.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Setting{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer func() { _ = sqlDB.Close() }()

	cfg := config.Config{
		Environment: "test", Host: "127.0.0.1", Port: "8080",
		SiteName: "Default", SentencesURL: "https://sentences.test",
		AutoUpdate: true, UpdateEvery: time.Hour, RefreshMillis: 5000,
		BackgroundAPI: "https://bg.test", AllowRegistration: true, APIKeyRequired: false,
		OAuth: config.OAuth{Enabled: true, BaseURL: "https://o.1v.fit"},
		JWT:   config.JWT{TTL: 24 * time.Hour},
	}
	service := newTestService(t, cfg, db)
	if service.String("site.name") != "Default" || service.Int("home.refresh_interval") != 5000 || service.Duration("auth.jwt_ttl") != 24*time.Hour {
		t.Fatalf("initial defaults not loaded: name=%q refresh=%d ttl=%s", service.String("site.name"), service.Int("home.refresh_interval"), service.Duration("auth.jwt_ttl"))
	}

	ctx := context.Background()
	if err := service.Update(ctx, map[string]string{
		"site.name": "  Custom Site  ", "home.refresh_interval": "7500",
		"auth.jwt_ttl": "30m", "quotes.auto_update": "false",
		"oauth.providers": " QQ, wx\nqq ", "api.require_key": "true",
		"system.listen": "ignored:9999",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	if service.String("site.name") != "Custom Site" || service.Int("home.refresh_interval") != 7500 ||
		service.Duration("auth.jwt_ttl") != 30*time.Minute || service.Bool("quotes.auto_update") ||
		!service.Bool("api.require_key") || service.String("oauth.providers") != "qq,wx" {
		t.Fatalf("updated values not applied: %+v", service.Snapshot())
	}

	for _, updates := range []map[string]string{
		{"site.name": "  "},
		{"home.refresh_interval": "0"},
		{"auth.jwt_ttl": "-5m"},
		{"api.require_key": "maybe"},
		{"oauth.base_url": "ftp://invalid"},
		{"unknown.key": "x"},
	} {
		if err := service.Update(ctx, updates); err == nil {
			t.Fatalf("expected validation error for %v", updates)
		} else {
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("expected ValidationError for %v, got %T", updates, err)
			}
		}
	}

	// Readonly fields are ignored when submitted directly.
	if err := service.Update(ctx, map[string]string{"system.listen": "hacked:1"}); err != nil {
		t.Fatal(err)
	}
	var fields []Field
	for _, field := range service.Snapshot() {
		if field.Key == "system.listen" {
			if field.Value != cfg.Address() || !field.ReadOnly {
				t.Fatalf("readonly field mutated: %+v", field)
			}
			fields = append(fields, field)
		}
	}
	if len(fields) == 0 {
		t.Fatal("system.listen missing from snapshot")
	}

	reloaded := newTestService(t, cfg, db)
	if reloaded.String("site.name") != "Custom Site" || reloaded.Int("home.refresh_interval") != 7500 ||
		reloaded.Duration("auth.jwt_ttl") != 30*time.Minute || reloaded.Bool("quotes.auto_update") ||
		!reloaded.Bool("api.require_key") || reloaded.String("oauth.providers") != "qq,wx" {
		t.Fatalf("persisted values not reloaded: %+v", reloaded.Snapshot())
	}
}
