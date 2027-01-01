package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Soroosh0098/gochat/internal/app"
	"github.com/Soroosh0098/gochat/web"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
func main() {
	cfg := app.Config{DataDir: env("GOCHAT_DATA_DIR", "./data"), Origin: env("GOCHAT_ORIGIN", "http://localhost:8080"), SecureCookies: env("GOCHAT_INSECURE_DEV", "false") != "true", SetupToken: os.Getenv("GOCHAT_SETUP_TOKEN")}
	a, err := app.Open(cfg)
	if err != nil {
		slog.Error("initialization failed", "error", err)
		os.Exit(1)
	}
	defer a.Close()
	s := &http.Server{Addr: env("GOCHAT_ADDR", "127.0.0.1:8080"), Handler: a.Handler(web.Assets()), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 120 * time.Second, WriteTimeout: 150 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	stop, done := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer done()
	go func() {
		<-stop.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	}()
	slog.Info("GoChat listening", "address", s.Addr, "origin", cfg.Origin)
	if err = s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
