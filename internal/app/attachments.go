package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxFileSize int64 = 12 << 20
const userFileQuota int64 = 1 << 30
const serverFileQuota int64 = 4 << 30

// Bound large memory operations across uploads/downloads for small self-hosted servers.
var attachmentSlots = make(chan struct{}, 3)

type Attachment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	Kind string `json:"kind"`
	Size int64  `json:"size"`
}
type uploadedFile struct {
	Attachment
	hash    string
	content []byte
}

func attachmentSlot(w http.ResponseWriter) bool {
	select {
	case attachmentSlots <- struct{}{}:
		return true
	default:
		fail(w, 429, "try_again")
		return false
	}
}
func safeFilename(s string) string {
	s = path.Base(strings.ReplaceAll(s, "\\", "/"))
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if s == "" || s == "." || s == ".." {
		return "attachment"
	}
	runes := []rune(s)
	if len(runes) > 160 {
		s = string(runes[:160])
	}
	return s
}
func inspectUpload(data []byte, voice bool) (kind, typ string, ok bool) {
	sniff := http.DetectContentType(data)
	switch sniff {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		if !voice {
			return "image", sniff, true
		}
	case "video/webm", "application/ogg", "video/mp4", "audio/wave", "audio/wav", "audio/mpeg", "audio/ogg", "audio/mp4":
		if voice {
			if sniff == "video/webm" {
				sniff = "audio/webm"
			}
			if sniff == "video/mp4" {
				sniff = "audio/mp4"
			}
			if sniff == "application/ogg" {
				sniff = "audio/ogg"
			}
			if sniff == "audio/wave" {
				sniff = "audio/wav"
			}
			return "voice", sniff, true
		}
	}
	if voice {
		return "", "", false
	}
	// Never serve HTML, SVG, JS, PDF, or unknown uploaded bytes inline.
	return "file", "application/octet-stream", true
}
func (a *App) sendFile(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	if !attachmentSlot(w) {
		return
	}
	defer func() { <-attachmentSlots }()
	r.Body = http.MaxBytesReader(w, r.Body, maxFileSize+(128<<10))
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, 400, "invalid_input")
		return
	}
	var v sendInput
	var content []byte
	var filename, mode string
	seen := map[string]bool{}
	for {
		part, e := mr.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil {
			fail(w, 413, "file_too_large")
			return
		}
		name := part.FormName()
		if seen[name] {
			part.Close()
			fail(w, 400, "invalid_input")
			return
		}
		seen[name] = true
		switch name {
		case "file":
			if part.FileName() == "" {
				part.Close()
				fail(w, 400, "invalid_input")
				return
			}
			filename = safeFilename(part.FileName())
			content, e = io.ReadAll(io.LimitReader(part, maxFileSize+1))
			part.Close()
			if e != nil || int64(len(content)) > maxFileSize {
				fail(w, 413, "file_too_large")
				return
			}
			if len(content) == 0 {
				fail(w, 400, "invalid_input")
				return
			}
		case "body", "clientId", "replyTo", "kind":
			b, readErr := io.ReadAll(io.LimitReader(part, 32769))
			part.Close()
			if readErr != nil || len(b) > 32768 || !utf8.Valid(b) {
				fail(w, 400, "invalid_input")
				return
			}
			switch name {
			case "body":
				v.Body = string(b)
			case "clientId":
				v.ClientID = string(b)
			case "kind":
				mode = string(b)
			case "replyTo":
				v.ReplyTo, e = strconv.ParseInt(string(b), 10, 64)
				if e != nil || v.ReplyTo < 0 {
					fail(w, 400, "invalid_reply")
					return
				}
			}
		default:
			part.Close()
			fail(w, 400, "invalid_input")
			return
		}
	}
	if len(content) == 0 || (mode != "" && mode != "file" && mode != "voice") {
		fail(w, 400, "invalid_input")
		return
	}
	kind, typ, ok := inspectUpload(content, mode == "voice")
	if !ok {
		fail(w, 415, "unsupported_audio")
		return
	}
	h := sha256.Sum256(content)
	a.persistMessage(w, r, u, id, v, &uploadedFile{Attachment: Attachment{Name: filename, Mime: typ, Kind: kind, Size: int64(len(content))}, hash: hex.EncodeToString(h[:]), content: content})
}
func (a *App) getAttachment(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !attachmentSlot(w) {
		return
	}
	defer func() { <-attachmentSlots }()
	var f Attachment
	var data []byte
	var timestamp int64
	err := a.db.QueryRowContext(r.Context(), `SELECT f.id,f.filename,f.mime,f.kind,f.size,f.content,m.created_at FROM message_attachments f JOIN messages m ON m.id=f.message_id JOIN members x ON x.conversation_id=m.conversation_id AND x.user_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0) LEFT JOIN message_details d ON d.message_id=m.id WHERE f.id=? AND m.conversation_id=? AND f.content IS NOT NULL AND COALESCE(d.deleted_at,0)=0`, u.ID, r.PathValue("file"), r.PathValue("id")).Scan(&f.ID, &f.Name, &f.Mime, &f.Kind, &f.Size, &data, &timestamp)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if int64(len(data)) != f.Size {
		fail(w, 500, "server_error")
		return
	}
	mode := "attachment"
	if r.URL.Query().Get("download") != "1" && (f.Kind == "voice" || f.Kind == "image") {
		mode = "inline"
	}
	w.Header().Set("Content-Type", f.Mime)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(mode, map[string]string{"filename": f.Name}))
	w.Header().Set("Cache-Control", "private, no-store")
	// An attachment opened directly cannot execute scripts or navigate its parent.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	http.ServeContent(w, r, f.Name, time.UnixMilli(timestamp), bytes.NewReader(data))
}
