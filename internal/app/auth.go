package app

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const cookieName = "gochat_session"
const sessionLife = 30 * 24 * time.Hour

var usernameRE = regexp.MustCompile("^[a-z0-9_][a-z0-9_.-]{2,31}$")

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Bio      string `json:"bio"`
}
type credentials struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Token    string `json:"token"`
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b), err
}
func digest(s string) string { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }
func hashPassword(p string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	h := argon2.IDKey([]byte(p), salt, 3, 64*1024, 2, 32)
	return "argon2id-v1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(h), nil
}
func verifyPassword(p, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "argon2id-v1" {
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[1])
	want, e2 := base64.RawStdEncoding.DecodeString(parts[2])
	if e != nil || e2 != nil || len(salt) != 16 || len(want) != 32 {
		return false
	}
	got := argon2.IDKey([]byte(p), salt, 3, 64*1024, 2, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}

var hashSlots = make(chan struct{}, 2)

func readyPassword(w http.ResponseWriter) bool {
	select {
	case hashSlots <- struct{}{}:
		return true
	default:
		fail(w, 429, "try_again")
		return false
	}
}
func normalize(c *credentials) bool {
	c.Username = strings.ToLower(strings.TrimSpace(c.Username))
	c.Name = strings.TrimSpace(c.Name)
	return usernameRE.MatchString(c.Username) && utf8.RuneCountInString(c.Name) >= 1 && utf8.RuneCountInString(c.Name) <= 80 && len(c.Password) >= 12 && len(c.Password) <= 256
}
func (a *App) status(w http.ResponseWriter, r *http.Request) {
	var n int
	err := a.db.QueryRowContext(r.Context(), "SELECT count(*) FROM users").Scan(&n)
	if err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, map[string]bool{"needsSetup": n == 0})
}
func (a *App) setup(w http.ResponseWriter, r *http.Request) {
	if !a.limit(r, "setup", 5, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	if !normalize(&c) || len(a.cfg.SetupToken) < 32 || subtle.ConstantTimeCompare([]byte(digest(c.Token)), []byte(digest(a.cfg.SetupToken))) != 1 {
		fail(w, 400, "invalid_setup")
		return
	}
	a.createAccount(w, r, c, true)
}
func (a *App) register(w http.ResponseWriter, r *http.Request) {
	if !a.limit(r, "register", 8, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	if !normalize(&c) || len(c.Token) < 32 {
		fail(w, 400, "invalid_input")
		return
	}
	a.createAccount(w, r, c, false)
}
func (a *App) createAccount(w http.ResponseWriter, r *http.Request, c credentials, owner bool) {
	if !readyPassword(w) {
		return
	}
	defer func() { <-hashSlots }()
	password, err := hashPassword(c.Password)
	if err != nil {
		a.internal(w, err)
		return
	}
	id, err := randomToken(18)
	if err != nil {
		a.internal(w, err)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	role := "member"
	now := time.Now().Unix()
	if owner {
		role = "owner"
		var n int
		if err = tx.QueryRow("SELECT count(*) FROM users").Scan(&n); err != nil {
			a.internal(w, err)
			return
		}
		if n != 0 {
			fail(w, 409, "already_configured")
			return
		}
	} else {
		var token string
		err = tx.QueryRow("SELECT token_hash FROM invites WHERE token_hash=? AND used_by IS NULL AND expires_at>?", digest(c.Token), now).Scan(&token)
		if checkRow(err) {
			fail(w, 400, "invalid_invite")
			return
		}
		if err != nil {
			a.internal(w, err)
			return
		}
	}
	_, err = tx.Exec("INSERT INTO users(id,username,name,password,role,created_at) VALUES(?,?,?,?,?,?)", id, c.Username, c.Name, password, role, now)
	if sqlConflict(err) {
		fail(w, 409, "username_taken")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if !owner {
		if _, err = tx.Exec("UPDATE invites SET used_by=? WHERE token_hash=?", id, digest(c.Token)); err != nil {
			a.internal(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.startSession(w, r, User{ID: id, Username: c.Username, Name: c.Name, Role: role})
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if !a.limit(r, "login", 60, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	if len(c.Password) > 256 || len(c.Username) > 64 {
		fail(w, 400, "invalid_input")
		return
	}
	if !a.limitKey("login-account:"+digest(strings.ToLower(strings.TrimSpace(c.Username))), 12, time.Minute) {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "try_again")
		return
	}
	if !readyPassword(w) {
		return
	}
	defer func() { <-hashSlots }()
	var u User
	var hash string
	err := a.db.QueryRowContext(r.Context(), "SELECT u.id,u.username,u.name,u.role,u.password,COALESCE(p.bio,'') FROM users u LEFT JOIN user_profiles p ON p.user_id=u.id WHERE u.username=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=u.id)", strings.ToLower(strings.TrimSpace(c.Username))).Scan(&u.ID, &u.Username, &u.Name, &u.Role, &hash, &u.Bio)
	if err != nil && !checkRow(err) {
		a.internal(w, err)
		return
	}
	if checkRow(err) { // Same expensive operation for unknown account.
		_ = argon2.IDKey([]byte(c.Password), make([]byte, 16), 3, 64*1024, 2, 32)
		fail(w, 401, "invalid_credentials")
		return
	}
	if !verifyPassword(c.Password, hash) {
		fail(w, 401, "invalid_credentials")
		return
	}
	a.startSession(w, r, u)
}
func (a *App) startSession(w http.ResponseWriter, r *http.Request, u User) {
	token, err := randomToken(32)
	if err != nil {
		a.internal(w, err)
		return
	}
	now := time.Now()
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM sessions WHERE user_id=? AND expires_at<=?", u.ID, now.Unix()); err != nil {
		a.internal(w, err)
		return
	}
	var count int
	if err = tx.QueryRow("SELECT count(*) FROM sessions WHERE user_id=?", u.ID).Scan(&count); err != nil {
		a.internal(w, err)
		return
	}
	if count >= 32 {
		fail(w, 429, "session_limit")
		return
	}
	res, err := tx.Exec("INSERT INTO sessions(token_hash,user_id,expires_at,created_at) SELECT ?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=?)", digest(token), u.ID, now.Add(sessionLife).Unix(), now.Unix(), u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		fail(w, 401, "unauthorized")
		return
	}
	if _, err = tx.Exec("INSERT INTO session_labels(token_hash,label) VALUES(?,?)", digest(token), sessionLabel(r.UserAgent())); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: a.cfg.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLife.Seconds())})
	reply(w, 200, u)
}

type authed func(http.ResponseWriter, *http.Request, User, string)

func (a *App) auth(next authed) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, e := r.Cookie(cookieName)
		if e != nil || len(c.Value) != 43 {
			fail(w, 401, "unauthorized")
			return
		}
		h := digest(c.Value)
		var u User
		e = a.db.QueryRowContext(r.Context(), "SELECT u.id,u.username,u.name,u.role,COALESCE(p.bio,'') FROM sessions s JOIN users u ON u.id=s.user_id LEFT JOIN user_profiles p ON p.user_id=u.id WHERE s.token_hash=? AND s.expires_at>? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=u.id)", h, time.Now().Unix()).Scan(&u.ID, &u.Username, &u.Name, &u.Role, &u.Bio)
		if errors.Is(e, sql.ErrNoRows) {
			fail(w, 401, "unauthorized")
			return
		}
		if e != nil {
			a.internal(w, e)
			return
		}
		if !a.limitAuthenticated(w, r, u.ID) {
			return
		}
		next(w, r, u, h)
	}
}
func (a *App) me(w http.ResponseWriter, r *http.Request, u User, _ string) { reply(w, 200, u) }
func (a *App) logout(w http.ResponseWriter, r *http.Request, u User, h string) {
	if _, err := a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=?", h); err != nil {
		a.internal(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", HttpOnly: true, Secure: a.cfg.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	a.hub.notify(u.ID)
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) sessions(w http.ResponseWriter, r *http.Request, u User, h string) {
	rows, err := a.db.QueryContext(r.Context(), "SELECT s.token_hash,s.created_at,s.expires_at,COALESCE(l.label,'Existing session') FROM sessions s LEFT JOIN session_labels l ON l.token_hash=s.token_hash WHERE s.user_id=? AND s.expires_at>? ORDER BY s.created_at DESC,s.token_hash", u.ID, time.Now().Unix())
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	type info struct {
		ID      string `json:"id"`
		Label   string `json:"label"`
		Current bool   `json:"current"`
		Created int64  `json:"createdAt"`
		Expires int64  `json:"expiresAt"`
	}
	out := []info{}
	for rows.Next() {
		var hash string
		var i info
		if err = rows.Scan(&hash, &i.Created, &i.Expires, &i.Label); err != nil {
			a.internal(w, err)
			return
		}
		i.Current = hash == h
		i.ID = sessionID(hash)
		out = append(out, i)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
func (a *App) revokeOthers(w http.ResponseWriter, r *http.Request, u User, h string) {
	if _, err := a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id=? AND token_hash<>?", u.ID, h); err != nil {
		a.internal(w, err)
		return
	}
	a.hub.notify(u.ID)
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) invite(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if u.Role != "owner" {
		fail(w, 403, "forbidden")
		return
	}
	if !a.limitKey("invite-account:"+u.ID, 30, time.Hour) {
		fail(w, 429, "try_again")
		return
	}
	token, err := randomToken(32)
	if err != nil {
		a.internal(w, err)
		return
	}
	var options struct {
		Hours int `json:"hours"`
	}
	if !decode(w, r, &options) {
		return
	}
	if options.Hours == 0 {
		options.Hours = 48
	}
	if options.Hours < 1 || options.Hours > 168 {
		fail(w, 400, "invalid_input")
		return
	}
	expiry := time.Now().Add(time.Duration(options.Hours) * time.Hour).Unix()
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO invites(token_hash,created_by,expires_at) VALUES(?,?,?)", digest(token), u.ID, expiry); err != nil {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec("INSERT INTO invite_labels(token_hash,id) VALUES(?,lower(hex(randomblob(16))))", digest(token)); err != nil {
		a.internal(w, err)
		return
	}
	if err = logAdmin(tx, u.ID, "invite_created", ""); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 201, map[string]any{"token": token, "expiresAt": expiry})
}
