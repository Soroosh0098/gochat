# GoChat v1.8.1 (development prerelease)

- Default encrypted chats accept the initial active roster of an unseen contact together. Once a contact has been seen, changed and newly enrolled devices remain blocked until independently verified; forgotten pins cannot be silently recreated.
- Direct chat creation respects first-contact versus strict verification. An earlier strict conversation is not automatically downgraded or deleted; a separate default chat is available after confirmation. Strict conversations are clearly labeled in the chat list.
- One-password setup for an existing browser session, with technical details under Security. Independently compare public fingerprints or use local QR generation and camera/photo scanning. The QR binds server origin, account, device, and exact fingerprint. No automatic independent-verification claim, no plaintext fallback.
- No database reset, external verification service, or Node runtime needed. Existing messages and keys are preserved. Browser encryption remains a preview, not independently audited.
