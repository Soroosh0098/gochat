# GoChat

A modern, open-source, self-hosted messenger for individuals, families, and teams. One Go server serves an embedded Next.js frontend and the messaging API.

> **Status: development preview (v1.11.0).** Core messaging, default encrypted new conversations and seventeen multiplayer games are implemented. Ordinary chats are server-readable. The encrypted preview is not independently security audited; the roadmap includes proposed features, not a guarantee of implementation.

## Download and install

**[Download the public release](https://github.com/Soroosh0098/gochat/releases/tag/v1.11.0)** · [English installation guide](docs/INSTALL.en.md) · [راهنمای نصب فارسی](docs/INSTALL.fa.md)

GoChat installs from a single Linux executable, with SQLite and the complete frontend embedded. No Docker, external database, package manager or Internet connection is required on the destination server. HTTPS is supported but optional on trusted private networks.

## Product vision

- Fast, approachable, mobile-first chat with light, dark and system themes.
- Persian (RTL) and English (LTR), including mixed-direction chat content.
- Installable progressive web app (PWA), with graceful behavior on unreliable connections.
- Simple deployment and control over where accounts, conversations and files are stored.

## Feature coverage (development preview)

| Area | Initial release | Later |
| --- | --- | --- |
| Accounts | Invite-only registration, usernames, profiles, device/session management | Blocking/reporting |
| Conversations | Direct and group chats, admin/member permissions, invites, unread counts, pinned messages | Conversation mute/archive |
| Messages | Text, emoji, replies, reactions, editing/deletion, forwarding, delivery/read state, typing/presence, search, attachments, images and voice notes | — |
| Reliability | Reconnect, persistent drafts and outbox, idempotent retry, bounded history, upload progress and authenticated resumable uploads | Richer offline browsing |
| Notifications | In-app notifications, simple browser opt-in and generic alerts while the app remains open | Background push when fully closed |
| Administration | First-run setup, user management, invite controls, quotas, moderation, retention, health, backup and restore | — |
| Privacy | HTTPS, access control scoped to every conversation and attachment, session revocation, secure configuration, no mandatory telemetry | Default E2EE for new conversations; independent review and stronger key management remain necessary |
| Calls | Small private and group WebRTC voice/video calls, microphone permission and ICE recovery | Operator-configured relay for restricted networks |

## Proposed architecture

- **Backend:** Go modular monolith, versioned HTTP/JSON API and authenticated WebSocket connections for real-time updates. Persist messages before acknowledgement; use durable event cursors and stable client message IDs for retries.
- **Frontend:** Next.js, React, TypeScript, CSS design system and accessible components. Static export (`output: "export"`) is built into the Go executable with `go:embed`. A fixed chat route with client-side conversation selection avoids build-time dependence on user conversation IDs. No Node.js process in production.
- **Storage:** SQLite in WAL mode for a simple single-instance deployment; PostgreSQL as a potential larger-deployment option. Bounded attachment and encrypted payloads are stored in the durable SQLite database behind authenticated access; optional object storage later. Separate durable configuration, database and uploads from the executable for safe upgrades and backups.
- **Deployment:** Caddy reverse proxy with HTTPS and WebSocket support, a Docker image or Linux executable with a systemd service. Use environment-based configuration, a non-root service and a persistent data directory. No hardcoded domains, credentials or keys. Health/readiness endpoints and release checks.
- **PWA:** Local fonts, icons and static assets; app manifest, installation instructions and service worker with versioned application-shell caching. Do not cache authenticated response bodies or attachments by default. Offline drafts/outbox, explicit sync and cleanup on logout. Push is optional and depends on browser/platform delivery services.
- **Security:** Argon2id password hashing, secure session cookies, CSRF and WebSocket origin checks, rate limits, permission checks, upload validation/quotas and backup recovery tests. Self-hosting and HTTPS do not alone provide end-to-end encryption. Clearly distinguish server-readable mode and encrypted-by-default new conversations. Do not invent cryptography or advertise unverified protection.

### Design direction

A quiet three-pane desktop layout (conversation list, chat, optional contextual details) becomes a single-pane mobile layout. Focus on readable message bubbles, subtle motion, keyboard navigation, visible focus, reduced-motion support, smooth scrolling, attachment previews, and clear sending/reconnecting/failed states. Keep external runtime assets optional.

## Proposed milestones

1. **Foundation:** repository conventions, CI, application shell, embed pipeline, database migrations, setup, authentication and responsive design system.
2. **Messaging:** persistent direct/group chats, WebSocket events, permissions, history, delivery state, reconnect and deduplication.
3. **Everyday experience:** attachments and voice notes, search, reactions, replies, profile controls, PWA installation, offline outbox and notifications.
4. **Self-hosting and release:** admin controls, retention, backup/restore, Docker and Linux releases, Caddy example and security/integration testing.
5. **End-to-end encryption:** encrypted-by-default new direct and group conversations using standard JOSE primitives; see the security limits below. Other advanced features are outside the approved scope.

References: [Next.js static exports](https://nextjs.org/docs/app/guides/static-exports) · [Caddy reverse proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy) · [PWA installation](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Making_PWAs_installable).

## License

MIT. See [LICENSE](LICENSE).

## Development preview: build and run

The v0.6.1 implementation includes owner setup, invite-only accounts, password
hashing, cookie sessions, direct and group text messaging, conversation-scoped
permissions, durable SQLite history, idempotent send retry, WebSocket sync,
unread counts, read indicators based on recipient read cursors, replies, editing,
deleting for everyone, six reactions, in-chat message search, group member
management and a responsive bilingual light/dark interface. Group admins can
add/remove members; new members can read earlier group history. A single check
means stored by the server, not delivery to a device; a double check means all
current other members have marked that message as read. Deleted messages retain
a tombstone and retry fingerprint, and old backups may retain previous content.
The PWA includes public-shell caching, per-account IndexedDB draft and pending-send persistence, authenticated file/image messages (12 MiB each), voice notes recorded locally before explicit sending, recipient-scoped downloads, upload progress, editable name/bio, and opt-in content-free browser notifications while the app is open. The local outbox remains on the device until sent or explicitly discarded; deliberate sign-out clears it, while expired sessions preserve it for the same account to sign in again. Fetched chat history and attachments are not cached by the service worker. Presence, typing, forwarding and resumable uploads are available; background push while fully closed and larger upload limits remain future work.

Attachment data is stored transactionally in the persistent SQLite database for this small-server preview. Limits: 12 MiB per file, 1 GiB per uploader and 4 GiB total live attachment bytes; three simultaneous attachment operations are allowed. The old pages of the database/WAL and backups can retain deleted bytes. The authenticated attachment endpoint never renders active file types inline. Browser voice recording requires an HTTPS origin (or localhost), microphone permission and a supported MediaRecorder audio format. The app does not record without an explicit user action.

Upgrading from v0.1.0, v0.2.0, v0.3.0 or v0.4.0 creates additional tables without changing existing
message IDs, users or sessions. Back up the SQLite database consistently before
upgrading (stop the service or use SQLite’s backup API; do not copy a live
WAL database in isolation).

**Local development only** (Go 1.26+ and Node.js 24):
```sh
make build
export GOCHAT_ORIGIN=http://localhost:8080
export GOCHAT_INSECURE_DEV=true
export GOCHAT_SETUP_TOKEN="$(openssl rand -hex 32)"
printf 'Setup token: %s\n' "$GOCHAT_SETUP_TOKEN"
./dist/gochat
```
Open http://localhost:8080 and use the one-time setup token to create the owner.
Passwords require at least twelve characters. The owner can create a
single-use invitation for other users. Keep the token and data directory private.

**HTTPS self-hosting (deployment template, not yet production certified):**
```sh
export GOCHAT_ORIGIN=https://chat.example.com
export GOCHAT_SETUP_TOKEN="$(openssl rand -hex 32)"
printf 'Setup token: %s\n' "$GOCHAT_SETUP_TOKEN"
docker compose -f deploy/compose.yaml up -d --build
```
Replace the example domain in the Caddy configuration with your own HTTPS
origin and use your existing Caddy reverse proxy. Keep the backend bound to
localhost at the host. For a binary installation, set GOCHAT_DATA_DIR to a
directory accessible only to the non-root GoChat service account and use
secure cookies (the default). Node is not required at runtime. Remove the
setup token from runtime configuration after owner creation; it cannot be
used to create a second owner. Secure your backups; ordinary chats remain readable by the server.

Run `make test` to build the static UI and execute the backend checks.


## Owner administration and operator maintenance (v0.4)

The owner-only Server administration console shows aggregate server health,
accounts, active sessions, invitation status, storage policy, verified local
backups and an audit log. Disable/re-enable members or revoke all of a member's
sessions without removing their account or historical messages. Only unused
invitations can be revoked; existing invite secrets are never displayed again.
The console does not expose private chat message contents.

The attachment size limit remains 12 MiB. The owner can change per-uploader
and total live attachment/ciphertext-byte quotas (initially 1 GiB and 4 GiB). Lowering
quotas does not delete existing files. Database files and backups have
additional storage overhead. Retention is disabled by default and requires
explicit confirmation to enable. A positive retention policy (7–3650 days)
clears up to 500 eligible messages each hour, or immediately on a confirmed
admin action, leaving tombstones, timestamps and idempotency fingerprints.
It does not erase older backups or guarantee physical erasure of SQLite pages.

The backup console creates up to ten verified local SQLite snapshots in
`GOCHAT_DATA_DIR/backups/` (mode 0700 directory, 0600 files). Use secure
operator access to copy them off the server; the web API does not expose
database dumps. Backup generation is asynchronous and validates SQLite
integrity, schema and foreign keys before publishing the snapshot. An
operator may create a separate backup online using the same snapshot method:

```sh
GOCHAT_DATA_DIR=/var/lib/gochat gochat backup --out /secure/backup/gochat.sqlite
gochat verify-backup --from /secure/backup/gochat.sqlite
```

To restore, stop every GoChat process using that data directory and run:

```sh
GOCHAT_DATA_DIR=/var/lib/gochat gochat restore --from /secure/backup/gochat.sqlite --confirm
```

The service locks its data directory so restore cannot replace a live database.
Restore verifies the snapshot, retains a verified pre-restore snapshot, and
invalidates all restored sessions and unused invitations. Restart GoChat with
the same persistent data directory after restoring. A backup may contain
password hashes and all readable messages: keep it private and encrypted at
rest. Copying a live SQLite database without its WAL is not a valid backup.
The snapshot destination must support atomic hard-link creation (normal
Linux server filesystems do). A consistent backup is verified in the tests.

## Independent releases and native deployment

The tagged release workflow builds the exact tagged Next.js export into Linux
amd64/arm64 and Windows amd64 Go executables, tests the source, and creates a
**draft prerelease** with checksums for maintainer review. No production SSH
key or domain is kept in the public repository. Existing CI also exercises
real browser flows and a Docker build. Start with `deploy/systemd/gochat.service`
and `deploy/systemd/gochat.env.example` for a native Linux installation, and
the Caddy example for HTTPS. The systemd template uses DynamicUser and keeps
data separate from the executable. For an existing compatible v0.4+ native
service, `deploy/upgrade-linux.sh` verifies a new binary's checksum, takes a
consistent backup while stopped, replaces only the GoChat executable, checks
health, and rolls back the executable if startup fails. Supply the actual
internal health URL and data directory if you customized the unit.

The release remains a preview. New conversations are encrypted by default in secure browser contexts; encryption is not independently audited.


## Encrypted conversations (v1.8 preview)

On HTTPS (or trustworthy loopback), the browser automatically generates and
registers the first-ever cryptographic device during password sign-in or
account creation. The password is not retained for enrollment. Existing or
revoked registrations are never silently replaced. If a browser with an
existing session lacks keys, open the encryption setup button and confirm the
account password once; additional devices and replacements still require
explicit password confirmation. Advanced sign-in options permit deferring
automatic key creation to use the optional local encrypted recovery mechanism.

New direct/group conversations default to encryption. In the default new-room
mode, a previously unseen peer's initial active device roster may be pinned together
provisionally for convenient first contact. The app always labels this identity
as **not independently verified**: a compromised directory/server at first
contact could substitute a key. Each pin binds the account, device ID and exact
fingerprint; it is stored locally, not inferred from the server at each send.
After initial contact, an additional, changed, revoked/replacement device or previously forgotten
verification requires independent fingerprint confirmation; missing active
devices block sending. There is no plaintext fallback. Compare fingerprints
through a trusted independent channel for strong identity assurance. The
advanced new-chat option requires independent verification of every recipient
from the start; existing strict encrypted conversations retain their policy.
If an earlier strict direct chat blocks a first message, **Use automatic
first-contact chat** opens a separately keyed chat only after confirmation;
old messages and strict policy are unchanged. The chat list distinguishes strict chats. Existing browser sessions
without keys can use one password-confirmed **Enable encrypted messaging** action.
Use Security to optionally show your own public QR code, scan the recipient's
trusted QR using the camera or a local photo, and explicitly confirm independent
comparison. QR parsing and generation happen on-device; the QR binds server
origin, account, device and fingerprint (no password or private keys).

Ordinary conversations and prior server-readable messages are not migrated,
rewritten, or advertised as encrypted. The ordinary-chat banner offers
**Start encrypted chat**, which starts a separate encrypted conversation with
the same active members; old history remains readable in its original chat.
An ordinary new chat is an explicit choice with a visible server-readable
warning; remote HTTP cannot use WebCrypto and requires that explicit ordinary
choice rather than silently downgrading an encrypted chat. Polls and scheduled
messages remain ordinary-chat features and do not send plaintext from encrypted
rooms.

The browser generates non-extractable P-256 signing and encryption keys through
WebCrypto and keeps them in local IndexedDB. Public keys are registered on the
server. A signed ES256 (JWS) payload binds the message to its conversation,
sender, device, client message ID and reply, and is encrypted using General
JWE A256GCM with ECDH-ES+A256KW wrapping for each active recipient device.
The server stores ciphertext and message metadata, validates the recipient
roster and serves encrypted content only to authorized members. Decryption,
signature verification and attachment reconstruction happen in the browser.
See [RFC 7515](https://www.rfc-editor.org/rfc/rfc7515),
[RFC 7516](https://www.rfc-editor.org/rfc/rfc7516),
[RFC 7518](https://www.rfc-editor.org/rfc/rfc7518) and
[RFC 7638](https://www.rfc-editor.org/rfc/rfc7638).

**Limits and threat model:** this is an experimental messaging design using
standard libraries, not an independently reviewed protocol or a Signal-grade
ratchet. It provides no forward secrecy, post-compromise security or
post-quantum protection. A compromised device or server that modifies the
JavaScript it serves can defeat protection; HTTPS and trusted software are
still required. The server sees identities, membership, timestamps, message
sizes and delivery/read metadata. Device loss or clearing browser storage can
make old messages unreadable; there is no server key escrow. Optional password-protected local recovery files are available only when creating keys with explicit recovery opt-in. New devices
and newly added group members receive future messages only; revoked devices
cannot receive future messages but already decrypted content cannot be recalled.
Encrypted text/file/voice content (6 MiB maximum original file size) is sealed
before transmission; encrypted drafts are not persisted, and queued encrypted
messages contain only ciphertext. Server-side search, message editing and
reactions are disabled for encrypted conversations; replies, deletion and
read status are supported. Deletion or retention cannot erase previously
downloaded content or older backups. Back up the server database, but do not
assume those backups restore local private keys.

## Multiplayer games (v0.6 preview)

The game's controller icon in a conversation opens a seven-game catalog. Invite
other conversation members, choose seats, and start when each invited player
accepts. All participants can close and reopen the same game later; committed
moves, invitations, scores and game state are preserved in SQLite, updated
through the existing real-time notification channel, and protected by
conversation membership and invitation checks. Only the server determines
legal moves, turns, dice and shuffled cards. No stakes, payments, betting or
external services are involved. Game state is server-managed, including in
encrypted chats; it is not E2EE. Only invited players can submit moves;
spectating is opt-in for current conversation members and excludes private hands and legal actions; there is no public leaderboard.

| Game | Players | Rules |
| --- | --- | --- |
| Tic-tac-toe | 2 | Three in a row wins; a full grid without a line draws. |
| Connect Four | 2 | Drop one disc into a non-full column; four horizontally, vertically or diagonally wins. |
| Backgammon | 2 | Standard 15 checkers, opening roll-off, legal dice usage including maximum possible moves and higher die when only one can play, bar priority, hits, doubles, bearing off and automatic passes; single game with no doubling cube. |
| Hokm | 4 | Fixed opposite-seat partnerships (1+3 vs 2+4), hakim picks trump after five cards, follow suit, highest trump/led suit wins, first seven tricks wins the hand; 7–0 kot scores two for hakim team or three for opponents, regular hand scores one, first team to seven points wins. Losing hakim passes clockwise. |
| Snakes and ladders | 2–5 | Server dice, fixed snakes/ladder board, exact roll to square 100 wins; overshoot stays in place, no extra turn on six. |
| Haft Khabis | 2–5 | Seven-card hands, match rank or suit, seven stacks +2, ace skips, ten reverses (two players skips), jack chooses suit, drawing (one or accumulated penalty) ends turn; first empty hand wins. Recycle old discards but keep the top. |
| Texas Hold’em Poker | 2–5 | Server-dealt private and community cards, fixed blinds, legal turn actions, showdown, split and side pots; virtual play points only. |

Cards are visible only to the requesting player; the server knows hands and
deck. Games are not part of message-retention policy; the UI lists up to 100
recent games per player and caps open invitations/matches at 20 per player.
Resignation ends a two-player match or awards the opposing Hokm team, and
cancels a multi-player snakes or Haft match. Removed/disabled participants lose
access and other players may cancel the match.

### Private discovery (v0.6.1)
Only the server owner can browse or search the account directory by name or username. Ordinary members can find a person only by their complete, case-sensitive unique user ID (copy it in Settings). Creating private/group conversations and adding new group members uses the same server-side rule; existing participants remain visible within their conversations. Share your ID only with people you wish to contact.

Conversation discovery and history are paginated in 100-item windows, with
server-side chat filtering and explicit older/newer navigation. Only the open
conversation fetches messages; encrypted message bodies are fetched and
decrypted near the visible scroll region (large encrypted attachments still
require an explicit action). The seven games use server-authoritative moves with
interactive boards, animated dice/tokens, and touch- and keyboard-accessible
card/board controls. Mobile chat height follows the visual viewport.

## Completely offline Linux installation (v0.6.2)

Download or transfer the **single executable** for your server's architecture
(`gochat-v1.11.0-linux-amd64.run` for standard 64-bit x86 servers, or
`gochat-v1.11.0-linux-arm64.run` for ARM64). Verify it against the release's
`SHA256SUMS`. There is no Docker, Node.js, Go compiler, external database, package
manager, mirror, CDN, or Internet requirement on the destination server. SQLite,
the static frontend, icons, fonts, and installer are built into this executable.
Linux with systemd is required only for system service installation.

```sh
chmod +x gochat-v1.11.0-linux-amd64.run
sudo ./gochat-v1.11.0-linux-amd64.run install
```

The installer proposes the detected server IP and port 8080, asks you to
explicitly accept HTTP if selected, creates a restricted systemd service and
private configuration, initializes its database, starts it, checks health, and
prints the setup URL and first-owner token. Don't share the token. No firewall,
DNS, Caddy, existing service, or external database is modified.

For a non-interactive private HTTP installation:

```sh
sudo ./gochat-v1.11.0-linux-amd64.run install --yes --origin http://192.168.1.10:8080
```

**HTTPS is optional.** HTTP exposes credentials and messages on the network; use
it only on a trusted private network. Browser E2EE, voice capture and installable
PWA require a secure context (HTTPS or localhost). The remote HTTP UI warns
users and disables those unavailable features; normal messaging, files, games
and accounts still work. No encrypted conversation is silently downgraded.
If you already have Caddy or another HTTPS proxy, use
`--origin https://chat.example.com` (defaults to backend 127.0.0.1:8080).
The installer does not change the proxy. For native TLS with an existing
certificate/key, use `--origin https://chat.example.com --tls-cert fullchain.pem --tls-key privkey.pem`.
No external CA is contacted. Supply a certificate trusted by users' devices;
valid public certificates and renewal require advance provisioning.

No root or systemd? Run in the foreground with
`./gochat-v1.11.0-linux-amd64.run run --origin http://localhost:8080 --data-dir ./data`.
You can specify a private LAN address instead. The process prints its setup
token; the same data directory persists accounts and chats.

Offline updates for installer-managed services:
```sh
sudo ./gochat-new-version-linux-amd64.run upgrade
```
This stops only GoChat briefly, verifies a SQLite snapshot and previous
executable backup under `/var/backups/gochat`, preserves configuration,
atomically replaces the binary, and restores the previous binary if startup
fails. It refuses to overwrite a manually installed service or downgrade.
Existing manually managed deployments keep their original deployment procedure.
Use `gochat status`, `gochat version`, `gochat licenses` or the existing backup
and restore commands when needed.

### Delete a conversation
Use the conversation's delete control and choose **Delete for me only** or,
for a direct conversation, **Delete for both of us**. The first hides the
conversation and makes its previous messages and attachments unavailable to
your account without affecting the other participants. New messages can make
the conversation visible again, starting after the cleared history. The second
permanently deletes the live server-held direct conversation, including its
messages, attachments and game rooms for both participants, after explicit
confirmation; a new conversation can still be started. Group conversations
only allow clearing your own history. Existing downloads, screenshots, local
offline copies and older backups cannot be remotely erased.

## GoChat v0.6.3: games, media, presence, and app updates

- Games now offer an immersive full-viewport mode with portrait and landscape
  layouts, visible current-turn indicators, tactile board/card controls,
  animations for moves and dice, and reduced-motion support. Texas Hold'em
  Poker supports two to five players with private hole cards, common cards,
  blinds, checks/calls/raises/folds, all-ins, side pots, split pots, showdown and
  rotating dealers. It is a bounded tournament (200 play points, 5/10 blinds,
  up to 12 hands or elimination) with **nonredeemable points only**: no money,
  purchases, deposits, cashout or prizes. Haft Khabis and Snakes & Ladders also
  support two to five players; existing two- and four-player rules are preserved.
- New game invitations are persistent inline conversation events. Invited
  participants can open the exact room and accept or decline; other group
  members see only generic invitation metadata. Game invitation metadata and
  gameplay are server-managed, even in an encrypted conversation. Older game
  rooms remain accessible in the Games list; no synthetic historical invitation
  messages are backfilled.
- Presence is based on current authenticated WebSocket connections. A direct
  chat displays its peer's status, and a group displays the online count and a
  scoped member list. Multiple devices count as one user. Ordinary users still
  cannot browse other accounts; presence is limited to shared conversations.
- Supported images open in an in-chat viewer. Browser-supported video and audio
  attachments play inside the conversation with native controls, authenticated
  downloads and byte-range delivery. Voice notes are encoded as mono PCM WAV for
  cross-browser compatibility; existing older recordings retain their original
  format and may need downloading if a receiving browser lacks its codec.
  Encrypted attachments are decrypted locally before playback. Recording still
  requires a secure browser context (HTTPS or localhost) and microphone permission.
- Settings now display the installed web-app version and currently reachable
  server version. When the deployed version changes, GoChat offers an explicit
  update/reload action, including activation of a waiting service worker. It
  does not wipe local chat drafts, the outbox or encryption keys. It pauses
  updates while a recording/upload or an unsaved secure draft is active. When
  offline, server version status is unknown, not falsely reported current.

## GoChat v0.7.0: offline reliability

- Account-scoped durable outbox, transient automatic retries with bounded backoff, and immediate reconnect when the browser returns online. Deliberate logout clears local drafts and pending messages; expired sessions retain them for the same account to sign in again.
- Attachments and encrypted envelopes over 512 KiB use authenticated 512 KiB checkpoints with SHA-256 verification. Checkpoints survive server restart, expire after 24 hours, and do not appear in chat until canonical validation/commit. Retrying a completed upload returns the original message.
- Sent (stored), delivered (recipient clients acknowledged receipt), and read (recipient clients marked visible) are distinct. Group checks mean all current recipients.
- Ordinary chat data and drafts are server/device-readable; no private history is cached for anonymous offline reload. Encrypted messages must be sealed with a live verified device roster before going into the outbox; already sealed ciphertext can retry offline and never falls back to plaintext.

## GoChat v0.8.0: messaging experience

Forward text and files to an existing conversation with a clear forwarded
label. A forwarded message is a new copy, not a link exposing the original
chat. Encrypted messages can be forwarded only after local decryption, to a
verified encrypted destination, and are sealed again on the sending device.
Direct participants and group admins can pin up to 20 messages; cleared or
deleted history is never revealed by the pin list. Typing indicators are
short-lived in-memory status, not transmitted drafts. Jump directly to an
unread, pinned, replied-to or search-result message, with bounded history.

## GoChat v0.9.0: privacy and security

Active session controls show coarse device/browser labels and timestamps;
revoke a single other session or all other sessions. Session identifiers are
not authentication tokens. Invitations are single-use and expire after an
owner-selected 1–168 hours. New encrypted-device enrollment and revocation
require the account password; renaming a device never changes its keys or
fingerprint. Scoped rate limits protect authenticated actions and login and
reauthentication attempts. See [SECURITY.md](SECURITY.md) for the threat model
and preview limitations. Project-owned tests are **not an independent audit**.

## GoChat v1.0.0: self-hosting experience

- Verified automatic SQLite snapshots are enabled daily by default (first run
  due after 24 hours), configurable or disabled in Server administration →
  Backups. Retention keeps seven automatic snapshots by default and never
  deletes manual or upgrade snapshots. A failed snapshot does not purge the
  previous backups; insufficient free disk is reported and retried.
- The admin panel reports uptime, local disk availability, Go heap memory,
  active WebSocket connections, backup storage and schedule. Verify an existing
  local backup from the panel without downloading its private contents.
- Offline installer upgrades retain the old binary and a verified snapshot.
  From v1.0, a successful installer-managed upgrade records integrity hashes
  and supports `sudo /usr/local/lib/gochat/gochat rollback`. This restores the
  previous verified binary (after snapshotting the current database), **not**
  old chat data. Explicit database restore remains a separate operation.
- Offline packages remain single binaries with embedded Next.js and SQLite,
  with no Docker, Node, package mirrors or external database required.


## GoChat v1.1.0: social games

- Create one rematch invitation from a finished game, preserving the roster
  and team order. Simultaneous rematch clicks resolve to the same invitation.
- Game creators may explicitly allow current chat members to watch. Spectator
  access is read-only, scoped to the chat, and may be revoked; private hands,
  undealt cards and legal moves are never sent to spectators.
- Personal per-game win/draw/loss totals, your-turn badges and optional generic
  game browser notifications when the page is hidden. No global user rankings.
- Public game tables, responsive portrait/landscape layouts, turn emphasis
  and result transitions respect reduced-motion preferences. All game points
  remain virtual with no money, wagers, prizes or redeemability.

## GoChat v1.2.0: data saver and interrupted connections
- Settings → **Data saver** offers Automatic, Always on, or Off. Automatic uses available browser network hints and smoothed chat-sync latency, not a speed test. The status indicator distinguishes disconnected/slow/connected; real-time chat events still sync, with fewer background polls and no typing traffic in data-saver mode.
- Chat lists use scoped conditional HTTP requests; unchanged lists return no body. The latest message page syncs only new records while the conversation revision is unchanged; edits, deletion, old-page navigation and large backlogs use a fresh bounded page.
- Incoming images/audio/video load on demand in data-saver mode. Large encrypted messages also wait for opening; the sender's photo/voice optimization is performed locally before encryption. Compatible static JPEG/PNG/WebP images can be downscaled and recompressed, and the built-in PCM WAV voice capture can be downsampled. Each eligible attachment shows the original and smaller option if optimization helped. Animated images, unsupported formats, videos and arbitrary documents retain their bytes. Both the 12 MiB ordinary and 6 MiB encrypted file limits still apply.
- Authenticated attachments and encrypted envelopes support byte ranges and stable ETags. The in-app download can pause/resume from received bytes, and large encrypted envelope transfers retry interrupted bytes before authenticated local decryption. Partial bytes are held only in tab memory; reload, leaving the chat or sign-out discards them. Authorization and cleared-history checks apply to every range request and no private media is cached by the service worker.

## GoChat v1.3.0: chat organization, scheduling and polls

- Create named personal folders, archive conversations, and filter the chat list without hiding or changing messages for anyone else.
- Choose all-message, mentions-only, or muted browser notifications per conversation. Ordinary-chat mentions use exact current-member usernames; the member picker never searches the global directory.
- Schedule text messages in ordinary chats for automatic server delivery, even when the browser is closed; cancel any queued message from the same chat.
- Create ordinary-chat polls, vote or withdraw, and optionally close a poll. Vote totals are anonymous to participants; messages cannot silently change their poll question or choices after publishing.
- Search encrypted text or attachment names **only within the current page's already-decrypted messages**, in browser memory. No encrypted query or cleartext index goes to the server or disk. Scheduling and polls are explicitly unavailable in encrypted chats.

[Messaging organization guide (English / فارسی)](docs/MESSAGING-ORGANIZATION.md)


## GoChat v1.4.0: private and group calls

- Explicit voice/video call invitations, up to four current chat members, with audio-only fallback, mute/camera controls, and screen sharing where supported.
- Responsive independent call panel; switching chats does not end a call. Incoming invitations never activate media devices.
- Ephemeral authenticated signaling through the embedded Go server, WebRTC media; optional operator-configured STUN/TURN without mandatory third-party services. A relay may be needed across different NATs. Existing message encryption is separate; call signaling is not device-verified E2EE.
- [Call setup, network requirements, and limitations](docs/CALLS.md).


## GoChat v1.5.0: device verification and encrypted identity recovery

- Bind verified device keys to the peer account, require independent fingerprint comparison, refuse duplicate keys at new enrollment, and bind newly signed messages to their intended recipient audience. Existing legacy messages remain readable; previously unbound peer verification pins must be explicitly reverified.
- Optional locally encrypted device identity backup at enrollment and validated local restoration, with no passphrase or private key uploaded. Current non-extractable device keys cannot retroactively be exported. A recovery file is sensitive and can enable historical decryption if compromised.
- [Security v1.5 threat model, recovery and protocol qualification plan](docs/security-v15.md). This is compatible JOSE hardening, **not** a forward-secure protocol implementation or independent audit.


## GoChat v1.6.0: safety, moderation and disaster recovery

- Explicit metadata-only user reports with owner review, direct-account blocking and unblocking, unified personal notification preferences. Existing direct history and shared groups remain; blocked direct calls, polls and scheduled delivery stop without automatic replay after unblock.
- Per-user quota overrides, bounded server performance trends, and verified backup-restore rehearsals in isolated copies. Rehearsals do not change the live database; actual restoration is an explicit operator action.
- [Safety, quota, moderation and recovery guide](docs/v16-safety-and-recovery.md).


## GoChat v1.7.0: 17 interactive multiplayer games

Ten new games: Chess, Checkers, Battleship, Dots & Boxes, Ludo, Dominoes, Persian Scattergories (اسم فامیل), Mafia, Pictionary and Quiz Battle. Native responsive portrait/landscape boards, drag or pointer controls where appropriate, keyboard access, reduced motion, real authoritative game rules and private game information. The original seven games remain available.

Chat-member-only matchmaking, opt-in 2/4/8-seat single-elimination tournaments for eligible two-player games, consent-based chat leaderboards, and reconnect-safe bracket state. Tournament spectators and ordinary rematches are disabled, direct contact restrictions remain authoritative, and no global user directory or monetary stakes are introduced.

See [Extended games and competition](docs/GAMES-EXTENDED.md) for rules and scope.


## GoChat v1.8.0: a quieter, safer chat experience

- Streamlined chat header and composer, preserved scroll anchors during incoming updates, compact app-version notices, accessible utility menus, and short-landscape layout fixes.
- Default encrypted new conversations with automatic first-device provisioning and provisional first-contact trust. Existing server-readable history stays intact; explicit trust verification remains necessary for stronger identity assurance and changed devices.
- Explicit microphone permission, camera-denied voice fallback, bounded ICE reconnection, and an operator-controlled TURN option with time-limited credentials. [See the calls guide](docs/CALLS.md).
- Dismissible browser notification opt-in after sign-in; generic alerts while GoChat is open.

## GoChat v1.8.1: simple encrypted first contact

- Automatically start encrypted messaging with a previously unseen contact’s initial active devices. Old strict direct chats stay separate, and changes still require verification.
- A one-password setup for existing sessions and optional local QR-code identity verification (camera or photo), without uploading secrets or downgrading encrypted messages.

## GoChat v1.9.0: the game arena redesign

- Original illustrations and materials for all 17 games, improved tabletop layouts and card artwork, split short-landscape game controls, responsive portrait/desktop, named seat indicators and category browsing.
- Server-confirmed movement, keyboard cell/column navigation, connection-safe gameplay, compact party-game scores and server-authorized deadline transitions. No new external graphics services or monetary wagers.
- [Game quality audit and repeatable checks](docs/GAMES-QUALITY.md).


## GoChat v1.10.0: optional built-in call relay

Calls can connect through the same Go binary on networks where direct
peer-to-peer media fails. Enable `GOCHAT_RELAY_IP` with a reachable IPv4
address and open the configured TURN client port (default 3478 UDP/TCP).
The closed relay forwards only between authenticated participants in one
active call, not arbitrary services. The existing external TURN
configuration remains supported. See [call setup](docs/CALLS.md) for
requirements, limits and troubleshooting.


## GoChat v1.11.0: account workspace and private contacts

Settings are grouped into a responsive profile, preferences, privacy/security,
app and owner administration workspace. Sharing your exact contact ID as a
QR code makes starting an encrypted conversation easier: import the code
from a photo in New chat, select the result, then create the conversation.
This does not grant automatic access to any chat or verify a device identity.
