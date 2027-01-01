"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  Gamepad2,
  LoaderCircle,
  Plus,
  RefreshCw,
  X,
  Trophy,
  Users,
  Dices,
  Check,
  Spade,
  ChevronDown,
  Flag,
} from "lucide-react";

type Lang = "en" | "fa";
type Kind =
  "tic-tac-toe" | "connect-four" | "backgammon" | "hokm" | "snakes" | "haft";
type Action = {
  kind: string;
  from?: number;
  to?: number;
  card?: string;
  suit?: string;
};
type Player = {
  id: string;
  name: string;
  username: string;
  seat: number;
  accepted: boolean;
  available: boolean;
};
type Room = {
  id: string;
  chat: string;
  title: string;
  kind: Kind;
  creator: string;
  status: "invited" | "active" | "finished" | "cancelled";
  revision: number;
  updatedAt: number;
  seat: number;
  players: Player[];
  winners: number[] | null;
  view?: View;
};
type Person = { id: string; name: string; username: string };
type Chat = { id: string; title: string; encrypted?: boolean };
type View = {
  turn: number;
  legal: Action[];
  width?: number;
  height?: number;
  cells?: number[];
  winning?: number[];
  last?: number;
  positions?: number[];
  links?: Record<string, number>;
  die?: number;
  lastSeat?: number;
  landed?: number;
  points?: number[];
  bar?: number[];
  off?: number[];
  dice?: number[];
  rolled?: number[];
  lastRoll?: number[];
  lastRollSeat?: number;
  hand?: string[];
  counts?: number[];
  top?: string;
  suit?: string;
  pendingDraw?: number;
  direction?: number;
  drawPile?: number;
  phase?: string;
  hakem?: number;
  handNumber?: number;
  trump?: string;
  trick?: { seat: number; card: string }[];
  lastTrick?: { seat: number; card: string }[];
  lastTrickWinner?: number;
  tricks?: number[];
  scores?: number[];
  lastHand?: { winner: number; points: number; tricks: number[] };
};
const catalog: {
  kind: Kind;
  en: string;
  fa: string;
  icon: string;
  min: number;
  max: number;
  rulesEn: string;
  rulesFa: string;
}[] = [
  {
    kind: "tic-tac-toe",
    en: "Tic-tac-toe",
    fa: "دوز",
    icon: "✕",
    min: 2,
    max: 2,
    rulesEn: "Three in a row wins. Fill the board without a line for a draw.",
    rulesFa: "سه مهره پشت‌سرهم، برنده است. اگر صفحه پر شود و خطی نباشد، مساوی.",
  },
  {
    kind: "connect-four",
    en: "Connect Four",
    fa: "چهار در یک ردیف",
    icon: "●",
    min: 2,
    max: 2,
    rulesEn: "Drop a disc into a column. Four in any direction wins.",
    rulesFa: "مهره را در یک ستون بیندازید. چهار مهره در هر جهت، برنده است.",
  },
  {
    kind: "backgammon",
    en: "Backgammon",
    fa: "تخته‌نرد",
    icon: "⚄",
    min: 2,
    max: 2,
    rulesEn:
      "Roll, use both dice when legal, enter from the bar first, hit single checkers and bear off all 15. No doubling cube.",
    rulesFa:
      "تاس بیندازید، هر دو تاس را در صورت امکان استفاده کنید، ابتدا مهره‌های روی بار را وارد کنید و هر ۱۵ مهره را خارج کنید. بدون داو.",
  },
  {
    kind: "hokm",
    en: "Hokm",
    fa: "حکم",
    icon: "♠",
    min: 4,
    max: 4,
    rulesEn:
      "Seats 1+3 versus 2+4. Hakem chooses trump after five cards. Follow suit; first seven tricks wins the hand; first team to seven points wins the match. A 7–0 hand scores two or three.",
    rulesFa:
      "صندلی‌های ۱ و ۳ مقابل ۲ و ۴. حاکم با پنج کارت حکم را تعیین می‌کند. خال زمینه اجباری است. هفت دست، برندهٔ دور و هفت امتیاز، برنده بازی. کوت ۲ یا ۳ امتیاز.",
  },
  {
    kind: "snakes",
    en: "Snakes & ladders",
    fa: "مارپله",
    icon: "↗",
    min: 2,
    max: 4,
    rulesEn:
      "Roll and follow snakes or ladders. Exact roll to 100 wins; a six does not grant another turn.",
    rulesFa:
      "تاس بیندازید و مسیر مارها و نردبان‌ها را طی کنید. با عدد دقیق به خانه ۱۰۰ برسید. شش، نوبت اضافه ندارد.",
  },
  {
    kind: "haft",
    en: "Haft Khabis",
    fa: "هفت خبیث",
    icon: "7",
    min: 2,
    max: 4,
    rulesEn:
      "Match suit or rank. Seven stacks +2, ace skips, ten reverses, jack changes suit. Drawing ends your turn; first empty hand wins.",
    rulesFa:
      "خال یا رتبه را تطبیق دهید. هفت +۲ قابل جمع، آس رد کردن نوبت، ده تغییر جهت و سرباز تغییر خال. کارت کشیدن پایان نوبت است؛ اولین دست خالی برنده.",
  },
];
const words = {
  en: {
    games: "Games",
    intro: "Play together, right inside GoChat.",
    all: "Your games",
    new: "New game",
    invite: "Invite to play",
    waiting: "Waiting for players",
    active: "In progress",
    finished: "Finished",
    cancelled: "Cancelled",
    accept: "Accept invitation",
    decline: "Decline",
    cancel: "Cancel game",
    resign: "Resign",
    rematch: "Play again",
    myturn: "Your turn",
    turn: "Turn",
    choose: "Choose a game",
    players: "Choose players",
    start: "Send invitation",
    you: "You",
    ready: "Ready",
    notReady: "Invited",
    back: "Back",
    close: "Close",
    empty: "No games yet. Start one from a conversation.",
    selectChat: "Open a conversation to invite friends.",
    privacy:
      "Games are server-managed and not end-to-end encrypted. No money or stakes.",
    updated: "Game changed; refreshed.",
    invalid: "That move is not allowed.",
    error: "Could not complete the game action.",
    loading: "Loading games",
    roll: "Roll dice",
    draw: "Draw",
    chooseSuit: "Choose a suit",
    trump: "Trump",
    hakem: "Hakem",
    team: "Team",
    tricks: "Tricks",
    points: "Points",
    round: "Hand",
    hand: "Your hand",
    lastTrick: "Last trick",
    winner: "Winner",
    drawn: "Draw",
    bar: "Bar",
    off: "Off",
    remaining: "Dice remaining",
    choosePiece: "Select a checker, then its destination.",
    unavailable: "A player is no longer available.",
    confirmResign: "End this game by resigning?",
    confirmCancel: "Cancel this game?",
    refresh: "Refresh",
    match: "Match",
    noMoves: "Waiting for the other players",
    direction: "Direction",
    deck: "Cards remaining",
    pending: "Penalty",
    yourCards: "Cards",
    lastRoll: "Last roll",
    rules: "Rules",
    current: "Current game",
    allChat: "All conversations",
    selectedChat: "This conversation",
    expired: "Session expired",
    partner: "Partner",
    opponent: "Opponent",
    youWin: "You win!",
    won: "won",
    noEligible: "Not enough members. Create a group or add players first.",
    invitations: "Game invitations",
    onBoard: "On board",
  },
  fa: {
    games: "بازی‌ها",
    intro: "با دوستانت، همین‌جا در گوچت بازی کن.",
    all: "بازی‌های شما",
    new: "بازی جدید",
    invite: "دعوت به بازی",
    waiting: "در انتظار بازیکنان",
    active: "در حال بازی",
    finished: "پایان‌یافته",
    cancelled: "لغوشده",
    accept: "پذیرش دعوت",
    decline: "رد دعوت",
    cancel: "لغو بازی",
    resign: "انصراف از بازی",
    rematch: "بازی دوباره",
    myturn: "نوبت شماست",
    turn: "نوبت",
    choose: "انتخاب بازی",
    players: "انتخاب بازیکنان",
    start: "ارسال دعوت",
    you: "شما",
    ready: "آماده",
    notReady: "دعوت‌شده",
    back: "بازگشت",
    close: "بستن",
    empty: "هنوز بازی‌ای نیست. از یک گفتگو شروع کن.",
    selectChat: "برای دعوت دوستان یک گفتگو را باز کن.",
    privacy:
      "بازی‌ها روی سرور مدیریت می‌شوند و رمزنگاری سرتاسری ندارند. بدون پول یا شرط‌بندی.",
    updated: "بازی تغییر کرد؛ به‌روز شد.",
    invalid: "این حرکت مجاز نیست.",
    error: "انجام عملیات بازی ممکن نشد.",
    loading: "در حال بارگیری بازی‌ها",
    roll: "تاس انداختن",
    draw: "کارت کشیدن",
    chooseSuit: "انتخاب خال",
    trump: "حکم",
    hakem: "حاکم",
    team: "تیم",
    tricks: "دست‌ها",
    points: "امتیاز",
    round: "دور",
    hand: "کارت‌های شما",
    lastTrick: "دست قبلی",
    winner: "برنده",
    drawn: "مساوی",
    bar: "بار",
    off: "خارج‌شده",
    remaining: "تاس‌های باقی‌مانده",
    choosePiece: "مهره و سپس مقصد را انتخاب کنید.",
    unavailable: "یک بازیکن دیگر در دسترس نیست.",
    confirmResign: "از بازی انصراف می‌دهید؟",
    confirmCancel: "بازی لغو شود؟",
    refresh: "به‌روزرسانی",
    match: "مسابقه",
    noMoves: "در انتظار بازیکنان دیگر",
    direction: "جهت",
    deck: "کارت‌های باقی‌مانده",
    pending: "جریمه",
    yourCards: "کارت",
    lastRoll: "آخرین تاس",
    rules: "قوانین",
    current: "بازی فعلی",
    allChat: "همه گفتگوها",
    selectedChat: "این گفتگو",
    expired: "نشست منقضی شده",
    partner: "هم‌تیمی",
    opponent: "حریف",
    youWin: "شما برنده شدی!",
    won: "برنده شد",
    noEligible: "اعضای کافی وجود ندارند؛ ابتدا گروه بسازید یا عضو اضافه کنید.",
    invitations: "دعوت‌های بازی",
    onBoard: "روی صفحه",
  },
};
type Word = keyof typeof words.en;
const suits: Record<string, string> = { S: "♠", H: "♥", D: "♦", C: "♣" };
const suitFa: Record<string, string> = {
    S: "پیک",
    H: "دل",
    D: "خشت",
    C: "گشنیز",
  },
  suitEn: Record<string, string> = {
    S: "Spades",
    H: "Hearts",
    D: "Diamonds",
    C: "Clubs",
  };
const colors = ["#078b75", "#f46453", "#7e66de", "#d59b24"];
function gameInfo(kind: Kind) {
  return catalog.find((x) => x.kind === kind)!;
}
function title(kind: Kind, lang: Lang) {
  return gameInfo(kind)[lang];
}
function tFor(lang: Lang) {
  return (k: Word) => words[lang][k];
}
function who(r: Room, seat: number, lang: Lang) {
  return seat === r.seat
    ? words[lang].you
    : r.players.find((p) => p.seat === seat)?.name || "—";
}
async function api<T>(path: string, body?: object): Promise<T> {
  const res = await fetch("/api/v1/" + path, {
    cache: "no-store",
    credentials: "same-origin",
    ...(body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        }),
  });
  const data = await res.json().catch(() => ({ error: "error" }));
  if (!res.ok) throw Error(data.error || "error");
  return data as T;
}
export function useGames(user: string) {
  const [rooms, setRooms] = useState<Room[]>([]),
    [loading, setLoading] = useState(false);
  const ref = useRef(user);
  ref.current = user;
  const seq = useRef(0);
  const refresh = useCallback(async () => {
    if (!user) return;
    const n = ++seq.current;
    try {
      const result = await api<Room[]>("games");
      if (ref.current === user && n === seq.current) setRooms(result);
    } catch {}
  }, [user]);
  useEffect(() => {
    setRooms([]);
    if (!user) return;
    setLoading(true);
    void refresh().finally(() => {
      if (ref.current === user) setLoading(false);
    });
    let timeout: ReturnType<typeof setTimeout> | undefined;
    const sync = () => {
      clearTimeout(timeout);
      timeout = setTimeout(() => void refresh(), 250);
    };
    window.addEventListener("gochat-sync", sync);
    const timer = setInterval(() => void refresh(), 15000);
    return () => {
      window.removeEventListener("gochat-sync", sync);
      clearTimeout(timeout);
      clearInterval(timer);
    };
  }, [user, refresh]);
  return { rooms, loading, refresh };
}
export function GameButton({
  lang,
  count,
  onClick,
  chat = false,
}: {
  lang: Lang;
  count: number;
  onClick: () => void;
  chat?: boolean;
}) {
  return (
    <button
      className="icon game-launch"
      title={chat ? words[lang].invite : words[lang].games}
      aria-label={chat ? words[lang].invite : words[lang].games}
      onClick={onClick}
    >
      <Gamepad2 size={22} />
      {count > 0 && <span className="game-badge">{Math.min(count, 99)}</span>}
    </button>
  );
}
function GameIcon({ kind }: { kind: Kind }) {
  return (
    <span className={"game-icon game-icon-" + kind} aria-hidden>
      {kind === "snakes" ? (
        <ArrowUpRight size={25} />
      ) : kind === "backgammon" ? (
        <Dices size={24} />
      ) : kind === "hokm" ? (
        <Spade size={24} />
      ) : (
        gameInfo(kind).icon
      )}
    </span>
  );
}
function Card({
  value,
  onClick,
  disabled = false,
  selected = false,
}: {
  value: string;
  onClick?: () => void;
  disabled?: boolean;
  selected?: boolean;
}) {
  const s = value.slice(-1),
    rank = value.slice(0, -1),
    red = s === "H" || s === "D";
  return onClick ? (
    <button
      type="button"
      className={
        "playing-card " + (red ? "red " : "") + (selected ? "card-picked" : "")
      }
      disabled={disabled}
      onClick={onClick}
      aria-label={"Card " + value}
      dir="ltr"
    >
      <b>{rank}</b>
      <span>{suits[s]}</span>
    </button>
  ) : (
    <span
      dir="ltr"
      className={"playing-card static " + (red ? "red" : "")}
      aria-label={"Card " + value}
    >
      <b>{rank}</b>
      <span>{suits[s]}</span>
    </span>
  );
}
function Dice({ n }: { n: number }) {
  return (
    <span className="game-die" aria-label={"Dice " + n}>
      {["", "⚀", "⚁", "⚂", "⚃", "⚄", "⚅"][n] || "—"}
    </span>
  );
}
function GridBoard({
  room,
  lang,
  move,
  busy,
}: {
  room: Room;
  lang: Lang;
  move: (action: Action) => void;
  busy: boolean;
}) {
  const v = room.view!,
    legal = room.status === "active" ? v.legal || [] : [],
    four = room.kind === "connect-four",
    w = v.width || 3;
  return (
    <div
      dir="ltr"
      className={"grid-game " + (four ? "connect-board" : "tic-board")}
      style={{ "--cols": w } as React.CSSProperties}
    >
      {four && (
        <div className="drop-row">
          {Array.from({ length: w }, (_, col) => {
            const a = legal.find((a) => a.kind === "drop" && a.to === col);
            return (
              <button
                key={col}
                aria-label={"Drop column " + (col + 1)}
                disabled={busy || !a}
                onClick={() => a && move(a)}
              >
                <ChevronDown size={20} />
              </button>
            );
          })}
        </div>
      )}
      <div className="grid-cells">
        {(v.cells || []).map((cell, i) => {
          const a = legal.find((a) => a.kind === "place" && a.to === i),
            winning = v.winning?.includes(i),
            cls =
              "grid-cell " +
              (cell >= 0 ? "filled seat-" + cell : "") +
              (winning ? " won-cell" : "") +
              (v.last === i ? " last-cell" : "");
          const piece = cell < 0 ? "" : four ? "●" : cell === 0 ? "×" : "○";
          return four ? (
            <span key={i} className={cls}>
              {piece}
            </span>
          ) : (
            <button
              key={i}
              className={cls}
              aria-label={"Cell " + (i + 1)}
              disabled={busy || !a}
              onClick={() => a && move(a)}
            >
              {piece}
            </button>
          );
        })}
      </div>
    </div>
  );
}
function snakeXY(n: number) {
  const row = Math.floor((n - 1) / 10),
    col = (n - 1) % 10;
  return [((row % 2 ? 9 - col : col) + 0.5) * 100, (9 - row + 0.5) * 100];
}
function SnakesBoard({
  room,
  lang,
  move,
  busy,
}: {
  room: Room;
  lang: Lang;
  move: (a: Action) => void;
  busy: boolean;
}) {
  const v = room.view!,
    t = tFor(lang),
    roll =
      room.status === "active"
        ? (v.legal || []).find((a) => a.kind === "roll")
        : undefined;
  const cells = Array.from({ length: 100 }, (_, i) => {
    const row = 9 - Math.floor(i / 10),
      col = i % 10;
    return row * 10 + (row % 2 ? 10 - col : col + 1);
  });
  return (
    <div className="snakes-wrap" dir="ltr">
      <div className="snake-board">
        {cells.map((n) => (
          <div
            key={n}
            className={"snake-cell " + (n === 100 ? "finish-cell" : "")}
          >
            <small>{n}</small>
            <div className="snake-tokens">
              {(v.positions || []).map((p, s) =>
                p === n ? (
                  <span
                    key={s}
                    style={{ background: colors[s] }}
                    title={who(room, s, lang)}
                  >
                    {s + 1}
                  </span>
                ) : null,
              )}
            </div>
          </div>
        ))}
        <svg viewBox="0 0 1000 1000" className="snake-paths" aria-hidden>
          {Object.entries(v.links || {}).map(([k, end]) => {
            const start = Number(k),
              [x, y] = snakeXY(start),
              [a, b] = snakeXY(end),
              up = end > start;
            const mx = (x + a) / 2,
              my = (y + b) / 2;
            return (
              <g key={k}>
                {up ? (
                  <>
                    <path
                      d={`M${x - 10} ${y} L${a - 10} ${b} M${x + 10} ${y} L${a + 10} ${b}`}
                      stroke="#148866"
                      strokeWidth="8"
                      opacity=".8"
                      fill="none"
                    />
                    {Array.from({ length: 7 }, (_, i) => (
                      <path
                        key={i}
                        d={`M${x + ((a - x) * i) / 7 - 14} ${y + ((b - y) * i) / 7} l28 0`}
                        stroke="#148866"
                        strokeWidth="6"
                      />
                    ))}
                  </>
                ) : (
                  <path
                    d={`M${x} ${y} Q${mx + 65} ${y}, ${mx} ${my} T${a} ${b}`}
                    stroke="#e45858"
                    strokeWidth="15"
                    strokeLinecap="round"
                    fill="none"
                    opacity=".75"
                  />
                )}
                <circle
                  cx={x}
                  cy={y}
                  r={13}
                  fill={up ? "#148866" : "#e45858"}
                />
              </g>
            );
          })}
        </svg>
      </div>
      <div className="game-controls" dir={lang === "fa" ? "rtl" : "ltr"}>
        <span>
          {(v.lastSeat ?? -1) >= 0 && (
            <>
              {who(room, v.lastSeat!, lang)}: <Dice n={v.die || 0} />
            </>
          )}
        </span>
        <button
          className="primary"
          disabled={!roll || busy}
          onClick={() => roll && move(roll)}
        >
          {busy ? <LoaderCircle className="spin" /> : <Dices />}
          {t("roll")}
        </button>
      </div>
      <div className="game-position-list">
        {(v.positions || []).map((p, s) => (
          <span key={s}>
            <i style={{ background: colors[s] }} />
            {who(room, s, lang)} · {p}
          </span>
        ))}
      </div>
    </div>
  );
}
function BackgammonBoard({
  room,
  lang,
  move,
  busy,
}: {
  room: Room;
  lang: Lang;
  move: (a: Action) => void;
  busy: boolean;
}) {
  const v = room.view!,
    t = tFor(lang),
    [src, setSrc] = useState<number | null>(null);
  useEffect(() => setSrc(null), [room.revision]);
  const legal = room.status === "active" ? v.legal || [] : [],
    roll = legal.find((a) => a.kind === "roll"),
    moves = legal.filter((a) => a.kind === "move");
  const choose = (point: number) => {
    const to = moves.find((a) => a.from === src && a.to === point);
    if (src !== null && to) {
      move(to);
      return;
    }
    if (moves.some((a) => a.from === point)) setSrc(point);
    else setSrc(null);
  };
  function point(n: number, top: boolean) {
    const val = v.points?.[n - 1] || 0,
      amount = Math.abs(val),
      player = val > 0 ? 0 : 1,
      source = moves.some((a) => a.from === n),
      dest = src !== null && moves.some((a) => a.from === src && a.to === n);
    return (
      <button
        key={n}
        className={
          "bg-point " +
          (top ? "top" : "bottom") +
          (n % 2 ? " bg-alt" : "") +
          (src === n ? " chosen-point" : "") +
          (dest ? " valid-point" : "")
        }
        disabled={busy || (!source && !dest)}
        aria-label={"Point " + n + ", " + amount + " checkers"}
        onClick={() => choose(n)}
      >
        <small>{n}</small>
        <span className="bg-triangle" />
        <span className="checkers">
          {Array.from({ length: Math.min(amount, 5) }, (_, i) => (
            <i key={i} className={"checker checker-" + player}>
              {i === 4 && amount > 5 ? amount - 4 : ""}
            </i>
          ))}
        </span>
      </button>
    );
  }
  const barSource = moves.some((a) => a.from === 0),
    offDest = src !== null && moves.some((a) => a.from === src && a.to === 25);
  return (
    <div className="bg-wrap" dir="ltr">
      <div className="bg-legend" dir={lang === "fa" ? "rtl" : "ltr"}>
        {[0, 1].map((s) => (
          <span key={s}>
            <i className={"checker checker-" + s} />
            {who(room, s, lang)} {s === 0 ? "↓" : "↑"}
          </span>
        ))}
      </div>
      <div className="bg-table">
        <div className="bg-half">
          {[13, 14, 15, 16, 17, 18].map((n) => point(n, true))}
        </div>
        <div className="bg-half">
          {[19, 20, 21, 22, 23, 24].map((n) => point(n, true))}
        </div>
        <div className="bg-middle">
          <button
            className={src === 0 ? "chosen-point" : ""}
            disabled={!barSource || busy}
            onClick={() => choose(0)}
            aria-label="Select bar"
          >
            {t("bar")} ·{" "}
            <span className="checker checker-0">{v.bar?.[0] || 0}</span>
            <span className="checker checker-1">{v.bar?.[1] || 0}</span>
          </button>
          <button
            className={offDest ? "valid-point" : ""}
            disabled={!offDest || busy}
            onClick={() => choose(25)}
            aria-label="Bear off"
          >
            {t("off")} ·{" "}
            <span className="checker checker-0">{v.off?.[0] || 0}</span>
            <span className="checker checker-1">{v.off?.[1] || 0}</span>
          </button>
        </div>
        <div className="bg-half">
          {[12, 11, 10, 9, 8, 7].map((n) => point(n, false))}
        </div>
        <div className="bg-half">
          {[6, 5, 4, 3, 2, 1].map((n) => point(n, false))}
        </div>
      </div>
      <div dir={lang === "fa" ? "rtl" : "ltr"} className="game-controls">
        <div>
          {t("remaining")}:{" "}
          {(v.dice || []).map((d, i) => (
            <Dice key={i} n={d} />
          ))}
        </div>
        <button
          className="primary"
          disabled={!roll || busy}
          onClick={() => roll && move(roll)}
        >
          {busy ? <LoaderCircle className="spin" /> : <Dices />}
          {t("roll")}
        </button>
      </div>
      <p className="muted">
        {t("choosePiece")}{" "}
        {v.lastRoll && v.lastRoll.length > 0 && (
          <>
            {t("lastRoll")}:{" "}
            {v.lastRoll.map((d, i) => (
              <Dice key={i} n={d} />
            ))}
          </>
        )}
      </p>
    </div>
  );
}
function CardsBoard({
  room,
  lang,
  move,
  busy,
}: {
  room: Room;
  lang: Lang;
  move: (a: Action) => void;
  busy: boolean;
}) {
  const v = room.view!,
    t = tFor(lang),
    hokm = room.kind === "hokm",
    [jack, setJack] = useState("");
  useEffect(() => setJack(""), [room.revision]);
  const legal = room.status === "active" ? v.legal || [] : [],
    draw = legal.find((a) => a.kind === "draw"),
    trumps = legal.filter((a) => a.kind === "trump");
  const pick = (c: string) => {
    const actions = legal.filter((a) => a.kind === "play" && a.card === c);
    if (actions.length === 1) {
      move(actions[0]);
      return;
    }
    if (actions.length > 1) setJack(c);
  };
  const suitButtons = (acts: Action[]) => (
    <div className="suit-choices">
      {acts.map((a, i) => (
        <button
          key={i}
          type="button"
          className={
            "secondary " + (["H", "D"].includes(a.suit || "") ? "red" : "")
          }
          disabled={busy}
          onClick={() => move(a)}
          aria-label={(lang === "fa" ? suitFa : suitEn)[a.suit || ""] || a.suit}
        >
          {suits[a.suit || ""]}
        </button>
      ))}
    </div>
  );
  return (
    <div className="card-game">
      <div className="card-players">
        {room.players.map((p) => (
          <div
            key={p.id}
            className={"card-player " + (v.turn === p.seat ? "card-turn" : "")}
          >
            <i style={{ background: colors[p.seat] }} />
            <b dir="auto">{who(room, p.seat, lang)}</b>
            <span>
              {v.counts?.[p.seat] || 0} {t("yourCards")}
              {hokm ? " · " + t("team") + " " + ((p.seat % 2) + 1) : ""}
            </span>
          </div>
        ))}
      </div>
      {hokm ? (
        <>
          <div className="scoreboard">
            {[0, 1].map((k) => (
              <div key={k}>
                <b>
                  {t("team")} {k + 1}
                </b>
                <strong>{v.scores?.[k] || 0} / 7</strong>
                <small>
                  {t("tricks")} {v.tricks?.[k] || 0}
                </small>
              </div>
            ))}
          </div>
          {v.lastHand && (
            <div className="last-hand-result">
              {t("team")} {v.lastHand.winner + 1} {t("won")} · +
              {v.lastHand.points} {t("points")} ·{" "}
              {v.lastHand.tricks.join(" : ")}
            </div>
          )}
          <div className="card-table">
            <div className="table-tags">
              <span>
                {t("round")} {v.handNumber || 1}
              </span>
              <span>
                {t("hakem")}: {who(room, v.hakem ?? -1, lang)}
              </span>
              <span>
                {t("trump")}: {suits[v.trump || ""] || "—"}
              </span>
            </div>
            <div className="trick-cards">
              {(v.trick || []).map((p) => (
                <div key={p.seat}>
                  <Card value={p.card} />
                  <small>{who(room, p.seat, lang)}</small>
                </div>
              ))}
              {!v.trick?.length && (
                <p>
                  {v.phase === "trump"
                    ? t("chooseSuit")
                    : t("turn") + ": " + who(room, v.turn, lang)}
                </p>
              )}
            </div>
            {(v.lastTrick || []).length > 0 && (
              <details>
                <summary>
                  {t("lastTrick")} · {who(room, v.lastTrickWinner ?? -1, lang)}
                </summary>
                <div className="last-trick">
                  {v.lastTrick?.map((p) => (
                    <Card key={p.seat} value={p.card} />
                  ))}
                </div>
              </details>
            )}
          </div>
          {trumps.length > 0 && (
            <div className="suit-prompt">
              {t("chooseSuit")}
              {suitButtons(trumps)}
            </div>
          )}
        </>
      ) : (
        <div className="card-table haft-table">
          <div className="deck-side">
            <button
              type="button"
              className="card-back"
              disabled={!draw || busy}
              onClick={() => draw && move(draw)}
            >
              <Spade />
              <strong>{v.pendingDraw ? "+" + v.pendingDraw : "+1"}</strong>
            </button>
            <small>
              {t("deck")}: {v.drawPile}
            </small>
          </div>
          <div>
            {v.top && <Card value={v.top} />}
            <div className="table-tags">
              <span>
                {t("trump")}: {suits[v.suit || ""]}
              </span>
              <span>{v.direction === -1 ? "↶" : "↷"}</span>
            </div>
            {v.pendingDraw ? (
              <span>
                {t("pending")}: +{v.pendingDraw}
              </span>
            ) : null}
          </div>
          <button
            className="primary compact"
            disabled={!draw || busy}
            onClick={() => draw && move(draw)}
          >
            {busy ? <LoaderCircle className="spin" /> : <Plus size={16} />}{" "}
            {t("draw")}
          </button>
        </div>
      )}
      {jack && (
        <div className="suit-prompt">
          {t("chooseSuit")}
          {suitButtons(
            legal.filter((a) => a.kind === "play" && a.card === jack),
          )}
        </div>
      )}
      <div className="hand-title">
        {t("hand")} <span>{v.hand?.length || 0}</span>
      </div>
      <div className="card-hand" dir="ltr">
        {(v.hand || []).map((c) => (
          <Card
            key={c}
            value={c}
            onClick={() => pick(c)}
            disabled={
              busy || !legal.some((a) => a.kind === "play" && a.card === c)
            }
            selected={jack === c}
          />
        ))}
      </div>
    </div>
  );
}
export function GameCenter({
  lang,
  user,
  chat,
  rooms,
  loading,
  refresh,
  onClose,
}: {
  lang: Lang;
  user: string;
  chat: Chat | undefined;
  rooms: Room[];
  loading: boolean;
  refresh: () => Promise<void>;
  onClose: () => void;
}) {
  const t = tFor(lang),
    [room, setRoom] = useState<Room | null>(null),
    [id, setID] = useState(""),
    [creating, setCreating] = useState(false),
    [kind, setKind] = useState<Kind>("tic-tac-toe"),
    [people, setPeople] = useState<Person[]>([]),
    [chosen, setChosen] = useState<string[]>([]),
    [busy, setBusy] = useState(false),
    [loadingRoom, setLoadingRoom] = useState(false),
    [error, setError] = useState(""),
    [onlyChat, setOnlyChat] = useState(false),
    [peopleLoading, setPeopleLoading] = useState(false);
  const sequence = useRef(0),
    account = useRef(user);
  account.current = user;
  const fetchRoom = useCallback(
    async (gameId: string, show = false) => {
      if (!gameId) return;
      const n = ++sequence.current;
      if (show) setLoadingRoom(true);
      try {
        const v = await api<Room>("games/" + encodeURIComponent(gameId));
        if (n === sequence.current && account.current === user) setRoom(v);
      } catch (e) {
        if (n === sequence.current) {
          setError((e as Error).message);
          setRoom(null);
        }
      } finally {
        if (n === sequence.current) setLoadingRoom(false);
      }
    },
    [user],
  );
  useEffect(() => {
    void refresh();
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    setRoom(null);
    if (!id) return;
    void fetchRoom(id, true);
    let pending: ReturnType<typeof setTimeout> | undefined;
    const sync = () => {
      clearTimeout(pending);
      pending = setTimeout(() => void fetchRoom(id), 150);
    };
    window.addEventListener("gochat-sync", sync);
    const timer = setInterval(() => void fetchRoom(id), 4000);
    return () => {
      sequence.current++;
      clearTimeout(pending);
      clearInterval(timer);
      window.removeEventListener("gochat-sync", sync);
    };
  }, [id, fetchRoom]);
  useEffect(() => {
    if (!creating || !chat) return;
    let live = true;
    setPeopleLoading(true);
    api<Person[]>("chats/" + encodeURIComponent(chat.id) + "/members")
      .then((p) => {
        if (live) setPeople(p.filter((x) => x.id !== user));
      })
      .catch((e) => {
        if (live) setError(e.message);
      })
      .finally(() => {
        if (live) setPeopleLoading(false);
      });
    return () => {
      live = false;
    };
  }, [creating, chat?.id, user]);
  const select = (x: string) => {
    setError("");
    setCreating(false);
    setID(x);
  };
  const start = (k: Kind) => {
    if (!chat) return;
    setID("");
    setRoom(null);
    setKind(k);
    setChosen([]);
    setError("");
    setCreating(true);
  };
  const info = gameInfo(kind);
  async function create() {
    if (
      !chat ||
      busy ||
      chosen.length + 1 < info.min ||
      chosen.length + 1 > info.max
    )
      return;
    setBusy(true);
    setError("");
    try {
      const r = await api<{ id: string }>(
        "chats/" + encodeURIComponent(chat.id) + "/games",
        { kind, players: chosen },
      );
      setCreating(false);
      setID(r.id);
      await refresh();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function act(action: string, move?: Action) {
    if (!room || busy) return;
    setBusy(true);
    setError("");
    const gameId = room.id;
    try {
      await api("games/" + encodeURIComponent(gameId) + "/action", {
        revision: room.revision,
        action,
        move,
      });
      await fetchRoom(gameId);
      await refresh();
    } catch (e) {
      setError((e as Error).message);
      await fetchRoom(gameId);
    } finally {
      setBusy(false);
    }
  }
  const sayError =
    error === "game_changed"
      ? t("updated")
      : error === "invalid_move"
        ? t("invalid")
        : error === "unauthorized"
          ? t("expired")
          : error === "not_found"
            ? t("unavailable")
            : t("error");
  const list = rooms.filter((x) => !onlyChat || x.chat === chat?.id);
  const invited =
    room?.players.find((p) => p.seat === room.seat)?.accepted === false;
  const unavailable = room?.players.some((p) => !p.available);
  const terminal = room?.status === "finished" || room?.status === "cancelled";
  const board = room?.view && room.status !== "invited";
  const back = () => {
    setCreating(false);
    setID("");
    setRoom(null);
    setError("");
  };
  return (
    <div className="overlay game-overlay">
      <section
        className="game-center"
        role="dialog"
        aria-modal="true"
        aria-label={t("games")}
      >
        <header className="game-header">
          <div className="game-header-brand">
            <span className="game-mark">
              <Gamepad2 size={26} />
            </span>
            <div>
              <h2>{t("games")}</h2>
              <p>{t("intro")}</p>
            </div>
          </div>
          <button
            className="icon"
            title={t("close")}
            aria-label={t("close")}
            onClick={onClose}
          >
            <X size={24} />
          </button>
        </header>
        <main className="game-content">
          {(id || creating) && (
            <button className="text-button game-back" onClick={back}>
              {lang === "fa" ? (
                <ArrowRight size={17} />
              ) : (
                <ArrowLeft size={17} />
              )}{" "}
              {t("back")}
            </button>
          )}
          {error && (
            <div role="alert" className="error">
              {sayError}
            </div>
          )}
          {!id && !creating && (
            <>
              <div className="game-section-head">
                <h3>{t("choose")}</h3>
                {chat && <span className="game-chip">{chat.title}</span>}
              </div>
              <div className="game-catalog">
                {catalog.map((g) => (
                  <button
                    key={g.kind}
                    type="button"
                    className="game-tile"
                    disabled={!chat}
                    onClick={() => start(g.kind)}
                  >
                    <GameIcon kind={g.kind} />
                    <div>
                      <b>{g[lang]}</b>
                      <small>
                        <Users size={14} />{" "}
                        {g.min === g.max ? g.min : g.min + "–" + g.max}
                      </small>
                    </div>
                    <Plus size={18} />
                  </button>
                ))}
              </div>
              {!chat && <p className="muted">{t("selectChat")}</p>}
              <div className="game-section-head">
                <h3>{t("all")}</h3>
                <div className="row">
                  <button
                    className="icon"
                    aria-label={t("refresh")}
                    onClick={() => void refresh()}
                  >
                    <RefreshCw size={17} />
                  </button>
                  {chat && (
                    <button
                      className="secondary compact"
                      onClick={() => setOnlyChat((v) => !v)}
                    >
                      {t(onlyChat ? "selectedChat" : "allChat")}
                    </button>
                  )}
                </div>
              </div>
              {loading && (
                <p>
                  <LoaderCircle className="spin" />
                  {t("loading")}
                </p>
              )}
              {!loading && !list.length && (
                <p className="game-empty">{t("empty")}</p>
              )}
              <div className="game-rooms">
                {list.map((r) => (
                  <button
                    key={r.id}
                    className="game-room-row"
                    onClick={() => select(r.id)}
                  >
                    <GameIcon kind={r.kind} />
                    <div>
                      <b>
                        {title(r.kind, lang)} · {r.title}
                      </b>
                      <small>
                        {r.players
                          .map((p) => (p.seat === r.seat ? t("you") : p.name))
                          .join(" · ")}
                      </small>
                    </div>
                    <span
                      className={
                        "game-chip " +
                        (r.status === "invited" &&
                        !r.players.find((p) => p.seat === r.seat)?.accepted
                          ? "invited"
                          : "")
                      }
                    >
                      {t(r.status === "invited" ? "waiting" : r.status)}
                    </span>
                  </button>
                ))}
              </div>
            </>
          )}
          {creating && (
            <>
              <div className="game-detail-title">
                <GameIcon kind={kind} />
                <div>
                  <h3>{title(kind, lang)}</h3>
                  <p>{info[lang === "fa" ? "rulesFa" : "rulesEn"]}</p>
                </div>
              </div>
              <h3>
                {t("players")} · {chosen.length + 1}/
                {info.min === info.max ? info.min : info.max}
              </h3>
              {peopleLoading ? (
                <LoaderCircle className="spin" />
              ) : (
                <>
                  <div className="game-people">
                    <div className="game-person picked">
                      <span
                        className="game-avatar"
                        style={{ background: colors[0] }}
                      >
                        1
                      </span>
                      <b>{t("you")}</b>
                      {kind === "hokm" && <small>{t("team")} 1</small>}
                      <Check size={18} />
                    </div>
                    {people.map((p) => {
                      const ix = chosen.indexOf(p.id),
                        sel = ix >= 0;
                      return (
                        <button
                          key={p.id}
                          type="button"
                          className={"game-person " + (sel ? "picked" : "")}
                          disabled={!sel && chosen.length >= info.max - 1}
                          onClick={() =>
                            setChosen((v) =>
                              sel ? v.filter((x) => x !== p.id) : [...v, p.id],
                            )
                          }
                        >
                          <span
                            className="game-avatar"
                            style={{
                              background: sel ? colors[ix + 1] : "var(--muted)",
                            }}
                          >
                            {sel ? ix + 2 : p.name.slice(0, 1).toUpperCase()}
                          </span>
                          <div>
                            <b>{p.name}</b>
                            <small>@{p.username}</small>
                          </div>
                          {sel && kind === "hokm" && (
                            <small>
                              {t(ix === 1 ? "partner" : "opponent")}
                            </small>
                          )}
                          {sel ? <Check size={18} /> : <Plus size={18} />}
                        </button>
                      );
                    })}
                  </div>
                  {people.length + 1 < info.min && (
                    <p className="muted">{t("noEligible")}</p>
                  )}
                </>
              )}
              <button
                className="primary game-wide"
                disabled={
                  busy ||
                  peopleLoading ||
                  chosen.length + 1 < info.min ||
                  chosen.length + 1 > info.max
                }
                onClick={() => void create()}
              >
                {busy ? <LoaderCircle className="spin" /> : <Gamepad2 />}
                {t("start")}
              </button>
            </>
          )}
          {id &&
            (loadingRoom && !room ? (
              <div className="game-empty">
                <LoaderCircle className="spin" />
                {t("loading")}
              </div>
            ) : (
              room && (
                <>
                  <div className="game-detail-title">
                    <GameIcon kind={room.kind} />
                    <div>
                      <h3>
                        {title(room.kind, lang)} · {room.title}
                      </h3>
                      <details>
                        <summary>{t("rules")}</summary>
                        <p>
                          {
                            gameInfo(room.kind)[
                              lang === "fa" ? "rulesFa" : "rulesEn"
                            ]
                          }
                        </p>
                      </details>
                    </div>
                    <span className="game-chip">
                      {t(room.status === "invited" ? "waiting" : room.status)}
                    </span>
                  </div>
                  {terminal ? (
                    <div className="game-result">
                      <Trophy size={30} />
                      <div>
                        <h3>
                          {room.status === "cancelled"
                            ? t("cancelled")
                            : room.winners?.length
                              ? room.winners.includes(room.seat)
                                ? t("youWin")
                                : t("winner") +
                                  ": " +
                                  room.winners
                                    .map((s) => who(room, s, lang))
                                    .join(" · ")
                              : t("drawn")}
                        </h3>
                        <p>{title(room.kind, lang)}</p>
                      </div>
                      {chat?.id === room.chat && (
                        <button
                          className="secondary"
                          onClick={() => {
                            start(room.kind);
                            setChosen(
                              room.players
                                .filter((p) => p.id !== user && p.available)
                                .map((p) => p.id),
                            );
                          }}
                        >
                          {t("rematch")}
                        </button>
                      )}
                    </div>
                  ) : (
                    <div
                      className={
                        "game-turn " +
                        (room.view?.turn === room.seat ? "mine" : "")
                      }
                    >
                      <span className="status-dot" />
                      {room.status === "invited"
                        ? t("waiting")
                        : room.view?.turn === room.seat
                          ? t("myturn")
                          : t("turn") +
                            ": " +
                            who(room, room.view?.turn ?? -1, lang)}
                    </div>
                  )}
                  {(room.status === "invited" ||
                    !["hokm", "haft"].includes(room.kind)) && (
                    <div className="game-participants">
                      {room.players.map((p) => (
                        <div
                          key={p.id}
                          className={
                            "game-participant " +
                            (room.view?.turn === p.seat &&
                            room.status === "active"
                              ? "playing-now"
                              : "")
                          }
                        >
                          <i style={{ background: colors[p.seat] }}>
                            {p.seat + 1}
                          </i>
                          <span>
                            <b>{who(room, p.seat, lang)}</b>
                            <small>
                              {room.kind === "hokm"
                                ? t("team") +
                                  " " +
                                  ((p.seat % 2) + 1) +
                                  (room.status === "invited" ? " · " : "")
                                : ""}
                              {room.status === "invited"
                                ? t(p.accepted ? "ready" : "notReady")
                                : p.available
                                  ? ""
                                  : t("unavailable")}
                            </small>
                          </span>
                        </div>
                      ))}
                    </div>
                  )}
                  {unavailable && !terminal && (
                    <div className="error">
                      {t("unavailable")}{" "}
                      <button
                        className="secondary"
                        disabled={busy}
                        onClick={() => void act("cancel")}
                      >
                        {t("cancel")}
                      </button>
                    </div>
                  )}
                  {room.status === "invited" && (
                    <div className="game-controls">
                      {invited && !unavailable && (
                        <button
                          className="primary"
                          disabled={busy}
                          onClick={() => void act("accept")}
                        >
                          {busy ? <LoaderCircle className="spin" /> : <Check />}
                          {t("accept")}
                        </button>
                      )}
                      {room.creator === user ? (
                        <button
                          className="secondary"
                          disabled={busy}
                          onClick={() => {
                            if (confirm(t("confirmCancel"))) void act("cancel");
                          }}
                        >
                          {t("cancel")}
                        </button>
                      ) : (
                        <button
                          className="secondary"
                          disabled={busy}
                          onClick={() => void act("decline")}
                        >
                          {t("decline")}
                        </button>
                      )}
                    </div>
                  )}
                  {board && (
                    <div className="game-board-shell">
                      {room.kind === "tic-tac-toe" ||
                      room.kind === "connect-four" ? (
                        <GridBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!unavailable}
                          move={(a) => void act("move", a)}
                        />
                      ) : room.kind === "snakes" ? (
                        <SnakesBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!unavailable}
                          move={(a) => void act("move", a)}
                        />
                      ) : room.kind === "backgammon" ? (
                        <BackgammonBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!unavailable}
                          move={(a) => void act("move", a)}
                        />
                      ) : (
                        <CardsBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!unavailable}
                          move={(a) => void act("move", a)}
                        />
                      )}
                    </div>
                  )}
                  {room.status === "active" && (
                    <div className="game-controls">
                      <button
                        className="secondary compact"
                        disabled={busy}
                        onClick={() => {
                          if (confirm(t("confirmResign"))) void act("resign");
                        }}
                      >
                        <Flag size={16} />
                        {t("resign")}
                      </button>
                      <button
                        className="icon"
                        aria-label={t("refresh")}
                        onClick={() => void fetchRoom(room.id, true)}
                      >
                        <RefreshCw size={17} />
                      </button>
                    </div>
                  )}
                </>
              )
            ))}
        </main>
        <footer className="game-footer">
          <Gamepad2 size={15} />
          <span>{t("privacy")}</span>
        </footer>
      </section>
    </div>
  );
}
