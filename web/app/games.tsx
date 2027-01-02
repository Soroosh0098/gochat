"use client";
import {ChessBoard, CheckersBoard} from "./strategy-boards";
import {BattleshipBoard} from "./battleship-board";
import {DotsBoard} from "./dots-board";
import {LudoBoard, DominoesBoard} from "./games-family";
import {MafiaBoard} from "./mafia-game";
import {PictionaryBoard} from "./pictionary-game";
import {QuizBoard, ScattergoriesBoard} from "./round-games";
import "./game-interactive.css";
import "./game-fullscreen.css";
import "./game-premium.css";
import { GameArtIcon, CardFaceArt, TicToken, ConnectCellArt } from "./game-art";
import { GameCompetition } from "./game-competition";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  Gamepad2,
  LoaderCircle,
  Plus,
  RefreshCw,
  X,
  Trophy,
  Users,
  Check,
  Spade,
  ChevronDown,
  Flag,
  Maximize2,
  Minimize2,
  Coins,
  Eye,
  BarChart3,
} from "lucide-react";

type Lang = "en" | "fa";
type Kind =
  | "tic-tac-toe"
  | "connect-four"
  | "backgammon"
  | "hokm"
  | "snakes"
  | "haft"
  | "poker"
  | "chess"
  | "checkers"
  | "battleship"
  | "dots"
  | "ludo"
  | "dominoes"
  | "mafia"
  | "pictionary"
  | "quiz"
  | "scattergories";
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
  muted?:boolean;
  directRestricted?:boolean;
  spectator:boolean;
  watchAllowed:boolean;
  tournament?:boolean;
  turn:number;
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
type GameStat={kind:Kind;played:number;wins:number;draws:number;losses:number};
type Person = { id: string; name: string; username: string };
type Chat = { id: string; title: string; encrypted?: boolean;directRestricted?:boolean };
type PokerPlayer = {
  seat: number;
  stack: number;
  bet: number;
  committed: number;
  folded: boolean;
  allIn: boolean;
  out: boolean;
};
type PokerResult = {
  reason: "fold" | "showdown";
  pot: number;
  payouts: number[];
  winners: number[];
  reveals: { seat: number; cards: string[]; category: string }[];
  handNumber: number;
};
type View = {
  dealer?: number;
  smallBlindSeat?: number;
  bigBlindSeat?: number;
  lastAction?: { seat: number; kind: string; amount: number; to: number };
  maxHands?: number;
  smallBlind?: number;
  bigBlind?: number;
  community?: string[];
  players?: PokerPlayer[];
  pot?: number;
  currentBet?: number;
  toCall?: number;
  minRaiseTo?: number;
  maxRaiseTo?: number;
  canRaise?: boolean;
  lastResult?: PokerResult;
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
  round?: number;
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
    max: 5,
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
    max: 5,
    rulesEn:
      "Match suit or rank. Seven stacks +2, ace skips, ten reverses, jack changes suit. Drawing ends your turn; first empty hand wins.",
    rulesFa:
      "خال یا رتبه را تطبیق دهید. هفت +۲ قابل جمع، آس رد کردن نوبت، ده تغییر جهت و سرباز تغییر خال. کارت کشیدن پایان نوبت است؛ اولین دست خالی برنده.",
  },
  {
    kind: "poker",
    en: "Texas Hold ’em",
    fa: "پوکر تگزاس هولدم",
    icon: "♦",
    min: 2,
    max: 5,
    rulesEn:
      "Texas Hold ’em with play points only. Two private cards and five shared cards, rotating blinds, best five-card hand; up to 12 hands. No real money, prizes or redeemable chips.",
    rulesFa:
      "تگزاس هولدم با امتیاز مجازی؛ دو کارت شخصی و پنج کارت مشترک، بلایند چرخشی، بهترین دست پنج‌کارتی. حداکثر ۱۲ دست؛ بدون پول واقعی، جایزه یا ژتون قابل تبدیل.",
  },
  {"kind": "chess", "en": "Chess", "fa": "شطرنج", "icon": "♞", "min": 2, "max": 2, "rulesEn": "Play legal chess moves; checkmate wins.", "rulesFa": "حرکت قانونی مهره‌ها؛ کیش و مات برنده است."},
  {"kind": "checkers", "en": "Checkers", "fa": "چکرز", "icon": "◉", "min": 2, "max": 2, "rulesEn": "Capture opposing pieces; jumps are mandatory.", "rulesFa": "مهره‌های حریف را بگیرید؛ پرش اجباری است."},
  {"kind": "battleship", "en": "Battleship", "fa": "نبرد دریایی", "icon": "⚓", "min": 2, "max": 2, "rulesEn": "Place your fleet secretly and sink all opposing ships.", "rulesFa": "ناوگان را مخفی بچینید و کشتی‌های حریف را غرق کنید."},
  {"kind": "dots", "en": "Dots & Boxes", "fa": "نقطه و مربع", "icon": "▦", "min": 2, "max": 4, "rulesEn": "Complete a box to gain a point and another turn.", "rulesFa": "با بستن مربع، امتیاز و یک نوبت دیگر بگیرید."},
  {"kind": "ludo", "en": "Ludo", "fa": "منچ", "icon": "⚅", "min": 2, "max": 4, "rulesEn": "Race all four pieces home. Rolls and legal moves are server-controlled.", "rulesFa": "هر چهار مهره را به مقصد برسانید؛ تاس و حرکت‌ها توسط سرور کنترل می‌شوند."},
  {"kind": "dominoes", "en": "Dominoes", "fa": "دومینو", "icon": "▣", "min": 2, "max": 4, "rulesEn": "Match tiles at either end; empty your hand or score on a blocked round.", "rulesFa": "کاشی‌ها را از دو سر جفت کنید و دست خود را خالی کنید."},
  {"kind": "mafia", "en": "Mafia", "fa": "مافیا", "icon": "◈", "min": 6, "max": 12, "rulesEn": "Private roles, night actions and public discussion/voting.", "rulesFa": "نقش‌های مخفی، اقدامات شبانه، گفتگو و رأی‌گیری."},
  {"kind": "pictionary", "en": "Pictionary", "fa": "نقاشی و حدس", "icon": "✎", "min": 3, "max": 10, "rulesEn": "Take turns drawing a secret prompt while others guess.", "rulesFa": "یکی نقاشی می‌کند و دیگران کلمه را حدس می‌زنند."},
  {"kind": "quiz", "en": "Quiz", "fa": "مسابقه دانستنی‌ها", "icon": "?", "min": 2, "max": 8, "rulesEn": "Answer timed questions simultaneously; score for correct answers.", "rulesFa": "هم‌زمان در مهلت مقرر پاسخ دهید و امتیاز بگیرید."},
  {"kind": "scattergories", "en": "Scattergories", "fa": "اسم فامیل", "icon": "ا", "min": 2, "max": 8, "rulesEn": "Write category answers starting with the shared letter; review and score.", "rulesFa": "با حرف مشترک پاسخ دسته‌ها را بنویسید، بررسی کنید و امتیاز بگیرید."},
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
    rematch: "Invite to rematch",
    spectate: "Watch game",
    watchable: "Watchable in this conversation",
    watchAllowed: "Allow chat members to watch",
    spectatorsOn:"Chat members may watch",
    watchHint: "Opt in for read-only spectators. Private hands and undealt cards are never shown.",
    watching: "Watching · read only",
    hiddenCards: "Private cards hidden",
    stats: "Your game statistics",
    played: "Played",
    wins: "Wins",
    losses: "Losses",
    draws: "Draws",
    yourTurnNotice: "Your turn in GoChat",
    gameInviteNotice: "New GoChat game invitation",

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
    rematch: "دعوت به بازی مجدد",
    spectate: "تماشای بازی",
    watchable: "بازی‌های قابل تماشا در این گفتگو",
    watchAllowed: "اجازه تماشا به اعضای گفتگو",
    spectatorsOn:"اعضای گفتگو می‌توانند تماشا کنند",
    watchHint: "تماشا فقط خواندنی است. کارت‌های خصوصی و کارت‌های توزیع‌نشده نمایش داده نمی‌شوند.",
    watching: "تماشا · فقط خواندنی",
    hiddenCards: "کارت‌های خصوصی پنهان‌اند",
    stats: "آمار بازی‌های شما",
    played: "تعداد بازی",
    wins: "برد",
    losses: "باخت",
    draws: "مساوی",
    yourTurnNotice: "در گوچت نوبت شماست",
    gameInviteNotice: "دعوت جدید به بازی در گوچت",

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
const colors = ["#078b75", "#f46453", "#7e66de", "#d59b24", "#2686db", "#a53d89", "#427b37", "#a96042", "#4b72b3", "#ac3e4c", "#765a22", "#607281"];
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
  if(seat<0)return "—";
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
  if (!res.ok) throw Object.assign(new Error(data.error || "error"),{status:res.status});
  return data as T;
}
export function useGames(user: string, lowBandwidth=false) {
  const [rooms, setRooms] = useState<Room[]>([]),
    [loading, setLoading] = useState(false);
  const ref = useRef(user);
  ref.current = user;
  const lowRef=useRef(lowBandwidth);
  lowRef.current=lowBandwidth;
  const seq = useRef(0);
  const seenAlerts=useRef<{user:string;keys:Set<string>}|null>(null);
  const refresh = useCallback(async () => {
    if (!user) return;
    const n = ++seq.current;
    try {
      const result = await api<Room[]>("games");
      if (ref.current === user && n === seq.current) {
        setRooms(result);
        const keys=new Set(result.flatMap(r=>r.status==="invited"&&!r.players.find(p=>p.seat===r.seat)?.accepted?[r.id+":invite"]:r.status==="active"&&r.turn===r.seat?[r.id+":turn"]:[]));
        const previous=seenAlerts.current;
        seenAlerts.current={user,keys};
        if(previous?.user===user&&document.visibilityState==="hidden"&&localStorage.getItem("gochat-notify:"+user)==="1"){
          const fresh=[...keys].filter(k=>!previous.keys.has(k)&&result.some(r=>!r.muted&&k.startsWith(r.id+":")));
          if(fresh.length){
            const language=localStorage.getItem("gochat-lang")==="fa"?"fa":"en";
            const content=words[language][fresh.some(k=>k.endsWith(":turn"))?"yourTurnNotice":"gameInviteNotice"];
            void navigator.serviceWorker?.getRegistration().then(reg=>{if(reg)void reg.showNotification("GoChat",{body:content,tag:"gochat-game",icon:"/icon-192.png"}).catch(()=>{});else if("Notification" in window&&Notification.permission==="granted"){try{new Notification("GoChat",{body:content,tag:"gochat-game"});}catch{}}}).catch(()=>{});
          }
        }
      }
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
      timeout = setTimeout(() => void refresh(), lowRef.current?800:250);
    };
    window.addEventListener("gochat-sync", sync);
    let timer:ReturnType<typeof setTimeout>;
    const poll=()=>{timer=setTimeout(()=>{void refresh();poll();},lowRef.current?60000:15000);};
    poll();
    return () => {
      window.removeEventListener("gochat-sync", sync);
      clearTimeout(timeout);
      clearTimeout(timer);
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
  return <span className={"game-icon game-icon-" + kind} aria-hidden><GameArtIcon kind={kind}/></span>;
}
// Touch drag mirrors desktop drag without waiting for native HTML drag support.
// Tap and keyboard clicks still use the ordinary button action.
function useBoardTouchDrag<T>(
  onDrop: (value: T, x: number, y: number) => void,
  onStart?: (value: T) => void,
) {
  const active = useRef<{
    value: T;
    x: number;
    y: number;
    id: number;
    moved: boolean;
  } | null>(null);
  const suppress = useRef(0);
  const [ghost, setGhost] = useState<{ value: T; x: number; y: number } | null>(
    null,
  );
  function bind(value: T, enabled: boolean) {
    return {
      onPointerDown: (e: React.PointerEvent<HTMLButtonElement>) => {
        if (e.pointerType !== "touch" || !enabled) return;
        active.current = {
          value,
          x: e.clientX,
          y: e.clientY,
          id: e.pointerId,
          moved: false,
        };
        e.currentTarget.setPointerCapture(e.pointerId);
      },
      onPointerMove: (e: React.PointerEvent<HTMLButtonElement>) => {
        const a = active.current;
        if (!a || a.id !== e.pointerId) return;
        if (!a.moved && Math.hypot(e.clientX - a.x, e.clientY - a.y) > 12) {
          a.moved = true;
          onStart?.(a.value);
        }
        if (a.moved) setGhost({ value: a.value, x: e.clientX, y: e.clientY });
      },
      onPointerUp: (e: React.PointerEvent<HTMLButtonElement>) => {
        const a = active.current;
        if (!a || a.id !== e.pointerId) return;
        active.current = null;
        setGhost(null);
        if (a.moved) {
          suppress.current = performance.now() + 400;
          onDrop(a.value, e.clientX, e.clientY);
        }
      },
      onPointerCancel: () => {
        active.current = null;
        setGhost(null);
      },
    };
  }
  return {
    bind,
    ghost,
    allowClick: () => performance.now() > suppress.current,
  };
}
function Card({
  value,
  onClick,
  disabled = false,
  selected = false,
  onDragStart,
  touch,
}: {
  value: string;
  onClick?: () => void;
  disabled?: boolean;
  selected?: boolean;
  onDragStart?: (e: React.DragEvent<HTMLButtonElement>) => void;
  touch?: React.HTMLAttributes<HTMLButtonElement>;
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
      draggable={!disabled && !!onDragStart}
      onDragStart={onDragStart}
      {...touch}
      aria-label={"Card " + value}
      dir="ltr"
    >
      <b className="card-corner">
        {rank}
        <em>{suits[s]}</em>
      </b>
      <CardFaceArt rank={rank==="T"?"10":rank} s={s}/>
      <b className="card-corner card-corner-bottom">
        {rank}
        <em>{suits[s]}</em>
      </b>
    </button>
  ) : (
    <span
      dir="ltr"
      className={"playing-card static " + (red ? "red" : "")}
      aria-label={"Card " + value}
    >
      <b className="card-corner">
        {rank}
        <em>{suits[s]}</em>
      </b>
      <CardFaceArt rank={rank==="T"?"10":rank} s={s}/>
      <b className="card-corner card-corner-bottom">
        {rank}
        <em>{suits[s]}</em>
      </b>
    </span>
  );
}
const dicePips: number[][] = [
  [],
  [4],
  [0, 8],
  [0, 4, 8],
  [0, 2, 6, 8],
  [0, 2, 4, 6, 8],
  [0, 2, 3, 5, 6, 8],
];
function Dice({ n, rolling = false }: { n: number; rolling?: boolean }) {
  return (
    <span
      className={"game-die physical-die" + (rolling ? " die-tumbling" : "")}
      aria-label={"Dice " + n}
    >
      {Array.from({ length: 9 }, (_, i) => (
        <i key={i} className={dicePips[n]?.includes(i) ? "pip" : ""} />
      ))}
    </span>
  );
}
function RollControl({
  roll,
  busy,
  onRoll,
  lang,
  dice,
}: {
  roll?: Action;
  busy: boolean;
  onRoll: (a: Action) => void;
  lang: Lang;
  dice: number[];
}) {
  const [rolling, setRolling] = useState(false);
  const rollStarted = useRef(0);
  const perform = () => {
    if (!roll || busy) return;
    rollStarted.current = performance.now();
    setRolling(true);
    onRoll(roll);
  };
  const touch = useBoardTouchDrag<boolean>(() => perform());
  useEffect(() => {
    if (!busy && rolling) {
      const timeout = setTimeout(
        () => setRolling(false),
        Math.max(0, 320 - (performance.now() - rollStarted.current)),
      );
      return () => clearTimeout(timeout);
    }
  }, [busy, rolling]);
  return (
    <button
      className={"physical-roll" + (touch.ghost ? " roll-grabbed" : "")}
      disabled={!roll || busy}
      aria-label={words[lang].roll}
      title={
        lang === "fa"
          ? "لمس کن یا تاس را بکش و رها کن"
          : "Tap, or swipe and release to roll"
      }
      {...touch.bind(true, !!roll && !busy)}
      onClick={() => {
        if (touch.allowClick()) perform();
      }}
    >
      <span className="dice-tray">
        {(dice.length ? dice : [1]).map((n, i) => (
          <Dice key={i} n={n} rolling={rolling} />
        ))}
      </span>
      <span>
        {rolling
          ? lang === "fa"
            ? "در حال انداختن تاس…"
            : "Rolling…"
          : words[lang].roll}
      </span>
    </button>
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
  const [hoverColumn, setHoverColumn] = useState<number | null>(null);
  const gridRefs=useRef<Array<HTMLButtonElement|null>>([]);
  function navigate(e:React.KeyboardEvent<HTMLButtonElement>,i:number){
    const step=e.key==="ArrowLeft"?-1:e.key==="ArrowRight"?1:!four&&e.key==="ArrowUp"?-w:!four&&e.key==="ArrowDown"?w:0;
    if(!step&&e.key!=="Home"&&e.key!=="End")return;
    e.preventDefault();const count=four?w:(v.cells?.length||w*w);let next=e.key==="Home"?0:e.key==="End"?count-1:i+step;const increment=e.key==="Home"?1:e.key==="End"?-1:step;
    while(next>=0&&next<count){const node=gridRefs.current[next];if(node&&!node.disabled){node.focus();return;}next+=increment;}
  }
  const own = room.seat;
  const drop = (col: number) =>
    legal.find((a) => a.kind === "drop" && a.to === col);
  const ghost =
    hoverColumn !== null && !busy && drop(hoverColumn)
      ? (v.cells || []).reduce(
          (last, cell, i) => (i % w === hoverColumn && cell < 0 ? i : last),
          -1,
        )
      : -1;
  return (
    <div
      dir="ltr"
      className={
        "grid-game interactive-grid " + (four ? "connect-board" : "tic-board")
      }
      onPointerLeave={() => setHoverColumn(null)}
      style={{ "--cols": w } as React.CSSProperties}
    >
      <div className="grid-seat-legend" aria-hidden>
        {room.players.map((p) => (
          <span
            key={p.seat}
            className={
              "grid-seat-" +
              p.seat +
              (v.turn === p.seat ? " grid-seat-active" : "")
            }
          >
            <i>{four ? "●" : p.seat === 0 ? "×" : "○"}</i>
            {who(room, p.seat, lang)}
          </span>
        ))}
      </div>
      {four && (
        <div className="drop-row">
          {Array.from({ length: w }, (_, col) => {
            const a = legal.find((a) => a.kind === "drop" && a.to === col);
            return (
              <button
                key={col}
                aria-label={"Drop column " + (col + 1)}
                ref={el=>{gridRefs.current[col]=el;}}
                onKeyDown={e=>navigate(e,col)}
                disabled={busy || !a}
                onPointerEnter={() => setHoverColumn(col)}
                onFocus={() => setHoverColumn(col)}
                onBlur={() => setHoverColumn(null)}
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
              (v.last === i ? " last-cell" : "") +
              (ghost === i ? " ghost-cell ghost-seat-" + own : "");
          const piece = cell < 0 ? "" : four ? "●" : cell === 0 ? "×" : "○";
          return four ? (
            <button
              type="button"
              key={i}
              className={cls}
              aria-label={
                "Board column " +
                ((i % w) + 1) +
                ", row " +
                (Math.floor(i / w) + 1)
              }
              disabled={busy || !drop(i % w)}
              tabIndex={-1}
              onPointerEnter={() => setHoverColumn(i % w)}
              onFocus={() => setHoverColumn(i % w)}
              onBlur={() => setHoverColumn(null)}
              onClick={() => {
                const action = drop(i % w);
                if (action) move(action);
              }}
            >
              {cell >= 0 ? (
                <span
                  key={v.last === i ? room.revision : 0}
                  className="physical-disc"
                  style={
                    { "--fall": Math.floor(i / w) + 1 } as React.CSSProperties
                  }
                >
                  <ConnectCellArt seat={cell} />
                </span>
              ) : <ConnectCellArt seat={-1} />}
            </button>
          ) : (
            <button
              key={i}
              className={cls}
              aria-label={"Cell " + (i + 1) + (piece?` · ${piece}`:"")}
              ref={el=>{gridRefs.current[i]=el;}}
              onKeyDown={e=>navigate(e,i)}
              disabled={busy || !a}
              onClick={() => a && move(a)}
            >
              {piece && (
                <span
                  key={v.last === i ? room.revision : 0}
                  className="tic-piece"
                >
                  <TicToken seat={cell}/>
                </span>
              )}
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
function snakeLinkPath(start:number,end:number){
  const [x,y]=snakeXY(start),[a,b]=snakeXY(end),mx=(x+a)/2,my=(y+b)/2;
  return `M${x} ${y} Q${mx+65} ${y}, ${mx} ${my} T${a} ${b}`;
}
function snakeTravel(start:number,end:number):number[][]{
  const [x,y]=snakeXY(start),[a,b]=snakeXY(end),mx=(x+a)/2,my=(y+b)/2;
  const q=(p:number[],c:number[],z:number[],t:number)=>p.map((v,i)=>(1-t)**2*v+2*(1-t)*t*c[i]+t*t*z[i]);
  if(end>start)return Array.from({length:8},(_,i)=>[x+(a-x)*(i+1)/8,y+(b-y)*(i+1)/8]);
  const c=[mx+65,y],mid=[mx,my],c2=[2*mx-c[0],2*my-c[1]];
  return [...Array.from({length:5},(_,i)=>q([x,y],c,mid,(i+1)/5)),...Array.from({length:5},(_,i)=>q(mid,c2,[a,b],(i+1)/5))];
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
  const boardRef = useRef<HTMLDivElement>(null);
  const lastRevision = useRef(room.revision);
  useEffect(() => {
    if (lastRevision.current === room.revision) return;
    const consecutive=room.revision===lastRevision.current+1;
    lastRevision.current = room.revision;
    if(!consecutive)return; // A reconnect snapshot is not a reenactment.
    const board = boardRef.current,
      seat = v.lastSeat ?? -1,
      landed = v.landed ?? 0;
    const final = v.positions?.[seat] ?? 0;
    if (
      !board ||
      seat < 0 ||
      !final ||
      !landed ||
      landed > 100 ||
      !v.die ||
      window.matchMedia("(prefers-reduced-motion: reduce)").matches
    )
      return;
    const token = board.querySelector<HTMLElement>(
      '[data-token-seat="' + seat + '"]',
    );
    if (!token || !token.animate) return;
    const from = Math.max(1, landed - v.die);
    const route = Array.from({ length: landed - from + 1 }, (_, i) => snakeXY(from+i));
    if (final !== landed) route.push(...snakeTravel(landed,final));
    const [x, y] = snakeXY(final),
      width = board.clientWidth,
      height = board.clientHeight,
      offset = (seat - 1.5) * 5;
    token.animate(
      route.map(([px,py]) => {
        return {
          transform: `translate(calc(-50% + ${offset + ((px - x) * width) / 1000}px),calc(-50% + ${((py - y) * height) / 1000}px))`,
        };
      }),
      { duration: Math.min(1500, route.length * 90), easing: "ease-out" },
    );
  }, [room.revision]); // Only animate new server-confirmed moves.
  const cells = Array.from({ length: 100 }, (_, i) => {
    const row = 9 - Math.floor(i / 10),
      col = i % 10;
    return row * 10 + (row % 2 ? 10 - col : col + 1);
  });
  return (
    <div className="snakes-wrap" dir="ltr">
      <div className="snake-board" ref={boardRef}>
        {cells.map((n) => (
          <div
            key={n}
            className={"snake-cell " + (n === 100 ? "finish-cell" : "")}
          >
            <small>{n}</small>
          </div>
        ))}
        <svg viewBox="0 0 1000 1000" className="snake-paths" aria-hidden>
          {Object.entries(v.links || {}).map(([k, end]) => {
            const start = Number(k),
              [x, y] = snakeXY(start),
              [a, b] = snakeXY(end),
              up = end > start;
            const length=Math.hypot(a-x,b-y)||1,nx=-(b-y)/length*15,ny=(a-x)/length*15;
            const heading=Math.atan2(b-y,a-x)*180/Math.PI;
            return (
              <g key={k}>
                {up ? <>
                  <path d={`M${x+nx} ${y+ny}L${a+nx} ${b+ny}M${x-nx} ${y-ny}L${a-nx} ${b-ny}`} stroke="#68543b" strokeWidth="11" fill="none" opacity=".8"/>
                  <path d={`M${x+nx} ${y+ny}L${a+nx} ${b+ny}M${x-nx} ${y-ny}L${a-nx} ${b-ny}`} stroke="#ba8c4c" strokeWidth="6" fill="none"/>
                  {Array.from({length:Math.max(3,Math.floor(length/42))},(_,i)=>{const f=(i+.5)/Math.max(3,Math.floor(length/42)),px=x+(a-x)*f,py=y+(b-y)*f;return <path key={i} d={`M${px+nx} ${py+ny}L${px-nx} ${py-ny}`} stroke="#b48240" strokeWidth="7" strokeLinecap="round"/>;})}
                  <circle cx={x} cy={y} r="9" fill="#bd8a41" stroke="#6b4c2b" strokeWidth="2"/>
                </>:<>
                  <path d={snakeLinkPath(start,end)} stroke="#71393a" strokeWidth="20" strokeLinecap="round" fill="none" opacity=".7"/>
                  <path d={snakeLinkPath(start,end)} stroke="#e76851" strokeWidth="15" strokeLinecap="round" fill="none"/>
                  <path d={snakeLinkPath(start,end)} stroke="#ffc28a" strokeWidth="4" strokeDasharray="8 10" strokeLinecap="round" fill="none" opacity=".8"/>
                  <g transform={`translate(${x} ${y}) rotate(${heading})`}>
                    <ellipse rx="18" ry="13" fill="#dc5e4d" stroke="#79383a" strokeWidth="2"/>
                    <ellipse cx="5" cy="-7" rx="4.7" ry="4" fill="#fff7da"/><ellipse cx="5" cy="7" rx="4.7" ry="4" fill="#fff7da"/>
                    <circle cx="7" cy="-7" r="2.3" fill="#492e32"/><circle cx="7" cy="7" r="2.3" fill="#492e32"/>
                    <path d="M16 0h9l5 -4m-5 4 5 4" fill="none" stroke="#9e2245" strokeWidth="2.5" strokeLinecap="round"/>
                  </g>
                </>}
              </g>
            );
          })}
        </svg>
        {(v.positions || []).map((p, s) => {
          if (!p) return null;
          const [x, y] = snakeXY(p);
          return (
            <span
              key={s}
              data-token-seat={s}
              className="snake-piece"
              title={who(room, s, lang)}
              style={
                {
                  background: colors[s],
                  left: x / 10 + "%",
                  top: y / 10 + "%",
                  "--token-offset": (s - 1.5) * 5 + "px",
                } as React.CSSProperties
              }
            >
              {s + 1}
            </span>
          );
        })}
      </div>
      <div className="game-controls" dir={lang === "fa" ? "rtl" : "ltr"}>
        <span>
          {(v.lastSeat ?? -1) >= 0 && (
            <>
              {who(room, v.lastSeat!, lang)}: <Dice n={v.die || 0} />
            </>
          )}
        </span>
        <RollControl
          roll={roll}
          busy={busy}
          onRoll={move}
          lang={lang}
          dice={[v.die || 1]}
        />
      </div>
      {(v.lastSeat ?? -1) >= 0 && (
        <p className="game-action-feed" aria-live="polite">
          {who(room, v.lastSeat!, lang)} ·{" "}
          {v.landed && v.landed > 100
            ? lang === "fa"
              ? "باید با عدد دقیق برسد"
              : "Exact roll needed"
            : v.landed && v.links?.[String(v.landed)]
              ? v.links[String(v.landed)] > v.landed
                ? lang === "fa"
                  ? "از نردبان بالا رفت!"
                  : "Climbed a ladder!"
                : lang === "fa"
                  ? "مار گزید!"
                  : "Caught by a snake!"
              : lang === "fa"
                ? "مهره حرکت کرد"
                : "Moved a token"}
        </p>
      )}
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
  const previousPoints = useRef(v.points || []);
  const [arrivals, setArrivals] = useState<number[]>([]);
  useEffect(() => {
    setSrc(null);
    const next = v.points || [];
    setArrivals(
      next.flatMap((p, i) =>
        p !== 0 &&
        (Math.sign(p) !== Math.sign(previousPoints.current[i] || 0) ||
          Math.abs(p) > Math.abs(previousPoints.current[i] || 0))
          ? [i + 1]
          : [],
      ),
    );
    previousPoints.current = next;
  }, [room.revision]);
  const legal = room.status === "active" ? v.legal || [] : [],
    roll = legal.find((a) => a.kind === "roll"),
    moves = legal.filter((a) => a.kind === "move");
  const touch = useBoardTouchDrag<number>((from, x, y) => {
    const target = document
      .elementFromPoint(x, y)
      ?.closest<HTMLElement>("[data-bg-point]");
    const dest = target ? Number(target.dataset.bgPoint) : -1;
    const action = moves.find((a) => a.from === from && a.to === dest);
    if (!busy && action) move(action);
    setSrc(null);
  }, setSrc);
  const choose = (point: number) => {
    if (!touch.allowClick()) return;
    const to = moves.find((a) => a.from === src && a.to === point);
    if (src !== null && to) {
      move(to);
      return;
    }
    if (moves.some((a) => a.from === point)) setSrc(point);
    else setSrc(null);
  };
  const dragSource = (e: React.DragEvent, point: number) => {
    if (busy || !moves.some((a) => a.from === point)) {
      e.preventDefault();
      return;
    }
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("application/x-gochat-checker", String(point));
    setSrc(point);
  };
  const dragDestination = (e: React.DragEvent, point: number) => {
    e.preventDefault();
    const raw = e.dataTransfer.getData("application/x-gochat-checker");
    if (busy || !raw) return;
    const action = moves.find((a) => a.from === Number(raw) && a.to === point);
    if (action) move(action);
    setSrc(null);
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
        aria-pressed={src === n}
        data-bg-point={n}
        {...touch.bind(n, source && !busy)}
        draggable={source && !busy}
        onDragStart={(e) => dragSource(e, n)}
        onDragEnd={() => setSrc(null)}
        onDragOver={(e) => {
          if (dest) e.preventDefault();
        }}
        onDrop={(e) => dragDestination(e, n)}
        onClick={() => choose(n)}
      >
        <small>{n}</small>
        <span className="bg-triangle" />
        <span className="checkers">
          {dest && <i className="bg-destination-mark">↓</i>}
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
      {touch.ghost && (
        <span
          className={"touch-game-ghost checker checker-" + room.seat}
          style={{ left: touch.ghost.x, top: touch.ghost.y }}
        />
      )}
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
            data-bg-point={0}
            {...touch.bind(0, barSource && !busy)}
            draggable={barSource && !busy}
            onDragStart={(e) => dragSource(e, 0)}
            onDragEnd={() => setSrc(null)}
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
            data-bg-point={25}
            onDragOver={(e) => {
              if (offDest) e.preventDefault();
            }}
            onDrop={(e) => dragDestination(e, 25)}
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
        <RollControl
          roll={roll}
          busy={busy}
          onRoll={move}
          lang={lang}
          dice={v.lastRoll?.length ? v.lastRoll : [1, 1]}
        />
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
  const dropCard = (e: React.DragEvent) => {
    e.preventDefault();
    if (busy) return;
    const card = e.dataTransfer.getData("application/x-gochat-card");
    if (card && legal.some((a) => a.kind === "play" && a.card === card))
      pick(card);
  };
  const canPlay = !busy && legal.some((a) => a.kind === "play");
  const touch = useBoardTouchDrag<string>((card, x, y) => {
    if (!busy && document.elementFromPoint(x, y)?.closest(".tabletop"))
      pick(card);
  });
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
    <div className={"card-game " + (hokm ? "hokm-room" : "haft-room")}>
      {touch.ghost && (
        <div
          className="touch-game-ghost"
          style={{ left: touch.ghost.x, top: touch.ghost.y }}
        >
          <Card value={touch.ghost.value} />
        </div>
      )}
      <div
        className="card-players"
        style={{ "--player-count": room.players.length } as React.CSSProperties}
      >
        {[...room.players]
          .sort(
            (a, b) =>
              ((a.seat - room.seat + room.players.length) %
                room.players.length) -
              ((b.seat - room.seat + room.players.length) %
                room.players.length),
          )
          .map((p) => (
            <div
              key={p.id}
              className={
                "card-player " + (v.turn === p.seat ? "card-turn" : "")
              }
            >
              <i style={{ background: colors[p.seat] }} />
              <b dir="auto">{who(room, p.seat, lang)}</b>
              {v.turn === p.seat && (
                <span className="turn-pill">
                  {lang === "fa" ? "نوبت" : "TURN"}
                </span>
              )}
              <span className="opponent-card-fan" aria-hidden>
                {Array.from(
                  { length: Math.min(v.counts?.[p.seat] || 0, 5) },
                  (_, i) => (
                    <i key={i} />
                  ),
                )}
              </span>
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
          <div
            className={"card-table tabletop" + (canPlay ? " can-play" : "")}
            onDragOver={(e) => {
              if (canPlay) e.preventDefault();
            }}
            onDrop={dropCard}
          >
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
            <div className="trick-cards hokm-compass" aria-label={lang==="fa"?"میز حکم":"Hokm trick table"}>
              {room.players.map(player=>{const relative=(player.seat-room.seat+4)%4,played=(v.trick||[]).find(p=>p.seat===player.seat);return <div key={player.id} className={`hokm-table-seat hokm-position-${relative}${v.turn===player.seat?" is-turn":""}`}><small dir="auto">{who(room,player.seat,lang)}</small>{played?<div className="trick-played" key={played.card}><Card value={played.card}/></div>:<span className="hokm-card-slot" aria-hidden="true">{(player.seat+1)}</span>}</div>;})}
              <div className="hokm-table-center"><span>{suits[v.trump||""]||"♠"}</span><small>{v.phase==="trump"?t("chooseSuit"):(v.trick?.length||0)+"/4"}</small></div>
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
        <div
          className={
            "card-table tabletop haft-table" + (canPlay ? " can-play" : "")
          }
          onDragOver={(e) => {
            if (canPlay) e.preventDefault();
          }}
          onDrop={dropCard}
        >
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
            {v.top && (
              <div key={v.top} className="trick-played">
                <Card value={v.top} />
              </div>
            )}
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
      {canPlay && (
        <p className="game-action-feed">
          {lang === "fa"
            ? "کارت مجاز را به میز بکشید یا لمس کنید."
            : "Drag a legal card onto the table or tap to play it."}
        </p>
      )}
      <div className="card-hand" dir="ltr">
        {(v.hand || []).map((c) => (
          <Card
            key={c}
            value={c}
            onClick={() => {
              if (touch.allowClick()) pick(c);
            }}
            touch={touch.bind(
              c,
              !busy && legal.some((a) => a.kind === "play" && a.card === c),
            )}
            onDragStart={(e) => {
              e.dataTransfer.effectAllowed = "move";
              e.dataTransfer.setData("application/x-gochat-card", c);
            }}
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
const pokerPhases: Record<string, [string, string]> = {
  preflop: ["Pre-flop", "پیش‌فلاپ"],
  flop: ["Flop", "فلاپ"],
  turn: ["Turn", "ترن"],
  river: ["River", "ریور"],
  between: ["Hand complete", "پایان دست"],
  finished: ["Match complete", "پایان بازی"],
};
function PokerBoard({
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
    fa = lang === "fa",
    label = (en: string, faText: string) => (fa ? faText : en);
  const legal = room.status === "active" ? v.legal || [] : [],
    [raise, setRaise] = useState(v.minRaiseTo || 0);
  useEffect(() => setRaise(v.minRaiseTo || 0), [room.revision]);
  const seated = v.players || [],
    own = seated.find((p) => p.seat === room.seat),
    result = v.lastResult;
  const min = v.minRaiseTo || 0,
    max = v.maxRaiseTo || 0,
    size = Math.max(min, Math.min(max, raise || min));
  const tableSeats = room.players
    .filter((p) => p.seat !== room.seat)
    .sort(
      (a, b) =>
        ((a.seat - room.seat + room.players.length) % room.players.length) -
        ((b.seat - room.seat + room.players.length) % room.players.length),
    );
  const act = (kind: string) => {
    const a = legal.find((a) => a.kind === kind);
    if (a && !busy) move(a);
  };
  const phase = pokerPhases[v.phase || ""]?.[fa ? 1 : 0] || "—";
  const actionLabels: Record<string, [string, string]> = {
    check: ["checked", "چک"],
    call: ["called", "کال"],
    fold: ["folded", "فولد"],
    raise: ["raised", "افزایش"],
    "all-in": ["all in", "آل این"],
  };
  function blind(seat: number) {
    return seat === v.smallBlindSeat ? (
      <i className="poker-blind" title={label("Small blind", "بلایند کوچک")}>
        SB
      </i>
    ) : seat === v.bigBlindSeat ? (
      <i className="poker-blind" title={label("Big blind", "بلایند بزرگ")}>
        BB
      </i>
    ) : null;
  }
  function seatCard(p: Player, pos: number) {
    const stack = seated.find((s) => s.seat === p.seat),
      reveal =
        v.phase === "between" || v.phase === "finished"
          ? result?.reveals?.find((r) => r.seat === p.seat)
          : undefined;
    return (
      <article
        key={p.id}
        className={
          "poker-seat" +
          (p.seat === v.turn ? " poker-seat-turn" : "") +
          (stack?.folded || stack?.out ? " poker-seat-folded" : "")
        }
        style={
          {
            "--seat-color": colors[p.seat],
            "--seat-slot": pos,
          } as React.CSSProperties
        }
      >
        <div className="poker-seat-head">
          <span className="poker-avatar">
            {p.name.slice(0, 1).toUpperCase()}
          </span>
          <div>
            <b dir="auto">{who(room, p.seat, lang)}</b>
            <small>
              <Coins size={12} />
              {stack?.stack ?? 0}
            </small>
          </div>
          {p.seat === v.dealer && (
            <i className="dealer-button" title={label("Dealer", "دیلر")}>
              D
            </i>
          )}
          {blind(p.seat)}
        </div>
        {p.seat === v.turn && (
          <span className="poker-turn-label">{label("TURN", "نوبت")}</span>
        )}
        <div
          className="poker-seat-cards"
          aria-label={label("Cards", "کارت‌ها")}
        >
          {reveal?.cards?.length
            ? reveal.cards.map((card) => <Card key={card} value={card} />)
            : !stack?.folded &&
              !stack?.out && (
                <>
                  <i className="poker-card-back" />
                  <i className="poker-card-back" />
                </>
              )}
        </div>
        {!!stack?.bet && (
          <span className="poker-bet" key={stack.bet}>
            <i />
            {stack.bet}
          </span>
        )}
        {stack?.allIn && (
          <small className="poker-state">{label("All in", "آل این")}</small>
        )}
        {stack?.folded && (
          <small className="poker-state">{label("Folded", "فولد")}</small>
        )}
        {stack?.out && (
          <small className="poker-state">{label("Out", "حذف شده")}</small>
        )}
      </article>
    );
  }
  return (
    <div className="poker-game">
      <div className="poker-meta">
        <span>
          {phase} · {label("Hand", "دست")} {v.handNumber || 1}/
          {v.maxHands || 12}
        </span>
        <span>
          {label("Blinds", "بلایند")} {v.smallBlind || 5}/{v.bigBlind || 10}
        </span>
        <span>{label("Play points only", "فقط امتیاز مجازی")}</span>
      </div>
      <div className="poker-table" dir="ltr" data-opponents={Math.max(1,tableSeats.length)}>
        <div
          className="poker-opponents"
          style={
            {
              "--opponents": Math.max(1, tableSeats.length),
            } as React.CSSProperties
          }
        >
          {tableSeats.map(seatCard)}
        </div>
        <div className="poker-felt">
          <b className="poker-brand">
            GOCHAT <strong>HOLD ’EM</strong>
          </b>
          <div className="poker-pot">
            <span className="poker-chip-stack">
              <i />
              <i />
              <i />
            </span>
            <div>
              <small>{label("POT", "پات")}</small>
              <strong key={v.pot}>{v.pot || 0}</strong>
            </div>
          </div>
          <div
            className="community-cards"
            aria-label={label("Community cards", "کارت‌های مشترک")}
          >
            {Array.from({ length: 5 }, (_, i) =>
              v.community?.[i] ? (
                <div key={v.community[i]} className="trick-played">
                  <Card value={v.community[i]} />
                </div>
              ) : (
                <div key={i} className="community-slot" aria-hidden>
                  ♦
                </div>
              ),
            )}
          </div>
          {v.lastAction ? (
            <small className="poker-current" role="status" key={room.revision}>
              {who(room, v.lastAction.seat, lang)} ·{" "}
              {actionLabels[v.lastAction.kind]?.[fa ? 1 : 0] ||
                v.lastAction.kind}
              {v.lastAction.amount > 0 ? " " + v.lastAction.amount : ""}
            </small>
          ) : (
            v.currentBet !== undefined && (
              <small className="poker-current">
                {label("Current bet", "شرط مجازی جاری")}: {v.currentBet}
              </small>
            )
          )}
        </div>
        <div
          className={
            "poker-own" + (v.turn === room.seat ? " poker-seat-turn" : "")
          }
        >
          <div className="poker-own-meta">
            <i
              className="poker-avatar"
              style={{ background: colors[room.seat] }}
            >
              {room.seat + 1}
            </i>
            <b>{label("You", "شما")}</b>
            {v.dealer === room.seat && <i className="dealer-button">D</i>}
            {blind(room.seat)}
            <span>
              <Coins size={14} />
              {own?.stack ?? 0}
            </span>
            {!!own?.bet && (
              <span className="poker-bet">
                <i />
                {own.bet}
              </span>
            )}
            {own?.folded && <small>{label("Folded", "فولد")}</small>}
          </div>
          <div className="poker-own-cards">
            {v.hand?.map((c) => (
              <Card key={c} value={c} />
            ))}
          </div>
        </div>
      </div>
      {(v.phase === "between" || v.phase === "finished") && result && (
        <div className="poker-result" role="status">
          <Trophy size={20} />
          <div>
            <b>
              {label("Hand winner", "برندهٔ دست")}:{" "}
              {(result.winners || [])
                .map((seat) => who(room, seat, lang))
                .join(" · ")}
            </b>
            <small>
              {label("Pot", "پات")}: {result.pot}{" "}
              {result.reason === "showdown"
                ? " · " + label("Showdown", "نمایش دست‌ها")
                : ""}
            </small>
            {result.reveals?.length > 0 && (
              <small>
                {result.reveals
                  .map(
                    (r) =>
                      who(room, r.seat, lang) +
                      ": " +
                      (fa
                        ? (
                            {
                              "high-card": "کارت بالا",
                              "one-pair": "یک جفت",
                              "two-pair": "دو جفت",
                              "three-of-a-kind": "سه‌تایی",
                              straight: "استریت",
                              flush: "فلاش",
                              "full-house": "فول‌هاوس",
                              "four-of-a-kind": "چهارتایی",
                              "straight-flush": "استریت فلاش",
                            } as Record<string, string>
                          )[r.category] || r.category
                        : r.category.replaceAll("-", " ")),
                  )
                  .join(" · ")}
              </small>
            )}
          </div>
        </div>
      )}
      <div
        className="poker-actions"
        aria-label={label("Poker actions", "حرکت‌های پوکر")}
      >
        {legal.some((a) => a.kind === "next") ? (
          <button
            className="primary poker-next"
            disabled={busy}
            onClick={() => act("next")}
          >
            {label("Next hand", "دست بعدی")}
          </button>
        ) : (
          room.status === "active" &&
          v.phase !== "between" && (
            <>
              <div className="poker-action-row">
                <button
                  className="secondary poker-fold"
                  disabled={busy || !legal.some((a) => a.kind === "fold")}
                  onClick={() => act("fold")}
                >
                  {label("Fold", "فولد")}
                </button>
                <button
                  className="primary poker-call"
                  disabled={
                    busy ||
                    !legal.some((a) => a.kind === "call" || a.kind === "check")
                  }
                  onClick={() =>
                    act(
                      legal.some((a) => a.kind === "check") ? "check" : "call",
                    )
                  }
                >
                  {(v.toCall || 0) > 0
                    ? label("Call", "کال") +
                      " " +
                      Math.min(v.toCall || 0, own?.stack || 0)
                    : label("Check", "چک")}
                </button>
                <button
                  className="secondary poker-allin"
                  disabled={busy || !legal.some((a) => a.kind === "all-in")}
                  onClick={() => act("all-in")}
                >
                  {label("All in", "آل این")}
                </button>
                <button
                  className="primary poker-raise"
                  disabled={
                    busy ||
                    !v.canRaise ||
                    !legal.some((a) => a.kind === "raise")
                  }
                  onClick={() => move({ kind: "raise", to: size })}
                >
                  {label("Raise to", "افزایش تا")} {size}
                </button>
              </div>
              {v.canRaise && legal.some((a) => a.kind === "raise") && (
                <div className="poker-raise-range">
                  <button
                    className="secondary compact"
                    disabled={busy}
                    onClick={() => setRaise(min)}
                  >
                    {label("Min", "حداقل")}
                  </button>
                  <input
                    type="range"
                    min={min}
                    max={max}
                    step={1}
                    value={size}
                    disabled={busy}
                    aria-label={label("Raise amount", "مقدار افزایش")}
                    onChange={(e) => setRaise(+e.target.value)}
                  />
                  <input
                    type="number"
                    min={min}
                    max={max}
                    value={raise}
                    disabled={busy}
                    aria-label={label(
                      "Raise amount in points",
                      "مقدار افزایش به امتیاز",
                    )}
                    onChange={(e) => setRaise(+e.target.value)}
                  />
                  <button
                    className="secondary compact"
                    disabled={busy}
                    onClick={() => setRaise(max)}
                  >
                    {label("Max", "حداکثر")}
                  </button>
                </div>
              )}
            </>
          )
        )}
      </div>
    </div>
  );
}
function SpectatorCards({room,lang}:{room:Room;lang:Lang}){
  const v=room.view!,t=tFor(lang),poker=room.kind==="poker",hokm=room.kind==="hokm";
  return <div className={"spectator-table "+(poker?"spectator-poker":"")}>
    <div className="spectator-seat-list">
      {room.players.map(p=>{
        const stack=v.players?.find(x=>x.seat===p.seat);
        return <article key={p.id} className={"spectator-seat "+(v.turn===p.seat?"watch-turn":"")} style={{"--seat-color":colors[p.seat]} as React.CSSProperties}>
          <div><b dir="auto">{p.name}</b>{v.turn===p.seat&&<small>{t("turn")}</small>}</div>
          {poker?<><span>{stack?.stack??0} {t("points")}</span><small>{lang==="fa"?"شرط مجازی":"Play bet"}: {stack?.bet??0}</small></>:<span>{v.counts?.[p.seat]??0} {t("yourCards")}</span>}
          <div className="spectator-card-backs" aria-label={t("hiddenCards")}>{Array.from({length:poker?2:Math.min(3,v.counts?.[p.seat]??0)},(_,i)=><i key={i}/>)}</div>
        </article>;
      })}
    </div>
    <div className="spectator-public-board">
      {poker?<><b>{lang==="fa"?"کارت‌های مشترک":"Community cards"} · {lang==="fa"?"بانک مجازی":"Play pot"} {v.pot||0}</b><div className="row wrap-actions">{v.community?.map((c,i)=><Card key={i+":"+c} value={c}/>)}</div></>:hokm?<><b>{t("trump")}: {suits[v.trump||""]||"—"} · {t("tricks")} {(v.tricks||[]).join(" : ")}</b><div className="row wrap-actions">{v.trick?.map(p=><div key={p.seat} className="spectator-played"><Card value={p.card}/><small>{who(room,p.seat,lang)}</small></div>)}</div>{v.scores&&<b>{t("points")}: {v.scores.join(" : ")}</b>}</>:<><b>{t("deck")}: {v.drawPile??0} · {t("pending")}: {v.pendingDraw??0}</b>{v.top&&<Card value={v.top}/>}</>}
      <p className="muted">{t("hiddenCards")}</p>
    </div>
  </div>
}
function AddedBoard({room,lang,busy,move}:{room:Room;lang:Lang;busy:boolean;move:(a:Action)=>void}){
  const props={view:room.view as any,seat:room.seat,lang,busy,spectator:room.spectator,move};
  const players=room.players,names=players.map(p=>p.name);
  switch(room.kind){
    case "chess":return <ChessBoard {...props}/>;
    case "checkers":return <CheckersBoard {...props}/>;
    case "battleship":return <BattleshipBoard {...props}/>;
    case "dots":return <DotsBoard {...props} names={names}/>;
    case "ludo":return <LudoBoard {...props} names={names} revision={room.revision}/>;
    case "dominoes":return <DominoesBoard {...props} names={names}/>;
    case "mafia":return <MafiaBoard {...props} players={players}/>;
    case "pictionary":return <PictionaryBoard {...props} players={players}/>;
    case "quiz":return <QuizBoard {...props} names={names}/>;
    case "scattergories":return <ScattergoriesBoard {...props} names={names}/>;
    default:return null;
  }
}
const addedKinds = new Set<Kind>(["chess","checkers","battleship","dots","ludo","dominoes","mafia","pictionary","quiz","scattergories"]);
export function GameCenter({
  lang,
  user,
  chat,
  rooms,
  loading,
  refresh,
  onClose,
  initialRoomId,
}: {
  lang: Lang;
  user: string;
  chat: Chat | undefined;
  rooms: Room[];
  loading: boolean;
  refresh: () => Promise<void>;
  onClose: () => void;
  initialRoomId?: string;
}) {
  const t = tFor(lang),
    [room, setRoom] = useState<Room | null>(null),
    [id, setID] = useState(initialRoomId || ""),
    [fullscreen, setFullscreen] = useState(true),
    [creating, setCreating] = useState(false),
    [kind, setKind] = useState<Kind>("tic-tac-toe"),
    [gameCategory,setGameCategory]=useState<"all"|"board"|"cards"|"party">("all"),
    [people, setPeople] = useState<Person[]>([]),
    [chosen, setChosen] = useState<string[]>([]),
    [busy, setBusy] = useState(false),
    [loadingRoom, setLoadingRoom] = useState(false),
    [roomSyncError,setRoomSyncError]=useState<""|"network"|"unavailable">(""),
    [error, setError] = useState(""),
    [onlyChat, setOnlyChat] = useState(false),
    [peopleLoading, setPeopleLoading] = useState(false),[allowSpectators,setAllowSpectators]=useState(false),[watchRooms,setWatchRooms]=useState<Room[]>([]),[stats,setStats]=useState<GameStat[]>([]);
  const sequence = useRef(0),
    account = useRef(user);
  useEffect(() => {
    try {
      setFullscreen(localStorage.getItem("gochat.game.fullscreen") !== "false");
    } catch {}
  }, []);
  useEffect(() => {
    if (initialRoomId) {
      setCreating(false);
      setID(initialRoomId);
    }
  }, [initialRoomId]);
  const toggleFullscreen = () =>
    setFullscreen((v) => {
      try {
        localStorage.setItem("gochat.game.fullscreen", String(!v));
      } catch {}
      return !v;
    });
  account.current = user;
  const fetchRoom = useCallback(
    async (gameId: string, show = false) => {
      if (!gameId) return;
      const n = ++sequence.current;
      if (show) setLoadingRoom(true);
      try {
        const v = await api<Room>("games/" + encodeURIComponent(gameId));
        if (n === sequence.current && account.current === user) {setRoom(v);setRoomSyncError("");}
      } catch (e) {
        if (n === sequence.current && account.current === user) {
          const status=(e as Error & {status?:number}).status;
          const transient=status===undefined||status>=500||status===429;
          setRoomSyncError(transient?"network":"unavailable");
          // Retain a same-room board during a temporary connection failure,
          // but never after a permission denial or a different room is opened.
          setRoom(old=>transient&&old?.id===gameId?old:null);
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
    setRoomSyncError("");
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
  useEffect(()=>{
    if(!chat){setWatchRooms([]);return;}
    let live=true;
    const update=()=>void api<Room[]>("chats/"+encodeURIComponent(chat.id)+"/watchable-games").then(v=>{if(live)setWatchRooms(v);}).catch(()=>{});
    update();const timer=setInterval(update,15000);window.addEventListener("gochat-sync",update);
    return()=>{live=false;clearInterval(timer);window.removeEventListener("gochat-sync",update);};
  },[chat?.id]);
  const finishedKey=rooms.filter(r=>r.status==="finished").map(r=>r.id).join(",");
  useEffect(()=>{let live=true;void api<GameStat[]>("games/stats").then(v=>{if(live)setStats(v);}).catch(()=>{});return()=>{live=false;};},[user,finishedKey]);
  async function rematch(){
    if(!room||busy||roomSyncError||room.spectator||room.directRestricted||room.tournament)return;setBusy(true);setError("");
    try{const r=await api<{id:string}>("games/"+encodeURIComponent(room.id)+"/rematch",{});select(r.id);await refresh();}
    catch(e){setError((e as Error).message);}finally{setBusy(false);}
  }
  async function toggleWatch(){
    if(!room||busy||roomSyncError||room.creator!==user||room.spectator||room.tournament||(room.directRestricted&&!room.watchAllowed))return;
    const gameId=room.id;setBusy(true);setError("");
    try{await api("games/"+encodeURIComponent(gameId)+"/spectators",{allow:!room.watchAllowed});await fetchRoom(gameId);await refresh();}
    catch(e){setError((e as Error).message);}finally{setBusy(false);}
  }
  const select = (x: string) => {
    setError("");
    setCreating(false);
    setID(x);
  };
  const start = (k: Kind) => {
    if (!chat||chat.directRestricted) return;
    setID("");
    setRoom(null);
    setKind(k);
    setChosen([]);setAllowSpectators(false);
    setError("");
    setCreating(true);
  };
  const info = gameInfo(kind);
  const categories=[{key:"all",en:"All games",fa:"همه بازی‌ها"},{key:"board",en:"Board games",fa:"بازی‌های رومیزی"},{key:"cards",en:"Cards",fa:"بازی‌های کارتی"},{key:"party",en:"Party",fa:"گروهی"}] as const;
  const categoryOf=(k:Kind)=>["hokm","haft","poker"].includes(k)?"cards":["mafia","pictionary","quiz","scattergories"].includes(k)?"party":"board";
  const shownGames=catalog.filter(g=>gameCategory==="all"||categoryOf(g.kind)===gameCategory);
  async function create() {
    if (
      !chat || chat.directRestricted ||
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
        { kind, players: chosen,allowSpectators },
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
  const acting = useRef(false);
  const [movePending,setMovePending]=useState(false);
  const [moveNotice,setMoveNotice]=useState("");
  const noticeTimer=useRef<ReturnType<typeof setTimeout>|undefined>(undefined);
  const activeGame=useRef(id);activeGame.current=id;
  useEffect(()=>()=>clearTimeout(noticeTimer.current),[]);
  useEffect(()=>{setMoveNotice("");setMovePending(false);clearTimeout(noticeTimer.current);},[id]);
  const [retryMove,setRetryMove]=useState<{id:string;phase?:string;round?:number;move:Action}|null>(null);
  const canRetry=!!(!roomSyncError&&retryMove && room?.id===retryMove.id && room.status==="active" && !room.directRestricted &&
    room.view?.phase===retryMove.phase && room.view?.round===retryMove.round &&
    room.view?.legal.some(a=>a.kind===retryMove.move.kind &&
      (a.to===undefined || a.to===retryMove.move.to || (a.to===0 && retryMove.move.to===undefined))));

  async function act(action: string, move?: Action, automatic=false) {
    if (!room || busy || roomSyncError || room.spectator || acting.current || (room.directRestricted && (action==="accept"||action==="move"))) return;
    acting.current=true;
    setRetryMove(null);
    setBusy(true);
    setError("");
    const gameId = room.id;
    if(action==="move"&&!automatic){clearTimeout(noticeTimer.current);setMoveNotice("");setMovePending(true);}
    try {
      await api("games/" + encodeURIComponent(gameId) + "/action", {
        revision: room.revision,
        action,
        move,
      });
      if(activeGame.current!==gameId){await refresh();return;}
      await fetchRoom(gameId);
      await refresh();
      if(action==="move"&&!automatic&&activeGame.current===gameId){setMoveNotice(lang==="fa"?"حرکت ثبت شد":"Move accepted");noticeTimer.current=setTimeout(()=>setMoveNotice(""),1900);}
    } catch (e) {
      if(activeGame.current!==gameId)return;
      if(automatic&&(e as Error).message==="game_changed"){await fetchRoom(gameId);return;}
      setError((e as Error).message);
      // A stale revision was rejected before execution. Preserve explicit
      // payloads for same-phase player submissions; never auto-replay.
      if ((e as Error).message==="game_changed" && move && ["mafia","pictionary","quiz","scattergories","battleship"].includes(room.kind)) {
        setRetryMove({id:gameId,phase:room.view?.phase,round:room.view?.round,move});
      }
      await fetchRoom(gameId);
    } finally {
      acting.current=false;
      setBusy(false);
      setMovePending(false);
    }
  }
  // Timed party-game stages transition only when the authoritative server
  // exposes the timeout action. Stagger candidates to avoid duplicate traffic;
  // explicit player moves and retry controls remain available.
  const progressed=useRef(new Set<string>());
  useEffect(()=>{progressed.current.clear();},[id]);
  useEffect(()=>{
    if(!room||room.id!==id||room.status!=="active"||room.spectator||room.directRestricted||busy||roomSyncError||error||room.players.some(p=>!p.available)||document.visibilityState!=="visible")return;
    const kinds=room.kind==="quiz"?["reveal","advance"]:room.kind==="scattergories"?["reveal","finalize","advance"]:room.kind==="pictionary"?["skip"]:[];
    const action=room.view?.legal.find(a=>kinds.includes(a.kind));if(!action)return;
    const key=`${room.id}:${room.view?.phase}:${room.view?.round}:${action.kind}`;
    if(progressed.current.has(key))return;
    const timer=setTimeout(()=>{if(document.visibilityState!=="visible"||activeGame.current!==room.id||acting.current)return;progressed.current.add(key);void act("move",action,true);},300+Math.max(0,room.seat)*220);
    return()=>clearTimeout(timer);
  },[room?.id,room?.revision,room?.view?.phase,room?.view?.round,room?.view?.legal.map(a=>a.kind).join(","),busy,roomSyncError,error,id]); // server-view-derived, no client timer authority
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
  const immersive = !!id && fullscreen;
  return (
    <div
      className={
        "overlay game-overlay" + (immersive ? " game-overlay-full" : "")
      }
    >
      <section
        className={
          "game-center" +
          (immersive ? " game-center-full" : "") +
          (board ? " game-center-playing" : "")
        }
        data-game-kind={room?.kind}
        role="dialog"
        aria-modal="true"
        aria-label={t("games")}
      >
        <header className="game-header">
          <div className="game-header-brand">
            {board&&<button type="button" className="icon game-back game-back-top" aria-label={t("back")} title={t("back")} onClick={back}>{lang==="fa"?<ArrowRight size={20}/>:<ArrowLeft size={20}/>}</button>}
            {board&&room?<GameIcon kind={room.kind}/>:<span className="game-mark"><Gamepad2 size={26}/></span>}
            <div className="game-header-heading">
              <h2>{board&&room?title(room.kind,lang):t("games")}</h2>
              <p>{board&&room?room.title:t("intro")}</p>
            </div>
          </div>
          <div className="game-header-actions">
            {board&&roomSyncError==="network"&&<span className="game-move-feedback pending" role="status"><LoaderCircle className="spin" size={15}/><span>{lang==="fa"?"قطع ارتباط؛ اتصال مجدد":"Reconnecting"}</span></span>}
            {board&&!roomSyncError&&(movePending||moveNotice)&&<span role="status" className={"game-move-feedback"+(movePending?" pending":"")}>{movePending?<><LoaderCircle size={15} className="spin"/><span>{lang==="fa"?"در حال ثبت حرکت":"Sending move"}</span></>:<><Check size={14}/><span>{moveNotice}</span></>}</span>}
            {id && (
              <button
                className="icon"
                aria-label={
                  fullscreen
                    ? lang === "fa"
                      ? "خروج از تمام صفحه"
                      : "Exit full screen"
                    : lang === "fa"
                      ? "تمام صفحه"
                      : "Full screen"
                }
                title={
                  fullscreen
                    ? lang === "fa"
                      ? "خروج از تمام صفحه"
                      : "Exit full screen"
                    : lang === "fa"
                      ? "تمام صفحه"
                      : "Full screen"
                }
                onClick={toggleFullscreen}
              >
                {fullscreen ? <Minimize2 size={21} /> : <Maximize2 size={21} />}
              </button>
            )}
            <button
              className="icon"
              title={t("close")}
              aria-label={t("close")}
              onClick={onClose}
            >
              <X size={24} />
            </button>
          </div>
        </header>
        <main
          className={"game-content" + (board ? " game-content-playing" : "")}
        >
          {!board&&(id || creating) && (
            <button className="text-button game-back" onClick={back}>
              {lang === "fa" ? (
                <ArrowRight size={17} />
              ) : (
                <ArrowLeft size={17} />
              )}{" "}
              {t("back")}
            </button>
          )}
          {roomSyncError&&<div className="game-sync-banner" role="status"><RefreshCw size={16}/><span>{roomSyncError==="network"?(lang==="fa"?"ارتباط موقتاً قطع شده؛ حرکت‌ها تا اتصال مجدد متوقف‌اند.":"Connection interrupted. Moves are paused until the board reconnects."):(lang==="fa"?"این بازی دیگر در دسترس نیست.":"This game is no longer available.")}</span><button type="button" className="secondary compact" onClick={()=>void fetchRoom(id,true)} disabled={loadingRoom}>{t("refresh")}</button></div>}
          {error && (
            <div role="alert" className="error">
              {sayError}
              {canRetry&&<button type="button" className="secondary compact" disabled={busy} onClick={()=>void act("move",retryMove!.move)}>{lang==="fa"?"تلاش دوباره":"Retry this move"}</button>}
            </div>
          )}
          {!id && !creating && (
            <>
              {chat && <GameCompetition key={chat.id} lang={lang} user={user} chat={chat} kinds={catalog} onOpenRoom={select} />}
              <div className="game-section-head">
                <h3>{t("choose")}</h3>
                {chat && <span className="game-chip">{chat.title}</span>}
              </div>
              <div className="game-category-bar" role="group" aria-label={lang==="fa"?"دسته‌بندی بازی‌ها":"Game categories"}>{categories.map(c=><button type="button" className={gameCategory===c.key?"selected":""} aria-pressed={gameCategory===c.key} key={c.key} onClick={()=>setGameCategory(c.key)}>{c[lang]}</button>)}</div>
              <div className="game-catalog">
                {shownGames.map((g) => (
                  <button
                    key={g.kind}
                    type="button"
                    className="game-tile"
                    data-game-kind={g.kind}
                    data-game-category={categoryOf(g.kind)}
                    disabled={!chat||!!chat.directRestricted}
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
              {stats.length>0&&<div className="game-stats"><h3><BarChart3 size={18}/>{t("stats")}</h3><div className="game-stats-grid">{stats.map(s=><article key={s.kind}><b>{title(s.kind,lang)}</b><span>{t("played")} {s.played}</span><div><span>{t("wins")} {s.wins}</span><span>{t("draws")} {s.draws}</span><span>{t("losses")} {s.losses}</span></div></article>)}</div></div>}
              {watchRooms.length>0&&<div className="game-watch-list"><h3><Eye size={18}/>{t("watchable")}</h3>{watchRooms.map(r=><button type="button" className="game-room-row" key={r.id} onClick={()=>select(r.id)}><GameIcon kind={r.kind}/><div><b>{title(r.kind,lang)}</b><small>{r.players.map(p=>p.name).join(" · ")}</small></div><span className="game-chip"><Eye size={14}/>{t("spectate")}</span></button>)}</div>}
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
                      {t(r.status==="active"&&r.turn===r.seat?"myturn":r.status === "invited" ? "waiting" : r.status)}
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
              <label className="game-watch-option"><input type="checkbox" checked={allowSpectators} onChange={e=>setAllowSpectators(e.target.checked)} disabled={busy}/><span><b>{t("watchAllowed")}</b><small>{t("watchHint")}</small></span></label>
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
                    {!board&&<GameIcon kind={room.kind} />}
                    <div>
                      <h3>{board?room.title:<>{title(room.kind,lang)} · {room.title}</>}</h3>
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
                  {room.tournament&&<div className="game-watch-banner"><Flag size={17}/>{lang==="fa"? (terminal?"بازی مسابقه؛ برای مرحله بعد به جدول مسابقه برگردید.":"بازی مسابقه · خصوصی برای شرکت‌کنندگان این بازی") : (terminal?"Tournament match · return to the bracket for the next assigned game.":"Tournament match · private to the assigned players")}</div>}
                  {room.spectator&&<div className="game-watch-banner" role="status"><Eye size={17}/>{t("watching")}</div>}
                  {!room.spectator&&room.watchAllowed&&room.creator!==user&&<div className="game-watch-banner"><Eye size={17}/>{t("spectatorsOn")}</div>}
                  {!room.spectator&&!room.tournament&&room.creator===user&&room.status!=="cancelled"&&<label className="game-watch-option compact"><input type="checkbox" checked={room.watchAllowed} onChange={()=>void toggleWatch()} disabled={busy || !!roomSyncError || (!!room.directRestricted&&!room.watchAllowed)}/><span>{t("watchAllowed")}{busy&&<LoaderCircle className="spin" size={14}/>}</span></label>}
                  {terminal ? (
                    <div
                      className="game-result interactive-result"
                      role="status"
                    >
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
                      {!room.spectator&&!room.tournament&&!unavailable&&!room.directRestricted&&<button className="secondary" disabled={busy||!!roomSyncError} onClick={()=>void rematch()}>{busy?<LoaderCircle className="spin"/>:null}{t("rematch")}</button>}
                    </div>
                  ) : (
                    <div
                      role="status"
                      aria-live="polite"
                      className={
                        "game-turn " +
                        (!room.spectator&&room.seat>=0 && room.view?.turn === room.seat ? "mine" : "")
                      }
                    >
                      <span
                        className="status-dot"
                        style={{
                          background:
                            room.view && room.view.turn >= 0
                              ? colors[room.view.turn]
                              : undefined,
                        }}
                      />
                      {room.status === "invited"
                        ? t("waiting")
                        : !room.spectator&&room.seat>=0 && room.view?.turn === room.seat
                          ? t("myturn")
                          : room.view?.turn === -1 && room.kind === "poker"
                            ? lang === "fa"
                              ? "پایان دست؛ آمادهٔ دست بعد"
                              : "Hand complete · ready for next hand"
                            : room.view?.turn === -1 && addedKinds.has(room.kind)
                              ? (lang === "fa" ? "مرحله هم‌زمان بازیکنان" : "Simultaneous player phase")
                              : t("turn") +
                              ": " +
                              who(room, room.view?.turn ?? -1, lang)}
                    </div>
                  )}
                  {(room.status === "invited" ||
                    !["hokm", "haft", "poker"].includes(room.kind)) && (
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
                            <b title={who(room,p.seat,lang)} dir="auto">{who(room, p.seat, lang)}</b>
                            {room.status === "active" &&
                              room.view?.turn === p.seat && (
                                <span className="turn-pill">
                                  {lang === "fa" ? "نوبت" : "TURN"}
                                </span>
                              )}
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
                  {unavailable && !terminal && !room.spectator && (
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
                      {invited && !unavailable && !room.directRestricted && (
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
                  {room.directRestricted&&<div className="error">{lang==="fa"?"ارتباط مستقیم مسدود است؛ بازی فقط قابل مشاهده است.":"Direct contact is blocked. This game is read-only."}</div>}
                  {board && (
                    <div className={"game-board-shell game-board-" + room.kind}>
                      {addedKinds.has(room.kind)?<AddedBoard room={room} lang={lang} busy={busy || !!roomSyncError || !!unavailable || room.spectator || terminal || !!room.directRestricted} move={(a)=>void act("move",a)}/>:room.spectator&&["hokm","haft","poker"].includes(room.kind)?<SpectatorCards room={room} lang={lang}/>:room.kind === "tic-tac-toe" ||
                      room.kind === "connect-four" ? (
                        <GridBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!roomSyncError || !!unavailable || room.spectator || !!room.directRestricted}
                          move={(a) => void act("move", a)}
                        />
                      ) : room.kind === "snakes" ? (
                        <SnakesBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!roomSyncError || !!unavailable || room.spectator || !!room.directRestricted}
                          move={(a) => void act("move", a)}
                        />
                      ) : room.kind === "backgammon" ? (
                        <BackgammonBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!roomSyncError || !!unavailable || room.spectator || !!room.directRestricted}
                          move={(a) => void act("move", a)}
                        />
                      ) : room.kind === "poker" ? (
                        <PokerBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!roomSyncError || !!unavailable || room.spectator || !!room.directRestricted}
                          move={(a) => void act("move", a)}
                        />
                      ) : (
                        <CardsBoard
                          room={room}
                          lang={lang}
                          busy={busy || !!roomSyncError || !!unavailable || room.spectator || !!room.directRestricted}
                          move={(a) => void act("move", a)}
                        />
                      )}
                    </div>
                  )}
                  {room.status === "active" && (
                    <div className="game-controls game-room-actions">
                      {!room.spectator&&<button className="secondary compact" disabled={busy||!!roomSyncError} onClick={()=>{if(confirm(t("confirmResign")))void act("resign");}}><Flag size={16}/>{t("resign")}</button>}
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
