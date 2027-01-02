package app

import (
	"bytes"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxEnvelope = 16 << 20

var cryptoSlots = make(chan struct{}, 2)
var deviceIDRE = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,80}$`)

type publicJWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (j publicJWK) valid() bool {
	if j.Kty != "EC" || j.Crv != "P-256" {
		return false
	}
	x, e := base64.RawURLEncoding.DecodeString(j.X)
	y, e2 := base64.RawURLEncoding.DecodeString(j.Y)
	return e == nil && e2 == nil && len(x) == 32 && len(y) == 32 && base64.RawURLEncoding.EncodeToString(x) == j.X && base64.RawURLEncoding.EncodeToString(y) == j.Y && elliptic.P256().IsOnCurve(new(big.Int).SetBytes(x), new(big.Int).SetBytes(y))
}

type CryptoDevice struct {
	ID         string    `json:"id"`
	UserID     string    `json:"userId"`
	Username   string    `json:"username"`
	Name       string    `json:"name"`
	Label      string    `json:"label"`
	Encryption publicJWK `json:"encryption"`
	Signing    publicJWK `json:"signing"`
	CreatedAt  int64     `json:"createdAt"`
	RevokedAt  int64     `json:"revokedAt"`
	Active     bool      `json:"active"`
}

func scanDevice(row scanner) (CryptoDevice, error) {
	var d CryptoDevice
	var enc, sign string
	err := row.Scan(&d.ID, &d.UserID, &d.Username, &d.Name, &d.Label, &enc, &sign, &d.CreatedAt, &d.RevokedAt, &d.Active)
	if err != nil {
		return d, err
	}
	if err = json.Unmarshal([]byte(enc), &d.Encryption); err != nil {
		return d, err
	}
	err = json.Unmarshal([]byte(sign), &d.Signing)
	return d, err
}

const deviceSelect = `SELECT d.id,d.user_id,u.username,u.name,d.label,d.encryption_jwk,d.signing_jwk,d.created_at,d.revoked_at`
const deviceFrom = ` FROM crypto_devices d JOIN users u ON u.id=d.user_id `

func (a *App) myCryptoDevices(w http.ResponseWriter, r *http.Request, u User, _ string) {
	rows, err := a.db.QueryContext(r.Context(), deviceSelect+",d.revoked_at=0"+deviceFrom+"WHERE d.user_id=? ORDER BY d.created_at DESC", u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	res := []CryptoDevice{}
	for rows.Next() {
		d, e := scanDevice(rows)
		if e != nil {
			a.internal(w, e)
			return
		}
		res = append(res, d)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, res)
}
func (a *App) registerCryptoDevice(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.encryptedTransportAllowed() {
		fail(w, 400, "crypto_unavailable")
		return
	}
	var v struct {
		ID         string    `json:"id"`
		AccountID  string    `json:"accountId,omitempty"`
		Label      string    `json:"label"`
		Password   string    `json:"password,omitempty"`
		FirstOnly  bool      `json:"firstOnly,omitempty"`
		Encryption publicJWK `json:"encryption"`
		Signing    publicJWK `json:"signing"`
	}
	if !decode(w, r, &v) {
		return
	}
	// Upgraded clients bind enrollment to the account that generated the
	// local key, preventing a tab/session switch from enrolling into another
	// login. Older clients omit the optional field and remain compatible.
	if v.AccountID != "" && v.AccountID != u.ID {
		fail(w, 403, "invalid_device")
		return
	}
	v.Label = strings.TrimSpace(v.Label)
	if !deviceIDRE.MatchString(v.ID) || !v.Encryption.valid() || !v.Signing.valid() || v.Encryption == v.Signing || v.Label == "" || utf8.RuneCountInString(v.Label) > 60 {
		fail(w, 400, "invalid_device")
		return
	}
	// Existing registrations may be retried idempotently; new public keys
	// require fresh proof of the account password, outside the DB transaction.
	registered, e := exists(r.Context(), a.db, "SELECT 1 FROM crypto_devices WHERE id=?", v.ID)
	if e != nil {
		a.internal(w, e)
		return
	}
	if !registered && !a.confirmPassword(w, r, u, v.Password) {
		return
	}
	enc, _ := json.Marshal(v.Encryption)
	sign, _ := json.Marshal(v.Signing)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var enabled int
	if err = tx.QueryRow("SELECT 1 FROM users WHERE id=? AND NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=?)", u.ID, u.ID).Scan(&enabled); err != nil {
		if checkRow(err) {
			fail(w, 401, "unauthorized")
		} else {
			a.internal(w, err)
		}
		return
	}
	var owner, oldEnc, oldSign string
	var revoked int64
	err = tx.QueryRow("SELECT user_id,encryption_jwk,signing_jwk,revoked_at FROM crypto_devices WHERE id=?", v.ID).Scan(&owner, &oldEnc, &oldSign, &revoked)
	if err == nil {
		if owner != u.ID || oldEnc != string(enc) || oldSign != string(sign) || revoked != 0 {
			fail(w, 409, "device_conflict")
			return
		}
	} else if checkRow(err) {
		if registered {
			fail(w, 409, "device_conflict")
			return
		}
		var count, total int
		if err = tx.QueryRow("SELECT count(*),COALESCE(sum(CASE WHEN revoked_at=0 THEN 1 ELSE 0 END),0) FROM crypto_devices WHERE user_id=?", u.ID).Scan(&total, &count); err != nil {
			a.internal(w, err)
			return
		}
		// Automatic enrollment is limited to the first-ever cryptographic
		// device, even under concurrent first logins. Additional or replacement
		// devices continue to require explicit password-confirmed setup.
		if v.FirstOnly && total != 0 {
			fail(w, 409, "device_conflict")
			return
		}
		if count >= 4 || total >= 32 {
			fail(w, 409, "device_limit")
			return
		}
		// Each cryptographic public key belongs to a single registered device
		// ID, regardless of account or key role. Includes revoked IDs; a file
		// restore reuses the same immutable registration rather than cloning
		// it as another identity. Do not silently rewrite old duplicates.
		var duplicate int
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM crypto_devices WHERE encryption_jwk IN (?,?) OR signing_jwk IN (?,?))", string(enc), string(sign), string(enc), string(sign)).Scan(&duplicate); err != nil {
			a.internal(w, err)
			return
		}
		if duplicate != 0 {
			fail(w, 409, "device_conflict")
			return
		}
		if _, err = tx.Exec("INSERT INTO crypto_devices(id,user_id,label,encryption_jwk,signing_jwk,created_at) VALUES(?,?,?,?,?,?)", v.ID, u.ID, v.Label, string(enc), string(sign), time.Now().UnixMilli()); err != nil {
			a.internal(w, err)
			return
		}
	} else {
		a.internal(w, err)
		return
	}
	d, err := scanDevice(tx.QueryRow(deviceSelect+",d.revoked_at=0"+deviceFrom+"WHERE d.id=?", v.ID))
	if err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.notifyCryptoPeers(r, u.ID)
	reply(w, 200, d)
}
func (a *App) revokeCryptoDevice(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.encryptedTransportAllowed() {
		fail(w, 400, "crypto_unavailable")
		return
	}
	var v struct {
		Confirm  bool   `json:"confirm"`
		Password string `json:"password,omitempty"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !v.Confirm {
		fail(w, 400, "invalid_input")
		return
	}
	// Do not leak or touch another user's device. Reauthentication is required
	// even on a currently authenticated browser for a destructive key change.
	own, e := exists(r.Context(), a.db, "SELECT 1 FROM crypto_devices WHERE id=? AND user_id=? AND revoked_at=0", r.PathValue("device"), u.ID)
	if e != nil {
		a.internal(w, e)
		return
	}
	if !own {
		fail(w, 404, "not_found")
		return
	}
	if !a.confirmPassword(w, r, u, v.Password) {
		return
	}
	res, err := a.db.ExecContext(r.Context(), "UPDATE crypto_devices SET revoked_at=? WHERE id=? AND user_id=? AND revoked_at=0 AND NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=?)", time.Now().UnixMilli(), r.PathValue("device"), u.ID, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		fail(w, 404, "not_found")
		return
	}
	a.notifyCryptoPeers(r, u.ID)
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) notifyCryptoPeers(r *http.Request, userID string) {
	rows, err := a.db.QueryContext(r.Context(), `SELECT DISTINCT x.user_id FROM members x JOIN members m ON m.conversation_id=x.conversation_id AND m.user_id=? JOIN conversation_security s ON s.conversation_id=x.conversation_id`, userID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			a.hub.notify(id)
		}
	}
	a.hub.notify(userID)
}

type CryptoDirectory struct {
	Members      []Person       `json:"members"`
	Devices      []CryptoDevice `json:"devices"`
	FirstContact bool           `json:"firstContact"`
}

func (a *App) chatCryptoDevices(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	ok, err := exists(r.Context(), a.db, "SELECT 1 FROM conversation_security WHERE conversation_id=?", id)
	if err != nil {
		a.internal(w, err)
		return
	}
	if !ok {
		fail(w, 404, "not_found")
		return
	}
	out := CryptoDirectory{Members: []Person{}, Devices: []CryptoDevice{}}
	out.FirstContact, err = exists(r.Context(), a.db, "SELECT 1 FROM conversation_first_contact WHERE conversation_id=?", id)
	if err != nil {
		a.internal(w, err)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT u.id,u.username,u.name FROM members m JOIN users u ON u.id=m.user_id WHERE m.conversation_id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=u.id) AND EXISTS(SELECT 1 FROM members viewer WHERE viewer.conversation_id=m.conversation_id AND viewer.user_id=?)`, id, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	for rows.Next() {
		var p Person
		if err = rows.Scan(&p.ID, &p.Username, &p.Name); err != nil {
			rows.Close()
			a.internal(w, err)
			return
		}
		out.Members = append(out.Members, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		a.internal(w, err)
		return
	}
	rows, err = a.db.QueryContext(r.Context(), deviceSelect+`,(d.revoked_at=0 AND EXISTS(SELECT 1 FROM members m WHERE m.conversation_id=? AND m.user_id=d.user_id) AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=d.user_id))`+deviceFrom+`WHERE EXISTS(SELECT 1 FROM members viewer WHERE viewer.conversation_id=? AND viewer.user_id=?) AND (EXISTS(SELECT 1 FROM members m WHERE m.conversation_id=? AND m.user_id=d.user_id) OR EXISTS(SELECT 1 FROM message_ciphertexts e JOIN messages msg ON msg.id=e.message_id WHERE msg.conversation_id=? AND e.sender_device=d.id AND msg.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=msg.conversation_id AND user_id=?),0))) ORDER BY u.username,d.created_at DESC`, id, id, u.ID, id, id, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		d, e := scanDevice(rows)
		if e != nil {
			a.internal(w, e)
			return
		}
		out.Devices = append(out.Devices, d)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}

type envelopeHeader struct {
	Alg string    `json:"alg"`
	Kid string    `json:"kid"`
	EPK publicJWK `json:"epk"`
}
type envelopeRecipient struct {
	Header       envelopeHeader `json:"header"`
	EncryptedKey string         `json:"encrypted_key"`
}
type envelope struct {
	Protected  string              `json:"protected"`
	IV         string              `json:"iv"`
	Ciphertext string              `json:"ciphertext"`
	Tag        string              `json:"tag"`
	Recipients []envelopeRecipient `json:"recipients"`
}

func strictDecode(data []byte, v any) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}
func b64Len(s string, n int) bool {
	b, e := base64.RawURLEncoding.DecodeString(s)
	return e == nil && len(b) == n && base64.RawURLEncoding.EncodeToString(b) == s
}
func b64Syntax(s string) bool {
	if len(s) < 2 || len(s)%4 == 1 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
func parseEnvelope(raw []byte) (envelope, []byte, bool) {
	var e envelope
	if len(raw) == 0 || len(raw) > maxEnvelope || !strictDecode(raw, &e) || len(e.Recipients) < 1 || len(e.Recipients) > 200 || !b64Len(e.IV, 12) || !b64Len(e.Tag, 16) || !b64Syntax(e.Ciphertext) || len(e.Protected) > 256 {
		return e, nil, false
	}
	p, err := base64.RawURLEncoding.DecodeString(e.Protected)
	var ph struct {
		Enc string `json:"enc"`
		Typ string `json:"typ"`
	}
	if err != nil || !strictDecode(p, &ph) || ph.Enc != "A256GCM" || ph.Typ != "gochat+jwe" {
		return e, nil, false
	}
	seen := map[string]bool{}
	for _, r := range e.Recipients {
		if r.Header.Alg != "ECDH-ES+A256KW" || !deviceIDRE.MatchString(r.Header.Kid) || seen[r.Header.Kid] || !r.Header.EPK.valid() || !b64Len(r.EncryptedKey, 40) {
			return e, nil, false
		}
		seen[r.Header.Kid] = true
	}
	canon, err := json.Marshal(e)
	return e, canon, err == nil && len(canon) <= maxEnvelope
}
func (a *App) sendEncrypted(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.encryptedTransportAllowed() {
		fail(w, 400, "crypto_unavailable")
		return
	}
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	select {
	case cryptoSlots <- struct{}{}:
		defer func() { <-cryptoSlots }()
	default:
		fail(w, 429, "try_again")
		return
	}
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		fail(w, 415, "json_required")
		return
	}
	var v struct {
		ClientID       string          `json:"clientId"`
		SenderDeviceID string          `json:"senderDeviceId"`
		ReplyTo        int64           `json:"replyTo,omitempty"`
		Envelope       json.RawMessage `json:"envelope"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxEnvelope+8192))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF || len(v.ClientID) < 16 || len(v.ClientID) > 80 || v.ReplyTo < 0 || !deviceIDRE.MatchString(v.SenderDeviceID) {
		fail(w, 400, "invalid_envelope")
		return
	}
	if expected, ok := r.Context().Value(stagedUploadKey{}).(string); ok && expected != v.ClientID {
		fail(w, 400, "invalid_input")
		return
	}
	env, canon, valid := parseEnvelope(v.Envelope)
	if !valid {
		fail(w, 400, "invalid_envelope")
		return
	}
	hash := bodyHash(string(canon))
	size := int64(len(canon))
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var authorized int
	err = tx.QueryRow(`SELECT 1 FROM members m JOIN conversation_security s ON s.conversation_id=m.conversation_id WHERE m.conversation_id=? AND m.user_id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=m.user_id)`, id, u.ID).Scan(&authorized)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	var existing, originalReply int64
	var originalHash, originalDevice string
	err = tx.QueryRow(`SELECT m.id,COALESCE(e.digest,''),COALESCE(e.sender_device,''),COALESCE(d.reply_to,0) FROM messages m LEFT JOIN message_details d ON d.message_id=m.id LEFT JOIN message_ciphertexts e ON e.message_id=m.id WHERE m.conversation_id=? AND m.sender_id=? AND m.client_id=?`, id, u.ID, v.ClientID).Scan(&existing, &originalHash, &originalDevice, &originalReply)
	if err == nil {
		var through int64
		if err = tx.QueryRow("SELECT COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=? AND user_id=?),0)", id, u.ID).Scan(&through); err != nil {
			a.internal(w, err)
			return
		}
		if existing <= through {
			fail(w, 409, "chat_cleared")
			return
		}
		if hash != originalHash || originalDevice != v.SenderDeviceID || originalReply != v.ReplyTo {
			fail(w, 409, "client_id_conflict")
			return
		}
	} else if checkRow(err) {
		if !a.allowDirectContact(w, r, tx, id, u.ID) {
			return
		}
		// The receiving device set must exactly match all enabled current members' active keys.
		rows, e := tx.Query(`SELECT d.id,d.user_id FROM crypto_devices d JOIN members m ON m.user_id=d.user_id AND m.conversation_id=? WHERE d.revoked_at=0 AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=d.user_id)`, id)
		if e != nil {
			a.internal(w, e)
			return
		}
		expected := map[string]string{}
		people := map[string]bool{}
		for rows.Next() {
			var dev, person string
			if e = rows.Scan(&dev, &person); e != nil {
				rows.Close()
				a.internal(w, e)
				return
			}
			expected[dev] = person
			people[person] = true
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			a.internal(w, e)
			return
		}
		var memberCount int
		if e = tx.QueryRow(`SELECT count(*) FROM members m WHERE m.conversation_id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=m.user_id)`, id).Scan(&memberCount); e != nil {
			a.internal(w, e)
			return
		}
		if memberCount < 2 || len(people) != memberCount || expected[v.SenderDeviceID] != u.ID || len(expected) != len(env.Recipients) {
			fail(w, 409, "device_roster_changed")
			return
		}
		for _, rec := range env.Recipients {
			if _, ok := expected[rec.Header.Kid]; !ok {
				fail(w, 409, "device_roster_changed")
				return
			}
		}
		var parent any
		if v.ReplyTo > 0 {
			var ok int
			e = tx.QueryRow("SELECT 1 FROM messages m LEFT JOIN message_details d ON d.message_id=m.id WHERE m.id=? AND m.conversation_id=? AND COALESCE(d.deleted_at,0)=0 AND NOT EXISTS(SELECT 1 FROM game_invitation_messages gi WHERE gi.message_id=m.id) AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=m.conversation_id AND user_id=?),0)", v.ReplyTo, id, u.ID).Scan(&ok)
			if checkRow(e) {
				fail(w, 400, "invalid_reply")
				return
			}
			if e != nil {
				a.internal(w, e)
				return
			}
			parent = v.ReplyTo
		}
		var uq, sq, used, total int64
		if e = tx.QueryRow("SELECT COALESCE((SELECT quota_mib FROM user_quota_overrides WHERE user_id=?),user_quota_mib),server_quota_mib FROM server_settings WHERE id=1", u.ID).Scan(&uq, &sq); e != nil {
			a.internal(w, e)
			return
		}
		if e = tx.QueryRow(`SELECT (SELECT COALESCE(sum(f.size),0) FROM message_attachments f JOIN messages m ON m.id=f.message_id WHERE f.content IS NOT NULL AND m.sender_id=?)+(SELECT COALESCE(sum(x.size),0) FROM message_ciphertexts x JOIN messages m ON m.id=x.message_id WHERE x.envelope IS NOT NULL AND m.sender_id=?)`, u.ID, u.ID).Scan(&used); e != nil {
			a.internal(w, e)
			return
		}
		if e = tx.QueryRow("SELECT (SELECT COALESCE(sum(size),0) FROM message_attachments WHERE content IS NOT NULL)+(SELECT COALESCE(sum(size),0) FROM message_ciphertexts WHERE envelope IS NOT NULL)").Scan(&total); e != nil {
			a.internal(w, e)
			return
		}
		if used+size > uq*(1<<20) || total+size > sq*(1<<20) {
			fail(w, 413, "storage_quota")
			return
		}
		result, e := tx.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,'',?)", id, u.ID, v.ClientID, time.Now().UnixMilli())
		if e != nil {
			a.internal(w, e)
			return
		}
		existing, e = result.LastInsertId()
		if e != nil {
			a.internal(w, e)
			return
		}
		if _, e = tx.Exec("INSERT INTO message_details(message_id,reply_to,original_hash) VALUES(?,?,?)", existing, parent, hash); e != nil {
			a.internal(w, e)
			return
		}
		if _, e = tx.Exec("INSERT INTO message_ciphertexts(message_id,sender_device,envelope,digest,size) VALUES(?,?,?,?,?)", existing, v.SenderDeviceID, string(canon), hash, size); e != nil {
			a.internal(w, e)
			return
		}
	} else {
		a.internal(w, err)
		return
	}
	m, err := scanMessage(tx.QueryRow(messageSelect+" WHERE m.id=?", u.ID, u.ID, u.ID, u.ID, u.ID, existing))
	if err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.notifyMembers(r.Context(), id)
	reply(w, 200, m)
}
func (a *App) getEncrypted(w http.ResponseWriter, r *http.Request, u User, _ string) {
	mid, err := strconv.ParseInt(r.PathValue("message"), 10, 64)
	if err != nil || mid < 1 {
		fail(w, 404, "not_found")
		return
	}
	select {
	case cryptoSlots <- struct{}{}:
		defer func() { <-cryptoSlots }()
	default:
		w.Header().Set("Retry-After", "1")
		fail(w, 429, "try_again")
		return
	}
	var raw, digest string
	err = a.db.QueryRowContext(r.Context(), `SELECT e.envelope,e.digest FROM message_ciphertexts e JOIN messages m ON m.id=e.message_id JOIN members x ON x.conversation_id=m.conversation_id AND x.user_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0) LEFT JOIN message_details d ON d.message_id=m.id WHERE m.id=? AND m.conversation_id=? AND e.envelope IS NOT NULL AND COALESCE(d.deleted_at,0)=0`, u.ID, mid, r.PathValue("id")).Scan(&raw, &digest)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if len(digest) == 64 {
		w.Header().Set("ETag", strconv.Quote(digest))
	}
	// Only the already authorized ciphertext may be fetched in byte ranges.
	// No decryption is possible on the server. No disk/browser cache.
	http.ServeContent(w, r, "encrypted.json", time.Time{}, strings.NewReader(raw))
}
