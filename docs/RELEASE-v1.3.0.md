# GoChat v1.3.0 (development prerelease)

- Private personal chat folders and archive filters, with per-chat all-message, mentions-only and muted notification preferences.
- Member-scoped exact `@username` mentions and member picker in ordinary conversations. Generic notifications never reveal message text.
- Durable ordinary-chat scheduled text delivery, even with the browser closed, and cancellation before send. Bounded queue, idempotent retry and membership checks.
- Anonymous ordinary-chat polls, votes and withdrawal, creator close, protected edit and scope, and stable final results.
- Local-only search of already-decrypted messages on the currently opened encrypted page, with no plaintext server query or persistent index. Polls and scheduled messages are explicitly unavailable in encrypted chats rather than downgrading encryption.
- Existing single-binary offline installation and low-bandwidth features remain.

Read [Messaging organization](MESSAGING-ORGANIZATION.md) and [Installation](INSTALL.en.md). Independent encryption audit remains outstanding. Deployment verification is separate from release publication.
