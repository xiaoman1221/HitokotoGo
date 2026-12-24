package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"HitokotoGo/internal/auth"
	"HitokotoGo/internal/config"
	"HitokotoGo/internal/database"
	"HitokotoGo/internal/httpapi"
	"HitokotoGo/internal/metrics"
	"HitokotoGo/internal/quote"
	"HitokotoGo/internal/repository"
	"HitokotoGo/internal/settings"
	webui "HitokotoGo/web"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return fmt.Errorf("创建数据目录失败: %w", err)
	}

	db, err := database.Open(cfg)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer func() {
		if err := sqlDB.Close(); err != nil {
			log.Printf("关闭数据库连接失败: %v", err)
		}
	}()

	settingsService := settings.New(cfg, repository.NewSettings(db))
	if err := settingsService.Load(context.Background()); err != nil {
		return err
	}

	quotes := quote.NewStore(cfg.DataDir)
	updater := quote.NewUpdater(cfg.DataDir, settingsService.String("quotes.sentences_url"))
	changed, syncErr := updater.Sync()
	if syncErr != nil {
		log.Printf("检查远端句子包失败，将尝试使用本地数据: %v", syncErr)
	} else if changed {
		log.Println("句子包已更新")
	}
	if err := quotes.Reload(); err != nil {
		// 版本相同也可能出现本地文件损坏，强制重新下载一次再加载。
		if repairErr := updater.Repair(); repairErr != nil {
			return fmt.Errorf("加载句子失败（%v），重新下载也失败: %w", err, repairErr)
		}
		if reloadErr := quotes.Reload(); reloadErr != nil {
			return fmt.Errorf("修复后重新加载句子失败: %w", reloadErr)
		}
	}
	total, bundleVersion, _ := quotes.Stats()
	log.Printf("共加载 %d 条句子，句子包版本 %s", total, bundleVersion)

	users := repository.NewUsers(db)
	tokens := auth.NewTokens(cfg.JWT)
	if ttl := settingsService.Duration("auth.jwt_ttl"); ttl > 0 {
		tokens.SetTTL(ttl)
	}
	authService := auth.NewService(users, tokens)
	collector := metrics.New()
	api := httpapi.New(cfg, quotes, users, authService, tokens, collector, webui.Dist(), settingsService, updater)

	updateCtx, cancelUpdate := context.WithCancel(context.Background())
	defer cancelUpdate()
	go updateLoop(updateCtx, settingsService, updater, quotes)

	server := &http.Server{
		Addr:              cfg.Address(),
		Handler:           api.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	shutdownSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverError := make(chan error, 1)
	go func() {
		log.Printf("HitokotoGo 已启动: http://%s（数据库 %s）", cfg.Address(), cfg.Database.Driver)
		serverError <- server.ListenAndServe()
	}()

	select {
	case err := <-serverError:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-shutdownSignal.Done():
		log.Println("正在关闭服务...")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(ctx)
	}
}

func updateLoop(ctx context.Context, settingsService *settings.Service, updater *quote.Updater, store *quote.Store) {
	lastCheck := time.Now()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if !settingsService.Bool("quotes.auto_update") {
				lastCheck = now
				continue
			}
			interval := settingsService.Duration("quotes.update_interval")
			if interval <= 0 || now.Sub(lastCheck) < interval {
				continue
			}
			lastCheck = now
			changed, err := updater.Sync()
			if err != nil {
				log.Printf("自动更新句子包失败: %v", err)
				continue
			}
			if !changed {
				continue
			}
			if err := store.Reload(); err != nil {
				log.Printf("自动更新后加载句子失败，继续使用内存中的旧数据: %v", err)
				continue
			}
			log.Println("句子包自动更新完成")
		}
	}
}
