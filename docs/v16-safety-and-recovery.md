# Safety, administrative moderation and recovery (v1.6)

## User safety

- Notification mode is account-specific and uses the same existing chat
  preference (all messages, mentions only, or muted). Changing the mode in
  the safety panel preserves folder and archive settings. Muted chats do not
  produce message or game alerts; mentions-only excludes game alerts.
  Messages, unread counts, and synchronization continue.
- Block is explicit and applies to **direct** contact in both directions,
  across ordinary and encrypted direct chats: new sends, file commits, typing,
  polls/votes, game invitations/moves, and new WebRTC calls are refused.
  Direct presence is hidden. Existing direct calls lose server signaling,
  and honest clients close peer connections at their next poll. The server
  cannot remotely shut down an independently maintained direct P2P session
  between modified/malicious clients. Common groups retain their membership,
  calls, and messages. Existing history is not deleted. A blocked direct
  chat remains available for reading and unblocking. Settings lists blocked
  users. Pending scheduled messages in either direction are held as private
  drafts, **not sent automatically even after unblocking**. Each sender may
  cancel a held draft and deliberately create a new schedule.
- Users can report a selected member or message with an explicit category
  and confirmation. Reports contain only account identifiers, the conversation
  and message identifiers, an encrypted flag, category, status and timestamps.
  No message bodies, thumbnails, attachment payloads, ciphertext, or keys are
  attached. A report of an encrypted message does **not** make its plaintext
  visible to the owner.

## Owner review

The moderation queue is owner-only. Review, resolve, dismiss or reopen a report
with explicit confirmation and an audit record. These status changes never
disable an account, delete messages, or create blocks. Separately confirmed
account suspension revokes sessions through the existing owner controls.

Each account may have an explicit file quota (minimum 12 MiB) or inherit the
global default. The separate server aggregate quota still applies. Lowering a
quota does not remove existing payloads. Normal and encrypted attachment
commits use the same effective account quota, including resumable uploads.

The overview displays bounded aggregate performance/storage observations
(sampled roughly every five minutes and retained for approximately 24 hours).
No user, route, message or network identifiers are stored. A request currently
in progress appears in a later sample. These aggregates are not an uptime
guarantee or a remote monitoring service.

## Rehearse a restore before touching live data

From the owner Backups panel, select **Rehearse restore** on a verified snapshot.
The server copies the snapshot into a mode-0700 disposable temporary directory,
runs the existing offline restore path and current schema migrations, verifies
SQLite integrity and foreign keys, confirms restored sessions and unused
invitations were invalidated and restored scheduled drafts were held (not
replayed), then removes the disposable database. Only counts
are returned. The live instance keeps running and is not modified. Rehearsal
needs temporary disk space (three times snapshot size plus a safety margin).
For very large databases or a slower server, run the CLI directly:

```bash
gochat verify-backup --from /secure/location/snapshot.sqlite
gochat restore-dry-run --from /secure/location/snapshot.sqlite
```

The snapshot can contain private conversation data. Keep it within secure
operator-controlled storage; no web download or live restore endpoint is
provided.

## Actual recovery (operator only; expressly destructive to newer live state)

1. Arrange downtime and warn users: restoring an older snapshot rolls back
   every change made after the snapshot (including recent messages, account
   settings, and reports). Confirm the exact source file and target data
   directory. Verify and rehearse the snapshot first.
2. Stop GoChat and confirm that no other process is using the data directory.
   For an installer-managed service:
   ```bash
   sudo systemctl stop gochat
   sudo systemctl is-active gochat
   ```
3. Make an independently verified copy of current data to a secure location
   with enough free space:
   ```bash
   sudo /usr/local/lib/gochat/gochat backup --data-dir /var/lib/gochat --out /secure/location/before-recovery.sqlite
   ```
4. Only after explicit operator confirmation run:
   ```bash
   sudo /usr/local/lib/gochat/gochat restore --data-dir /var/lib/gochat --from /secure/location/snapshot.sqlite --confirm
   ```
   The command requires exclusive data-directory ownership, verifies the
   snapshot, stages the data in a new file, invalidates restored sessions and
   unused invitations, and writes a verified **before-restore** snapshot before
   atomically replacing the database.
5. Start GoChat, check the service and /healthz, sign in again, and verify
   representative account/chat metadata without exposing private content:
   ```bash
   sudo systemctl start gochat
   sudo systemctl status gochat --no-pager
   curl -fsS http://127.0.0.1:8080/healthz
   ```
   Use the configured listen port and HTTPS endpoint, not the example port, as
   appropriate. Do not remove the prior verified snapshot until recovery is
   confirmed. If recovery is incorrect, repeat stop/verify/rehearse/restore
   using the retained pre-restore snapshot; restoration again invalidates
   sessions and unused invitations.
