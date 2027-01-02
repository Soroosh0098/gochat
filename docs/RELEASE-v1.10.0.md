# GoChat v1.10.0 — optional internal call relay

- Optional Pion TURN inside the single Go process. No separate daemon or
  Internet download is needed at install time. Default: disabled.
- Direct ICE still works, existing external TURN deployments are unchanged.
- Relay-only clients can use UDP or TCP transport. The relay itself forwards
  media only between the live, authorized TURN allocations of different
  participants in the same GoChat call; no arbitrary peer proxy.
- Expiring credential checks, room isolation, loopback-only allocations,
  allocation and connection quotas and per-allocation bandwidth limits.
- Call tiles show whether the browser's selected candidate pair is direct or
  relayed, when verified by local WebRTC statistics.
- Configuration: [CALLS.md](CALLS.md). No user data migration is needed.
  HTTPS remains necessary for browser capture except on trustworthy localhost.

## Verification

Go tests exercise real Pion TURN UDP and TCP client traffic, wrong credentials,
cross-call and arbitrary service isolation, revoked participants, and bounded
allocations. Browser CI exercises the existing direct call and a relay-only
audio/video connection with actual inbound RTP. Testing the exact network
paths of a deployed server remains an operator step. The feature is not an
independent security audit or a promise to traverse every firewall.
