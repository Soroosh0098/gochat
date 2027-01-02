package app

import (
	"net/http"
	"testing"
)

func TestDeviceIdentityPublicKeyUniquenessAndAccountBinding(t *testing.T) {
	_, h, owner, member, ou, mu := adminFixture(t)
	p := func(path string, data map[string]any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	path := "/api/v1/crypto/devices"
	enc, sign := testPublic(t), testPublic(t)
	enroll := func(id, account, password string, e, s publicJWK) map[string]any {
		return map[string]any{"id": id, "accountId": account, "password": password, "label": "Browser", "encryption": e, "signing": s}
	}
	ownerPassword, memberPassword := "a good example password", "another example password"
	id := "owner-device-identity-1"
	want(t, p(path, enroll(id, mu.ID, ownerPassword, enc, sign), owner), 403)
	want(t, p(path, enroll(id, ou.ID, ownerPassword, enc, sign), owner), 200)
	// Idempotent retry of the same immutable device remains compatible.
	want(t, p(path, enroll(id, ou.ID, "", enc, sign), owner), 200)
	// Any reused key, even swapping encryption and signature roles across
	// accounts, must fail without revealing its registered owner.
	want(t, p(path, enroll("member-device-identity-1", mu.ID, memberPassword, enc, testPublic(t)), member), 409)
	want(t, p(path, enroll("member-device-identity-2", mu.ID, memberPassword, testPublic(t), sign), member), 409)
	want(t, p(path, enroll("member-device-identity-3", mu.ID, memberPassword, sign, testPublic(t)), member), 409)
	want(t, p(path, enroll("owner-device-identity-2", ou.ID, ownerPassword, testPublic(t), enc), owner), 409)
	want(t, p(path+"/"+id+"/revoke", map[string]any{"confirm": true, "password": ownerPassword}, owner), 200)
	want(t, p(path, enroll("member-device-identity-4", mu.ID, memberPassword, enc, sign), member), 409)
	want(t, p(path, enroll("member-device-identity-5", mu.ID, memberPassword, testPublic(t), testPublic(t)), member), 200)
}
