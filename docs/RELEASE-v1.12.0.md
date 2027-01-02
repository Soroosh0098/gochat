# GoChat v1.12.0 candidate — mandatory encrypted messaging

This candidate changes the write policy, not past history. New messages and
attachments in direct and group conversations must be sealed on the sending
browser. The server rejects plaintext message creation, edits, and upload
continuation in protected rooms. An older client must update; no plaintext
fallback is provided. Existing ordinary conversations are upgraded in place
and historical text/files remain explicitly marked as server-readable. Existing
strict verification rooms retain strict verification, with an explicit separate
automatic room option. A fresh password login provisions an additional browser
without a second prompt, subject to device limits; a revoked or conflicting
local identity is not silently replaced.

Default rooms provisionally pin newly observed active device keys (including
a user's additional browsers). Existing changed/blocked pins are never
replaced; optional independent verification and strict rooms remain available.
Automatic trust relies on the authenticated directory and cannot prove a peer's
identity against a compromised server. There is no claim of independent audit,
forward secrecy, post-compromise security or post-quantum protection in the
current JOSE message format.

Remote ordinary HTTP cannot provide WebCrypto. Use HTTPS (or trustworthy
localhost for testing); the offline installer is still independent of package
mirrors and external service dependencies. No old message content is re-encrypted
on the server. Legacy scheduled plaintext drafts are held, never automatically
delivered, and may be reviewed/canceled. New plaintext-only scheduling and
poll creation cannot be offered without a separate ciphertext-aware design.
Game events and call/signaling metadata are not encrypted chat message content.

## Update and reliability fixes

Ciphertext reads that temporarily contend for the server crypto slots retry
automatically with bounded backoff; authentication and key failures are not
bypassed. An encrypted draft in another conversation no longer disables the
PWA update button. Updating asks for explicit confirmation before discarding
unsent encrypted drafts or attachments, checks that the outbox is durable,
and leaves stored messages, session and encryption identity intact. Actual
in-flight operations still prevent a reload, with a concrete explanation.

## Stronger protocol qualification

The follow-on design should qualify a maintained implementation of MLS
([RFC 9420](https://www.rfc-editor.org/rfc/rfc9420.html)) for both direct and
group chats, with browser-compatible WebAssembly or another supported
implementation, not a home-grown ratchet. See [existing qualification plan](security-v15.md).
Require deterministic epoch/commit ordering, replay/fork defenses, secure local
state storage, real forward-secrecy and post-compromise tests, authenticated
multi-device membership, migration with a clearly separate epoch and no
silent downgrade, cross-browser compatibility, upstream provenance and an
independent application security review. Encrypting newly sent content does
not render old plaintext backups or previously compromised endpoints safe.

This candidate is not ready to publish until the mandatory policy and existing
feature regression suites pass; it does not implement MLS yet.
