package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fonu/fonu/internal/app"
	"github.com/fonu/fonu/internal/config"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/settings"
)

//go:embed all:web/dist
var webDist embed.FS

func main() {
	cfg := config.Load()
 if len(os.Args)==2&&os.Args[1]=="--reset-admin-access"{
  if _,err:=os.Stat(cfg.DBPath());err!=nil{log.Fatalf("locate existing database: %v",err)}
  conn,err:=db.Open(cfg.DBPath());if err!=nil{log.Fatalf("open database: %v",err)}
  defer conn.Close()
  if err:=settings.NewStore(conn).Set(context.Background(),settings.KeyAdminAccess,`{"lan_only":false,"allowed":[],"trusted_proxies":[]}`);err!=nil{log.Fatalf("reset admin access: %v",err)}
  log.Print("后台访问限制已重置，仍需管理员登录；请先隔离公网入口并尽快重新启用限制")
  return
 }
	migrationsDir, err := app.ResolveMigrationsDir()
	if err != nil {
		log.Fatalf("resolve migrations: %v", err)
	}

	staticFS, err := fs.Sub(webDist, "web/dist")
	if err != nil {
		log.Fatalf("load static files: %v", err)
	}

	application, err := app.New(cfg, staticFS, migrationsDir)
	if err != nil {
		log.Fatalf("start application: %v", err)
	}

	runDone:=make(chan error,1)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)
	go func(){runDone<-application.Run()}()
	var runErr error
	select{
	case <-stop:
	case runErr=<-runDone:
		if errors.Is(runErr,http.ErrServerClosed){runErr=nil}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := application.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
	if runErr!=nil{log.Fatalf("server error: %v",runErr)}
}
