# Extended games and competition (v1.7)
The original seven games remain supported. Ten additional independent engines are
registered and expose the same authenticated chat-scoped invitations/reconnect
API. No external runtime resources or real money are involved.

| Game | Players | Notes |
|---|---:|---|
| Chess | 2 | Legal move checks, castling, promotion, en passant, checkmate/draw |
| Checkers | 2 | Mandatory capture, multiple jumps, kings |
| Battleship | 2 | Private fleet placement, simultaneous readiness, aimed shots |
| Dots & Boxes | 2–4 | Claim edges, close boxes, retain turn on capture |
| Ludo | 2–4 | Server dice, home lanes, safe squares, captures |
| Dominoes | 2–4 | Private hand, shared chain, draw/pass, round scores |
| Mafia | 6–12 | Private roles, simultaneous night choices, discussion and vote |
| Pictionary | 3–10 | Bounded drawing strokes, bilingual secret prompts, guesses |
| Quiz | 2–8 | Timed simultaneous responses and server-scored rounds |
| Scattergories | 2–8 | Persian letters and categories, submissions, disputes, scoring |

Game invitation labels and desktop/mobile immersive boards are bilingual.
The server owns move validation and random events. A stale revision is rejected,
not auto-replayed. Where a same-round/phase simultaneous submission conflicts, the
UI can offer a deliberate retry after refreshing; a changed phase or no longer
legal action is not automatically sent. Reconnecting fetches authoritative room
state. Only the room creator can opt in to chat-member spectators, who cannot move. Spectator responses
are explicitly allowlisted: no private hands, unrevealed fleets, secret prompts,
private role/choice data, individual quiz answers or submitted category words.
Public discussion/incorrect guesses are user-authored public in-game data.
Timed games require an eligible participant's advance/reveal action at deadline,
rather than a server timer that could run while all participants disconnect.

Run the server against a disposable data directory and run
`tests/games_v17_smoke.py` with `GOCHAT_TEST_URL`,
`GOCHAT_TEST_SETUP_TOKEN` and optional `CHROMIUM_PATH`. The test intentionally
waits out the normal registration rate limit before creating 13 accounts.


## Chat-only competition

Eligible two-player games can be matched among current members of the selected chat. Queue entries are explicit, expire after 15 minutes, and produce a normal invitation; joining a queue never accepts a match automatically.

Single-elimination tournaments support two, four or eight seats. Each invitee accepts explicitly, then the tournament brackets use the same authoritative game engines and revision-checked game results. Draw replays are bounded; unresolved tied matches terminate without arbitrary winners. Open a competition panel again after reconnecting to resume the current bracket. Spectators and ordinary rematches are disabled for bracket matches.

Leaderboard sharing is opt-in per participant, scoped to the current chat, and can be withdrawn. This is not a global player directory and tournament wins have no monetary value, stakes or redeemable rewards. New direct competitions and score sharing respect existing direct-contact blocks. Shared-group participation follows the existing safety policy.
