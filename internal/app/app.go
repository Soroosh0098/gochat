package app

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

type Config struct {
	DataDir       string
	Origin        string
	SetupToken    string
	SecureCookies bool
	AllowHTTP     bool
}

type App struct {
	metrics       requestMetrics
	startedAt     time.Time
	db            *sql.DB
	cfg           Config
	origin        string
	hub           *hub
	limits        map[string]bucket
	limitsMu      sync.Mutex
	dataLock      *dataLock
	bgCancel      context.CancelFunc
	bgCtx         context.Context
	bg            sync.WaitGroup
	backupMu      sync.Mutex
	backupRunning bool
	backupError   string
	maintenanceMu sync.Mutex
	uploadMu      sync.Mutex
	typingMu      sync.Mutex
	typing        map[string]map[string]time.Time
	calls         *callService
	relay         *embeddedRelay
}

type bucket struct {
	attempts int
	reset    time.Time
}

func Open(cfg Config) (*App, error) {
	relayCfg, err := parseEmbeddedRelay(cfg.Origin)
	if err != nil {
		return nil, err
	}
	turnSecret := os.Getenv("GOCHAT_TURN_SECRET")
	callICE, callErr := parseCallICE(os.Getenv("GOCHAT_ICE_SERVERS"), turnSecret)
	if callErr != nil {
		return nil, callErr
	}
	if relayCfg != nil {
		turnSecret, err = relaySecret()
		if err != nil {
			return nil, err
		}
		host := net.JoinHostPort(relayCfg.ip.String(), strconv.Itoa(relayCfg.port))
		callICE = []callICEServer{{URLs: []string{"stun:" + host}}, {URLs: []string{"turn:" + host + "?transport=udp", "turn:" + host + "?transport=tcp"}}}
	}
	u, err := url.Parse(cfg.Origin)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("GOCHAT_ORIGIN must be an absolute origin without path")
	}
	loopback := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if !cfg.SecureCookies && (u.Scheme != "http" || (!loopback && !cfg.AllowHTTP)) {
		return nil, errors.New("HTTP outside loopback requires explicit GOCHAT_ALLOW_HTTP=true")
	}
	if cfg.SecureCookies && u.Scheme != "https" {
		return nil, errors.New("HTTPS origin required (or explicitly allow HTTP)")
	}
	if err = os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return nil, err
	}
	lock, err := lockData(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			lock.Close()
		}
	}()
	f, err := os.OpenFile(filepath.Join(cfg.DataDir, "gochat.sqlite"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	filename := f.Name()
	f.Close()
	if err = os.Chmod(filename, 0600); err != nil {
		return nil, err
	}
	dsn, err := sqlitePath(filename, false)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, q := range []string{"PRAGMA foreign_keys=ON", "PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000", schema} {
		if _, err = db.Exec(q); err != nil {
			db.Close()
			return nil, err
		}
	}
	if err = requireEncryptedConversations(db); err != nil {
		db.Close()
		return nil, err
	}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil {
		db.Close()
		return nil, err
	}
	if count == 0 && len(cfg.SetupToken) < 32 {
		db.Close()
		return nil, errors.New("first run requires GOCHAT_SETUP_TOKEN (at least 32 characters)")
	}
	a := &App{startedAt: time.Now(), db: db, cfg: cfg, origin: u.Scheme + "://" + u.Host, hub: newHub(), limits: make(map[string]bucket), dataLock: lock, calls: newCallService(callICE, turnSecret)}
	if relayCfg != nil {
		a.relay, err = startEmbeddedRelay(relayCfg, a.calls)
		if err != nil {
			db.Close()
			return nil, err
		}
		slog.Info("Embedded call relay enabled", "address", net.JoinHostPort(relayCfg.bind.String(), strconv.Itoa(relayCfg.port)))
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.bgCancel = cancel
	a.bgCtx = ctx
	a.bg.Add(3)
	go a.maintenance(ctx)
	go a.scheduledLoop(ctx)
	go a.callMaintenance(ctx)
	success = true
	return a, nil
}

// Browser WebCrypto is available on HTTPS and trustworthy loopback origins only.
func (a *App) encryptedTransportAllowed() bool {
	u, err := url.Parse(a.origin)
	return err == nil && (u.Scheme == "https" || u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

func (a *App) Close() error {
	if a.relay != nil {
		a.relay.Close()
	}
	if a.bgCancel != nil {
		a.bgCancel()
	}
	a.bg.Wait()
	err := a.db.Close()
	if a.dataLock != nil {
		a.dataLock.Close()
	}
	return err
}

func (a *App) Handler(assets fs.FS) http.Handler {
	m := http.NewServeMux()
	hashes := inlineScriptHashes(assets)
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if a.db.PingContext(r.Context()) != nil {
			fail(w, 503, "unavailable")
			return
		}
		reply(w, 200, map[string]string{"status": "ok", "version": Version})
	})
	m.HandleFunc("GET /api/v1/status", a.status)
	m.HandleFunc("POST /api/v1/setup", a.setup)
	m.HandleFunc("POST /api/v1/login", a.login)
	m.HandleFunc("POST /api/v1/register", a.register)
	m.HandleFunc("GET /api/v1/me", a.auth(a.me))
	m.HandleFunc("POST /api/v1/logout", a.auth(a.logout))
	m.HandleFunc("GET /api/v1/sessions", a.auth(a.sessions))
	m.HandleFunc("POST /api/v1/sessions/revoke-others", a.auth(a.revokeOthers))
	m.HandleFunc("POST /api/v1/sessions/{session}/revoke", a.auth(a.revokeSession))
	m.HandleFunc("POST /api/v1/invites", a.auth(a.invite))
	m.HandleFunc("GET /api/v1/users", a.auth(a.users))
	m.HandleFunc("GET /api/v1/chats", a.auth(a.chats))
	m.HandleFunc("GET /api/v1/chat-folders", a.auth(a.listChatFolders))
	m.HandleFunc("GET /api/v1/chat-notifications", a.auth(a.notificationCursor))
	m.HandleFunc("POST /api/v1/chats/{id}/preferences", a.auth(a.setChatPreferences))
	m.HandleFunc("GET /api/v1/chats/{id}/scheduled", a.auth(a.listScheduledMessages))
	m.HandleFunc("POST /api/v1/chats/{id}/scheduled", a.auth(a.scheduleMessage))
	m.HandleFunc("POST /api/v1/chats/{id}/scheduled/{client}/cancel", a.auth(a.cancelScheduledMessage))
	m.HandleFunc("GET /api/v1/chats/{id}/polls", a.auth(a.listPolls))
	m.HandleFunc("POST /api/v1/chats/{id}/polls", a.auth(a.createPoll))
	m.HandleFunc("POST /api/v1/chats/{id}/polls/{message}/action", a.auth(a.pollAction))
	m.HandleFunc("GET /api/v1/chats/presence", a.auth(a.getChatPresence))
	m.HandleFunc("POST /api/v1/chats", a.auth(a.createChat))
	m.HandleFunc("POST /api/v1/chats/{id}/delete", a.auth(a.deleteChat))
	m.HandleFunc("GET /api/v1/chats/{id}/messages", a.auth(a.messages))
	m.HandleFunc("POST /api/v1/chats/{id}/messages", a.auth(a.send))
	m.HandleFunc("POST /api/v1/chats/{id}/files", a.auth(a.sendFile))
	m.HandleFunc("POST /api/v1/chats/{id}/uploads/{client}/start", a.auth(a.startUpload))
	m.HandleFunc("POST /api/v1/chats/{id}/uploads/{client}/part", a.auth(a.addUploadPart))
	m.HandleFunc("POST /api/v1/chats/{id}/uploads/{client}/finish", a.auth(a.finishUpload))
	m.HandleFunc("POST /api/v1/chats/{id}/uploads/{client}/cancel", a.auth(a.cancelUpload))
	m.HandleFunc("POST /api/v1/chats/{id}/delivered", a.auth(a.markDelivered))
	m.HandleFunc("GET /api/v1/chats/{id}/pins", a.auth(a.listPins))
	m.HandleFunc("GET /api/v1/chats/{id}/typing", a.auth(a.listTyping))
	m.HandleFunc("POST /api/v1/chats/{id}/typing", a.auth(a.setTyping))
	m.HandleFunc("GET /api/v1/chats/{id}/attachments/{file}", a.auth(a.getAttachment))
	m.HandleFunc("POST /api/v1/me/profile", a.auth(a.updateProfile))
	m.HandleFunc("POST /api/v1/chats/{id}/messages/{message}/action", a.auth(a.messageAction))
	m.HandleFunc("GET /api/v1/chats/{id}/members", a.auth(a.chatMembers))
	m.HandleFunc("POST /api/v1/chats/{id}/members", a.auth(a.changeMembers))
	m.HandleFunc("POST /api/v1/chats/{id}/read", a.auth(a.markRead))
	m.HandleFunc("GET /api/v1/chats/{id}/safety", a.auth(a.getChatSafety))
	m.HandleFunc("POST /api/v1/chats/{id}/safety", a.auth(a.changeChatSafety))
	m.HandleFunc("GET /api/v1/safety/blocked", a.auth(a.listBlocked))
	m.HandleFunc("POST /api/v1/safety/blocked/{user}/remove", a.auth(a.unblockUser))
	m.HandleFunc("POST /api/v1/chats/{id}/reports", a.auth(a.createReport))
	m.HandleFunc("GET /api/v1/admin/reports", a.admin(a.adminReports))
	m.HandleFunc("POST /api/v1/admin/reports/{report}/action", a.admin(a.adminReportAction))
	m.HandleFunc("POST /api/v1/admin/users/{user}/quota", a.admin(a.adminUserQuota))
	m.HandleFunc("GET /api/v1/admin/overview", a.admin(a.adminOverview))
	m.HandleFunc("GET /api/v1/admin/health/history", a.admin(a.adminHealthHistory))
	m.HandleFunc("GET /api/v1/admin/users", a.admin(a.adminUsers))
	m.HandleFunc("POST /api/v1/admin/users/{user}/action", a.admin(a.adminUserAction))
	m.HandleFunc("GET /api/v1/admin/invites", a.admin(a.adminInvites))
	m.HandleFunc("POST /api/v1/admin/invites/{invite}/revoke", a.admin(a.adminRevokeInvite))
	m.HandleFunc("POST /api/v1/admin/settings", a.admin(a.adminSettings))
	m.HandleFunc("POST /api/v1/admin/retention", a.admin(a.adminRetention))
	m.HandleFunc("GET /api/v1/admin/backups", a.admin(a.adminBackups))
	m.HandleFunc("POST /api/v1/admin/backups", a.admin(a.adminStartBackup))
	m.HandleFunc("POST /api/v1/admin/backups/{name}/delete", a.admin(a.adminDeleteBackup))
	m.HandleFunc("POST /api/v1/admin/backups/{name}/verify", a.admin(a.adminVerifyBackup))
	m.HandleFunc("POST /api/v1/admin/backups/{name}/dry-run", a.admin(a.adminDryRunBackup))
	m.HandleFunc("POST /api/v1/admin/backup-policy", a.admin(a.adminBackupPolicy))
	m.HandleFunc("GET /api/v1/admin/audit", a.admin(a.adminAudit))
	m.HandleFunc("GET /api/v1/crypto/devices", a.auth(a.myCryptoDevices))
	m.HandleFunc("POST /api/v1/crypto/devices", a.auth(a.registerCryptoDevice))
	m.HandleFunc("POST /api/v1/crypto/devices/{device}/revoke", a.auth(a.revokeCryptoDevice))
	m.HandleFunc("POST /api/v1/crypto/devices/{device}/rename", a.auth(a.renameCryptoDevice))
	m.HandleFunc("GET /api/v1/chats/{id}/devices", a.auth(a.chatCryptoDevices))
	m.HandleFunc("POST /api/v1/chats/{id}/encrypted", a.auth(a.sendEncrypted))
	m.HandleFunc("GET /api/v1/chats/{id}/encrypted/{message}", a.auth(a.getEncrypted))
	m.HandleFunc("GET /api/v1/games", a.auth(a.listGames))
	m.HandleFunc("GET /api/v1/games/stats", a.auth(a.gameStats))
	m.HandleFunc("GET /api/v1/chats/{id}/watchable-games", a.auth(a.watchableGames))
	m.HandleFunc("POST /api/v1/games/{game}/rematch", a.auth(a.rematchGame))
	m.HandleFunc("POST /api/v1/games/{game}/spectators", a.auth(a.setSpectators))
	m.HandleFunc("GET /api/v1/chats/{id}/matchmaking", a.auth(a.gameQueueStatus))
	m.HandleFunc("POST /api/v1/chats/{id}/matchmaking", a.auth(a.gameQueueAction))
	m.HandleFunc("GET /api/v1/chats/{id}/tournaments", a.auth(a.listTournaments))
	m.HandleFunc("POST /api/v1/chats/{id}/tournaments", a.auth(a.createTournament))
	m.HandleFunc("GET /api/v1/chats/{id}/tournaments/{tournament}", a.auth(a.getTournament))
	m.HandleFunc("POST /api/v1/chats/{id}/tournaments/{tournament}/action", a.auth(a.tournamentAction))
	m.HandleFunc("GET /api/v1/chats/{id}/game-leaderboard", a.auth(a.competitionLeaderboard))
	m.HandleFunc("POST /api/v1/chats/{id}/games", a.auth(a.createGame))
	m.HandleFunc("GET /api/v1/games/{game}", a.auth(a.getGame))
	m.HandleFunc("POST /api/v1/games/{game}/action", a.auth(a.gameAction))
	m.HandleFunc("GET /ws", a.auth(a.socket))
	a.registerCallRoutes(m)
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "not_found") })
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			fail(w, 405, "method_not_allowed")
			return
		}
		if assets == nil {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		if stat, err := fs.Stat(assets, name); err == nil && stat.IsDir() {
			name = path.Join(name, "index.html")
		}
		if strings.HasPrefix(name, "_next/static/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFileFS(w, r, assets, name)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(self), microphone=(self), display-capture=(self), geolocation=()")
		// Permit only the exact inline scripts from the embedded export.
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'"+hashes+"; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; media-src 'self' blob:; connect-src 'self' "+a.origin+" "+strings.Replace(a.origin, "http", "ws", 1)+"; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; worker-src 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/ws" {
			w.Header().Set("Cache-Control", "no-store")
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			if r.Header.Get("Origin") != a.origin {
				fail(w, 403, "invalid_origin")
				return
			}
		}
		a.measureAPI(m, w, r)
	})
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, code string) {
	reply(w, status, map[string]string{"error": code})
}
func (a *App) internal(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	fail(w, 500, "server_error")
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		fail(w, 415, "json_required")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		fail(w, 400, "invalid_input")
		return false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		fail(w, 400, "invalid_input")
		return false
	}
	return true
}
func (a *App) limit(r *http.Request, action string, max int, period time.Duration) bool {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	return a.limitKey("ip:"+action+":"+ip, max, period)
}
func (a *App) limitKey(key string, max int, period time.Duration) bool {
	now := time.Now()
	a.limitsMu.Lock()
	defer a.limitsMu.Unlock()
	if len(a.limits) > 4096 {
		for k, b := range a.limits {
			if now.After(b.reset) {
				delete(a.limits, k)
			}
		}
		if len(a.limits) > 4096 {
			return false
		}
	}
	b := a.limits[key]
	if now.After(b.reset) {
		b = bucket{reset: now.Add(period)}
	}
	if b.attempts >= max {
		return false
	}
	b.attempts++
	a.limits[key] = b
	return true
}
func checkRow(err error) bool { return errors.Is(err, sql.ErrNoRows) }
func exists(ctx context.Context, db *sql.DB, q string, args ...any) (bool, error) {
	var v int
	err := db.QueryRowContext(ctx, q, args...).Scan(&v)
	if checkRow(err) {
		return false, nil
	}
	return err == nil, err
}
func sqlConflict(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique constraint")
}
func wrap(op string, err error) error { return fmt.Errorf("%s: %w", op, err) }
