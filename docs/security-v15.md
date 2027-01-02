# GoChat encrypted-conversation security — v1.5 implementation and migration design

## Implemented hardening, not a third-party audit

The current opt-in encrypted conversations still use JOSE JWS (ES256), then
General JWE (A256GCM with ECDH-ES+A256KW per authorized device); encryption
and signing happen in browser WebCrypto. The server persists the envelope and
routing metadata, not message content or local private keys.

This release:

- Binds local trust records to the **peer account ID, device ID and exact
  fingerprint**. Pre-existing fingerprint-only pins are preserved in local
  storage but require one independent re-verification before sending or
  reading from that peer. The old device keys and old ciphertext are preserved.
- Requires users to compare with the fingerprint on the actual other device
  through a trusted independent channel, and confirm the comparison. The
  unverified server-provided fingerprint is not displayed or copyable. Only
  the current browser's own fingerprint can be copied as an independent
  verification reference. Account identifiers are shown to disambiguate names.
- Rejects new registrations of a public key already registered in either
  role under any device ID, including revoked devices. Retries of the exact
  existing active registration remain idempotent. Existing registrations are
  not rewritten by the migration. Upgraded clients also submit the expected
  account ID so a concurrent account/session switch cannot silently enroll
  the device into another account.
- Adds an **optional signed audience extension to the existing v1 plaintext
  structure** (inside the JWS, then encrypted). Upgraded receivers check the
  canonical device IDs in the actual historical JWE recipient array against
  the signed audience, including the local account/device/fingerprint and
  sender account/device/fingerprint. A legitimate change to current membership
  does not prevent reading a past message that was addressed to that device.
  Old clients still accept the v1 JSON with the extra field; upgraded clients
  still read authentic earlier v1 messages without the extension. Such
  earlier messages do not gain retroactive audience binding.
- Preserves non-extractable device keys in existing IndexedDB records, and
  gates plaintext rendering on the exact authenticated message context and
  current peer trust. There is no plaintext fallback for encrypted chats.

This is an internal implementation review and regression-tested hardening,
**not an independent cryptographic audit**.

## Local, password-encrypted device recovery (optional)

Recovery can be opted into **when generating new device keys**. Existing
non-extractable private CryptoKeys cannot be exported retroactively; enabling
recovery must not silently replace those keys. If a user explicitly replaces
keys, old ciphertext keyed only to the replaced device may become unreadable.
A new device still requires independent verification by peers.

The browser temporarily generates extractable P-256 key pairs solely for
creating an encrypted recovery artifact. Before persistence, it imports both
private keys as **non-extractable** CryptoKeys and validates their relationship
with their public keys by signing/verifying a probe and checking an ephemeral
ECDH shared secret. Raw private JWK fields are never uploaded, written to
IndexedDB, included in diagnostic logs or saved into a plaintext file.
Ephemeral JavaScript values cannot be guaranteed to be erased from browser
memory, but plaintext byte buffers are cleared where practical.

The fixed v1 recovery envelope uses browser WebCrypto with:

- PBKDF2-HMAC-SHA-256 (600,000 iterations), a random 32-byte salt;
- AES-256-GCM, a random 12-byte IV and 128-bit authentication tag;
- authenticated associated data binding the format/version to the exact
  origin and account ID. The decrypted payload repeats that scope and includes
  the device ID, label and keys.

The envelope stores only format identifiers, the fixed KDF parameters, salt,
IV and authenticated ciphertext. Parameters, sizes and canonical base64url
encoding are validated before KDF work. A separate recovery passphrase of 14–256
characters is required; choose a truly strong unique passphrase because anyone
with a copy of the file can attempt offline guesses. The passphrase is never
stored or sent to GoChat. The encrypted file can be downloaded from the
browser that opted into recovery; no recovery service or server backup is
introduced. Keep the file and passphrase separately. There is no forgotten
passphrase reset.

Restoration is local, into a browser with **no existing keys for that account**.
It requires the original exact origin and account, validates both key pairs,
and checks that the same device ID and public keys are still active in the
authenticated account's device registry. It never registers another device,
never replaces an existing identity and never silently reactivates a revoked
device. An IndexedDB atomic insert also prevents overwriting keys created by
another tab during recovery. Peer trust is not copied in the backup: verify
peers independently in the recovered browser.

Restoring a file creates a copy of the *same* cryptographic device identity,
not a new separately revocable device. Do this only when the old device is
lost or still under your control; if the old device is compromised, revoke
that identity and enroll fresh keys instead. Both copies could decrypt or
sign as the same device. Deleting a backup file locally cannot retract
another copy. Server snapshots do not contain this backup or private keys.

WebCrypto primitive references:
- [WebCrypto PBKDF2 parameters](https://developer.mozilla.org/en-US/docs/Web/API/Pbkdf2Params)
- [WebCrypto AES-GCM parameters](https://developer.mozilla.org/en-US/docs/Web/API/AesGcmParams)
- [OWASP password storage guidance, PBKDF2 work factor](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html#pbkdf2)

PBKDF2 is selected here for the existing offline browser's vetted built-in
WebCrypto implementation and broad platform compatibility, not because it
is more memory-hard than Argon2id. The v1 format is bounded and parameter
changes would require an explicit new backup version.

## Remaining security properties and limitations

Static recipient P-256 encryption keys mean the current arrangement does
**not** provide forward secrecy: an adversary who acquires a recipient's
long-lived private decryption key and stored envelopes can decrypt earlier
messages addressed to it, including previous copies sent to the sender's own
device. A password-protected backup is another sensitive copy of that same
long-lived key. This design also has **no automatic post-compromise security**:
compromised registered keys remain useful for future traffic until revoked
and replaced. A compromised signing key may be used for forgery until other
participants stop trusting it. Revocation prevents new legitimate routing to
the revoked device but cannot erase old ciphertext or plaintext already
obtained by an endpoint. It does not provide post-quantum security.

The browser's non-extractable key flag prevents ordinary key export; it does
not defend against malicious code executing in that browser origin and
calling the cryptographic APIs, a compromised browser/OS/extension, or a
compromised server that serves malicious frontend JavaScript. HTTPS, a
well-controlled origin, safe deployment, CSP and timely dependency updates
continue to matter. The server sees routing metadata, account/device IDs,
membership, message timing and size; group membership verification and
traffic-observation resistance are distinct problems. Participants can
always disclose content they have decrypted. The normal chat mode is still
server-readable; encryption is not retroactive or automatic for all chats.

## Protocol upgrade evaluation (not enabled in v1.5)

A complete forward-secure group protocol requires more than rotating the
existing ECDH/JWE envelopes. Do not invent a ratchet.

| Candidate | Suitability | Remaining work / release decision |
| --- | --- | --- |
| [Signal specifications](https://signal.org/docs/) and [official libsignal](https://github.com/signalapp/libsignal) | PQXDH and Double Ratchet address asynchronous peer sessions; Sesame covers multi-device session management. Official TypeScript bindings are documented for the native Node bridge, not a supported standalone static-web implementation. | No drop-in static-browser library identified here. A custom port or ratchet is not appropriate for this release. Native-app route would change the product architecture and still require group and multi-device design. |
| [MLS RFC 9420](https://www.rfc-editor.org/rfc/rfc9420.html), [MLS architecture RFC 9750](https://www.rfc-editor.org/rfc/rfc9750.html) | Standard explicitly covers two-member through larger groups and key/epoch evolution with forward secrecy and post-compromise security under its conditions. **Preferred protocol to qualify for GoChat's group-centric design.** | Standard alone is not an implementation. [OpenMLS](https://github.com/openmls/openmls/blob/main/README.md) lists wasm32 among built-but-not-tested targets. [mls-rs](https://github.com/awslabs/mls-rs) offers WASM and experimental WebCrypto but its own status says a full independent audit is outstanding. A supported, reviewed pinned browser implementation, durable storage and cross-client interoperability must be confirmed before release; neither is selected for production here. |
| [Matrix SDK crypto WASM](https://github.com/matrix-org/matrix-sdk-crypto-wasm) and [vodozemac](https://github.com/matrix-org/vodozemac) | Existing browser-oriented crypto machine; the vodozemac core has an independent audit ([published report](https://matrix.org/media/Least%20Authority%20-%20Matrix%20vodozemac%20Final%20Audit%20Report.pdf)). | Matrix-specific state machine, identity/trust and delivery interfaces would need a correct Matrix-compatible architecture, not a raw cryptographic adapter. [Megolm group ratchet](https://spec.matrix.org/latest/olm-megolm/megolm/) alone lacks post-compromise security and maintaining long-lived history keys changes forward-secrecy guarantees. A core audit does not certify our integration. Alternative if adopting the broader Matrix design, not an instant fix. |

This review is based on the protocol and upstream project documentation;
no candidate Wasm engine was installed into the production frontend,
benchmarked, or independently reviewed in this phase.

### Staged MLS feasibility and migration plan

1. **Qualify an established implementation.** Pin the exact upstream version,
   source checksum, license and Wasm provider; require supported browser
   packaging, known test vectors and relevant security review. Build JS/Wasm,
   SDK and any worker artifacts as local assets embedded in the Go binary;
   no CDN or runtime download. Verify the supported browser CSP profile rather
   than weakening the current policy to accommodate unqualified code.
2. **Design identities and opaque delivery.** The current verified user/device
   identity directory is not sufficient by itself. Authenticated device
   credentials must bind user, device and protocol keys; one-time KeyPackages
   and their consumption need bounded expiration/replay protection. Go should
   route opaque proposals/commits/Welcomes/application ciphertext; it must
   not derive group secrets. Clients independently validate membership changes
   and protocol identities. Authenticate the negotiated protocol capability
   to prevent silent fallback.
3. **Implement durable client state.** Adopt the qualified SDK's storage API
   in origin-scoped storage, with one writer per account/room across tabs,
   transactional state+outbox updates before sending, monotonic epoch/message
   tracking, commit conflict/fork handling and bounded skipped-message
   buffering. Handle offline recipients, concurrent joins/leaves, duplicate
   and out-of-order delivery, rejoin and removal explicitly. Rotate/update
   group keys using SDK-supported operations and delete obsolete secrets as
   prescribed. Plan any historical plaintext cache separately: retaining old
   ratchet keys or recoverable plaintext may weaken forward secrecy.
4. **No silent migration or degradation.** Keep the existing JOSE message
   format and old local identities to read existing ciphertext. Introduce a
   separately identified, explicitly chosen protocol version for new encrypted
   conversations once all participating devices can authenticate/support it.
   Do not re-encrypt old messages on the server or fall back to ordinary chat
   or legacy JOSE if modern negotiation fails. Any migration of an existing
   room must create a clearly marked new cryptographic epoch with consent and
   preserve legacy history; it cannot grant retroactive forward secrecy.
5. **Recovery under the new protocol.** Identity-only backups and fresh device
   enrollment are distinct from ratchet/message-state backups. Never restore
   stale ratchet state into a live identity (rollback can repeat keys or
   reveal deleted history). Recover via SDK-supported rejoin/update and a
   separately reviewed history-sharing design; not by copying live secrets.

### Required qualification tests before enabling the new protocol

- Upstream conformance vectors and interoperability against a second
  implementation; pinned build reproducibility and dependency/license review.
- Authenticated identity/key substitution, duplicate/replayed KeyPackages,
  forged control traffic, malformed envelopes and malicious delivery service.
- Actual FS tests: compromise current secrets after older accepted messages
  and prove those messages remain inaccessible once historical keys are
  deleted. PCS tests: compromise the epoch, remove/rotate, process valid
  updates and prove an outsider with old secrets cannot read new ciphertext.
- Multiple users/devices and independent fresh browser profiles: add/remove,
  revoke/replace, offline welcome, out-of-order and duplicate deliveries,
  competing commits, delivery forks, crashed tabs during send or commit,
  IndexedDB storage corruption/quota failure, restore/rejoin and downgrade
  rejection. Preserve readable old JOSE data without plaintext fallback.
- Full offline embedded Go binary build, HTTPS and CSP, bounded bandwidth and
  memory, browser-worker isolation, actual recent Android Chrome and iOS
  Safari/PWA devices plus desktop browsers, including low-memory/background
  suspension.
- Independent application-level security review and documented remediation
  before any claim of audited forward secrecy or production readiness.

Until these conditions are met, v1.5 deliberately retains the compatible
hardened JOSE implementation and documents its limitations. The user-facing
privacy wording must not claim Signal-equivalent encryption, FS/PCS, or
an independent audit.
