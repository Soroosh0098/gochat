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
organization. An optional GoChat-only relay is bundled with the binary; no external runtime is required.

### Simplest option: GoChat-only embedded relay (v1.10)

For a normal self-hosted IPv4 server, this is the easiest offline setup. It
runs inside the Go process; there is no separate package, database, Docker
container, public STUN service, or new Caddy HTTP route. It is off by default.
Existing external coturn configurations continue to work unchanged.

In the protected GoChat environment (normally `/etc/gochat/gochat.env`), set:

```ini
GOCHAT_RELAY_IP=YOUR_REACHABLE_SERVER_IPV4
# Optional, if public IP is translated by NAT:
# GOCHAT_RELAY_BIND_IP=YOUR_SERVER_LOCAL_IPV4
# In a container, an explicit 0.0.0.0 bind is also supported.
# Optional: GOCHAT_RELAY_PORT=3478
```

Replace the placeholder with the actual address. The bind IP defaults to the
advertised address; it must exist on the server, or be explicitly set to
0.0.0.0 (all local IPv4 interfaces). An IPv4 address reachable by
both clients is required. Allow inbound **3478/UDP and 3478/TCP** (or the
configured port), and forward both to the local bind IP if behind NAT. The
embedded relay is designed for GoChat alone: the relay-to-relay media path
stays inside the server and its allocations bind only to loopback. Do not
open the local allocation-port range 49160–49259 on the public firewall.
There is no TURN/TLS listener in this mode. If the required port is blocked,
use an appropriately configured external TURN/TLS service below.

Remove external `GOCHAT_ICE_SERVERS` and `GOCHAT_TURN_SECRET` from the process
environment before enabling this mode; mixing two modes fails explicitly
rather than leaking credentials or accidentally routing through an
unconfigured relay. Restart GoChat through your established service
procedure. The server confirms that the listeners were opened; this does not
test Internet routing. A literal address is used so the installer does not
need DNS or Internet access. The relay is usable on a reachable private LAN
as well. HTTPS (or trustworthy browser localhost) remains mandatory for
browser media capture, not for installing GoChat.

The relay uses Pion TURN. It issues temporary credentials scoped to a joined
participant and active call, rejects unknown, expired and revoked participants,
and only transfers packets between active allocations of different
participants in the **same call**. Even an authenticated participant cannot
use it to contact an arbitrary Internet or local service. Media allocations
are IPv4/UDP only (client transport can be UDP or TCP); the server limits
concurrent allocations, per-participant allocations, TCP connections, idle
connections and packet bandwidth. These are resource safeguards, not
protection against every possible denial-of-service attack. The relay forwards
DTLS/SRTP media unchanged; it does not decrypt the audio/video. Direct ICE
paths are still available and preferable where they work. The exact selected
path is shown in the remote participant tile when browser stats support it.
No candidate IP addresses are included in that UI.

The relay has been tested with genuine TURN client allocations over UDP and
TCP, including same-call bidirectional forwarding, cross-call isolation and
revocation. Test from two real networks before relying on your deployment;
firewalls, routing and captive proxies remain outside GoChat's control.

### Recommended: authenticated, self-hosted coturn

If both parties can see an invitation but the call never connects, your
problem may be the media path, not the Caddy HTTPS reverse proxy. GoChat
signaling already travels through the browser's HTTPS connection; STUN/TURN
uses separate listeners. You can run [coturn](https://github.com/coturn/coturn)
on the same server or a separate host reachable by both users. Use a
dedicated relay hostname resolving directly to its public IP (not an HTTP
proxy or CDN-proxied record). If that host is behind NAT, forward the relay's
UDP port range one-to-one and configure coturn's external IP mapping. The
example requires coturn to be installed; it is not part of the GoChat binary
or offline installer.

Generate a dedicated shared secret on the GoChat host using a CSPRNG, e.g.
`openssl rand -hex 32`. Put the same value in the protected coturn and
GoChat environment files; never publish or send the secret to a client.
Prefer coturn's TURN REST authentication to a permanent browser-visible
password. Example coturn configuration (typically `/etc/turnserver.conf`):

```ini
listening-port=3478
realm=relay.example.com
fingerprint
use-auth-secret
static-auth-secret=REPLACE-WITH-YOUR-RANDOM-SECRET
min-port=49160
max-port=49259
user-quota=12
total-quota=100
no-cli
no-multicast-peers
no-tls
no-dtls
# Do not permit relay access to internal services or cloud metadata.
denied-peer-ip=0.0.0.0-0.255.255.255
denied-peer-ip=10.0.0.0-10.255.255.255
denied-peer-ip=100.64.0.0-100.127.255.255
denied-peer-ip=127.0.0.0-127.255.255.255
denied-peer-ip=169.254.0.0-169.254.255.255
denied-peer-ip=172.16.0.0-172.31.255.255
denied-peer-ip=192.168.0.0-192.168.255.255
denied-peer-ip=fc00::-fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff
denied-peer-ip=fe80::-febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff
```

This example uses TURN over UDP and TCP, no anonymous allocations. Also
restrict relay egress with your host firewall to protect local and management
networks, including the relay host's own sensitive services; configure
interface/listener addresses to match your actual host. If behind NAT, use
coturn's `external-ip=PUBLIC_IP/PRIVATE_IP` setting and correct forwarded
ports. Do not copy placeholder values unchanged. Allow inbound **3478/UDP
and 3478/TCP** for client connections, and **49160–49259/UDP** for media
relay allocations (plus corresponding outbound traffic). For hosts where
UDP client transport is unavailable, TCP transport is useful; where it is
also blocked, enable TURN TLS with coturn's certificate and key, remove the
`no-tls` line, add a reachable **5349/TCP** listener, and obtain a trusted
certificate matching the relay hostname. TURN/TLS on remote TCP 443 requires
a separate IP/host if Caddy already occupies that port. Do not change
Caddy's HTTP configuration to proxy TURN. See the [official coturn example
configuration](https://github.com/coturn/coturn/blob/master/examples/etc/turnserver.conf)
for interface, certificate, quota and additional egress restrictions.

For an existing systemd service, update its actual protected environment
file (normally `/etc/gochat/gochat.env` for installer-managed services;
custom installations may differ). Use both UDP and TCP URLs so browsers
can choose a reachable path:

```ini
GOCHAT_TURN_SECRET=REPLACE-WITH-SAME-RANDOM-SECRET
GOCHAT_ICE_SERVERS='[{"urls":["stun:relay.example.com:3478"]},{"urls":["turn:relay.example.com:3478?transport=udp","turn:relay.example.com:3478?transport=tcp"]}]'
```

If TLS is configured, add `turns:relay.example.com:5349?transport=tcp` to the
TURN URL list. Restart coturn and GoChat through their normal service
management procedures after safely saving their configurations
(`systemctl restart coturn` and `systemctl restart gochat` on typical
systemd installations; existing calls end during a restart). Check both
service statuses and host/firewall listeners. Test a real call between
devices on different networks, e.g. home broadband and cellular. A relay
candidate and successful inbound audio are the practical checks; a
successful HTTP health check is not sufficient. In Chrome/Chromium
`chrome://webrtc-internals` can show the selected candidate pair and
inbound RTP counters. Do not share the detailed trace publicly because
it can contain IP addresses and credential metadata.

GoChat generates temporary TURN credentials only for the joined, bound
browser. Each user/call has a distinct username, valid no longer than the
call's maximum four-hour lifetime plus a ten-minute refresh margin.
The secret never appears in poll results. A participant can still see and
use their temporary TURN credential until it expires, so quotas, egress
firewall rules and secret rotation remain important. If multiple relay
hosts are listed using this mode they must share the same secret. The
traditional operator-provided static username/password also remains
supported if `GOCHAT_TURN_SECRET` is unset, but avoid long-lived browser
credentials where possible.

```ini
GOCHAT_ICE_SERVERS='[{"urls":["turn:relay.example.com:3478?transport=udp","turn:relay.example.com:3478?transport=tcp"],"username":"gochat-restricted","credential":"REPLACE-WITH-DEDICATED-RELAY-PASSWORD"}]'
```

The JSON is strictly validated at startup (max four entries, four URLs each;
STUN/TURN URI schemes only). The sample host is illustrative, not a working
relay. A TURN relay forwards media packets and consumes its own bandwidth;
it terminates neither endpoint's WebRTC DTLS/SRTP media encryption. DNS,
certificate, external routing and firewall for the operator's relay are
outside this implementation. Actual external relay connectivity still
requires a test on the operator's network.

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
Signal-grade or claim no IP metadata exposure. Message encryption remains a separate feature; new conversations default to it.

## Troubleshooting

- If the call button reports calls are unavailable, use HTTPS and a supported modern browser.
- Always click Voice/Video call or Accept before the browser requests the
  microphone. Incoming invitations never activate media. If permission was
  previously denied, the browser may refuse immediately without showing a
  new prompt. Open the site's permission controls (lock/settings icon in
  the browser address bar) and enable Microphone. Also check operating-system
  privacy settings and the default audio input. On iPhone, check Safari or
  the installed app's microphone settings as applicable. Reload and retry.
  GoChat reports blocked, missing and currently unavailable microphones
  separately. A camera refusal does not discard an already granted microphone.
- The active call reports whether a remote peer is connecting, reconnecting,
  connected, or failed. Temporary ICE failures attempt up to two bounded
  renegotiations; failures without configured TURN offer a specific server
  relay hint. They are not falsely reported as a successful media connection.
- If the call remains connecting across different networks, check whether
  both clients are reachable or configure a dedicated self-hosted STUN/TURN
  relay as described above.
- An active call may end if the browser goes into the background, the network
  changes, your session expires or the server restarts. No media is held for
  later delivery.
- A low-bandwidth connection can benefit from voice-only mode. Small group
  calls use a full peer mesh; media bandwidth increases with participants.

The WebRTC transport protects media, but calls do not use GoChat's
device-fingerprint verification protocol for encrypted messages. Message encryption still works independently.
