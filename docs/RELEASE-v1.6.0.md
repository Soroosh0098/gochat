# GoChat v1.6.0 (development prerelease)

- Consent-based, metadata-only reports and an owner moderation queue; no silent encrypted plaintext disclosure.
- Direct-account blocking and unblocking, unified personal notification modes, scope checks for new calls, polls and games, and held scheduled drafts that never silently replay after unblock. Existing shared-group membership and direct history remain.
- Per-account storage quota overrides within the server limit and bounded health/performance metrics.
- Verified, isolated restore rehearsals and explicit operator recovery instructions. A rehearsal preserves the live database and sessions; actual restore is a separate operator-initiated action.
- Existing v1.5 device verification/key recovery, v1.4 calls, messaging, and offline single-binary architecture remain.

See the [safety and recovery guide](v16-safety-and-recovery.md). Independent encryption audit and a production forward-secret protocol remain outstanding. Production health is verified separately.
