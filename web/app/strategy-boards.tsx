"use client";
import "./strategy-board.css";
import {
  useEffect,
  useId,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type PointerEvent,
} from "react";

type Lang = "en" | "fa";
type Action = {
  kind: string;
  from?: number;
  to?: number;
  card?: string;
  suit?: string;
};
type StrategyView = {
  board?: number[];
  turn: number;
  legal?: Action[];
  ply?: number;
  lastFrom?: number;
  lastTo?: number;
  lastCard?: string;
  lastCaptured?: number;
  forcedFrom?: number;
  winner?: number;
  reason?: string;
  drawOffer?: number;
  inCheck?: boolean;
  kingSquare?: number;
  halfmove?: number;
  fullmove?: number;
  quietPlies?: number;
  repetitions?: number;
  captured?: number[][] | number[];
};
type Props = {
  view: StrategyView;
  seat: number;
  lang: Lang;
  busy: boolean;
  move: (a: Action) => void;
  spectator?: boolean;
};
const copy = {
  en: {
    white: "White",
    black: "Black",
    red: "Red",
    ivory: "Ivory",
    turn: "to move",
    board: "Game board",
    square: "square",
    empty: "empty",
    pawn: "Pawn",
    knight: "Knight",
    bishop: "Bishop",
    rook: "Rook",
    queen: "Queen",
    king: "King",
    man: "Man",
    available: "legal destination",
    selected: "selected",
    capture: "Capture",
    captured: "Captured",
    check: "Check",
    move: "Move",
    choose:
      "Choose a piece, then a highlighted square. Drag or use arrow keys and Enter.",
    forced: "Capture is mandatory; continue with the same piece.",
    jump: "Capture is mandatory",
    watching: "Spectator · board is read-only",
    promotion: "Choose promotion",
    chooseAction: "Choose action",
    play: "Play move",
    cancel: "Cancel",
    offer: "Offer draw",
    accept: "Accept draw",
    decline: "Decline draw",
    claim: "Claim draw",
    claimAfter: "Claim draw with this move",
    offered: "Draw offered · waiting for your opponent",
    offeredToYou: "Your opponent offers a draw",
    repetitions: "Repetitions",
    halfMoves: "Half-moves without pawn move or capture",
    quiet: "Quiet king-only turns",
    checkmate: "Checkmate",
    stalemate: "Stalemate",
    insufficient_material: "Insufficient mating material",
    fivefold_repetition: "Fivefold repetition",
    seventy_five_moves: "75-move rule",
    claimed_draw: "Draw claimed",
    agreed_draw: "Draw agreed",
    threefold_repetition: "Threefold repetition",
    forty_moves: "40 moves each without capture or man move",
    no_moves: "No legal moves",
  },
  fa: {
    white: "سفید",
    black: "سیاه",
    red: "قرمز",
    ivory: "عاجی",
    turn: "نوبت حرکت",
    board: "صفحهٔ بازی",
    square: "خانه",
    empty: "خالی",
    pawn: "سرباز",
    knight: "اسب",
    bishop: "فیل",
    rook: "رخ",
    queen: "وزیر",
    king: "شاه",
    man: "مهره",
    available: "مقصد مجاز",
    selected: "انتخاب‌شده",
    capture: "زدن مهره",
    captured: "مهره‌های گرفته‌شده",
    check: "کیش",
    move: "حرکت",
    choose:
      "مهره را انتخاب کنید و به خانهٔ روشن ببرید. لمس، کشیدن یا کلیدهای جهت‌نما و Enter.",
    forced: "زدن مهره اجباری است؛ با همان مهره ادامه دهید.",
    jump: "زدن مهره اجباری است",
    watching: "تماشاچی · بدون امکان حرکت",
    promotion: "انتخاب ترفیع",
    chooseAction: "انتخاب اقدام",
    play: "انجام حرکت",
    cancel: "انصراف",
    offer: "پیشنهاد مساوی",
    accept: "پذیرش مساوی",
    decline: "رد پیشنهاد",
    claim: "درخواست مساوی",
    claimAfter: "درخواست مساوی با این حرکت",
    offered: "پیشنهاد مساوی ارسال شد",
    offeredToYou: "حریف پیشنهاد مساوی داده است",
    repetitions: "تکرار وضعیت",
    halfMoves: "حرکت بدون سرباز یا گرفتن مهره",
    quiet: "حرکت‌های شاه بدون گرفتن مهره",
    checkmate: "کیش و مات",
    stalemate: "پات",
    insufficient_material: "ناتوانی مهره‌ها در مات",
    fivefold_repetition: "پنج بار تکرار",
    seventy_five_moves: "قانون ۷۵ حرکت",
    claimed_draw: "مساوی با درخواست",
    agreed_draw: "مساوی توافقی",
    threefold_repetition: "سه بار تکرار",
    forty_moves: "۴۰ حرکت هر طرف بدون گرفتن یا حرکت مهرهٔ عادی",
    no_moves: "بدون حرکت قانونی",
  },
} as const;
const promotionValue: Record<string, number> = { Q: 5, R: 4, B: 3, N: 2 };

function ChessPiece({ piece }: { piece: number }) {
  const type = Math.abs(piece), gradient=useId();
  // Original vector chess silhouettes, with distinct profiles at phone sizes.
  return (
    <svg
      viewBox="0 0 64 64"
      className={
        "strategy-chess-piece " + (piece > 0 ? "white-piece" : "black-piece")
      }
      aria-hidden="true"
    >
      <defs><linearGradient id={gradient} x1="0" y1="0" x2="1" y2="1"><stop offset="0" stopColor={piece>0?"#fffff4":"#656d78"}/><stop offset=".43" stopColor={piece>0?"#f0e2c1":"#313842"}/><stop offset="1" stopColor={piece>0?"#c5a77e":"#131b25"}/></linearGradient></defs>
      <g
        stroke="var(--piece-edge)"
        strokeWidth="2.1"
        strokeLinejoin="round"
        strokeLinecap="round"
        fill={`url(#${gradient})`}
      >
        {type === 1 && (
          <>
            <circle cx="32" cy="15.2" r="8.3" />
            <path d="M25 25Q32 20 39 25L40 30 37 32Q39 44 47 49L45 53H19L17 49Q25 44 27 32L24 30Z" />
            <path
              d="M21 33h22"
              stroke="var(--piece-glint)"
              fill="none"
              strokeWidth="1.5"
            />
          </>
        )}
        {type === 2 && (
          <>
            <path d="M20 50Q17 46 21 41L36 26 26 29 18 36 11 31 16 21 21 17 20 10 29 14 35 9 40 14Q50 19 52 34L49 50Z" />
            <path
              d="M29 15Q43 16 47 30L45 45M16 25l5 2"
              stroke="var(--piece-shade)"
              fill="none"
            />
            <circle
              cx="28"
              cy="21"
              r="2"
              fill="var(--piece-edge)"
              stroke="none"
            />
          </>
        )}
        {type === 3 && (
          <>
            <circle cx="32" cy="8" r="3.3" />
            <path d="M32 11Q46 20 44 31 41 37 35 37L38 44 46 50 44 53H20L18 50 26 44 29 37Q21 36 20 30 19 21 32 11Z" />
            <path
              d="M33 16l-7 12M23 37h18M22 44h20"
              stroke="var(--piece-shade)"
              fill="none"
            />
          </>
        )}
        {type === 4 && (
          <>
            <path d="M13 11h10v8h5v-8h8v8h5v-8h10v17l-7 5v11l5 5-2 4H17l-2-4 5-5V33l-7-5Z" />
            <path
              d="M14 27h36M21 34h22M23 42h18"
              stroke="var(--piece-shade)"
              fill="none"
            />
          </>
        )}
        {type === 5 && (
          <>
            <circle cx="12" cy="13" r="3.3" />
            <circle cx="23" cy="10" r="3.3" />
            <circle cx="32" cy="7" r="3.3" />
            <circle cx="41" cy="10" r="3.3" />
            <circle cx="52" cy="13" r="3.3" />
            <path d="m13 16 8 12 3-14 8 13 8-13 3 14 8-12-5 25-6 7 6 5H18l6-5-6-7Z" />
            <path
              d="M20 38h24M24 46h16"
              stroke="var(--piece-shade)"
              fill="none"
            />
          </>
        )}
        {type === 6 && (
          <>
            <path d="M29 5h6v7h7v6h-7v7h-6v-7h-7v-6h7Z" />
            <path d="M32 24Q22 15 15 24 8 35 20 40L23 45 18 51 20 53h24l2-2-5-6 3-5q12-5 5-16-7-9-17 0Z" />
            <path
              d="M20 39h24M23 45h18M32 25v12"
              stroke="var(--piece-shade)"
              fill="none"
            />
          </>
        )}
        <path d="M19 48H45Q51 49 51 55L53 57Q53 59 50 59H14Q11 59 11 57L13 55Q13 49 19 48Z" />
        <path
          d="M16 54h32"
          stroke="var(--piece-glint)"
          fill="none"
          strokeWidth="1.4"
        />
      </g>
    </svg>
  );
}
function CheckersPiece({ piece }: { piece: number }) {
  return (
    <svg
      className={"strategy-checker " + (piece > 0 ? "red-disc" : "ivory-disc")}
      viewBox="0 0 64 64"
      aria-hidden="true"
    >
      <ellipse
        cx="32"
        cy="39"
        rx="26"
        ry="22"
        fill="var(--disc-edge)"
        stroke="var(--disc-edge)"
        strokeWidth="1.5"
      />
      <ellipse
        cx="32"
        cy="30"
        rx="26"
        ry="23"
        fill="var(--disc-top)"
        stroke="var(--disc-edge)"
        strokeWidth="2"
      />
      <ellipse
        cx="32"
        cy="29"
        rx="20"
        ry="17"
        fill="var(--disc-inner)"
        stroke="var(--disc-edge)"
        strokeWidth="1.5"
      />
      <ellipse
        cx="32"
        cy="29"
        rx="15"
        ry="12.5"
        fill="none"
        stroke="var(--disc-glint)"
        strokeWidth="1.5"
      />
      <path
        d="M14 18Q31 3 49 18"
        fill="none"
        stroke="var(--disc-glint)"
        strokeWidth="1.5"
        strokeLinecap="round"
      />
      {Math.abs(piece) === 2 && (
        <path
          d="M20 23l7 5 5-9 5 9 7-5-3 15H23Z"
          fill="var(--disc-crown)"
          stroke="var(--disc-edge)"
          strokeWidth="1.5"
          strokeLinejoin="round"
        />
      )}
    </svg>
  );
}
function Piece({ piece, chess }: { piece: number; chess: boolean }) {
  return chess ? <ChessPiece piece={piece} /> : <CheckersPiece piece={piece} />;
}
function posName(p: number) {
  return "abcdefgh"[p % 8] + String(8 - Math.floor(p / 8));
}
function actualRowCol(p: number, flipped: boolean) {
  const n = flipped ? 63 - p : p;
  return [Math.floor(n / 8), n % 8] as const;
}

function StrategyBoard({
  view,
  seat,
  lang,
  busy,
  move,
  spectator,
  chess,
}: Props & { chess: boolean }) {
  const t = copy[lang],
    board = view.board || [];
  const cells = Array.from({ length: 64 }, (_, i) =>
    seat === 1 && !spectator ? 63 - i : i,
  );
  const flipped = seat === 1 && !spectator;
  const legal = spectator || view.reason ? [] : view.legal || [];
  const moveActions = legal.filter((a) => a.kind === "move");
  const claims = legal.filter(
    (a) => a.kind === "claim_draw" && a.from !== a.to,
  );
  const sources = new Set(moveActions.map((a) => a.from));
  const [selected, setSelected] = useState<number | null>(null);
  const [choices, setChoices] = useState<Action[]>([]);
  const [focused, setFocused] = useState<number>(flipped ? 63 : 0);
  const [ghost, setGhost] = useState<{
    piece: number;
    x: number;
    y: number;
  } | null>(null);
  const root = useRef<HTMLDivElement>(null);
  const selectionRef = useRef<number | null>(null);
  const drag = useRef<{
    from: number;
    x: number;
    y: number;
    id: number;
    moved: boolean;
  } | null>(null);
  const suppress = useRef(0);
  const terminal = !!view.reason;
  const disabled = busy || spectator || terminal;
  const currentTurn = view.turn === seat && !disabled;
  const pendingOffer = view.drawOffer ?? -1;
  const lastFrom = view.lastFrom ?? -1,
    lastTo = view.lastTo ?? -1;
  const kingSquare = view.inCheck ? view.kingSquare : -1;
  const captureTargets = new Set(
    moveActions
      .filter(
        (a) =>
          a.from === selected &&
          (chess
            ? !!board[a.to ?? -1] ||
              (Math.abs(board[a.from ?? -1] || 0) === 1 &&
                (a.from ?? 0) % 8 !== (a.to ?? 0) % 8)
            : Math.abs(
                Math.floor((a.from ?? 0) / 8) - Math.floor((a.to ?? 0) / 8),
              ) === 2),
      )
      .map((a) => a.to),
  );
  const destinations = new Set(
    moveActions.filter((a) => a.from === selected).map((a) => a.to),
  );
  const team = (s: number) =>
    chess ? (s === 0 ? t.white : t.black) : s === 0 ? t.red : t.ivory;
  const name = (p: number) => {
    const n = Math.abs(p),
      side = team(p > 0 ? 0 : 1);
    const piece = chess
      ? [t.empty, t.pawn, t.knight, t.bishop, t.rook, t.queen, t.king][n] ||
        t.empty
      : n === 2
        ? t.king
        : t.man;
    return side + " " + piece;
  };
  function chooseSquare(square: number | null) {
    selectionRef.current = square;
    setSelected(square);
  }
  useEffect(() => {
    setChoices([]);
    setGhost(null);
    drag.current = null;
    if (
      !chess &&
      view.forcedFrom !== undefined &&
      view.forcedFrom >= 0 &&
      view.turn === seat &&
      !spectator
    )
      chooseSquare(view.forcedFrom);
    else chooseSquare(null);
  }, [
    view.ply,
    view.turn,
    view.forcedFrom,
    seat,
    spectator,
    chess,
    view.reason,
  ]);
  // An arrival is only animated inside the current board position; no
  // optimistic move is rendered before the authoritative server response.
  function send(a: Action) {
    if (disabled) return;
    setChoices([]);
    chooseSquare(null);
    move(a);
  }
  function destination(from: number, to: number) {
    if (disabled) return;
    const actions = moveActions.filter((a) => a.from === from && a.to === to);
    if (!actions.length) return;
    const drawOptions = claims.filter((a) => a.from === from && a.to === to);
    if (actions.length === 1 && !drawOptions.length) {
      send(actions[0]);
      return;
    }
    setChoices([...actions, ...drawOptions]);
  }
  function click(p: number) {
    if (disabled || Date.now() < suppress.current) return;
    setChoices([]);
    const old = selectionRef.current;
    if (old !== null && moveActions.some((a) => a.from === old && a.to === p)) {
      destination(old, p);
      return;
    }
    if (sources.has(p)) {
      chooseSquare(
        old === p && !(view.forcedFrom !== undefined && view.forcedFrom === p)
          ? null
          : p,
      );
      return;
    }
    if (view.forcedFrom === undefined || view.forcedFrom < 0)
      chooseSquare(null);
  }
  function pointerStart(e: PointerEvent<HTMLButtonElement>, from: number) {
    if (disabled || !sources.has(from) || e.button !== 0) return;
    drag.current = {
      from,
      x: e.clientX,
      y: e.clientY,
      id: e.pointerId,
      moved: false,
    };
    try {
      e.currentTarget.setPointerCapture(e.pointerId);
    } catch {}
  }
  function pointerMove(e: PointerEvent<HTMLButtonElement>) {
    const d = drag.current;
    if (!d || d.id !== e.pointerId || disabled) return;
    if (!d.moved && Math.hypot(e.clientX - d.x, e.clientY - d.y) < 8) return;
    if (!d.moved) {
      d.moved = true;
      setChoices([]);
      chooseSquare(d.from);
    }
    setGhost({ piece: board[d.from], x: e.clientX, y: e.clientY });
    e.preventDefault();
  }
  function pointerEnd(e: PointerEvent<HTMLButtonElement>, cancel = false) {
    const d = drag.current;
    if (!d || d.id !== e.pointerId) return;
    drag.current = null;
    setGhost(null);
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {}
    if (!d.moved) return;
    suppress.current = Date.now() + 350;
    e.preventDefault();
    if (cancel) return;
    const elem = document
      .elementFromPoint(e.clientX, e.clientY)
      ?.closest("[data-strategy-square]");
    const to =
      elem && root.current?.contains(elem)
        ? Number(elem.getAttribute("data-strategy-square"))
        : -1;
    if (to >= 0 && to < 64) destination(d.from, to);
  }
  function key(e: KeyboardEvent<HTMLButtonElement>, square: number) {
    const index = cells.indexOf(square),
      r = Math.floor(index / 8),
      c = index % 8;
    let nr = r,
      nc = c;
    if (e.key === "ArrowLeft") nc = Math.max(0, c - 1);
    else if (e.key === "ArrowRight") nc = Math.min(7, c + 1);
    else if (e.key === "ArrowUp") nr = Math.max(0, r - 1);
    else if (e.key === "ArrowDown") nr = Math.min(7, r + 1);
    else if (e.key === "Home") nc = 0;
    else if (e.key === "End") nc = 7;
    else if (e.key === "Escape") {
      setChoices([]);
      if (view.forcedFrom === undefined || view.forcedFrom < 0)
        chooseSquare(null);
      return;
    } else return;
    e.preventDefault();
    const next = cells[nr * 8 + nc];
    setFocused(next);
    root.current
      ?.querySelector<HTMLButtonElement>(
        "[data-strategy-square='" + next + "']",
      )
      ?.focus();
  }
  const reason =
    view.reason && view.reason in t
      ? t[view.reason as keyof typeof t]
      : view.reason;
  const captures = Array.isArray(view.captured) ? view.captured : [];
  const currentClaim = legal.find(
    (a) => a.kind === "claim_draw" && a.from === a.to,
  );
  const drawOffer = legal.find((a) => a.kind === "offer_draw"),
    drawAccept = legal.find((a) => a.kind === "accept_draw"),
    drawDecline = legal.find((a) => a.kind === "decline_draw");
  const otherSeat = seat === 1 ? 0 : 1,
    mySeat = seat === 1 ? 1 : 0;
  const order = [otherSeat, mySeat];
  return (
    <div
      className={
        "strategy-room " + (chess ? "strategy-chess" : "strategy-draughts")
      }
      dir={lang === "fa" ? "rtl" : "ltr"}
    >
      <div className="strategy-players">
        {order.map((s) => (
          <div
            key={s}
            className={
              "strategy-player " +
              (!terminal && view.turn === s ? "active" : "")
            }
          >
            <span className="strategy-player-token">
              <Piece
                chess={chess}
                piece={(s === 0 ? 1 : -1) * (chess ? 6 : 1)}
              />
            </span>
            <div>
              <strong>{team(s)}</strong>
              {!terminal && view.turn === s && <small>{t.turn}</small>}
            </div>
            <div className="strategy-captures" aria-label={t.captured}>
              {chess && Array.isArray(captures[s]) ? (
                (captures[s] as number[]).map((count, i) =>
                  count > 0 ? (
                    <span key={i}>
                      <Piece chess piece={(s === 0 ? -1 : 1) * (i + 1)} />
                      <b>{count}</b>
                    </span>
                  ) : null,
                )
              ) : !chess ? (
                <span className="strategy-disc-count">
                  {Number(captures[s] || 0)} / 12
                </span>
              ) : null}
            </div>
          </div>
        ))}
      </div>
      <div className="strategy-frame" dir="ltr">
        <div
          ref={root}
          className="strategy-board"
          aria-label={t.board}
          role="group"
        >
          {cells.map((p, index) => {
            const piece = board[p] || 0,
              row = Math.floor(p / 8),
              column = p % 8,
              visualRow = Math.floor(index / 8),
              visualCol = index % 8;
            const isSource = sources.has(p) && !disabled,
              isDestination = destinations.has(p) && !disabled;
            const isLast = p === lastFrom || p === lastTo,
              checked = p === kingSquare;
            const moved =
              piece &&
              p === lastTo &&
              lastFrom >= 0 &&
              lastFrom < 64 &&
              lastFrom !== lastTo;
            let animation: CSSProperties | undefined;
            if (moved) {
              const [fr, fc] = actualRowCol(lastFrom, flipped),
                [tr, tc] = actualRowCol(lastTo, flipped);
              animation = {
                "--travel-x": (fc - tc) * 100 + "%",
                "--travel-y": (fr - tr) * 100 + "%",
              } as CSSProperties;
            }
            const cls = [
              "strategy-square",
              (row + column) % 2 === 0 ? "light" : "dark",
              isSource ? "source" : "",
              p === selected ? "selected" : "",
              isDestination ? "destination" : "",
              captureTargets.has(p) ? "capture-target" : "",
              isLast ? "last" : "",
              p === lastFrom ? "last-from" : "",
              checked ? "checked" : "",
              drag.current?.from === p && ghost ? "dragging-origin" : "",
            ]
              .filter(Boolean)
              .join(" ");
            const aria = [
              posName(p),
              piece ? name(piece) : t.empty,
              p === selected ? t.selected : "",
              isDestination ? t.available : "",
              checked ? t.check : "",
            ]
              .filter(Boolean)
              .join(", ");
            return (
              <button
                key={p}
                type="button"
                className={cls}
                data-strategy-square={p}
                aria-label={aria}
                aria-pressed={p === selected}
                tabIndex={p === focused ? 0 : -1}
                onFocus={() => setFocused(p)}
                onClick={() => click(p)}
                onKeyDown={(e) => key(e, p)}
                onPointerDown={(e) => pointerStart(e, p)}
                onPointerMove={pointerMove}
                onPointerUp={(e) => pointerEnd(e)}
                onPointerCancel={(e) => pointerEnd(e, true)}
              >
                {visualCol === 0 && (
                  <span className="strategy-coordinate rank" aria-hidden="true">
                    {8 - row}
                  </span>
                )}
                {visualRow === 7 && (
                  <span className="strategy-coordinate file" aria-hidden="true">
                    {"abcdefgh"[column]}
                  </span>
                )}
                {piece !== 0 && (
                  <span
                    key={
                      moved
                        ? "arrival-" + view.ply + "-" + piece
                        : "piece-" + piece
                    }
                    className={
                      "strategy-piece-wrap " + (moved ? "arriving" : "")
                    }
                    style={animation}
                  >
                    <Piece piece={piece} chess={chess} />
                  </span>
                )}
                {isDestination &&
                  (!piece ? (
                    <i className="strategy-target-dot" aria-hidden="true" />
                  ) : (
                    <i className="strategy-target-ring" aria-hidden="true" />
                  ))}
              </button>
            );
          })}
        </div>
      </div>
      {ghost && (
        <div
          className={
            "strategy-drag-ghost " +
            (chess ? "strategy-chess" : "strategy-draughts")
          }
          style={{ left: ghost.x, top: ghost.y }}
        >
          <Piece piece={ghost.piece} chess={chess} />
        </div>
      )}
      {choices.length > 0 && (
        <div
          className="strategy-choice"
          role="group"
          aria-label={
            chess && choices.some((a) => a.card) ? t.promotion : t.chooseAction
          }
        >
          <strong>
            {chess && choices.some((a) => a.card)
              ? t.promotion
              : t.chooseAction}
          </strong>
          <div className="strategy-choice-actions">
            {choices.map((a, i) => (
              <button
                key={i}
                type="button"
                disabled={disabled}
                onClick={() => send(a)}
              >
                {a.card && (
                  <span>
                    <Piece
                      chess={chess}
                      piece={
                        (seat === 1 ? -1 : 1) * (promotionValue[a.card] || 5)
                      }
                    />
                  </span>
                )}
                {a.kind === "claim_draw"
                  ? t.claimAfter
                  : a.card
                    ? name(
                        (seat === 1 ? -1 : 1) * (promotionValue[a.card] || 5),
                      )
                    : t.play}
              </button>
            ))}
            <button type="button" onClick={() => setChoices([])}>
              {t.cancel}
            </button>
          </div>
        </div>
      )}
      <div className="strategy-status" role="status" aria-live="polite">
        {reason ? (
          <strong className="strategy-result">{reason}</strong>
        ) : spectator ? (
          <span>{t.watching}</span>
        ) : !chess && (view.forcedFrom ?? -1) >= 0 ? (
          <strong>{t.forced}</strong>
        ) : chess && view.inCheck ? (
          <strong className="strategy-check">
            {t.check} · {team(view.turn)}
          </strong>
        ) : !chess &&
          currentTurn &&
          moveActions.some(
            (a) =>
              Math.abs(
                Math.floor((a.from ?? 0) / 8) - Math.floor((a.to ?? 0) / 8),
              ) === 2,
          ) ? (
          <strong>{t.jump}</strong>
        ) : (
          <span>{t.choose}</span>
        )}
        {chess && (
          <small>
            {t.move} {view.fullmove || 1} · {t.repetitions}:{" "}
            {view.repetitions || 0} · {t.halfMoves}: {view.halfmove || 0}
          </small>
        )}
        {!chess && (
          <small>
            {t.repetitions}: {view.repetitions || 0} · {t.quiet}:{" "}
            {view.quietPlies || 0}
          </small>
        )}
      </div>
      {!terminal && pendingOffer >= 0 && !spectator && (
        <div className="strategy-draw-notice">
          {pendingOffer === seat ? t.offered : t.offeredToYou}
        </div>
      )}
      {(drawOffer || drawAccept || drawDecline || currentClaim) &&
        !spectator &&
        !terminal && (
          <div className="strategy-draw-actions">
            {drawOffer && (
              <button
                type="button"
                disabled={busy}
                onClick={() => send(drawOffer)}
              >
                {t.offer}
              </button>
            )}
            {drawAccept && (
              <button
                type="button"
                disabled={busy}
                className="strategy-accept"
                onClick={() => send(drawAccept)}
              >
                {t.accept}
              </button>
            )}
            {drawDecline && (
              <button
                type="button"
                disabled={busy}
                onClick={() => send(drawDecline)}
              >
                {t.decline}
              </button>
            )}
            {currentClaim && (
              <button
                type="button"
                disabled={busy}
                className="strategy-accept"
                onClick={() => send(currentClaim)}
              >
                {t.claim}
              </button>
            )}
          </div>
        )}
    </div>
  );
}
export function ChessBoard(props: Props) {
  return <StrategyBoard {...props} chess />;
}
export function CheckersBoard(props: Props) {
  return <StrategyBoard {...props} chess={false} />;
}
