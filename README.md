# GoChat

A modern, open-source, self-hosted messenger for individuals, families, and teams. One Go server serves an embedded Next.js frontend and the messaging API.

> **Status: planning.** The product direction below is a proposal, not a list of implemented or production-ready features.

## Product vision

- Fast, approachable, mobile-first chat with light, dark and system themes.
- Persian (RTL) and English (LTR), including mixed-direction chat content.
- Installable progressive web app (PWA), with graceful behavior on unreliable connections.
- Simple deployment and control over where accounts, conversations and files are stored.

## Proposed features

| Area | Initial release | Later |
| --- | --- | --- |
| Accounts | Invite-only registration, usernames, profiles, device/session management, block and report | Optional public registration, MFA/passkeys, SSO |
| Conversations | Direct and group chats, admin/member permissions, invites, unread counts, mute, pin and archive | Channels, threads, polls, message scheduling |
| Messages | Text, emoji, replies, reactions, editing/deletion, forwarding, delivery/read state, typing/presence, search, attachments, images and voice notes | Stickers, disappearing messages |
| Reliability | Reconnect and catch-up, persistent drafts, queued sends with idempotent retry, pagination, upload progress and clear failure states | Resumable uploads and richer offline functionality |
| Notifications | In-app notifications, browser notifications where supported, optional push with privacy-conscious previews | Per-chat and device notification schedules |
| Administration | First-run setup, user management, invite controls, quotas, moderation, retention, health, backup and restore | Advanced observability, integrations and multi-instance scaling |
| Privacy | HTTPS, access control scoped to every conversation and attachment, session revocation, secure configuration, no mandatory telemetry | End-to-end encryption using a reviewed protocol, subject to security design and verification |
| Calls | Not part of initial release | WebRTC audio/video and optional self-hosted TURN |

## Proposed architecture

- **Backend:** Go modular monolith, versioned HTTP/JSON API and authenticated WebSocket connections for real-time updates. Persist messages before acknowledgement; use durable event cursors and stable client message IDs for retries.
- **Frontend:** Next.js, React, TypeScript, Tailwind CSS and accessible components. Static export (`output: "export"`) is built into the Go executable with `go:embed`. A fixed chat route with client-side conversation selection avoids build-time dependence on user conversation IDs. No Node.js process in production.
- **Storage:** SQLite in WAL mode for a simple single-instance deployment; PostgreSQL as a potential larger-deployment option. Attachments are stored outside the executable, behind authenticated access, in a persistent local volume; optional object storage later. Separate durable configuration, database and uploads from the executable for safe upgrades and backups.
- **Deployment:** Caddy reverse proxy with HTTPS and WebSocket support, a Docker image or Linux executable with a systemd service. Use environment-based configuration, a non-root service and a persistent data directory. No hardcoded domains, credentials or keys. Health/readiness endpoints and release checks.
- **PWA:** Local fonts, icons and static assets; app manifest, installation instructions and service worker with versioned application-shell caching. Do not cache authenticated response bodies or attachments by default. Offline drafts/outbox, explicit sync and cleanup on logout. Push is optional and depends on browser/platform delivery services.
- **Security:** Argon2id password hashing, secure session cookies, CSRF and WebSocket origin checks, rate limits, permission checks, upload validation/quotas and backup recovery tests. Self-hosting and HTTPS do not alone provide end-to-end encryption. Clearly distinguish server-readable mode and future E2EE; define encryption and key management before finalizing message schemas. Do not invent cryptography or advertise unverified protection.

### Design direction

A quiet three-pane desktop layout (conversation list, chat, optional contextual details) becomes a single-pane mobile layout. Focus on readable message bubbles, subtle motion, keyboard navigation, visible focus, reduced-motion support, smooth scrolling, attachment previews, and clear sending/reconnecting/failed states. Keep external runtime assets optional.

## Proposed milestones

1. **Foundation:** repository conventions, CI, application shell, embed pipeline, database migrations, setup, authentication and responsive design system.
2. **Messaging:** persistent direct/group chats, WebSocket events, permissions, history, delivery state, reconnect and deduplication.
3. **Everyday experience:** attachments and voice notes, search, reactions, replies, profile controls, PWA installation, offline outbox and notifications.
4. **Self-hosting and release:** admin controls, retention, backup/restore, Docker and Linux releases, Caddy example and security/integration testing.
5. **Advanced capabilities:** privacy protocol integration, audio/video, channels, bots/API and scaling after the core is stable.

References: [Next.js static exports](https://nextjs.org/docs/app/guides/static-exports) · [Caddy reverse proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy) · [PWA installation](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Making_PWAs_installable).

## License

MIT. See [LICENSE](LICENSE).
