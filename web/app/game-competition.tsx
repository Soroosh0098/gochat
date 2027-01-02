"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Check,
  ChevronDown,
  ChevronUp,
  Flag,
  LoaderCircle,
  RefreshCw,
  Search,
  ShieldCheck,
  Trophy,
  Users,
} from "lucide-react";
import "./game-competition.css";

type Lang = "en" | "fa";
type Chat = { id: string; title: string; directRestricted?: boolean };
type Kind = { kind: string; en: string; fa: string; min: number; max: number };
type Person = { id: string; name: string; username: string };
type Queue = {
  status: "idle" | "waiting" | "matched";
  kind?: string;
  gameId?: string;
  expiresAt?: number;
};
type Player = {
  id: string;
  name: string;
  position: number;
  accepted: boolean;
  showScore: boolean;
  available: boolean;
};
type Match = {
  round: number;
  slot: number;
  playerA?: string;
  playerB?: string;
  winner?: string;
  status: string;
  gameId?: string;
  draws: number;
  attempts: number;
};
type Tournament = {
  id: string;
  chat: string;
  organizer: string;
  title: string;
  kind: string;
  status: "invited" | "active" | "finished" | "cancelled";
  seats: number;
  roundCount: number;
  champion?: string;
  reason?: string;
  revision: number;
  players: Player[];
  matches: Match[];
  updatedAt: number;
};
type Score = {
  id: string;
  name: string;
  played: number;
  wins: number;
  championships: number;
};

const copy = {
  en: {
    title: "Friend competitions",
    subtitle: "Only members of this conversation",
    queue: "Find a match",
    tournaments: "Tournaments",
    leaderboard: "Leaderboard",
    inviteCount: "pending invites",
    queueHint:
      "Opt in to a two-player match with someone in this chat who chooses the same game. No public matchmaking.",
    joinQueue: "Find an opponent",
    leaveQueue: "Stop searching",
    waiting: "Waiting for a friend",
    queueTime: "Search expires after 15 minutes. You can leave and return.",
    matched: "Match found",
    openMatch: "Open game invitation",
    resumeMatch: "Open match",
    game: "Game",
    create: "Create tournament",
    name: "Tournament name",
    choose: "Choose friends",
    seats: "participants",
    chooseHint:
      "Choose 1, 3 or 7 friends for a 2, 4 or 8-player single-elimination bracket.",
    you: "You",
    share: "Show my results on this chat’s leaderboard",
    scoreHint:
      "Optional. You can hide them later. Ordinary chat games never appear here.",
    tournamentHint:
      "Every player accepts the tournament, then each match. Draws replay up to twice; a third draw ends the cup without a champion.",
    active: "In progress",
    invited: "Awaiting consent",
    finished: "Completed",
    cancelled: "Cancelled",
    accepted: "Accepted",
    notAccepted: "Invitation pending",
    pending: "Awaiting players",
    playing: "Game ready",
    blocked: "Waiting for availability",
    won: "Resolved",
    draw: "Draw limit reached",
    unknown: "To be decided",
    unavailable: "Unavailable",
    round: "Round",
    final: "Final",
    bestOf: "Single elimination",
    accept: "Accept tournament",
    decline: "Decline",
    start: "Start tournament",
    cancel: "Cancel tournament",
    retry: "Resume blocked matches",
    hide: "Hide my leaderboard results",
    show: "Share my leaderboard results",
    allAccepted: "All players accepted",
    notAll: "Waiting for all players to accept",
    championship: "Champion",
    drawn: "Ended after three draws; no champion.",
    attempts: "Match-attempt limit reached; no champion.",
    confirmCancel: "Cancel this tournament and its unfinished matches?",
    confirmDecline: "Decline this tournament invitation?",
    noTournaments: "No tournaments for you in this chat yet.",
    noScores: "No opted-in tournament results yet.",
    scoreScope:
      "Only opted-in tournament results from this conversation. No private game history or global ranking.",
    wins: "Match wins",
    played: "Matches",
    cups: "Cups",
    refresh: "Refresh competition",
    back: "All tournaments",
    createInvite: "Send tournament invitations",
    dismiss: "Close invitation form",
    loading: "Loading competitions",
    error: "Could not update competitions. Try again.",
    changed: "Competition changed. The latest status is shown.",
    limit:
      "Too many active competitions or game rooms. Finish an existing one first.",
    invalid: "That action is no longer available.",
    privacy:
      "Virtual competition only. No money, stakes, purchases, prizes or redeemable rewards.",
  },
  fa: {
    title: "رقابت دوستانه",
    subtitle: "فقط اعضای همین گفتگو",
    queue: "یافتن حریف",
    tournaments: "مسابقات",
    leaderboard: "جدول امتیازات",
    inviteCount: "دعوت در انتظار",
    queueHint:
      "برای مسابقه دونفره با یکی از اعضای همین گفتگو که همین بازی را انتخاب کرده ثبت‌نام کنید. جست‌وجوی عمومی وجود ندارد.",
    joinQueue: "جست‌وجوی حریف",
    leaveQueue: "توقف جست‌وجو",
    waiting: "منتظر یکی از دوستان",
    queueTime: "جست‌وجو بعد از ۱۵ دقیقه منقضی می‌شود؛ می‌توانید بعداً برگردید.",
    matched: "حریف پیدا شد",
    openMatch: "باز کردن دعوت بازی",
    resumeMatch: "باز کردن بازی",
    game: "بازی",
    create: "ساخت مسابقه",
    name: "نام مسابقه",
    choose: "انتخاب دوستان",
    seats: "شرکت‌کننده",
    chooseHint:
      "۱، ۳ یا ۷ نفر انتخاب کنید تا مسابقه حذفی ۲، ۴ یا ۸ نفره برگزار شود.",
    you: "شما",
    share: "نمایش نتایج من در جدول امتیازات همین گفتگو",
    scoreHint:
      "اختیاری است و بعداً می‌توانید مخفی کنید. بازی‌های عادی در این جدول نمایش داده نمی‌شوند.",
    tournamentHint:
      "همه ابتدا مسابقه و سپس هر بازی خود را می‌پذیرند. بازی مساوی تا دو بار تکرار می‌شود؛ سومین مساوی مسابقه را بدون قهرمان پایان می‌دهد.",
    active: "در حال اجرا",
    invited: "در انتظار پذیرش",
    finished: "پایان‌یافته",
    cancelled: "لغوشده",
    accepted: "پذیرفته",
    notAccepted: "در انتظار پذیرش دعوت",
    pending: "در انتظار بازیکنان",
    playing: "بازی آماده است",
    blocked: "منتظر در دسترس بودن",
    won: "نتیجه مشخص شد",
    draw: "حد تکرار مساوی",
    unknown: "هنوز مشخص نیست",
    unavailable: "در دسترس نیست",
    round: "مرحله",
    final: "فینال",
    bestOf: "حذفی",
    accept: "پذیرش مسابقه",
    decline: "رد دعوت",
    start: "شروع مسابقه",
    cancel: "لغو مسابقه",
    retry: "ادامه بازی‌های متوقف‌شده",
    hide: "مخفی کردن نتایج من",
    show: "نمایش نتایج من",
    allAccepted: "همه پذیرفته‌اند",
    notAll: "منتظر پذیرش همه بازیکنان",
    championship: "قهرمان",
    drawn: "پس از سه مساوی بدون قهرمان پایان یافت.",
    attempts: "حد تلاش بازی تمام شد؛ بدون قهرمان.",
    confirmCancel: "این مسابقه و بازی‌های ناتمام آن لغو شوند؟",
    confirmDecline: "دعوت این مسابقه رد شود؟",
    noTournaments: "هنوز مسابقه‌ای برای شما در این گفتگو وجود ندارد.",
    noScores: "هنوز نتیجه رضایت‌داده‌شده‌ای برای جدول وجود ندارد.",
    scoreScope:
      "فقط نتایج اختیاری مسابقات همین گفتگو؛ بدون تاریخچه بازی‌های خصوصی یا رتبه‌بندی سراسری.",
    wins: "بردها",
    played: "بازی‌ها",
    cups: "قهرمانی",
    refresh: "به‌روزرسانی رقابت",
    back: "همه مسابقات",
    createInvite: "ارسال دعوت مسابقه",
    dismiss: "بستن فرم دعوت",
    loading: "در حال بارگیری رقابت‌ها",
    error: "به‌روزرسانی رقابت ممکن نبود؛ دوباره تلاش کنید.",
    changed: "رقابت تغییر کرد؛ آخرین وضعیت نمایش داده شده است.",
    limit: "مسابقات یا بازی‌های فعال بیش از حد هستند. ابتدا یکی را تمام کنید.",
    invalid: "این اقدام دیگر در دسترس نیست.",
    privacy:
      "فقط رقابت مجازی، بدون پول، شرط‌بندی، خرید، جایزه یا پاداش قابل تبدیل.",
  },
};
type Tab = "queue" | "tournaments" | "leaderboard";

async function competitionAPI<T>(path: string, body?: object): Promise<T> {
  const response = await fetch("/api/v1/" + path, {
    credentials: "same-origin",
    cache: "no-store",
    ...(body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        }),
  });
  const result = await response.json().catch(() => ({ error: "error" }));
  if (!response.ok) throw new Error(result.error || "error");
  return result as T;
}

export function GameCompetition({
  lang,
  user,
  chat,
  kinds,
  onOpenRoom,
}: {
  lang: Lang;
  user: string;
  chat: Chat;
  kinds: Kind[];
  onOpenRoom: (id: string) => void;
}) {
  const t = copy[lang],
    availableKinds = kinds.filter((k) => k.min <= 2 && k.max >= 2);
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState<Tab>("queue");
  const [kind, setKind] = useState(availableKinds[0]?.kind ?? "tic-tac-toe");
  const [queue, setQueue] = useState<Queue>({ status: "idle" });
  const [tournaments, setTournaments] = useState<Tournament[]>([]);
  const [scores, setScores] = useState<Score[]>([]);
  const [selected, setSelected] = useState("");
  const [detail, setDetail] = useState<Tournament | null>(null);
  const [creating, setCreating] = useState(false);
  const [people, setPeople] = useState<Person[]>([]);
  const [chosen, setChosen] = useState<string[]>([]);
  const [title, setTitle] = useState("");
  const [share, setShare] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const alive = useRef(true);
  const generation = useRef(0);
  const path = "chats/" + encodeURIComponent(chat.id);
  const selection =
    detail?.id === selected
      ? detail
      : tournaments.find((x) => x.id === selected);
  const invitations = tournaments.filter(
    (x) =>
      x.status === "invited" && !x.players.find((p) => p.id === user)?.accepted,
  ).length;
  const gameName = (k: string) =>
    availableKinds.find((g) => g.kind === k)?.[lang] ?? k;

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      generation.current++;
    };
  }, []);

  const refresh = useCallback(
    async (show = false) => {
      const n = ++generation.current;
      if (show) setLoading(true);
      try {
        // Invitations are fetched even when collapsed; private queue details and
        // optional leaderboard are fetched only on the visible tab.
        const list = await competitionAPI<Tournament[]>(path + "/tournaments");
        if (n !== generation.current || !alive.current) return;
        setTournaments(list);
        if (open && tab === "tournaments" && selected) {
          const item = await competitionAPI<Tournament>(
            path + "/tournaments/" + encodeURIComponent(selected),
          );
          if (n !== generation.current || !alive.current) return;
          setDetail(item);
        }
        if (open && tab === "queue") {
          const q = await competitionAPI<Queue>(path + "/matchmaking");
          if (n !== generation.current || !alive.current) return;
          setQueue(q);
        }
        if (open && tab === "leaderboard") {
          const s = await competitionAPI<Score[]>(path + "/game-leaderboard");
          if (n !== generation.current || !alive.current) return;
          setScores(s);
        }
      } catch (e) {
        if (show && n === generation.current && alive.current)
          setError((e as Error).message);
      } finally {
        if (n === generation.current && alive.current) setLoading(false);
      }
    },
    [path, open, tab, selected],
  );

  useEffect(() => {
    void refresh(open);
    let timer: ReturnType<typeof setTimeout>;
    const sync = () => {
      clearTimeout(timer);
      timer = setTimeout(() => void refresh(), 250);
    };
    window.addEventListener("gochat-sync", sync);
    const interval = open
      ? setInterval(() => {
          if (!document.hidden) void refresh();
        }, 12000)
      : undefined;
    return () => {
      generation.current++;
      clearTimeout(timer);
      if (interval) clearInterval(interval);
      window.removeEventListener("gochat-sync", sync);
    };
  }, [refresh, open]);

  useEffect(() => {
    if (!creating) return;
    let live = true;
    void competitionAPI<Person[]>(path + "/members")
      .then((list) => {
        if (live) setPeople(list.filter((p) => p.id !== user));
      })
      .catch((e) => {
        if (live) setError(e.message);
      });
    return () => {
      live = false;
    };
  }, [creating, path, user]);

  async function act(work: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await work();
    } catch (e) {
      if (alive.current) setError((e as Error).message);
    } finally {
      if (alive.current) {
        setBusy(false);
        await refresh();
      }
    }
  }
  function queueAction(action: "join" | "leave") {
    if(chat.directRestricted && action==="join") return;
    void act(async () => {
      const q = await competitionAPI<Queue>(path + "/matchmaking", {
        action,
        ...(action === "join" ? { kind } : {}),
      });
      if (alive.current) setQueue(q);
    });
  }
  function tournamentAction(v: Tournament, action: string, shareScore = false) {
    if(chat.directRestricted && ["accept","start","resume","show-score"].includes(action)) return;
    void act(async () => {
      await competitionAPI(
        path + "/tournaments/" + encodeURIComponent(v.id) + "/action",
        { revision: v.revision, action, shareScore },
      );
    });
  }
  function createTournament() {
    if (chat.directRestricted || !title.trim() || ![1, 3, 7].includes(chosen.length)) return;
    void act(async () => {
      const r = await competitionAPI<{ id: string }>(path + "/tournaments", {
        title: title.trim(),
        kind,
        players: chosen,
        shareScore: share,
      });
      if (alive.current) {
        setCreating(false);
        setSelected(r.id);
      }
    });
  }
  const actionError =
    error === "game_changed"
      ? t.changed
      : error === "game_limit"
        ? t.limit
        : error === "invalid_game_action" || error === "invalid_game_players"
          ? t.invalid
          : t.error;
  const statusText = (status: string) =>
    status === "invited"
      ? t.invited
      : status === "active"
        ? t.active
        : status === "finished"
          ? t.finished
          : t.cancelled;
  function showTab(next: Tab) {
    setTab(next);
    setCreating(false);
    setError("");
  }
  return (
    <section className="competition-panel">
      <button
        className="competition-toggle"
        type="button"
        aria-expanded={open}
        aria-controls="competition-content"
        onClick={() => setOpen((v) => !v)}
      >
        <span className="competition-emblem">
          <Trophy size={21} />
        </span>
        <span>
          <b>{t.title}</b>
          <small>
            {t.subtitle} · {chat.title}
          </small>
        </span>
        {!chat.directRestricted && invitations > 0 && (
          <strong className="competition-invite-badge">
            {invitations} {t.inviteCount}
          </strong>
        )}
        {open ? <ChevronUp size={19} /> : <ChevronDown size={19} />}
      </button>
      {open && (
        <div className="competition-content" id="competition-content">
          <div className="competition-tabs" role="tablist" aria-label={t.title}>
            {(["queue", "tournaments", "leaderboard"] as const).map((item) => (
              <button
                type="button"
                key={item}
                role="tab"
                id={"competition-tab-" + item}
                aria-controls={"competition-page-" + item}
                aria-selected={tab === item}
                onClick={() => showTab(item)}
              >
                {item === "queue" ? (
                  <Search size={16} />
                ) : item === "tournaments" ? (
                  <Flag size={16} />
                ) : (
                  <Trophy size={16} />
                )}{" "}
                <span>{t[item]}</span>
              </button>
            ))}
          </div>
          {(loading || error) && (
            <div
              className="competition-feedback"
              role={error ? "alert" : "status"}
            >
              {loading && (
                <>
                  <LoaderCircle size={16} className="spin" /> {t.loading}
                </>
              )}
              {error && <span>{actionError}</span>}
            </div>
          )}
          <div
            role="tabpanel"
            id={"competition-page-" + tab}
            aria-labelledby={"competition-tab-" + tab}
          >
            {tab === "queue" && (
              <div className="competition-section">
                <p>{t.queueHint}</p>
                {chat.directRestricted && <p role="status">{lang==="fa"?"ارتباط مستقیم مسدود است.":"Direct contact is blocked."}</p>}
                {queue.status === "idle" ? (
                  <>
                    <label className="competition-label">
                      <span>{t.game}</span>
                      <select
                        value={kind}
                        onChange={(e) => setKind(e.target.value)}
                      >
                        {availableKinds.map((k) => (
                          <option value={k.kind} key={k.kind}>
                            {k[lang]}
                          </option>
                        ))}
                      </select>
                    </label>
                    <button
                      type="button"
                      className="competition-primary"
                      disabled={busy || !!chat.directRestricted || availableKinds.length === 0}
                      onClick={() => queueAction("join")}
                    >
                      <Search size={17} />
                      {t.joinQueue}
                    </button>
                  </>
                ) : queue.status === "waiting" ? (
                  <div className="competition-status" role="status">
                    <i className="competition-search-dot" />
                    <div>
                      <b>
                        {t.waiting} · {gameName(queue.kind ?? "")}
                      </b>
                      <small>{t.queueTime}</small>
                    </div>
                    <button
                      type="button"
                      className="competition-secondary"
                      disabled={busy}
                      onClick={() => queueAction("leave")}
                    >
                      {t.leaveQueue}
                    </button>
                  </div>
                ) : (
                  <div className="competition-status">
                    <Check size={19} />
                    <div>
                      <b>
                        {t.matched} · {gameName(queue.kind ?? "")}
                      </b>
                    </div>
                    <button
                      type="button"
                      className="competition-primary"
                      disabled={!queue.gameId}
                      onClick={() => queue.gameId && onOpenRoom(queue.gameId)}
                    >
                      {t.openMatch}
                    </button>
                  </div>
                )}
              </div>
            )}
            {tab === "tournaments" && (
              <div className="competition-section">
                {creating ? (
                  <>
                    <button
                      type="button"
                      className="competition-text"
                      onClick={() => setCreating(false)}
                    >
                      {t.dismiss}
                    </button>
                    <label className="competition-label">
                      <span>{t.name}</span>
                      <input
                        value={title}
                        onChange={(e) => setTitle(e.target.value)}
                        maxLength={60}
                      />
                    </label>
                    <label className="competition-label">
                      <span>{t.game}</span>
                      <select
                        value={kind}
                        onChange={(e) => setKind(e.target.value)}
                      >
                        {availableKinds.map((k) => (
                          <option value={k.kind} key={k.kind}>
                            {k[lang]}
                          </option>
                        ))}
                      </select>
                    </label>
                    <p>{t.chooseHint}</p>
                    <h4>
                      {t.choose} · {chosen.length + 1} {t.seats}
                    </h4>
                    <div className="competition-people">
                      {people.map((p) => (
                        <button
                          type="button"
                          key={p.id}
                          aria-pressed={chosen.includes(p.id)}
                          disabled={
                            !chosen.includes(p.id) && chosen.length >= 7
                          }
                          onClick={() =>
                            setChosen((prev) =>
                              prev.includes(p.id)
                                ? prev.filter((id) => id !== p.id)
                                : [...prev, p.id],
                            )
                          }
                        >
                          <span className="competition-person-avatar">
                            {p.name.slice(0, 1)}
                          </span>
                          <span>
                            {p.name}
                            <small>@{p.username}</small>
                          </span>
                          {chosen.includes(p.id) && <Check size={16} />}
                        </button>
                      ))}
                    </div>
                    <label className="competition-checkbox">
                      <input
                        type="checkbox"
                        checked={share}
                        onChange={(e) => setShare(e.target.checked)}
                      />
                      <span>
                        <b>{t.share}</b>
                        <small>{t.scoreHint}</small>
                      </span>
                    </label>
                    <button
                      type="button"
                      className="competition-primary"
                      disabled={
                        busy || !!chat.directRestricted ||
                        !title.trim() ||
                        ![1, 3, 7].includes(chosen.length)
                      }
                      onClick={createTournament}
                    >
                      {t.createInvite}
                    </button>
                  </>
                ) : selection ? (
                  <TournamentDetail
                    key={selection.id}
                    tournament={selection}
                    user={user}
                    lang={lang}
                    busy={busy}
                    restricted={!!chat.directRestricted}
                    gameName={gameName(selection.kind)}
                    onBack={() => setSelected("")}
                    onAction={(action, show) =>
                      tournamentAction(selection, action, show)
                    }
                    onOpenRoom={onOpenRoom}
                  />
                ) : (
                  <>
                    <p>{t.tournamentHint}</p>
                    <button
                      type="button"
                      className="competition-primary"
                      disabled={!!chat.directRestricted}
                      onClick={() => {
                        setCreating(true);
                        setChosen([]);
                        setShare(false);
                        setTitle("");
                      }}
                    >
                      <Users size={17} />
                      {t.create}
                    </button>
                    {tournaments.length === 0 && (
                      <p className="competition-empty">{t.noTournaments}</p>
                    )}
                    {tournaments.map((x) => (
                      <button
                        type="button"
                        className="competition-tournament-row"
                        key={x.id}
                        onClick={() => {
                          setSelected(x.id);
                          setShare(false);
                        }}
                      >
                        <span className="competition-emblem">
                          <Flag size={17} />
                        </span>
                        <span>
                          <b>{x.title}</b>
                          <small>
                            {gameName(x.kind)} · {x.seats} {t.seats}
                          </small>
                        </span>
                        <strong
                          className={
                            "competition-state competition-state-" + x.status
                          }
                        >
                          {statusText(x.status)}
                        </strong>
                      </button>
                    ))}
                  </>
                )}
              </div>
            )}
            {tab === "leaderboard" && (
              <div className="competition-section">
                <p>{t.scoreScope}</p>
                {scores.length === 0 ? (
                  <p className="competition-empty">{t.noScores}</p>
                ) : (
                  <div className="competition-leaderboard">
                    {scores.map((s, i) => (
                      <article
                        key={s.id}
                        className={i === 0 ? "competition-first" : ""}
                      >
                        <span className="competition-rank">
                          {i === 0 ? <Trophy size={19} /> : i + 1}
                        </span>
                        <div>
                          <b>{s.id === user ? t.you : s.name}</b>
                          <small>
                            {t.played} {s.played}
                          </small>
                        </div>
                        <div>
                          <strong>{s.wins}</strong>
                          <small>{t.wins}</small>
                        </div>
                        <div>
                          <strong>{s.championships}</strong>
                          <small>{t.cups}</small>
                        </div>
                      </article>
                    ))}
                  </div>
                )}
              </div>
            )}
          </div>
          <footer className="competition-footer">
            <ShieldCheck size={15} />
            <span>{t.privacy}</span>
            <button
              type="button"
              className="icon"
              aria-label={t.refresh}
              onClick={() => void refresh(true)}
            >
              <RefreshCw size={17} />
            </button>
          </footer>
        </div>
      )}
    </section>
  );
}

function TournamentDetail({
  tournament: x,
  user,
  lang,
  busy,
  restricted,
  gameName,
  onBack,
  onAction,
  onOpenRoom,
}: {
  tournament: Tournament;
  user: string;
  lang: Lang;
  busy: boolean;
  restricted: boolean;
  gameName: string;
  onBack: () => void;
  onAction: (action: string, share?: boolean) => void;
  onOpenRoom: (id: string) => void;
}) {
  const t = copy[lang],
    [share, setShare] = useState(false),
    me = x.players.find((p) => p.id === user);
  const allAccepted = x.players.every((p) => p.accepted),
    allAvailable = x.players.every((p) => p.available);
  const name = (id?: string) =>
    !id
      ? t.unknown
      : id === user
        ? t.you
        : x.players.find((p) => p.id === id)?.name || t.unavailable;
  const matchText = (status: string) =>
    status === "playing"
      ? t.playing
      : status === "blocked"
        ? t.blocked
        : status === "won"
          ? t.won
          : status === "draw"
            ? t.draw
            : status === "cancelled"
              ? t.cancelled
              : t.pending;
  const terminal = x.status === "finished" || x.status === "cancelled";
  return (
    <>
      <button className="competition-text" type="button" onClick={onBack}>
        {t.back}
      </button>
      <div className="competition-detail-heading">
        <span className="competition-emblem">
          <Trophy size={21} />
        </span>
        <div>
          <h3>{x.title}</h3>
          <small>
            {gameName} · {x.seats} {t.seats} · {t.bestOf}
          </small>
        </div>
      </div>
      {terminal && (
        <div className="competition-outcome">
          <Trophy size={23} />
          <b>
            {x.champion
              ? `${t.championship}: ${name(x.champion)}`
              : x.reason === "draw_limit"
                ? t.drawn
                : x.reason === "attempt_limit"
                  ? t.attempts
                  : t.cancelled}
          </b>
        </div>
      )}
      <div className="competition-roster">
        {x.players.map((p) => (
          <div key={p.id}>
            <span>{name(p.id)}</span>
            <small>
              {!p.available
                ? t.unavailable
                : p.accepted
                  ? t.accepted
                  : t.notAccepted}
            </small>
            {p.accepted && <Check size={15} />}
          </div>
        ))}
      </div>
      {x.status === "invited" && (
        <>
          <p>{allAccepted ? t.allAccepted : t.notAll}</p>
          {!me?.accepted && (
            <>
              <label className="competition-checkbox">
                <input
                  type="checkbox"
                  checked={share}
                  onChange={(e) => setShare(e.target.checked)}
                />
                <span>
                  <b>{t.share}</b>
                  <small>{t.scoreHint}</small>
                </span>
              </label>
              <div className="competition-actions">
                <button
                  type="button"
                  className="competition-primary"
                  disabled={busy || restricted}
                  onClick={() => onAction("accept", share)}
                >
                  {t.accept}
                </button>
                <button
                  type="button"
                  className="competition-secondary"
                  disabled={busy}
                  onClick={() => {
                    if (confirm(t.confirmDecline)) onAction("decline");
                  }}
                >
                  {t.decline}
                </button>
              </div>
            </>
          )}
          {x.organizer === user && (
            <button
              type="button"
              className="competition-primary"
              disabled={busy || restricted || !allAccepted || !allAvailable}
              onClick={() => onAction("start")}
            >
              {t.start}
            </button>
          )}
        </>
      )}
      {x.matches.length > 0 && (
        <div className="competition-bracket">
          {Array.from({ length: x.roundCount }, (_, r) => (
            <section key={r} className="competition-round">
              <h4>
                {r + 1 === x.roundCount ? t.final : t.round + " " + (r + 1)}
              </h4>
              {x.matches
                .filter((m) => m.round === r + 1)
                .map((m) => (
                  <article
                    className={
                      "competition-match competition-match-" + m.status
                    }
                    key={m.round + ":" + m.slot}
                  >
                    <div
                      className={
                        m.winner === m.playerA && m.winner
                          ? "competition-winner"
                          : ""
                      }
                    >
                      <span>{name(m.playerA)}</span>
                      {m.winner === m.playerA && m.winner && (
                        <Check size={15} />
                      )}
                    </div>
                    <div
                      className={
                        m.winner === m.playerB && m.winner
                          ? "competition-winner"
                          : ""
                      }
                    >
                      <span>{name(m.playerB)}</span>
                      {m.winner === m.playerB && m.winner && (
                        <Check size={15} />
                      )}
                    </div>
                    <small>
                      {matchText(m.status)}
                      {m.draws > 0 ? ` · ${m.draws}/3` : ""}
                    </small>
                    {m.gameId && m.status !== "cancelled" && (
                      <button
                        type="button"
                        className="competition-secondary"
                        onClick={() => onOpenRoom(m.gameId!)}
                      >
                        {t.resumeMatch}
                      </button>
                    )}
                  </article>
                ))}
            </section>
          ))}
        </div>
      )}
      <div className="competition-actions">
        {x.status === "active" &&
          x.matches.some((m) => m.status === "blocked") && (
            <button
              type="button"
              className="competition-primary"
              disabled={busy || restricted}
              onClick={() => onAction("resume")}
            >
              <RefreshCw size={16} />
              {t.retry}
            </button>
          )}
        {me?.accepted && (
          <button
            type="button"
            className="competition-secondary"
            disabled={busy || (restricted&&!me.showScore)}
            onClick={() => onAction(me.showScore ? "hide-score" : "show-score")}
          >
            {me.showScore ? t.hide : t.show}
          </button>
        )}
        {!terminal && (x.organizer === user || !allAvailable) && (
          <button
            type="button"
            className="competition-danger"
            disabled={busy}
            onClick={() => {
              if (confirm(t.confirmCancel)) onAction("cancel");
            }}
          >
            {t.cancel}
          </button>
        )}
      </div>
    </>
  );
}
