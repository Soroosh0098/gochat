package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"time"
)

const uploadChunk = 512 << 10
const uploadTTL = 24 * time.Hour

var uploadID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,80}$`)
var uploadDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

type stagedUploadKey struct{}

type stagedUpload struct {
	Kind     string
	Digest   string
	Total    int64
	Received int64
	Complete bool
}

func (a *App) uploadKey(w http.ResponseWriter, r *http.Request, u User) (string, string, bool) {
	id, cid := r.PathValue("id"), r.PathValue("client")
	if !uploadID.MatchString(cid) {
		fail(w, 400, "invalid_input")
		return "", "", false
	}
	if !a.member(w, r, u, id) {
		return "", "", false
	}
	return id, cid, true
}
func (a *App) startUpload(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id, cid, ok := a.uploadKey(w, r, u)
	if !ok {
		return
	}
	if !a.allowDirectContact(w, r, a.db, id, u.ID) {
		return
	}
	var v struct {
		Kind   string `json:"kind"`
		Digest string `json:"digest"`
		Total  int64  `json:"total"`
	}
	if !decode(w, r, &v) {
		return
	}
	max := int64(maxFileSize + (128 << 10))
	if v.Kind == "encrypted" {
		max = maxEnvelope + 8192
	}
	if !uploadDigest.MatchString(v.Digest) || (v.Kind != "files" && v.Kind != "encrypted") || v.Total <= 0 || v.Total > max {
		fail(w, 400, "invalid_input")
		return
	}
	if v.Kind == "encrypted" && !a.encryptedTransportAllowed() {
		fail(w, 400, "crypto_unavailable")
		return
	}
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	now := time.Now()
	if _, err = tx.Exec("DELETE FROM resumable_uploads WHERE expires_at<=?", now.Unix()); err != nil {
		a.internal(w, err)
		return
	}
	var encrypted bool
	err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM conversation_security WHERE conversation_id=?)", id).Scan(&encrypted)
	if err != nil {
		a.internal(w, err)
		return
	}
	if encrypted != (v.Kind == "encrypted") {
		fail(w, 409, "encryption_required")
		return
	}
	var s stagedUpload
	err = tx.QueryRow("SELECT kind,total,received,complete,digest FROM resumable_uploads WHERE conversation_id=? AND user_id=? AND client_id=?", id, u.ID, cid).Scan(&s.Kind, &s.Total, &s.Received, &s.Complete, &s.Digest)
	if err == nil {
		if s.Kind != v.Kind || s.Total != v.Total || s.Digest != v.Digest {
			fail(w, 409, "client_id_conflict")
			return
		}
	} else if checkRow(err) {
		// Reservations use total size to bound partial uploads even for abandoned clients.
		var count, used, global int64
		err = tx.QueryRow("SELECT count(*),COALESCE(sum(total),0) FROM resumable_uploads WHERE user_id=? AND complete=0", u.ID).Scan(&count, &used)
		if err == nil {
			err = tx.QueryRow("SELECT COALESCE(sum(total),0) FROM resumable_uploads WHERE complete=0").Scan(&global)
		}
		if err != nil {
			a.internal(w, err)
			return
		}
		if count >= 6 || used+v.Total > 64<<20 || global+v.Total > 256<<20 {
			fail(w, 429, "upload_queue_full")
			return
		}
		_, err = tx.Exec("INSERT INTO resumable_uploads(conversation_id,user_id,client_id,kind,total,expires_at,digest) VALUES(?,?,?,?,?,?,?)", id, u.ID, cid, v.Kind, v.Total, now.Add(uploadTTL).Unix(), v.Digest)
		if err != nil {
			a.internal(w, err)
			return
		}
		s = stagedUpload{Kind: v.Kind, Total: v.Total}
	} else {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec("UPDATE resumable_uploads SET expires_at=? WHERE conversation_id=? AND user_id=? AND client_id=?", now.Add(uploadTTL).Unix(), id, u.ID, cid); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, map[string]any{"received": s.Received, "complete": s.Complete})
}
func (a *App) addUploadPart(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id, cid, ok := a.uploadKey(w, r, u)
	if !ok {
		return
	}
	if !a.allowDirectContact(w, r, a.db, id, u.ID) {
		return
	}
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 || offset%uploadChunk != 0 {
		fail(w, 400, "invalid_input")
		return
	}
	if !attachmentSlot(w) {
		return
	}
	defer func() { <-attachmentSlots }()
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uploadChunk))
	if err != nil || len(data) == 0 {
		fail(w, 400, "invalid_input")
		return
	}
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var s stagedUpload
	err = tx.QueryRow("SELECT kind,total,received,complete,digest FROM resumable_uploads WHERE conversation_id=? AND user_id=? AND client_id=? AND expires_at>?", id, u.ID, cid, time.Now().Unix()).Scan(&s.Kind, &s.Total, &s.Received, &s.Complete, &s.Digest)
	if checkRow(err) {
		fail(w, 404, "upload_expired")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if s.Kind != "encrypted" {
		fail(w, 409, "encryption_required")
		return
	}
	if s.Complete {
		reply(w, 200, map[string]int64{"received": s.Total})
		return
	}
	if offset >= s.Total || offset+int64(len(data)) > s.Total || (offset+int64(len(data)) != s.Total && len(data) != uploadChunk) {
		fail(w, 400, "invalid_input")
		return
	}
	if offset < s.Received {
		var old []byte
		err = tx.QueryRow("SELECT content FROM resumable_parts WHERE conversation_id=? AND user_id=? AND client_id=? AND offset=?", id, u.ID, cid, offset).Scan(&old)
		if err != nil || !bytes.Equal(old, data) {
			fail(w, 409, "client_id_conflict")
			return
		}
	} else if offset == s.Received {
		if _, err = tx.Exec("INSERT INTO resumable_parts VALUES(?,?,?,?,?)", id, u.ID, cid, offset, data); err != nil {
			a.internal(w, err)
			return
		}
		s.Received += int64(len(data))
		if _, err = tx.Exec("UPDATE resumable_uploads SET received=?,expires_at=? WHERE conversation_id=? AND user_id=? AND client_id=?", s.Received, time.Now().Add(uploadTTL).Unix(), id, u.ID, cid); err != nil {
			a.internal(w, err)
			return
		}
	} else {
		fail(w, 409, "upload_offset")
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, map[string]int64{"received": s.Received})
}
func (a *App) finishUpload(w http.ResponseWriter, r *http.Request, u User, hash string) {
	id, cid, ok := a.uploadKey(w, r, u)
	if !ok {
		return
	}
	if !a.allowDirectContact(w, r, a.db, id, u.ID) {
		return
	}
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	var s stagedUpload
	err := a.db.QueryRowContext(r.Context(), "SELECT kind,total,received,complete,digest FROM resumable_uploads WHERE conversation_id=? AND user_id=? AND client_id=? AND expires_at>?", id, u.ID, cid, time.Now().Unix()).Scan(&s.Kind, &s.Total, &s.Received, &s.Complete, &s.Digest)
	if checkRow(err) {
		fail(w, 404, "upload_expired")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if s.Complete {
		m, e := scanMessage(a.db.QueryRowContext(r.Context(), messageSelect+" WHERE m.conversation_id=? AND m.sender_id=? AND m.client_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=? AND user_id=?),0)", u.ID, u.ID, u.ID, u.ID, u.ID, id, u.ID, cid, id, u.ID))
		if e == sql.ErrNoRows {
			fail(w, 409, "chat_cleared")
			return
		}
		if e != nil {
			a.internal(w, e)
			return
		}
		reply(w, 200, m)
		return
	}
	if s.Received != s.Total {
		fail(w, 409, "upload_offset")
		return
	}
	var b bytes.Buffer
	b.Grow(int(s.Total))
	rows, e := a.db.QueryContext(r.Context(), "SELECT offset,content FROM resumable_parts WHERE conversation_id=? AND user_id=? AND client_id=? ORDER BY offset", id, u.ID, cid)
	if e != nil {
		a.internal(w, e)
		return
	}
	for rows.Next() {
		var at int
		var part []byte
		e = rows.Scan(&at, &part)
		if e != nil || at != b.Len() {
			rows.Close()
			fail(w, 409, "upload_offset")
			return
		}
		b.Write(part)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		a.internal(w, e)
		return
	}
	if sum := sha256.Sum256(b.Bytes()); hex.EncodeToString(sum[:]) != s.Digest {
		fail(w, 409, "client_id_conflict")
		return
	}
	if int64(b.Len()) != s.Total {
		fail(w, 409, "upload_offset")
		return
	}
	// Reuse the canonical validation, quota, authorization and idempotent commit path.
	req := r.Clone(context.WithValue(r.Context(), stagedUploadKey{}, cid))
	req.Body = io.NopCloser(&b)
	req.ContentLength = s.Total
	resp := httptest.NewRecorder()
	if s.Kind == "files" {
		req.Header.Set("Content-Type", "multipart/form-data; boundary=gochat-"+cid)
		a.sendFile(resp, req, u, hash)
	} else {
		req.Header.Set("Content-Type", "application/json")
		a.sendEncrypted(resp, req, u, hash)
	}
	if resp.Code >= 200 && resp.Code < 300 {
		tx, e := a.db.BeginTx(context.Background(), nil)
		if e == nil {
			if _, e = tx.Exec("DELETE FROM resumable_parts WHERE conversation_id=? AND user_id=? AND client_id=?", id, u.ID, cid); e == nil {
				_, e = tx.Exec("UPDATE resumable_uploads SET complete=1 WHERE conversation_id=? AND user_id=? AND client_id=?", id, u.ID, cid)
			}
			if e == nil {
				e = tx.Commit()
			} else {
				tx.Rollback()
			}
		}
		if e != nil {
			a.internal(w, e)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(resp.Code)
	_, _ = w.Write(resp.Body.Bytes())
}
func (a *App) cancelUpload(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id, cid, ok := a.uploadKey(w, r, u)
	if !ok {
		return
	}
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	if _, err := a.db.ExecContext(r.Context(), "DELETE FROM resumable_uploads WHERE conversation_id=? AND user_id=? AND client_id=?", id, u.ID, cid); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

// Explicit acknowledgement of data received by a client (not merely stored).
func (a *App) markDelivered(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	var v struct {
		Through int64 `json:"through"`
	}
	if !decode(w, r, &v) {
		return
	}
	if v.Through < 0 {
		fail(w, 400, "invalid_input")
		return
	}
	res, err := a.db.ExecContext(r.Context(), `INSERT INTO member_deliveries(conversation_id,user_id,through)
 SELECT ?,?,COALESCE(max(id),0) FROM messages WHERE conversation_id=? AND id<=?
 ON CONFLICT(conversation_id,user_id) DO UPDATE SET through=excluded.through WHERE excluded.through>member_deliveries.through`, id, u.ID, id, v.Through)
	if err != nil {
		a.internal(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		a.notifyMembers(r.Context(), id)
	}
	reply(w, 200, map[string]bool{"ok": true})
}
