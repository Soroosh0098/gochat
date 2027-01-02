# Private and group calls

GoChat supports one-to-one and small group voice/video calls with microphone,
camera and screen-sharing controls. A call requires an explicit user action;
incoming invitations never turn on devices. Choose the phone button in the
conversation header, select voice or video, then wait for the other person to
accept. Video falls back to voice if the camera cannot be opened, and you can
later turn the camera on. Use the call toolbar to mute, stop video, share the
screen or hang up. Minimize to continue using chat while a call is active.

Calls are available in conversations with two to four enabled members.
GoChat does not provide a public dialing directory, call links or call
recording. Calls have a four-hour maximum and ring for up to 45 seconds.
Calls and membership-related signaling are ephemeral; they are not saved
in the GoChat database.

## Optional self-hosted ICE relay

By default `GOCHAT_ICE_SERVERS` is unset/empty, so the browser uses its own
local candidates with no third-party STUN/TURN request. LAN or otherwise
directly reachable peers can connect without Internet access. Different NATs,
firewalls, or client isolation may prevent direct connectivity. In that case
operate your own STUN/TURN service, or use one explicitly approved by your
organization. No relay server is bundled with GoChat.

For an existing systemd service, update its protected environment file with
an example like the following, replacing the host and dedicated relay
credentials. The installer-managed service normally uses
`/etc/gochat/gochat.env`; manually deployed services should use their
existing environment file. Do not copy real credentials to a public repo.

```ini
GOCHAT_ICE_SERVERS='[{"urls":["stun:relay.example.com:3478"]},{"urls":["turn:relay.example.com:3478?transport=udp","turns:relay.example.com:5349?transport=tcp"],"username":"gochat-restricted","credential":"REPLACE-WITH-DEDICATED-RELAY-PASSWORD"}]'
```

The JSON is strictly validated at server startup (max four entries, four
URLs each; STUN/TURN URI schemes only). The sample host is illustrative, not
a working relay. Credentials are only returned to the joined, bound browser;
a participant necessarily sees their ICE credentials, so restrict relay
permissions, quotas and usage, and rotate dedicated credentials. Do not use
administrator credentials or expose an unrestricted TURN relay. A TURN
relay forwards media packets and consumes its own bandwidth; it terminates
neither endpoint's WebRTC DTLS/SRTP media encryption. DNS, certificate,
external routing and firewall for the operator's relay are outside this
implementation. Relay connectivity has not been tested with a live external
STUN/TURN server.

HTTPS (or trustworthy browser localhost) is required for media-device APIs.
Ordinary remote HTTP cannot be used for calls. Modern browser support is
required; screen sharing is available only where `getDisplayMedia` is
supported, explicit audio/video capture permission is mandatory, and browser/
OS background suspension can interrupt sessions. Selecting video with an
unavailable camera attempts an audio-only fallback before creating/accepting
a call. Camera can be enabled later. Screen sharing is explicit and outgoing
screen video replaces camera video; stopping sharing never starts the camera
automatically. No screen audio, call recording, PSTN dialing, background
push ringing, paid infrastructure, SFU, large conference, or server-side
media mixing is included. WebRTC has standard DTLS/SRTP protected media;
the signaling server sees offer/answer, connection metadata and participant
IDs. Signaling is not device-verified end-to-end encryption and the call
protocol has not been independently audited. Do not market calls as
Signal-grade or claim no IP metadata exposure. Existing opt-in message
encryption remains separate and unchanged.

## Troubleshooting

- If the call button is disabled, use HTTPS and a supported modern browser.
- If the webcam or microphone is unavailable, check explicit browser and
  operating-system permissions, then try voice mode.
- If the call remains connecting across different networks, check whether
  both clients are reachable or configure a dedicated self-hosted STUN/TURN
  relay as described above.
- An active call may end if the browser goes into the background, the network
  changes, your session expires or the server restarts. No media is held for
  later delivery.
- A low-bandwidth connection can benefit from voice-only mode. Small group
  calls use a full peer mesh; media bandwidth increases with participants.

The WebRTC transport protects media, but calls do not use GoChat's
device-fingerprint verification protocol for encrypted messages. Existing
message encryption still works independently.
