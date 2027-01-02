package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	root "github.com/Soroosh0098/gochat"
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
		var err error
		switch os.Args[1] {
		case "install", "upgrade", "rollback", "status":
			err = installationCommand(os.Args[1], os.Args[2:])
		case "run":
			err = runCommand(os.Args[2:])
		case "licenses":
			fmt.Print(root.LicenseText())
		case "--help", "-h", "help":
			fmt.Println("GoChat " + app.Version + "\n  sudo ./gochat install       Interactive offline systemd installation\n  sudo ./gochat upgrade       Offline upgrade of an installer-managed service\n  sudo ./gochat rollback      Restore previous verified binary (preserve live data)\n  ./gochat run                 Portable foreground server\n  ./gochat status              Installed service status\n  ./gochat version | licenses | backup | verify-backup | restore-dry-run | restore")
		default:
			err = maintenanceCommand(os.Args[1], os.Args[2:])
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := serve(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func serve() error {
	origin := env("GOCHAT_ORIGIN", "http://localhost:8080")
	allowHTTP := env("GOCHAT_ALLOW_HTTP", "false") == "true"
	insecureDev := env("GOCHAT_INSECURE_DEV", "false") == "true"
	httpOrigin := strings.HasPrefix(origin, "http://")
	cfg := app.Config{DataDir: env("GOCHAT_DATA_DIR", "./data"), Origin: origin, SecureCookies: !(httpOrigin && (allowHTTP || insecureDev)), AllowHTTP: allowHTTP, SetupToken: os.Getenv("GOCHAT_SETUP_TOKEN")}
	a, err := app.Open(cfg)
	if err != nil {
		return fmt.Errorf("initialization failed: %w", err)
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
	cert, key := os.Getenv("GOCHAT_TLS_CERT"), os.Getenv("GOCHAT_TLS_KEY")
	if dir := os.Getenv("CREDENTIALS_DIRECTORY"); dir != "" && env("GOCHAT_TLS_CREDENTIALS", "") == "true" {
		cert, key = filepath.Join(dir, "gochat-cert"), filepath.Join(dir, "gochat-key")
	}
	if (cert == "") != (key == "") {
		return errors.New("both TLS certificate and key are required")
	}
	if cert != "" && !strings.HasPrefix(origin, "https://") {
		return errors.New("TLS requires an HTTPS origin")
	}
	if httpOrigin && allowHTTP {
		slog.Warn("HTTP mode: credentials and messages are not protected in transit. Use a trusted private network.")
	}
	slog.Info("GoChat listening", "address", s.Addr, "origin", cfg.Origin)
	if cert != "" {
		s.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		err = s.ListenAndServeTLS(cert, key)
	} else {
		err = s.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func setupToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Portable mode needs no root, systemd, or separate runtime. HTTP is explicit.
func runCommand(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	origin := fs.String("origin", "http://localhost:8080", "URL users will open (HTTP or HTTPS)")
	listen := fs.String("listen", "", "listen address; defaults to origin port")
	data := fs.String("data-dir", "./data", "persistent data directory")
	cert := fs.String("tls-cert", "", "existing TLS certificate (optional)")
	key := fs.String("tls-key", "", "existing TLS private key (optional)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	u, err := url.Parse(*origin)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("enter an absolute HTTP or HTTPS origin")
	}
	addr, err := originListen(*origin, *listen, *cert != "")
	if err != nil {
		return err
	}
	token := os.Getenv("GOCHAT_SETUP_TOKEN")
	if token == "" {
		token, err = setupToken()
		if err != nil {
			return err
		}
	}
	// The setup token is needed only for a new database; printing a random token
	// on an existing instance is harmless and does not recreate an owner.
	for k, v := range map[string]string{"GOCHAT_ORIGIN": *origin, "GOCHAT_ADDR": addr, "GOCHAT_DATA_DIR": *data, "GOCHAT_ALLOW_HTTP": fmt.Sprint(u.Scheme == "http"), "GOCHAT_SETUP_TOKEN": token, "GOCHAT_TLS_CERT": *cert, "GOCHAT_TLS_KEY": *key} {
		if err = os.Setenv(k, v); err != nil {
			return err
		}
	}
	fmt.Println("Open:", *origin, "\nFirst-run setup token (only for a new database):", token)
	return serve()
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
	case "restore-dry-run":
		if *from == "" {
			return errors.New("restore-dry-run requires --from filename")
		}
		info, err := app.RestoreDryRun(ctx, *from)
		if err != nil {
			return fmt.Errorf("restore rehearsal failed: %w", err)
		}
		fmt.Printf("Restore rehearsal verified (isolated copy; live data unchanged). Accounts: %d; chats: %d; messages: %d; sessions invalidated: %d; unused invitations invalidated: %d.\n", info.Users, info.Chats, info.Messages, info.InvalidatedSessions, info.InvalidatedInvites)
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
		return errors.New("usage: gochat [version | backup --out file | verify-backup --from file | restore-dry-run --from file | restore --from file --confirm]")
	}
	return nil
}
