# GoChat roadmap

Sequential milestones, with regression tests and production deployment gates.
Each implementation is tracked independently of deployment and external security review. See the release notes for v1.1.0 and SECURITY.md for known limitations.

- v0.7: durable account-scoped outbox; automatic backoff/reconnect; authenticated resumable transfers and distinct sent/delivered/read receipts.
- v0.8: refine existing reply, edit, reaction and search flows; add explicit forwarding, pins, scoped typing status and unread navigation.
- v0.9: strengthen session and device management, rate limits, invitation lifecycle, security test coverage and threat-model documentation. An independent external security audit is not equivalent to project-owned tests and remains an external prerequisite to any audited claim.
- v1.0: scheduled verified backups, safe documented upgrades and rollback, admin health/storage reporting, production packages and offline installation.
- v1.1: rematch, authorized spectators with redacted hidden information, statistics, game notifications and responsive animation refinements.

No production account or real chat data is needed for regression tests. All
deployment steps must preserve existing chats and encryption key compatibility.

## Next milestones (v1.2–v1.7)

- **v1.2 — Low bandwidth:** adaptive local media optimization with an original-file option, resumable downloads, incremental synchronization, and connection status. No unrequested media downloads or decrypted-history caching.
- **v1.3 — Messaging:** scheduled messages, polls, mentions, folders and archived conversations, per-chat notifications, local encrypted-message search.
- **v1.4 — Calls:** private/group voice and video, screen sharing, audio-only fallback, administrator-configurable self-hosted relay. No mandatory external signaling provider.
- **v1.5 — Security:** review established forward-secure encryption approaches, strengthen verification and optional encrypted recovery, document residual risks; obtain independent external review before describing encryption as audited.
- **v1.6 — Administration:** moderation, storage quotas, user reporting, metrics and disaster-recovery tests; respect encrypted-chat privacy.
- **v1.7 — Games:** Chess, Checkers, Battleship, Dots and Boxes, Ludo, Dominoes, Persian Scattergories, Mafia, Pictionary, Quiz Battle, friend-scoped matchmaking and competition, reconnect-safe authoritative game state and rich accessible portrait/landscape interaction. No real-money gaming.

Each version is tested, released and deployed in sequence. Do not mark the
next phase complete before its own checks and production health pass.
