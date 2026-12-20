package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/palemoky/fight-the-landlord/internal/config"
	"github.com/palemoky/fight-the-landlord/internal/server"
)

func loadConfig(flags *flag.FlagSet, args []string) (*config.Config, error) {
	path := flags.String("config", "config.yaml", "配置文件路径")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	cfg, err := config.Load(*path)
	if !errors.Is(err, os.ErrNotExist) {
		return cfg, err
	}
	explicit := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			explicit = true
		}
	})
	if explicit {
		return nil, err
	}
	return config.DefaultsFromEnv(), nil
}

func main() {
	cfg, err := loadConfig(flag.CommandLine, os.Args[1:])
	if err != nil {
		log.Fatalf("加载配置文件失败: %v", err)
	}

	// 创建服务器
	srv, err := server.NewServer(cfg)
	if err != nil {
		log.Fatalf("创建服务器失败: %v", err)
	}

	// 监听关闭信号
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// 启动服务器
	go func() {
		log.Println("🎮 斗地主服务器启动中...")
		if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("服务器启动失败: %v", err)
		}
	}()

	// 等待关闭信号
	<-ctx.Done()
	log.Println("📢 收到关闭信号，开始优雅关闭...")
	srv.GracefulShutdown(cfg.Game.ShutdownTimeoutDuration())
}
