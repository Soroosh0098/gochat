# Game quality and playability programme (GoChat 1.9)

## What was assessed

Every one of the 17 games was opened in an authenticated, disposable multiplayer instance at 1440 × 900 desktop, 390 × 844 phone portrait and 844 × 390 phone landscape (51 initial screenshots). The original rule engines and tests were read before making presentation changes. The main observed problems were duplicated headers/seat lists, long scrolling panels on short landscape screens, undersized game controls and cards, generic catalog icons, and missing clear feedback when connectivity interrupted a move. On the baseline, the short-landscape chess, checkers, Battleship, Dots and Boxes and Ludo boards extended far beyond the available screen height. Quiz and Scattergories displayed multiple score panels above their primary action.

## Quality criteria

1. Legality stays server-authoritative, including private cards, roles and fleets. No local optimistic game result, silent failed-move replay, or hidden-data leaks to spectators.
2. Full-screen primary controls and boards should fit landscape. Complex answer forms and logs may scroll intentionally; never crop interactive targets or create horizontal page overflow. Keep actions reachable with touch, keyboard and reduced motion.
3. Original on-device vector art, readable shapes/colors, lightweight material shading and purposeful move animation. No copying commercial artwork, no external CDN dependencies, no audio downloads or paid game assets.
4. A move has a clear pending/accepted state. A transient failure keeps the last board visible but pauses actions until a fresh authoritative state arrives. Explicit authorization denial clears the board. Time-limited party stages advance only after the server offers the deadline action; no automatic private answers, guessing, choices or unbounded retry.
5. Actual playability is tested with separate authenticated browsers, max-player configurations, reconnects, and real legal moves. Browser emulation is not a physical-device hardware/performance certification.

## Game-by-game treatment

| Game | Art direction and playable change | Rules/qualification to preserve |
|---|---|---|
| Tic-tac-toe | Raised wood squares, original layered X/O tokens, keyboard arrow navigation with legal-cell focus | Three in a row; complete draw/win through human browsers |
| Connect Four | Deep blue physical rack, inset holes, raised colored discs and preview, arrow-key column focus | Gravity and four in a row; server-correct arrival and reload |
| Backgammon | Walnut-style table depth, tactile checkers and legible dice, clear turn/connection state | Bar priority, hit, bearing off, both dice/max legal moves, higher die rule; casual single game, no doubling stakes |
| Hokm | Full four-seat trick arrangement with public played cards, original pip/court art, scalable hand and visible trump | Partnerships, follow suit, choice of trump, scoring and privacy; 13-card hand reachable on phone/desktop |
| Snakes & Ladders | Illustrated heads, scaled curved snakes, rotated ladder rails/rungs, token walks each square and follows true curved/linear link | Exact finish, server die and no movement on overshoot; reconnect snapshots do not reenact missed moves |
| Haft Khabis | Actual pip layouts and original mirrored court art; readable deck, draw pile and hand with tactile highlights | 7 stacking, skips/reverse/J suit, legal draws, private hands; up to five players |
| Texas Hold'em | Felt material, chip stacks and desktop seated table, numbered cards, responsive mobile action bar | Existing nonredeemable points only; blinds, all-ins, side pots, split pots and folds; no money or prizes |
| Chess | Original vector pieces with ivory/ebony gradients, physical board and full square landscape fit | Existing castling, promotion, en passant, draw claims, repetition, 50/75 move rules, checkmate; preserved engine |
| Checkers | Layered discs and complete landscape board, side capture controls | Existing mandatory capture, continuous jump, kinging and selected variant draws |
| Battleship | Textured ocean, joined tapered hull segments, impact marks, landscape fleet/target tabs | Private placement, actual legal fire, hit/miss/sunk and spectator projection |
| Dots & Boxes | Paper/material board and raised dots; full landscape lattice and named scores | Claim edges, completed box and extra turn, max four players |
| Ludo | Tactile colored pawns, compact scoreboard, full landscape board and real step-by-step track animation from server-confirmed consecutive move | Safe squares, capture, exact home, no local forged dice or illegal moves |
| Dominoes | Ivory tiles on warm felt, side-by-side landscape chain/actions, names, readable hand | Connect matching ends, draw/pass, round scoring and private hands; keep chain auto-scroll |
| Mafia | Atmospheric night city and seat highlights, no duplicate roster above play | Preserve private night actions, role visibility and simultaneous voting; no leaked choices |
| Pictionary | Paper/canvas, tactile tools, compact roster and visible guess entry; server expiry skips a timed-out drawing round | Bounded drawing strokes, private prompt, server-scored guessing |
| Quiz | Question and choices first, collapsible scores, prominent timer; deadline reveal/advance after server authorization | Simultaneous answers remain private until reveal; no automatic answer selection |
| Scattergories | Inputs and lock action first, compact letter/challenge card, collapsible scores and timed server-authorized stage transitions | Persian-only normalized submissions, majority disputes and scoring; never auto-fill answers |

## Research references

- The [FIDE Laws of Chess](https://handbook.fide.com/chapter/E012023) are a reference for the existing rule checks, not a claim of tournament certification.
- The [US Backgammon Federation basics](https://usbgf.org/backgammon-basics-how-to-play/) explain legal movement and open points. GoChat intentionally continues the casual no-doubling variant.
- [WCAG 2.2](https://www.w3.org/TR/WCAG22/) provides keyboard/focus, target sizing and motion guidance. Board details may be dense on small displays, so the adjacent move/input controls remain available.

## Repeatable checks

- `go test ./internal/games ./internal/app` and the existing multi-browser game, competition, invitation and spectator suites.
- `tests/game_quality_smoke.py` covers original artwork, real keyboard move, network recovery without losing the board, clearing on authorization failure, and a real server-authorized deadline reveal.
- `tests/game_visual_audit.py` opens all 17 games, checks 3 viewport sizes and visible short-landscape physical boards, saves screenshots/metrics to `VISUAL_OUTPUT` on disposable localhost. It intentionally respects the normal registration limiter. The visual review is separate from functional and security checks.
