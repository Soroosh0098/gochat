package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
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

// readBoxes walks ISO BMFF boxes (MP4/M4A/MOV) without trusting their sizes.
// The media handler is in moov/trak/mdia/hdlr, which may be at the end of the file.
func readBoxes(data []byte, visit func(string, []byte)) {
	for len(data) >= 8 {
		size := uint64(binary.BigEndian.Uint32(data))
		head := 8
		if size == 1 {
			if len(data) < 16 {
				return
			}
			size = binary.BigEndian.Uint64(data[8:16])
			head = 16
		} else if size == 0 {
			size = uint64(len(data))
		}
		if size < uint64(head) || size > uint64(len(data)) {
			return
		}
		visit(string(data[4:8]), data[head:int(size)])
		data = data[int(size):]
	}
}
func bmffMedia(data []byte) (string, bool) {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return "", false
	}
	var found, avif, quicktime, audioBrand, audio, video bool
	readBoxes(data, func(typ string, body []byte) {
		switch typ {
		case "ftyp":
			if len(body) < 8 {
				return
			}
			found = true
			quicktime = string(body[:4]) == "qt  "
			for off := 0; off+4 <= len(body); off += 4 {
				if off == 4 {
					continue
				} // minor version, not a compatible brand
				switch string(body[off : off+4]) {
				case "avif", "avis":
					avif = true
				case "M4A ", "M4B ", "M4P ":
					audioBrand = true
				}
			}
		case "moov":
			readBoxes(body, func(typ string, body []byte) {
				if typ != "trak" {
					return
				}
				readBoxes(body, func(typ string, body []byte) {
					if typ != "mdia" {
						return
					}
					readBoxes(body, func(typ string, body []byte) {
						if typ == "hdlr" && len(body) >= 12 {
							switch string(body[8:12]) {
							case "soun":
								audio = true
							case "vide":
								video = true
							}
						}
					})
				})
			})
		}
	})
	if !found {
		return "", false
	}
	if avif && !video && !audio {
		return "image/avif", true
	}
	if video {
		if quicktime {
			return "video/quicktime", true
		}
		return "video/mp4", true
	}
	if audio || audioBrand {
		return "audio/mp4", true
	}
	return "", false
}

// WebM audio and video share the same EBML magic. Find TrackType inside the
// Tracks elements, respecting variable-width sizes and unknown segment size.
func ebmlVint(data []byte, id bool) (n uint64, width int, unknown bool) {
	if len(data) == 0 || data[0] == 0 {
		return 0, 0, false
	}
	mask := byte(0x80)
	width = 1
	for data[0]&mask == 0 {
		width++
		mask >>= 1
	}
	if width > len(data) || id && width > 4 {
		return 0, 0, false
	}
	n = uint64(data[0])
	if !id {
		n &= uint64(mask - 1)
	}
	for i := 1; i < width; i++ {
		n = n<<8 | uint64(data[i])
	}
	return n, width, !id && n == (uint64(1)<<uint(width*7))-1
}
func ebmlWalk(data []byte, visit func(uint64, []byte)) {
	// The element path is fixed-depth below; only early track metadata matters.
	for len(data) > 0 {
		id, iw, _ := ebmlVint(data, true)
		if iw == 0 {
			return
		}
		size, sw, unknown := ebmlVint(data[iw:], false)
		if sw == 0 {
			return
		}
		body := data[iw+sw:]
		if unknown {
			size = uint64(len(body))
		}
		if size > uint64(len(body)) {
			return
		}
		visit(id, body[:int(size)])
		data = body[int(size):]
	}
}
func webmMedia(data []byte) string {
	var audio, video bool
	ebmlWalk(data, func(id uint64, data []byte) {
		if id != 0x18538067 {
			return
		} // Segment
		ebmlWalk(data, func(id uint64, data []byte) {
			if id != 0x1654ae6b {
				return
			} // Tracks
			ebmlWalk(data, func(id uint64, data []byte) {
				if id != 0xae {
					return
				} // TrackEntry
				ebmlWalk(data, func(id uint64, data []byte) {
					if id != 0x83 || len(data) != 1 {
						return
					} // TrackType
					if data[0] == 1 {
						video = true
					}
					if data[0] == 2 {
						audio = true
					}
				})
			})
		})
	})
	if video {
		return "video/webm"
	}
	if audio {
		return "audio/webm"
	}
	return ""
}
func oggMedia(data []byte) string {
	audio, video := false, false
	// Scan only leading codec headers, bounded to 64 KiB.
	for off := 0; off+27 <= len(data) && off < 64<<10; {
		if string(data[off:off+4]) != "OggS" {
			break
		}
		count := int(data[off+26])
		head := off + 27 + count
		if head > len(data) {
			break
		}
		size := 0
		for _, l := range data[off+27 : head] {
			size += int(l)
		}
		if head+size > len(data) {
			break
		}
		prefix := data[head : head+size]
		switch {
		case bytes.HasPrefix(prefix, []byte{0x80, 't', 'h', 'e', 'o', 'r', 'a'}):
			video = true
		case bytes.HasPrefix(prefix, []byte("OpusHead")), bytes.HasPrefix(prefix, []byte{1, 'v', 'o', 'r', 'b', 'i', 's'}), bytes.HasPrefix(prefix, []byte{0x7f, 'F', 'L', 'A', 'C'}):
			audio = true
		}
		off = head + size
	}
	if video {
		return "video/ogg"
	}
	if audio {
		return "audio/ogg"
	}
	return ""
}

func inspectUpload(data []byte, voice bool) (kind, typ string, ok bool) {
	sniff := http.DetectContentType(data)
	typ = sniff
	switch {
	case sniff == "image/png", sniff == "image/jpeg", sniff == "image/gif", sniff == "image/webp":
	case sniff == "video/webm":
		typ = webmMedia(data)
		if typ == "" { // Older files may not expose complete track metadata.
			if voice {
				typ = "audio/webm"
			} else {
				typ = "video/webm"
			}
		}
	case sniff == "application/ogg":
		typ = oggMedia(data)
		if typ == "" && voice {
			typ = "audio/ogg"
		}
	case sniff == "audio/wave" || sniff == "audio/wav" || sniff == "audio/x-wav":
		typ = "audio/wav"
	case sniff == "audio/mpeg":
	case len(data) >= 16 && string(data[4:8]) == "ftyp":
		if detected, yes := bmffMedia(data); yes {
			typ = detected
		} else if sniff == "video/mp4" {
			if voice {
				typ = "audio/mp4"
			} else {
				typ = "video/mp4"
			}
		} else {
			typ = ""
		}
	case bytes.HasPrefix(data, []byte("fLaC")):
		typ = "audio/flac"
	case len(data) >= 4 && data[0] == 0xff && data[1]&0xe0 == 0xe0 && data[1]&0x06 != 0 && data[2]&0xf0 != 0xf0 && data[2]&0x0c != 0x0c:
		// MPEG audio frame sync, valid layer, bitrate and sampling fields.
		typ = "audio/mpeg"
	case len(data) >= 7 && data[0] == 0xff && data[1]&0xf6 == 0xf0 && data[2]&0x3c != 0x3c:
		// AAC ADTS fixed header (layer bits must be zero).
		typ = "audio/aac"
	default:
		typ = ""
	}
	if voice {
		if isInlineAudio(typ) {
			return "voice", typ, true
		}
		return "", "", false
	}
	if strings.HasPrefix(typ, "image/") {
		return "image", typ, true
	}
	if isInlineAudio(typ) || isInlineVideo(typ) {
		return "file", typ, true
	}
	// Never serve HTML, SVG, JS, PDF, or unknown uploaded bytes inline.
	return "file", "application/octet-stream", true
}
func isInlineAudio(typ string) bool {
	switch typ {
	case "audio/wav", "audio/mpeg", "audio/mp4", "audio/webm", "audio/ogg", "audio/flac", "audio/aac":
		return true
	}
	return false
}
func isInlineVideo(typ string) bool {
	switch typ {
	case "video/mp4", "video/webm", "video/ogg", "video/quicktime":
		return true
	}
	return false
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
		case "body", "clientId", "replyTo", "kind", "forwarded":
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
			case "forwarded":
				if string(b) != "true" {
					fail(w, 400, "invalid_input")
					return
				}
				v.Forwarded = true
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
	if expected, ok := r.Context().Value(stagedUploadKey{}).(string); ok && expected != v.ClientID {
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
	var digest string
	err := a.db.QueryRowContext(r.Context(), `SELECT f.id,f.filename,f.mime,f.kind,f.size,f.content,m.created_at,f.digest FROM message_attachments f JOIN messages m ON m.id=f.message_id JOIN members x ON x.conversation_id=m.conversation_id AND x.user_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0) LEFT JOIN message_details d ON d.message_id=m.id WHERE f.id=? AND m.conversation_id=? AND f.content IS NOT NULL AND COALESCE(d.deleted_at,0)=0`, u.ID, r.PathValue("file"), r.PathValue("id")).Scan(&f.ID, &f.Name, &f.Mime, &f.Kind, &f.Size, &data, &timestamp, &digest)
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
	// Reinspect stored bytes, including legacy generic audio/video attachments.
	// Content type is never taken from filename, upload headers or database MIME.
	kind, typ, ok := inspectUpload(data, f.Kind == "voice")
	if !ok {
		kind, typ = "file", "application/octet-stream"
	}
	if r.URL.Query().Get("download") != "1" && (kind == "voice" || kind == "image" || isInlineAudio(typ) || isInlineVideo(typ)) {
		mode = "inline"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType(mode, map[string]string{"filename": f.Name}))
	w.Header().Set("Cache-Control", "private, no-store")
	// Immutable content hash; ServeContent validates ranges and If-Range after
	// membership/deletion checks on every request.
	if len(digest) == 64 {
		w.Header().Set("ETag", strconv.Quote(digest))
	}
	// An attachment opened directly cannot execute scripts or navigate its parent.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	http.ServeContent(w, r, f.Name, time.UnixMilli(timestamp), bytes.NewReader(data))
}
