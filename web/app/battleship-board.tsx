"use client";
import { useState, useRef, type KeyboardEvent } from "react";
import {
  Check,
  Crosshair,
  RotateCw,
  Shield,
  Shuffle,
  Undo2,
  Waves,
} from "lucide-react";
import "./battleship-board.css";

type Action = {
  kind: string;
  from?: number;
  to?: number;
  card?: string;
  suit?: string;
};
type Lang = "en" | "fa";
type BattleView = {
  phase: "placement" | "play" | "finished";
  turn: number;
  width: number;
  height: number;
  ready: boolean[];
  shots: number[][];
  remaining: number[];
  ownShips?: number[][];
  nextShip?: number;
  lastShot?: {
    seat: number;
    cell: number;
    outcome: "miss" | "hit" | "sunk";
    sunk?: number;
  };
  winner: number;
  legal: Action[];
};
type Props = {
  view: BattleView;
  seat: number;
  lang: Lang;
  busy: boolean;
  move: (a: Action) => void;
  spectator?: boolean;
};

const copy = {
  en: {
    fleet: "Your fleet",
    target: "Target waters",
    board: "Player",
    ships: "Ships afloat",
    place: "Arrange your fleet",
    placeHint: "Choose an orientation and tap any highlighted start square.",
    horizontal: "Horizontal",
    vertical: "Vertical",
    random: "Random fleet",
    undo: "Undo",
    reset: "Clear",
    ready: "Fleet ready",
    locked: "Fleet locked",
    opponentReady: "Opponent ready",
    opponentPlacing: "Opponent arranging",
    watch: "Spectator view · private fleets hidden",
    private: "Unrevealed opponent squares remain hidden",
    you: "You",
    placeShip: "Place ship",
    readyHint: "All five ships are placed. Lock your fleet to begin.",
    waiting: "Waiting for the other fleet",
    fireHint: "Choose an untried target square to fire.",
    waitingTurn: "Opponent's turn · watch your fleet",
    yourTurn: "Your turn to fire",
    complete: "Battle complete",
    miss: "Miss",
    hit: "Hit",
    sunk: "Ship sunk",
    unknown: "Untried",
    ship: "Ship",
    water: "Water",
    last: "Last shot",
    player: "Player",
    length: "squares",
    shipsPlaced: "Fleet placed",
    ownReady: "You are ready",
    shotLegend: "Shot outcomes",
    dataError: "Waiting for board data",
    placePreview: "Valid ship placement",
    unavailable: "Unavailable",
    opponent: "Opponent",
  },
  fa: {
    fleet: "ناوگان شما",
    target: "آب‌های حریف",
    board: "بازیکن",
    ships: "کشتی سالم",
    place: "ناوگان خود را بچینید",
    placeHint: "جهت را انتخاب کنید و روی یکی از خانه‌های شروع روشن بزنید.",
    horizontal: "افقی",
    vertical: "عمودی",
    random: "چیدمان تصادفی",
    undo: "برگردان",
    reset: "پاک کردن",
    ready: "ناوگان آماده",
    locked: "ناوگان قفل شده",
    opponentReady: "حریف آماده است",
    opponentPlacing: "حریف در حال چیدن",
    watch: "حالت تماشا · ناوگان‌ها مخفی‌اند",
    private: "خانه‌های امتحان‌نشده حریف مخفی می‌مانند",
    you: "شما",
    placeShip: "قرار دادن کشتی",
    readyHint: "هر پنج کشتی چیده شده‌اند؛ آماده شوید تا بازی آغاز شود.",
    waiting: "منتظر ناوگان حریف",
    fireHint: "یک خانه امتحان‌نشده از صفحه حریف را انتخاب کنید.",
    waitingTurn: "نوبت حریف · مراقب ناوگان خود باشید",
    yourTurn: "نوبت شلیک شما",
    complete: "پایان نبرد",
    miss: "خطا",
    hit: "اصابت",
    sunk: "کشتی غرق شد",
    unknown: "امتحان‌نشده",
    ship: "کشتی",
    water: "آب",
    last: "آخرین شلیک",
    player: "بازیکن",
    length: "خانه",
    shipsPlaced: "کشتی‌های چیده‌شده",
    ownReady: "شما آماده‌اید",
    shotLegend: "نتیجه شلیک‌ها",
    dataError: "در انتظار داده‌های صفحه",
    placePreview: "چیدمان مجاز کشتی",
    unavailable: "غیرمجاز",
    opponent: "حریف",
  },
};
const fleetLengths = [5, 4, 3, 3, 2];
const coord = (i: number, width: number) =>
  `${String.fromCharCode(65 + (i % width))}${Math.floor(i / width) + 1}`;

function OceanGrid({
  width,
  height,
  shot,
  ships,
  selectedStart,
  placement,
  orientation,
  canPlace,
  canFire,
  busy,
  title,
  remaining,
  lang,
  last,
  action,
  visible,
}: {
  width: number;
  height: number;
  shot: number[];
  ships: number[][];
  selectedStart: number | null;
  placement: boolean;
  orientation: "h" | "v";
  canPlace: ReadonlyMap<number, Action>;
  canFire: ReadonlySet<number>;
  busy: boolean;
  title: string;
  remaining?: number;
  lang: Lang;
  last?: number;
  action: (cell: number) => void;
  visible: boolean;
}) {
  const t = copy[lang];
  const [focus, setFocus] = useState(0);
  const [hover, setHover] = useState<number | null>(null);
  const refs = useRef<Array<HTMLButtonElement | null>>([]);
  const previewStart = hover ?? selectedStart;
  const preview = new Set<number>();
  const possible =
    previewStart === null ? undefined : canPlace.get(previewStart);
  if (possible && possible.from !== undefined && possible.to !== undefined) {
    const step = orientation === "v" ? width : 1;
    for (let i = possible.from; i <= possible.to; i += step) preview.add(i);
  }
  const fleet = new Map<
    number,
    { id: number; direction: "h" | "v"; part: "first" | "middle" | "last" }
  >();
  for (let n = 0; n < ships.length; n++) {
    const ship = ships[n],
      direction = ship.length > 1 && ship[1] - ship[0] === width ? "v" : "h";
    ship.forEach((cell, i) =>
      fleet.set(cell, {
        id: n,
        direction,
        part: i === 0 ? "first" : i === ship.length - 1 ? "last" : "middle",
      }),
    );
  }
  function key(e: KeyboardEvent<HTMLButtonElement>, i: number) {
    let next = i;
    if (e.key === "ArrowRight") next = (i % width) + 1 < width ? i + 1 : i;
    else if (e.key === "ArrowLeft") next = i % width > 0 ? i - 1 : i;
    else if (e.key === "ArrowDown")
      next = i + width < width * height ? i + width : i;
    else if (e.key === "ArrowUp") next = i >= width ? i - width : i;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = width * height - 1;
    else return;
    e.preventDefault();
    refs.current[next]?.focus();
  }
  return (
    <section
      className={"battle-ocean" + (visible ? " battle-mobile-show" : "")}
      data-placement={placement ? "true" : undefined}
    >
      <div className="battle-ocean-title">
        <b>{title}</b>
        {remaining !== undefined && (
          <span>
            <Shield size={14} /> {remaining} {t.ships}
          </span>
        )}
      </div>
      <div
        className="battle-grid"
        dir="ltr"
        role="group"
        aria-label={title}
        style={{
          gridTemplateColumns: `1.05em repeat(${width}, minmax(0, 1fr))`,
        }}
      >
        <span aria-hidden="true" />
        {Array.from({ length: width }, (_, c) => (
          <span
            className="battle-coordinate"
            key={"col" + c}
            aria-hidden="true"
          >
            {String.fromCharCode(65 + c)}
          </span>
        ))}
        {Array.from({ length: height }, (_, r) => [
          <span
            className="battle-coordinate"
            key={"row" + r}
            aria-hidden="true"
          >
            {r + 1}
          </span>,
          ...Array.from({ length: width }, (_, c) => {
            const i = r * width + c,
              state = shot[i] ?? 0,
              ship = fleet.get(i);
            const enabled =
              !busy && (placement ? canPlace.has(i) : canFire.has(i));
            const stateWord =
              state === 1
                ? t.miss
                : state === 2
                  ? t.hit
                  : state === 3
                    ? t.sunk
                    : ship !== undefined
                      ? t.ship
                      : placement
                        ? t.water
                        : t.unknown;
            const cls = [
              "battle-cell",
              "battle-cell-" + state,
              ship !== undefined ? "battle-ship" : "",
              preview.has(i) ? "battle-preview" : "",
              selectedStart === i ? "battle-selected" : "",
              enabled ? "battle-available" : "",
              last === i ? "battle-last-shot" : "",
            ]
              .filter(Boolean)
              .join(" ");
            return (
              <button
                type="button"
                className={cls}
                key={i}
                data-cell={i}
                data-ship={ship?.id}
                data-direction={ship?.direction}
                data-part={ship?.part}
                ref={(el) => {
                  refs.current[i] = el;
                }}
                aria-label={`${coord(i, width)} · ${stateWord}${enabled && placement ? " · " + t.placePreview : ""}`}
                aria-disabled={!enabled}
                tabIndex={i === focus ? 0 : -1}
                onFocus={() => {
                  setFocus(i);
                  if (placement) setHover(i);
                }}
                onBlur={() => setHover(null)}
                onPointerEnter={() => {
                  if (placement) setHover(i);
                }}
                onPointerLeave={() => setHover(null)}
                onKeyDown={(e) => key(e, i)}
                onClick={() => {
                  if (enabled) action(i);
                }}
              >
                <span
                  className="battle-shot-mark"
                  aria-hidden="true"
                  key={state + ":" + (last === i)}
                >
                  {state === 1
                    ? "•"
                    : state === 2
                      ? "×"
                      : state === 3
                        ? "✦"
                        : ""}
                </span>
              </button>
            );
          }),
        ])}
      </div>
    </section>
  );
}

export function BattleshipBoard({
  view,
  seat,
  busy,
  lang,
  move,
  spectator = false,
}: Props) {
  const t = copy[lang];
  const [orientation, setOrientation] = useState<"h" | "v">("h");
  const [mobile, setMobile] = useState<"target" | "fleet">("target");
  const [selection, setSelection] = useState<number | null>(null);
  const own = spectator || seat < 0 || seat > 1 ? 0 : seat;
  const other = 1 - own;
  const placing = view.phase === "placement";
  const placement = placing && !spectator && !view.ready?.[own];
  const shots = view.shots;
  const ships = spectator ? [] : (view.ownShips ?? []);
  const legal = spectator ? [] : (view.legal ?? []);
  const available = (kind: string) =>
    !busy && legal.some((a) => a.kind === kind);
  const canPlace = new Map<number, Action>();
  const canFire = new Set<number>();
  for (const a of legal) {
    if (a.kind === "place" && a.from !== undefined && a.to !== undefined) {
      const isHorizontal =
        Math.floor(a.from / view.width) === Math.floor(a.to / view.width);
      if ((orientation === "h") === isHorizontal) canPlace.set(a.from, a);
    } else if (a.kind === "fire" && a.to !== undefined) canFire.add(a.to);
  }
  const last = view.lastShot;
  const ownLast = last?.seat === other ? last.cell : undefined;
  const otherLast = last?.seat === own ? last.cell : undefined;
  const remaining = view.remaining ?? [5, 5];
  if (!shots?.[own] || !shots?.[other] || !view.width || !view.height)
    return <p>{t.dataError}</p>;
  const fleetTitle = spectator ? `${t.board} 1` : t.fleet;
  const targetTitle = spectator ? `${t.board} 2` : t.target;
  const phaseLabel = spectator
    ? t.watch
    : placing
      ? placement
        ? t.place
        : t.waiting
      : view.phase === "finished"
        ? t.complete
        : view.turn === seat
          ? t.yourTurn
          : t.waitingTurn;
  const showOwn = placing && !spectator;
  const selected =
    selection !== null && canPlace.has(selection) ? selection : null;
  function placeSelected() {
    if (selected === null || busy) return;
    const a = canPlace.get(selected);
    if (a) {
      move(a);
      setSelection(null);
    }
  }
  return (
    <div className="battle-arena">
      <div className="battle-heading">
        <span className="battle-icon">
          <Waves size={22} />
        </span>
        <div>
          <b>{phaseLabel}</b>
          <small>
            {placing && !spectator
              ? placement
                ? view.nextShip
                  ? t.placeHint
                  : t.readyHint
                : t.locked
              : !spectator && view.phase === "play" && view.turn === seat
                ? t.fireHint
                : spectator
                  ? t.watch
                  : t.private}
          </small>
        </div>
      </div>
      {placing && (
        <div className="battle-ready-row">
          {[own, other].map((p) => (
            <span className={view.ready?.[p] ? "battle-ready" : ""} key={p}>
              {view.ready?.[p] ? <Check size={14} /> : <Waves size={14} />}
              {spectator
                ? `${t.player} ${p + 1}`
                : p === own
                  ? view.ready?.[p]
                    ? t.ownReady
                    : t.place
                  : view.ready?.[p]
                    ? t.opponentReady
                    : t.opponentPlacing}
            </span>
          ))}
        </div>
      )}
      {placement && (
        <div className="battle-setup">
          <div className="battle-fleet-list" aria-label={t.shipsPlaced}>
            {fleetLengths.map((len, i) => (
              <div
                key={i}
                className={
                  i < ships.length
                    ? "battle-fleet-done"
                    : i === ships.length
                      ? "battle-fleet-next"
                      : ""
                }
                aria-label={`${t.ship} ${i + 1}: ${len} ${t.length}`}
              >
                {Array.from({ length: len }, (_, j) => (
                  <i key={j} />
                ))}
                {i < ships.length && <Check size={12} />}
              </div>
            ))}
          </div>
          <div className="battle-setup-actions">
            {view.nextShip !== 0 && (
              <div
                className="battle-segment"
                role="group"
                aria-label={t.horizontal + " / " + t.vertical}
              >
                <button
                  type="button"
                  disabled={busy}
                  aria-pressed={orientation === "h"}
                  onClick={() => {
                    setOrientation("h");
                    setSelection(null);
                  }}
                >
                  <span aria-hidden="true">▬</span>
                  {t.horizontal}
                </button>
                <button
                  type="button"
                  disabled={busy}
                  aria-pressed={orientation === "v"}
                  onClick={() => {
                    setOrientation("v");
                    setSelection(null);
                  }}
                >
                  <span aria-hidden="true">▮</span>
                  {t.vertical}
                </button>
              </div>
            )}
            <button
              type="button"
              className="battle-icon-button"
              disabled={!available("random")}
              onClick={() => {
                setSelection(null);
                move({ kind: "random" });
              }}
            >
              <Shuffle size={15} />
              {t.random}
            </button>
            <button
              type="button"
              className="battle-icon-button"
              disabled={!available("undo")}
              onClick={() => {
                setSelection(null);
                move({ kind: "undo" });
              }}
            >
              <Undo2 size={15} />
              {t.undo}
            </button>
            <button
              type="button"
              className="battle-icon-button"
              disabled={!available("reset")}
              onClick={() => {
                setSelection(null);
                move({ kind: "reset" });
              }}
            >
              <RotateCw size={15} />
              {t.reset}
            </button>
          </div>
        </div>
      )}
      {!showOwn && (
        <div
          className="battle-switch battle-segment"
          role="group"
          aria-label={fleetTitle + " / " + targetTitle}
        >
          <button
            type="button"
            aria-pressed={mobile === "fleet"}
            onClick={() => setMobile("fleet")}
          >
            <Shield size={16} />
            {fleetTitle}
          </button>
          <button
            type="button"
            aria-pressed={mobile === "target"}
            onClick={() => setMobile("target")}
          >
            <Crosshair size={16} />
            {targetTitle}
          </button>
        </div>
      )}
      <div className={"battle-boards" + (showOwn ? " battle-single" : "")}>
        <OceanGrid
          width={view.width}
          height={view.height}
          shot={shots[own]}
          ships={ships}
          selectedStart={selected}
          placement={placement}
          orientation={orientation}
          canPlace={canPlace}
          canFire={new Set()}
          busy={busy || spectator}
          title={fleetTitle}
          remaining={remaining[own]}
          lang={lang}
          last={ownLast}
          action={(cell) => setSelection(cell)}
          visible={showOwn || mobile === "fleet"}
        />
        {!showOwn && (
          <OceanGrid
            width={view.width}
            height={view.height}
            shot={shots[other]}
            ships={[]}
            selectedStart={null}
            placement={false}
            orientation={orientation}
            canPlace={new Map()}
            canFire={canFire}
            busy={busy || spectator}
            title={targetTitle}
            remaining={remaining[other]}
            lang={lang}
            last={otherLast}
            action={(cell) => move({ kind: "fire", to: cell })}
            visible={mobile === "target"}
          />
        )}
      </div>
      {placement && (
        <div className="battle-confirm">
          {view.nextShip !== 0 ? (
            <button
              type="button"
              className="battle-main-button"
              disabled={selected === null || busy}
              onClick={placeSelected}
            >
              <Check size={18} />
              {t.placeShip} · {view.nextShip} {t.length}
              {selected !== null && (
                <>
                  {" "}
                  · <span dir="ltr">{coord(selected, view.width)}</span>
                </>
              )}
            </button>
          ) : (
            <button
              type="button"
              className="battle-main-button"
              disabled={!available("ready")}
              onClick={() => move({ kind: "ready" })}
            >
              <Check size={18} />
              {t.ready}
            </button>
          )}
        </div>
      )}
      {last && (
        <div
          className={"battle-feedback battle-feedback-" + last.outcome}
          role="status"
          aria-live="polite"
        >
          <Crosshair size={18} />
          <span>
            <strong>
              {t.last} · {t[last.outcome]}
            </strong>{" "}
            <b dir="ltr">{coord(last.cell, view.width)}</b> ·{" "}
            {spectator
              ? `${t.player} ${last.seat + 1}`
              : last.seat === own
                ? t.you
                : t.opponent}
            {last.outcome === "sunk" && last.sunk
              ? ` · ${last.sunk} ${t.length}`
              : ""}
          </span>
        </div>
      )}
      <div className="battle-legend" aria-label={t.shotLegend}>
        <span>
          <i className="legend-miss">•</i>
          {t.miss}
        </span>
        <span>
          <i className="legend-hit">×</i>
          {t.hit}
        </span>
        <span>
          <i className="legend-sunk">✦</i>
          {t.sunk}
        </span>
      </div>
    </div>
  );
}
