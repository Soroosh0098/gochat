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
