# GoChat v1.5.0 (development prerelease)

- Hardened independent device/account fingerprint verification; explicit re-verification of legacy unbound pins, duplicate public-key registration rejection, and signed recipient-audience binding for new encrypted messages.
- Optional locally passphrase-encrypted identity backup at enrollment and validated local restoration. Browser-held private keys and backup passphrases are never sent to the server. Existing non-extractable identity keys cannot be exported retroactively; recovery is optional and its risks are documented.
- Backwards-compatible legacy message decryption and selected-page local encrypted search. Existing chat and call features remain.
- Dedicated real-browser recovery, legacy-message, tamper, wrong-scope, and revocation tests.

This is not an independent security audit or deployed forward-secret protocol. See the [security threat model and staged MLS qualification plan](security-v15.md) for remaining limitations and test gates. The release preserves the existing compatible JOSE protocol until a vetted protocol is fully qualified. Production health is verified separately.
