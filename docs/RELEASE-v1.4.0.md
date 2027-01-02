# GoChat v1.4.0 (development prerelease)

- Private and small-group voice/video calls with up to four current members, explicit invitation and acceptance, camera/microphone controls, and audio-only fallback.
- Screen sharing where the browser supports it, independent responsive call panel, and no automatic media activation for incoming invitations.
- Ephemeral, scoped authenticated signaling on the embedded Go server, direct WebRTC media, and optional operator-controlled STUN/TURN configuration. No mandatory external runtime or provider.
- Strict CI browser test requires genuine inbound audio/video RTP. Actual external relay and physical-device chooser behavior require representative device/network testing.
- Existing message encryption is separate from call signaling; there is no independent security audit or device-verified call signaling claim. HTTPS or trustworthy localhost required for media device APIs.

Read [Calls](CALLS.md) for setup and limitations; [Install](INSTALL.en.md) for offline installation. Production health is verified separately.
