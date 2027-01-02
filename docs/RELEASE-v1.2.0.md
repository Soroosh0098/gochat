# GoChat v1.2.0 (development prerelease)

Designed to reduce bandwidth use on slow or intermittent connections.

- Auto, always-on and off data saver settings with a connection-quality indicator.
- Conditional, authenticated chat metadata and incremental message synchronization; edits and deletions still refresh a bounded history page.
- Local image and built-in PCM voice optimization, with the original-file option preserved. Animated images, videos, documents and unsupported formats are not silently altered.
- On-demand image and media loading in data-saver mode. Unnecessary typing and background polling are reduced.
- Authenticated byte-range downloads, with pause/resume and ciphertext retry before local authentication and decryption. Partial bytes remain in tab memory and are discarded on reload or leaving the chat.
- Existing history limits, privacy boundaries, single executable, SQLite, HTTPS options and offline installation remain.

Independent encryption audit remains outstanding. WebCrypto, microphone capture and PWA installation require a secure browser context. Production availability is verified separately from release publication.

See the [installation guide](INSTALL.en.md) or [راهنمای نصب فارسی](INSTALL.fa.md).
