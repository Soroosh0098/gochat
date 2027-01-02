"use client";
import "./games-family.css";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { CSSProperties, PointerEvent } from "react";

type FamilyAction = {
  kind: string;
  from?: number;
  to?: number;
  card?: string;
  suit?: string;
};
type FamilyProps = {
  view: any;
  seat: number;
  lang: "en" | "fa";
  busy: boolean;
  move: (a: FamilyAction) => void;
  spectator?: boolean;
  names?:string[];
  revision?:number;
};
type Dot = [number, number];
const tr = (lang: string, en: string, fa: string) => (lang === "fa" ? fa : en);
const players = ["#e24752", "#249b70", "#e7ae29", "#3987d9"];
const playerDark = ["#942e3a", "#176d4f", "#976818", "#255ca0"];
const playerName = (lang: string, seat: number) =>
  lang === "fa" ? `بازیکن ${seat + 1}` : `Player ${seat + 1}`;
const asStyle = (vars: Record<string, string | number>) =>
  vars as CSSProperties;
const pips: Record<number, number[]> = {
  0: [],
  1: [4],
  2: [0, 8],
  3: [0, 4, 8],
  4: [0, 2, 6, 8],
  5: [0, 2, 4, 6, 8],
  6: [0, 2, 3, 5, 6, 8],
};
function Pips({ value }: { value: number }) {
  return (
    <span className="family-pips" aria-hidden="true">
      {Array.from({ length: 9 }, (_, i) => (
        <i key={i} className={pips[value]?.includes(i) ? "visible" : ""} />
      ))}
    </span>
  );
}
const ring: Dot[] = [
  [6, 1],
  [6, 2],
  [6, 3],
  [6, 4],
  [6, 5],
  [5, 6],
  [4, 6],
  [3, 6],
  [2, 6],
  [1, 6],
  [0, 6],
  [0, 7],
  [0, 8],
  [1, 8],
  [2, 8],
  [3, 8],
  [4, 8],
  [5, 8],
  [6, 9],
  [6, 10],
  [6, 11],
  [6, 12],
  [6, 13],
  [6, 14],
  [7, 14],
  [8, 14],
  [8, 13],
  [8, 12],
  [8, 11],
  [8, 10],
  [8, 9],
  [9, 8],
  [10, 8],
  [11, 8],
  [12, 8],
  [13, 8],
  [14, 8],
  [14, 7],
  [14, 6],
  [13, 6],
  [12, 6],
  [11, 6],
  [10, 6],
  [9, 6],
  [8, 5],
  [8, 4],
  [8, 3],
  [8, 2],
  [8, 1],
  [8, 0],
  [7, 0],
  [6, 0],
];
const centers: Dot[] = [
  [1, 1],
  [1, 10],
  [10, 10],
  [10, 1],
];
const safe = new Set([0, 8, 13, 21, 26, 34, 39, 47]);
function pieceDot(offset: number, progress: number, piece: number): Dot {
  const color = offset / 13;
  if (progress === -1)
    return [
      centers[color][0] + Math.floor(piece / 2) * 3,
      centers[color][1] + (piece % 2) * 3,
    ];
  if (progress <= 50) return ring[(offset + progress) % 52];
  const lane = progress - 50;
  if (color === 0) return [7, lane];
  if (color === 1) return [lane, 7];
  if (color === 2) return [7, 14 - lane];
  return [14 - lane, 7];
}
function slotColor(view: any, i: number) {
  return (view.offsets?.[i] ?? i * 13) / 13;
}
function pointStyle(dot: Dot) {
  return asStyle({ "--row": dot[0], "--col": dot[1] });
}

export function LudoBoard({
  view,
  seat,
  busy,
  move,
  spectator,
  lang,
  names,
  revision,
}: FamilyProps) {
  const pieces: number[][] = view.pieces || [];
  const legal: FamilyAction[] = spectator || busy ? [] : view.legal || [];
  const roll = legal.find((a) => a.kind === "roll");
  const board = useRef<HTMLDivElement>(null);
  const previousRevision=useRef(revision), travel=useRef<Animation|null>(null);
  const labelPlayer=(n:number)=>!spectator&&n===seat?tr(lang,"You","شما"):names?.[n]||playerName(lang,n);
  useLayoutEffect(()=>{
    const last=previousRevision.current;previousRevision.current=revision;
    if(last===revision)return;
    travel.current?.cancel();travel.current=null;
    if(revision===undefined||last===undefined||revision!==last+1||!board.current||window.matchMedia("(prefers-reduced-motion: reduce)").matches)return;
    const s=view.lastSeat,p=view.lastPiece,from=view.lastFrom,to=view.lastTo;
    if(s<0||p<0||from< -1||to<0||to-from>6||to<=from||!Number.isInteger(view.offsets?.[s]))return;
    const button=board.current.querySelector<HTMLElement>(`[data-ludo-token="${s}-${p}"]`);if(!button?.animate)return;
    const final=pieceDot(view.offsets[s],to,p),rect=board.current.getBoundingClientRect();
    const path=Array.from({length:to-from+1},(_,i)=>pieceDot(view.offsets[s],from+i,p));
    const frames:Keyframe[]=path.flatMap(([row,col],i)=>{const x=(col-final[1])*rect.width/15,y=(row-final[0])*rect.height/15;return i===path.length-1?[{translate:"0px 0px"}]:[{translate:`${x}px ${y}px`},{translate:`${(x+(path[i+1][1]-final[1])*rect.width/15)/2}px ${(y+(path[i+1][0]-final[0])*rect.height/15)/2-4}px`}];});
    travel.current=button.animate(frames,{duration:Math.min(850,Math.max(180,(path.length-1)*110)),easing:"linear"});
    return()=>{travel.current?.cancel();travel.current=null;};
  },[revision]); // server-confirmed consecutive move only
  const dragRef = useRef<{
    key: string;
    x: number;
    y: number;
    action: FamilyAction;
    moved: boolean;
  } | null>(null);
  const suppress = useRef(false);
  const [drag, setDrag] = useState<{
    key: string;
    dx: number;
    dy: number;
  } | null>(null);
  const [rolling, setRolling] = useState(false);
  const rollSignature = `${view.lastSeat}:${view.die}:${view.rolled}:${view.turn}:${view.lastPiece}`;
  useEffect(() => {
    if (rolling && !busy) {
      const timer = window.setTimeout(() => setRolling(false), 220);
      return () => window.clearTimeout(timer);
    }
  }, [rolling, busy, rollSignature]);
  const doRoll = () => {
    if (roll) {
      setRolling(true);
      move(roll);
    }
  };
  const findMove = (p: number) =>
    legal.find((a) => a.kind === "move" && a.from === p);
  const legalMoves = legal.filter((a) => a.kind === "move");
  const begin = (
    e: PointerEvent<HTMLButtonElement>,
    key: string,
    a?: FamilyAction,
  ) => {
    if (!a || e.button !== 0) return;
    dragRef.current = {
      key,
      x: e.clientX,
      y: e.clientY,
      action: a,
      moved: false,
    };
    e.currentTarget.setPointerCapture(e.pointerId);
  };
  const dragMove = (e: PointerEvent<HTMLButtonElement>) => {
    const d = dragRef.current;
    if (!d) return;
    const dx = e.clientX - d.x,
      dy = e.clientY - d.y;
    if (Math.hypot(dx, dy) > 6) {
      d.moved = true;
      setDrag({ key: d.key, dx, dy });
    }
  };
  const stop = (e: PointerEvent<HTMLButtonElement>, cancel = false) => {
    const d = dragRef.current;
    dragRef.current = null;
    setDrag(null);
    if (!d) return;
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {}
    if (!d.moved || cancel) return;
    suppress.current = true;
    window.setTimeout(() => (suppress.current = false), 0);
    const rect = board.current?.getBoundingClientRect();
    if (!rect) return;
    const dot = pieceDot(view.offsets[seat], d.action.to!, d.action.from!);
    const col = ((e.clientX - rect.left) * 15) / rect.width,
      row = ((e.clientY - rect.top) * 15) / rect.height;
    if (row >= dot[0] && row < dot[0] + 1 && col >= dot[1] && col < dot[1] + 1)
      move(d.action);
  };
  const groups = new Map<
    string,
    { s: number; p: number; d: Dot; pos: number }[]
  >();
  pieces.forEach((ps, s) =>
    ps.forEach((pos, p) => {
      const d = pieceDot(view.offsets[s], pos, p),
        k = d.join(",");
      groups.set(k, [...(groups.get(k) || []), { s, p, d, pos }]);
    }),
  );
  const tokens = Array.from(groups.values()).flatMap((g) =>
    g.map((t, i) => ({ ...t, i, total: g.length })),
  );
  const activeColors = pieces.map((_, i) => slotColor(view, i));
  const finished = pieces.map((ps) => ps.filter((p) => p === 56).length);
  const title =
    view.turn < 0
      ? tr(lang, "Match finished", "بازی تمام شد")
      : view.turn === seat && !spectator
        ? view.rolled
          ? tr(
              lang,
              "Move a highlighted pawn",
              "یکی از مهره‌های روشن را حرکت دهید",
            )
          : tr(lang, "Your turn · Roll the dice", "نوبت شماست · تاس بیندازید")
        : `${labelPlayer(view.turn)} · ${tr(lang, "to play", "نوبت بازی")}`;
  return (
    <div className="family-game ludo-shell">
      <div className="family-status">
        <div>
          <strong>{title}</strong>
          <small>
            {tr(
              lang,
              "Six to enter · Exact finish · Capture or six = extra roll",
              "برای ورود ۶ لازم است · پایان با عدد دقیق · زدن مهره یا ۶ = تاس مجدد",
            )}
          </small>
        </div>
        <button
          type="button"
          className="family-roll"
          disabled={!roll}
          onClick={doRoll}
          aria-label={tr(lang, "Roll the dice", "انداختن تاس")}
        >
          <span className={`family-die ${rolling ? "rolling" : ""}`}>
            <Pips value={view.die || 1} />
          </span>
          <span>
            {rolling
              ? tr(lang, "Rolling…", "در حال انداختن…")
              : roll
                ? tr(lang, "Roll", "تاس")
                : `${tr(lang, "Dice", "تاس")}: ${view.die || "—"}`}
          </span>
        </button>
      </div>
      <div
        className="ludo-board"
        ref={board}
        dir="ltr"
        aria-label={tr(lang, "Ludo board", "صفحه منچ")}
      >
        {centers.map(([r, c], i) => (
          <div
            key={i}
            className={`ludo-yard ${activeColors.includes(i) ? "" : "inactive"}`}
            style={asStyle({
              "--row": r - 1,
              "--col": c - 1,
              "--piece": players[i],
              "--deep": playerDark[i],
            })}
          >
            <div className="ludo-yard-inner">
              {[0, 1, 2, 3].map((p) => (
                <span key={p} />
              ))}
            </div>
          </div>
        ))}
        {ring.map((d, i) => (
          <div
            key={i}
            style={asStyle({
              ...pointStyle(d),
              "--piece": players[Math.floor(i / 13)],
            })}
            className={`ludo-cell ${i % 13 === 0 ? "start" : ""} ${safe.has(i) ? "safe" : ""}`}
          >
            {safe.has(i) && <span>✦</span>}
          </div>
        ))}
        {[0, 1, 2, 3].flatMap((color) =>
          Array.from({ length: 5 }, (_, i) => (
            <div
              key={`${color}-${i}`}
              className="ludo-cell lane"
              style={asStyle({
                ...pointStyle(pieceDot(color * 13, 51 + i, 0)),
                "--piece": players[color],
              })}
            />
          )),
        )}
        <div className="ludo-center">
          <span>◆</span>
        </div>
        {legalMoves.map((a) => (
          <div
            key={a.from}
            title={tr(lang, "Destination", "مقصد")}
            className="ludo-target"
            style={pointStyle(pieceDot(view.offsets[seat], a.to!, a.from!))}
          />
        ))}
        {tokens.map(({ s, p, d, pos, i, total }) => {
          const color = slotColor(view, s),
            key = `${s}-${p}`,
            action = s === seat ? findMove(p) : undefined;
          const stack = total > 1,
            angle = (Math.PI * 2 * i) / total,
            spread = stack ? (total > 4 ? 23 : 35) : 0;
          const cap = (view.captured || []).some(
            (c: { seat: number; piece: number }) =>
              c.seat === s && c.piece === p,
          );
          const recent = view.lastSeat === s && view.lastPiece === p;
          const delta = drag?.key === key ? drag : undefined;
          return (
            <button
              key={key}
              type="button"
              data-ludo-token={key}
              className={`ludo-pawn ${action ? "movable" : ""} ${cap ? "captured" : ""} ${recent ? "recent" : ""} ${delta ? "dragging" : ""}`}
              style={asStyle({
                ...pointStyle(d),
                "--piece": players[color],
                "--deep": playerDark[color],
                "--shift-x": `${Math.cos(angle) * spread}%`,
                "--shift-y": `${Math.sin(angle) * spread}%`,
                "--drag-x": `${delta?.dx || 0}px`,
                "--drag-y": `${delta?.dy || 0}px`,
                "--scale": stack ? 0.48 : 0.76,
              })}
              aria-label={`${labelPlayer(s)}, ${tr(lang, "pawn", "مهره")} ${p + 1}, ${pos < 0 ? tr(lang, "yard", "خانه") : pos === 56 ? tr(lang, "finished", "رسیده") : pos}${action ? `, ${tr(lang, "move", "حرکت")}` : ""}`}
              aria-disabled={!action}
              tabIndex={action ? 0 : -1}
              onClick={() => {
                if (action && !suppress.current) move(action);
              }}
              onPointerDown={(e) => begin(e, key, action)}
              onPointerMove={dragMove}
              onPointerUp={(e) => stop(e)}
              onPointerCancel={(e) => stop(e, true)}
            >
              <span>{p + 1}</span>
            </button>
          );
        })}
      </div>
      <div className="family-score-strip">
        {finished.map((n, i) => (
          <div
            className={`family-score ${i === view.turn ? "active" : ""}`}
            style={asStyle({ "--piece": players[slotColor(view, i)] })}
            key={i}
          >
            <span>
              {labelPlayer(i)}
            </span>
            <b>{n}/4</b>
          </div>
        ))}
      </div>
      {legalMoves.length > 0 && (
        <div
          className="ludo-action-strip"
          aria-label={tr(lang, "Legal pawn moves", "حرکت‌های مجاز مهره")}
        >
          {legalMoves.map((a) => (
            <button
              key={a.from}
              type="button"
              onClick={() => move(a)}
              style={asStyle({ "--piece": players[slotColor(view, seat)] })}
            >
              <i>{a.from! + 1}</i>
              {a.to === 56
                ? tr(lang, "Finish", "پایان")
                : a.to === 0
                  ? tr(lang, "Enter", "ورود")
                  : tr(lang, "Move", "حرکت")}
            </button>
          ))}
        </div>
      )}
      <p className="family-hint">
        {legalMoves.length
          ? tr(
              lang,
              "Tap a highlighted pawn to move, or drag it to the highlighted destination.",
              "روی مهرهٔ روشن بزنید یا آن را به مقصد مشخص‌شده بکشید.",
            )
          : tr(
              lang,
              "Star squares are safe from capture.",
              "خانه‌های ستاره‌دار از زدن مهره‌ها محافظت می‌کنند.",
            )}
      </p>
    </div>
  );
}

function DominoTile({
  a,
  b,
  small = false,
}: {
  a: number;
  b: number;
  small?: boolean;
}) {
  return (
    <span
      className={`domino-tile ${a === b ? "double" : ""} ${small ? "mini" : ""}`}
      aria-hidden="true"
    >
      <span>
        <Pips value={a} />
      </span>
      <i />
      <span>
        <Pips value={b} />
      </span>
    </span>
  );
}
function dominoPair(card: string): [number, number] {
  const p = card.split("-").map(Number);
  return [p[0] || 0, p[1] || 0];
}
const tileName = (lang: string, card: string) => {
  const [a, b] = dominoPair(card);
  return tr(lang, `Tile ${a}–${b}`, `مهرهٔ ${a} و ${b}`);
};
export function DominoesBoard({
  view,
  seat,
  lang,
  busy,
  move,
  spectator,
  names,
}: FamilyProps) {
  const labelPlayer=(n:number)=>!spectator&&n===seat?tr(lang,"You","شما"):names?.[n]||playerName(lang,n);
  const legal: FamilyAction[] = spectator || busy ? [] : view.legal || [];
  const chain: { a: number; b: number }[] = view.chain || [];
  const hand: string[] = spectator ? [] : view.hand || [];
  const [chosen, setChosen] = useState("");
  const ref = useRef<{
    card: string;
    x: number;
    y: number;
    moved: boolean;
  } | null>(null);
  const chainRef = useRef<HTMLDivElement>(null);
  const suppress = useRef(false);
  const [drag, setDrag] = useState<{
    card: string;
    dx: number;
    dy: number;
  } | null>(null);
  const playActions = legal.filter((a) => a.kind === "play");
  const actionFor = (card: string, side: string) =>
    playActions.find((a) => a.card === card && a.suit === side);
  const options = chosen ? playActions.filter((a) => a.card === chosen) : [];
  const selected = options.length ? chosen : "";
  useEffect(() => {
    setChosen("");
    setDrag(null);
    ref.current = null;
  }, [
    view.round,
    view.turn,
    view.phase,
    view.lastAction,
    view.lastTile,
    chain.length,
    busy,
  ]);
  useEffect(() => {
    const rail = chainRef.current;
    if (rail && view.lastAction === "play") {
      rail.scrollTo({
        left: view.lastSide === "left" ? 0 : rail.scrollWidth,
        behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
          ? "auto"
          : "smooth",
      });
    }
  }, [chain.length, view.lastSide, view.lastAction]);
  const select = (card: string) => {
    const actions = playActions.filter((a) => a.card === card);
    if (actions.length === 1) {
      move(actions[0]);
      setChosen("");
    } else if (actions.length > 1) setChosen(card);
  };
  const drop = (e: PointerEvent<HTMLButtonElement>, cancel = false) => {
    const d = ref.current;
    ref.current = null;
    setDrag(null);
    if (!d) return;
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {}
    if (!d.moved || cancel) return;
    suppress.current = true;
    window.setTimeout(() => (suppress.current = false), 0);
    const node = document
      .elementFromPoint(e.clientX, e.clientY)
      ?.closest("[data-domino-end]") as HTMLElement | null;
    const side = node?.dataset.dominoEnd;
    if (side) {
      const action = actionFor(d.card, side);
      if (action) {
        setChosen("");
        move(action);
        return;
      }
    }
    setChosen(d.card);
  };
  const controls = legal.filter((a) => a.kind !== "play");
  const status =
    view.phase === "finished"
      ? tr(lang, "Match finished", "بازی تمام شد")
      : view.phase === "round-end"
        ? tr(lang, "Round completed", "دور تمام شد")
        : view.turn === seat && !spectator
          ? tr(lang, "Your turn", "نوبت شماست")
          : `${labelPlayer(view.turn)} · ${tr(lang, "to play", "نوبت بازی")}`;
  const last =
    view.lastSeat >= 0
      ? view.lastAction === "draw"
        ? tr(lang, "drew a tile", "مهره برداشت")
        : view.lastAction === "pass"
          ? tr(lang, "passed", "رد کرد")
          : view.lastAction === "play"
            ? `${tr(lang, "played", "گذاشت")} ${view.lastTile}`
            : ""
      : "";
  return (
    <div className="family-game domino-shell">
      <div className="family-status">
        <div>
          <strong>{status}</strong>
          <small>
            {tr(lang, "Round", "دور")} {view.round} ·{" "}
            {tr(lang, "First to", "اولین نفر تا")} {view.targetScore}{" "}
            {tr(lang, "points · up to 12 rounds", "امتیاز · حداکثر ۱۲ دور")}
          </small>
        </div>
        <div className="domino-stock">
          <span className="domino-backs">◆</span>
          <b>{view.stock}</b>
          <small>{tr(lang, "Stock", "مخزن")}</small>
        </div>
      </div>
      <div className="family-score-strip">
        {(view.scores || []).map((score: number, i: number) => (
          <div
            key={i}
            className={`family-score ${view.turn === i ? "active" : ""}`}
            style={asStyle({ "--piece": players[i] })}
          >
            <span>
              {labelPlayer(i)}
            </span>
            <b>
              {score} <small>{tr(lang, "pts", "امتیاز")}</small>
            </b>
            <small>
              {view.counts?.[i] || 0} {tr(lang, "tiles", "مهره")}
            </small>
          </div>
        ))}
      </div>
      <div className="domino-table" dir="ltr">
        <div className="domino-ends">
          {["left", "right"].map((side) => {
            const open = side === "left" ? view.left : view.right;
            const possible = selected ? actionFor(selected, side) : undefined;
            const canDrop =
              (drag || chosen) &&
              playActions.some(
                (a) => a.card === (drag?.card || chosen) && a.suit === side,
              );
            return (
              <button
                key={side}
                type="button"
                data-domino-end={side}
                className={`domino-end ${possible || canDrop ? "available" : ""}`}
                disabled={!possible && !canDrop}
                aria-label={tr(
                  lang,
                  `Play on ${side} end`,
                  side === "left" ? "گذاشتن در سمت چپ" : "گذاشتن در سمت راست",
                )}
                onClick={() => possible && move(possible)}
              >
                <span>{side === "left" ? "←" : "→"}</span>
                <b>{open >= 0 ? open : "–"}</b>
                <small>{tr(lang, side, side === "left" ? "چپ" : "راست")}</small>
              </button>
            );
          })}
        </div>
        <div
          className="domino-chain"
          ref={chainRef}
          aria-label={tr(lang, "Domino chain", "زنجیرهٔ دومینو")}
          tabIndex={0}
        >
          {chain.length ? (
            chain.map((t, i) => (
              <div
                key={`${Math.min(t.a, t.b)}-${Math.max(t.a, t.b)}`}
                className={`domino-chain-item ${view.lastAction === "play" && ((view.lastSide === "left" && i === 0) || (view.lastSide === "right" && i === chain.length - 1)) ? "last" : ""}`}
              >
                <DominoTile a={t.a} b={t.b} />
              </div>
            ))
          ) : (
            <div className="domino-empty">
              {tr(lang, "Place the first tile", "اولین مهره را بگذارید")}
            </div>
          )}
        </div>
        <div className="domino-table-note" dir={lang === "fa" ? "rtl" : "ltr"}>
          {last
            ? `${labelPlayer(view.lastSeat)} · ${last}`
            : tr(
                lang,
                "Connect matching numbers",
                "اعداد مشابه را به هم وصل کنید",
              )}
        </div>
      </div>
      {view.phase !== "playing" && (
        <div className="domino-round-summary">
          <b>
            {(view.roundWinners || [])
              .map((i: number) => labelPlayer(i))
              .join(lang === "fa" ? " و " : " & ")}{" "}
            · {tr(lang, "Round winner", "برندهٔ دور")}
          </b>
          <span>
            {tr(lang, "Remaining pips", "امتیاز مهره‌های مانده")}:{" "}
            {(view.roundPoints || []).join(" · ")}
          </span>
        </div>
      )}
      {!spectator && hand.length > 0 && (
        <div className="domino-hand-wrap">
          <strong>{tr(lang, "Your tiles", "مهره‌های شما")}</strong>
          <div className="domino-hand" dir="ltr">
            {hand.map((c) => {
              const [a, b] = dominoPair(c),
                available = playActions.some((x) => x.card === c),
                delta = drag?.card === c ? drag : undefined;
              return (
                <button
                  key={c}
                  type="button"
                  aria-label={tileName(lang, c)}
                  aria-disabled={!available}
                  tabIndex={available ? 0 : -1}
                  className={`domino-hand-tile ${available ? "available" : ""} ${selected === c ? "chosen" : ""} ${delta ? "dragging" : ""}`}
                  style={asStyle({
                    "--drag-x": `${delta?.dx || 0}px`,
                    "--drag-y": `${delta?.dy || 0}px`,
                  })}
                  onClick={() => {
                    if (available && !suppress.current) select(c);
                  }}
                  onPointerDown={(e) => {
                    if (available && e.button === 0) {
                      ref.current = {
                        card: c,
                        x: e.clientX,
                        y: e.clientY,
                        moved: false,
                      };
                      e.currentTarget.setPointerCapture(e.pointerId);
                    }
                  }}
                  onPointerMove={(e) => {
                    const d = ref.current;
                    if (d && Math.hypot(e.clientX - d.x, e.clientY - d.y) > 6) {
                      d.moved = true;
                      setDrag({
                        card: c,
                        dx: e.clientX - d.x,
                        dy: e.clientY - d.y,
                      });
                    }
                  }}
                  onPointerUp={(e) => drop(e)}
                  onPointerCancel={(e) => drop(e, true)}
                >
                  <DominoTile a={a} b={b} />
                </button>
              );
            })}
          </div>
        </div>
      )}
      {controls.length > 0 && (
        <div className="family-controls">
          {controls.map((a) => (
            <button type="button" key={a.kind} onClick={() => move(a)}>
              {a.kind === "draw"
                ? tr(lang, "Draw a tile", "برداشتن مهره")
                : a.kind === "pass"
                  ? tr(lang, "Pass turn", "رد کردن نوبت")
                  : tr(lang, "Start next round", "شروع دور بعد")}
            </button>
          ))}
        </div>
      )}
      <p className="family-hint">
        {selected
          ? tr(
              lang,
              "Choose the left or right end.",
              "سمت راست یا چپ را انتخاب کنید.",
            )
          : tr(
              lang,
              "Tap a playable tile, or drag it to a matching end.",
              "روی مهرهٔ قابل بازی بزنید یا آن را به انتهای سازگار بکشید.",
            )}
      </p>
    </div>
  );
}
