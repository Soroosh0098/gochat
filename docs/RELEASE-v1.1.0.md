# GoChat v1.1.0 (development prerelease)

A self-hosted messenger with an embedded Next.js frontend and SQLite database.
No Docker, Node.js, Go compiler, external database, package mirrors or
internet connection is required to install the Linux executable on a target
server.

### What's new since v0.6.3
- **Offline reliability:** durable send outbox, automatic reconnect/retry,
  512 KiB authenticated resumable transfers with checked SHA-256 integrity,
  and sent/delivered/read receipts.
- **Messaging:** forward text and files, re-seal encrypted forwards only to
  verified encrypted conversations, pins, scoped ephemeral typing, and jump
  from unread, replied, pinned, and search results.
- **Security:** session list and per-session revocation, custom 1–168 hour
  single-use invitation expiry, password-confirmed device enrollment and
  revocation, rename devices, scoped rate limiting and vulnerability checks.
- **Administration:** automatic verified daily backups (configurable,
  seven by default), safe auto-only retention, health/storage metrics,
  verified backups and an offline installer rollback preserving live data.
- **Social games:** direct rematches, opt-in current-chat spectators whose
  view excludes private hands and moves, own game statistics and game turn
  alerts with responsive board layout and reduced-motion support.

### Offline install
Download the Linux AMD64 or ARM64 `.run` file and `SHA256SUMS`; match the
architecture with `uname -m`. Verify and run:

```bash
sha256sum --ignore-missing -c SHA256SUMS
chmod +x gochat-v1.1.0-linux-amd64.run
sudo ./gochat-v1.1.0-linux-amd64.run install
```

For an existing systemd installer-managed installation, use the new binary's
`upgrade` command, which backs up before replacing the old executable. Manual
rollback is available after successful v1.0+ installer upgrades. See INSTALL
guides in English/Persian. Windows ZIP contains a portable executable.

### Security and compatibility
Development prerelease, not an independently audited end-to-end encryption
protocol. Ordinary chats are server-readable. Verify fingerprints independently
for opt-in encrypted chats; no forward secrecy, post-compromise security,
key transparency or key recovery. Remote HTTP is allowed explicitly for
trusted private networks but lacks transport encryption and secure browser
features. Games are server-managed and points have no monetary value.
