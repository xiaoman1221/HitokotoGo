package database

import (
	"path/filepath"
	"testing"

	"HitokotoGo/internal/config"
	"HitokotoGo/internal/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testConfig(path string) config.Config {
	return config.Config{
		Environment: "test",
		Database:    config.Database{Driver: "sqlite", DSN: path},
	}
}

func TestOpenPromotesEarliestLegacyUserToSuperAdmin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Exec(`CREATE TABLE users (
		id integer PRIMARY KEY AUTOINCREMENT,
		username text NOT NULL,
		email text NOT NULL,
		password_hash text NOT NULL,
		created_at datetime,
		updated_at datetime
	)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := legacy.Exec(`INSERT INTO users (username, email, password_hash, created_at, updated_at) VALUES
		('first', 'first@example.com', 'x', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		('second', 'second@example.com', 'x', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatal(err)
	}
	legacySQL, _ := legacy.DB()
	_ = legacySQL.Close()

	db, err := Open(testConfig(path))
	if err != nil {
		t.Fatalf("open migrated database: %v", err)
	}
	var users []model.User
	if err := db.Order("id ASC").Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 {
		t.Fatalf("users = %d, want 2", len(users))
	}
	if users[0].Role != model.RoleSuperAdmin || users[1].Role != model.RoleUser {
		t.Fatalf("roles = %q, %q; want super_admin, user", users[0].Role, users[1].Role)
	}
	sqlDB, _ := db.DB()
	_ = sqlDB.Close()

	// Reopening must keep the promotion stable and not change other users.
	db, err = Open(testConfig(path))
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}
	defer func() {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	}()
	if err := db.Order("id ASC").Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if users[0].Role != model.RoleSuperAdmin || users[1].Role != model.RoleUser {
		t.Fatalf("roles after reopen = %q, %q", users[0].Role, users[1].Role)
	}
}
