package database

import (
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"HitokotoGo/internal/config"
	"HitokotoGo/internal/model"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ensureSuperAdmin promotes the earliest existing account when an upgraded
// database has users but no super administrator yet.
func ensureSuperAdmin(db *gorm.DB) error {
	var admins int64
	if err := db.Model(&model.User{}).Where("role = ?", model.RoleSuperAdmin).Count(&admins).Error; err != nil {
		return err
	}
	if admins > 0 {
		return nil
	}
	var first model.User
	err := db.Order("id ASC").First(&first).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return db.Model(&first).Update("role", model.RoleSuperAdmin).Error
}

func Open(cfg config.Config) (*gorm.DB, error) {
	var dialector gorm.Dialector
	switch cfg.Database.Driver {
	case "sqlite":
		dialector = sqlite.Open(cfg.Database.DSN)
	case "mysql":
		dialector = mysql.Open(cfg.Database.DSN)
	case "postgres":
		dialector = postgres.Open(cfg.Database.DSN)
	default:
		return nil, fmt.Errorf("不支持的数据库驱动: %s", cfg.Database.Driver)
	}

	logLevel := logger.Error
	if cfg.Environment == "development" {
		logLevel = logger.Warn
	}
	gormLogger := logger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  logLevel,
		IgnoreRecordNotFoundError: true,
		Colorful:                  false,
	})
	db, err := gorm.Open(dialector, &gorm.Config{
		Logger:         gormLogger,
		TranslateError: true,
		NowFunc:        func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("连接 %s 数据库失败: %w", cfg.Database.Driver, err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.Favorite{}, &model.OAuthAccount{}, &model.APIKey{}, &model.Setting{}); err != nil {
		return nil, fmt.Errorf("数据库迁移失败: %w", err)
	}
	if err := ensureSuperAdmin(db); err != nil {
		return nil, fmt.Errorf("初始化管理员失败: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("获取数据库连接池失败: %w", err)
	}
	if cfg.Database.Driver == "sqlite" {
		// 单连接可以避免 SQLite 在并发写入时出现 database is locked。
		sqlDB.SetMaxOpenConns(1)
	} else {
		sqlDB.SetMaxOpenConns(25)
		sqlDB.SetMaxIdleConns(5)
		sqlDB.SetConnMaxLifetime(30 * time.Minute)
	}
	return db, nil
}
