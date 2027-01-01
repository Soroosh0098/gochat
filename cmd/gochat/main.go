package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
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
	if len(os.Args) > 1 {
		if err := maintenanceCommand(os.Args[1], os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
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

func maintenanceCommand(command string, args []string) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	data := fs.String("data-dir", env("GOCHAT_DATA_DIR", "./data"), "GoChat data directory")
	from := fs.String("from", "", "input snapshot")
	out := fs.String("out", "", "new backup filename")
	confirm := fs.Bool("confirm", false, "confirm restoring (invalidates sessions and unused invites)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	switch command {
	case "version":
		fmt.Println(app.Version)
	case "backup":
		if *out == "" {
			return errors.New("backup requires --out filename")
		}
		if err := app.Snapshot(ctx, filepath.Join(*data, "gochat.sqlite"), *out); err != nil {
			return err
		}
		fmt.Println("Verified backup created:", *out)
	case "verify-backup":
		if *from == "" {
			return errors.New("verify-backup requires --from filename")
		}
		if err := app.VerifyBackup(ctx, *from); err != nil {
			return err
		}
		fmt.Println("GoChat backup verified")
	case "restore":
		if !*confirm || *from == "" {
			return errors.New("stop GoChat, then use restore --from filename --confirm")
		}
		before, err := app.RestoreBackup(ctx, *data, *from)
		if err != nil {
			return fmt.Errorf("restore failed (prior snapshot %q): %w", before, err)
		}
		fmt.Println("Restore verified. All sessions and unused invitations have been invalidated. Prior snapshot:", before)
	default:
		return errors.New("usage: gochat [version | backup --out file | verify-backup --from file | restore --from file --confirm]")
	}
	return nil
}
