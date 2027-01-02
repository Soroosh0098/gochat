# GoChat security model (development preview)

GoChat is a self-hosted application. This document distinguishes implemented
protections from limitations; it is not a representation of independent audit.

## Implemented
- Same-origin state-changing APIs, HttpOnly/SameSite=Strict session cookies,
  Secure cookies on TLS, hashed random 256-bit session and invitation tokens,
  Argon2id passwords, scoped authorization, rate and concurrency limits.
- Self-managed invitations, maximum 32 active sessions for newly signed-in
  accounts, individual session revocation, no raw session token or IP in the UI.
- Legacy ordinary chat contents remain readable by the host. New direct and
  group chat writes require browser-side encryption over HTTPS or trustworthy
  loopback. Existing conversations migrate without rewriting historical content.
- Encrypted devices generate non-extractable P-256 encryption and signing keys
  in browser WebCrypto. Signed content binds chat, sender, client and reply ID.
  A General JWE uses AES-GCM and ECDH-ES+A256KW wrapping for the active roster.
  Verify fingerprints independently; new device enrollment/revocation requires
  current account password. Private keys never go to the server.
- Message/file membership, deleted-history cutoff, device ownership, upload
  digest/idempotency and bounds, permission and cross-account regression tests.
- Revocation prevents new messages being encrypted for revoked devices; it
  cannot retract copies already received. The server sees metadata (members,
  device identifiers, timing, lengths, and delivery status).

- Automatic rooms provisionally pin newly observed active devices, including new
  browser registrations, without a routine manual step. Known changed or blocked
  pins are not overwritten, and strict rooms still require independent verification.
  An initially or later compromised directory may introduce substituted device
  keys; provisional trust is not verified identity. Optional local verification QR
  binds origin/account/device/fingerprint with independent confirmation.


## Limitations
- **No independent external security audit has been performed.** Internal code
  reviews, unit tests, real-browser encryption tests, and dependency checks
  are not a substitute. Do not describe the project as audited.
- No Signal-grade Double Ratchet/PQXDH, forward secrecy, post-compromise
  security, key transparency, or history recovery from lost private keys.
  New devices cannot decrypt historical messages not addressed to them.
- Browser-delivered JS trusts the host serving the app; a compromised web
  server, endpoint, browser extension, or unverified recipient can undermine
  confidentiality. HTTPS alone does not eliminate these risks. HTTP mode
  intentionally does not support E2EE, voice capture or installable PWA on
  remote insecure origins, and new message/file writes are disabled there.
- Legacy local pending plaintext may remain readable by the browser profile
  until opened and sealed for retry. New encrypted pending content is ciphertext;
  encrypted drafts are not saved in local plaintext. Server-scheduled legacy
  drafts remain held until reviewed/canceled. Do not use shared browser profiles.
- Data retained in backups or on recipient devices cannot be remotely erased.

Report security problems privately to the maintainer; do not post secrets,
private conversations, exploit payloads or credentials to public issues.
A production high-risk deployment should commission independent review
before making stronger security claims.


### v1.5 device verification and local recovery

See [security-v15.md](docs/security-v15.md) for updated peer-identity binding, signed recipient audiences, optional passphrase-encrypted local identity backups, backwards compatibility and remaining risks. Forward secrecy, post-compromise security and independent external security review remain unimplemented/unverified; the MLS qualification plan is intentionally not an enabled protocol.

The optional embedded TURN relay is off by default. It checks active joined call credentials, confines forwarding to same-call loopback allocations, bounds allocation count and packet bandwidth, and rejects arbitrary peer endpoints. It is not a general-purpose TURN service. Network-level denial-of-service protection and independent security review remain operator/external tasks. See [call relay configuration](docs/CALLS.md).
