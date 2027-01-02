"use client";
import {
  useRef,
  useState,
  type KeyboardEvent,
  type CSSProperties,
} from "react";
import { Grid2X2, Trophy, Zap } from "lucide-react";
import "./dots-board.css";

type Action = {
  kind: string;
  from?: number;
  to?: number;
  card?: string;
  suit?: string;
};
type DotsView = {
  size: number;
  turn: number;
  edges: number[];
  boxes: number[];
  scores: number[];
  lastEdge: number;
  claimed?: number[];
  legal: Action[];
};
type Props = {
  view: DotsView;
  seat: number;
  lang: "en" | "fa";
  busy: boolean;
  move: (a: Action) => void;
  spectator?: boolean;
  names?:string[];
};

const copy = {
  en: {
    title: "Complete a box, score a point",
    hint: "Tap a line between two dots. Closing a box keeps your turn.",
    wait: "Waiting for the next player",
    turn: "Your turn",
    extra: "Box completed · extra turn",
    boxes: "Boxes claimed",
    player: "Player",
    you: "You",
    watch: "Spectator view",
    complete: "Board complete",
    winner: "Most boxes",
    tie: "Tie",
    open: "Available",
    draw: "Draw",
    horizontal: "horizontal",
    vertical: "vertical",
    edge: "edge",
    row: "row",
    col: "column",
    claimed: "Claimed by",
    board: "Dots and Boxes board",
    owner: "Owner",
    unavailable: "Unavailable",
    empty: "Waiting for board data",
  },
  fa: {
    title: "هر مربع کامل، یک امتیاز",
    hint: "روی خط بین دو نقطه بزنید؛ با کامل کردن مربع دوباره نوبت شماست.",
    wait: "منتظر نوبت بازیکن بعد",
    turn: "نوبت شما",
    extra: "مربع کامل شد · نوبت اضافه",
    boxes: "مربع‌های کامل",
    player: "بازیکن",
    you: "شما",
    watch: "حالت تماشا",
    complete: "صفحه کامل شد",
    winner: "بیشترین مربع",
    tie: "مساوی",
    open: "آزاد",
    draw: "رسم",
    horizontal: "افقی",
    vertical: "عمودی",
    edge: "خط",
    row: "ردیف",
    col: "ستون",
    claimed: "گرفته‌شده توسط",
    board: "صفحه نقطه و خط",
    owner: "مالک",
    unavailable: "غیرمجاز",
    empty: "در انتظار داده‌های صفحه",
  },
};
const dotsColors = ["#1877bb", "#a94c36", "#17836b", "#8459bb"];

export function DotsBoard({
  view,
  seat,
  busy,
  lang,
  move,
  spectator = false,
  names,
}: Props) {
  const t = copy[lang],
    size = view.size;
  const [focus, setFocus] = useState(0);
  const refs = useRef<Array<HTMLButtonElement | null>>([]);
  if (
    !size ||
    !view.edges?.length ||
    !view.boxes?.length ||
    !view.scores?.length
  )
    return <p>{t.empty}</p>;
  const half = size * (size + 1);
  const points = size * size;
  const count = view.scores.reduce((a, b) => a + b, 0);
  const terminal = view.turn < 0;
  const allowed = new Set(
    spectator || busy
      ? []
      : (view.legal ?? []).filter((a) => a.kind === "edge").map((a) => a.to),
  );
  const recent = new Set(view.claimed ?? []);
  const high = Math.max(...view.scores);
  const winners = view.scores
    .map((n, i) => (n === high ? i : -1))
    .filter((i) => i >= 0);
  const playerName = (p: number) =>
    !spectator && p === seat ? t.you : names?.[p]||`${t.player} ${p + 1}`;
  function edgePosition(edge: number) {
    if (edge < half) {
      return { x: (edge % size) * 2 + 1, y: Math.floor(edge / size) * 2 };
    }
    const offset = edge - half;
    return {
      x: (offset % (size + 1)) * 2,
      y: Math.floor(offset / (size + 1)) * 2 + 1,
    };
  }
  function keyboard(e: KeyboardEvent<HTMLButtonElement>, edge: number) {
    const current = edgePosition(edge);
    let next = -1;
    if (e.key === "Home") next = 0;
    else if (e.key === "End") next = view.edges.length - 1;
    else if (
      ["ArrowRight", "ArrowLeft", "ArrowDown", "ArrowUp"].includes(e.key)
    ) {
      let best = Infinity;
      for (let i = 0; i < view.edges.length; i++) {
        const pos = edgePosition(i),
          dx = pos.x - current.x,
          dy = pos.y - current.y;
        const forward =
          e.key === "ArrowRight"
            ? dx
            : e.key === "ArrowLeft"
              ? -dx
              : e.key === "ArrowDown"
                ? dy
                : -dy;
        const cross =
          e.key === "ArrowRight" || e.key === "ArrowLeft"
            ? Math.abs(dy)
            : Math.abs(dx);
        if (forward <= 0) continue;
        const distance = forward + 1.65 * cross;
        if (distance < best) {
          best = distance;
          next = i;
        }
      }
    } else return;
    e.preventDefault();
    if (next >= 0) refs.current[next]?.focus();
  }
  const dotTrack = "var(--dots-dot)";
  const boxTrack = "minmax(0, 1fr)";
  const tracks = Array.from({ length: 2 * size + 1 }, (_, i) =>
    i % 2 === 0 ? dotTrack : boxTrack,
  ).join(" ");
  const nodes = [];
  for (let r = 0; r <= 2 * size; r++) {
    for (let c = 0; c <= 2 * size; c++) {
      const key = r + ":" + c;
      if (r % 2 === 0 && c % 2 === 0) {
        nodes.push(
          <span className="dots-lattice-node" key={key} aria-hidden="true">
            <i />
          </span>,
        );
      } else if (r % 2 === 1 && c % 2 === 1) {
        const box = Math.floor(r / 2) * size + Math.floor(c / 2),
          owner = view.boxes[box];
        nodes.push(
          <div
            key={key}
            data-box={box}
            className={
              "dots-lattice-box" +
              (owner >= 0 ? " dots-box-owned" : "") +
              (recent.has(box) ? " dots-box-new" : "")
            }
            style={
              {
                "--dots-color": owner >= 0 ? dotsColors[owner] : "transparent",
              } as CSSProperties
            }
            aria-label={
              owner >= 0 ? `${t.owner}: ${playerName(owner)}` : t.open
            }
          >
            {owner >= 0 && <span aria-hidden="true">{owner + 1}</span>}
            {recent.has(box) && <i aria-hidden="true">+1</i>}
          </div>,
        );
      } else {
        const horizontal = r % 2 === 0;
        const row = Math.floor(r / 2),
          col = Math.floor(c / 2);
        const edge = horizontal
          ? row * size + col
          : half + row * (size + 1) + col;
        const owner = view.edges[edge],
          legal = allowed.has(edge);
        nodes.push(
          <button
            type="button"
            className={
              "dots-lattice-edge " +
              (horizontal ? "dots-horizontal" : "dots-vertical") +
              (owner >= 0 ? " dots-edge-owned" : "") +
              (legal ? " dots-edge-legal" : "") +
              (view.lastEdge === edge ? " dots-edge-last" : "")
            }
            data-edge={edge}
            key={key}
            ref={(el) => {
              refs.current[edge] = el;
            }}
            style={
              {
                "--dots-color":
                  owner >= 0
                    ? dotsColors[owner]
                    : (dotsColors[Math.max(0, seat)] ?? "var(--accent)"),
              } as CSSProperties
            }
            aria-label={`${horizontal ? t.horizontal : t.vertical} ${t.edge} · ${t.row} ${row + 1}, ${t.col} ${col + 1} · ${owner >= 0 ? t.claimed + " " + playerName(owner) : legal ? t.open : t.unavailable}`}
            aria-disabled={!legal}
            tabIndex={edge === focus ? 0 : -1}
            onFocus={() => setFocus(edge)}
            onKeyDown={(e) => keyboard(e, edge)}
            onClick={() => {
              if (legal) move({ kind: "edge", to: edge });
            }}
          >
            <span aria-hidden="true" />
          </button>,
        );
      }
    }
  }
  const turnText = terminal
    ? t.complete
    : spectator
      ? t.watch
      : view.turn === seat
        ? t.turn
        : t.wait;
  return (
    <div className="dots-arena">
      <div className="dots-heading">
        <i className="dots-mark">
          <Grid2X2 size={23} />
        </i>
        <div>
          <b>{t.title}</b>
          <small>
            {terminal
              ? winners.length === 1
                ? `${t.winner}: ${playerName(winners[0])}`
                : t.tie
              : t.hint}
          </small>
        </div>
        <strong className="dots-progress">
          {count}/{points}
        </strong>
      </div>
      <div className="dots-scores" aria-label={t.boxes}>
        {view.scores.map((score, p) => (
          <div
            key={p}
            className={
              "dots-score" +
              (view.turn === p ? " dots-playing" : "") +
              (terminal && winners.includes(p) ? " dots-score-winner" : "")
            }
            style={{ "--dots-color": dotsColors[p] } as CSSProperties}
          >
            <div className="dots-seat-badge">{p + 1}</div>
            <div>
              <b>{playerName(p)}</b>
              <small>{t.boxes}</small>
            </div>
            <strong>{score}</strong>
            {terminal && winners.includes(p) && <Trophy size={14} />}
          </div>
        ))}
      </div>
      <div
        className={
          "dots-turn-line" +
          (view.turn === seat && !spectator ? " dots-my-turn" : "")
        }
        role="status"
        aria-live="polite"
      >
        {recent.size > 0 && !terminal ? (
          <>
            <Zap size={15} />{" "}
            <span>
              {t.extra}
              {recent.size > 1 ? ` · +${recent.size}` : ""} ·{" "}
              {playerName(view.turn)}
            </span>
          </>
        ) : (
          <span>
            {turnText}
            {!terminal && (spectator || view.turn !== seat)
              ? ` · ${playerName(view.turn)}`
              : ""}
          </span>
        )}
      </div>
      <div
        className="dots-board"
        role="group"
        aria-label={t.board}
        dir="ltr"
        style={{ gridTemplateColumns: tracks, gridTemplateRows: tracks }}
      >
        {nodes}
      </div>
    </div>
  );
}
