"use client";
import { useEffect, useState } from "react";
import {
  Moon,
  Sun,
  ShieldCheck,
  Search,
  Users,
  Vote,
  MessageCircle,
  Check,
  LockKeyhole,
  Eye,
  Skull,
  Send,
  Trophy,
  Hourglass,
} from "lucide-react";
import "./party-games.css";

type PartyAction = {
  kind: string;
  from?: number;
  to?: number;
  card?: string;
  suit?: string;
};
type PartyPlayer = { seat: number; name: string };
type MafiaView = {
  phase: string;
  round: number;
  alive: boolean[];
  role?: string;
  teammates?: number[];
  investigation?: { seat: number; mafia: boolean; round: number }[];
  myChoice?: number;
  myReady?: boolean;
  readyCount?: number;
  voteCount?: number;
  discussion?: { seat: number; text: string }[];
  lastEvent?: {
    phase: string;
    round: number;
    eliminated: number;
    tied: boolean;
    tally?: number[];
  };
  winningTeam?: string;
  revealedRoles?: string[];
  legal?: PartyAction[];
};
type Props = {
  view: MafiaView;
  seat: number;
  lang: "en" | "fa";
  busy: boolean;
  move: (a: PartyAction) => void;
  spectator?: boolean;
  players?: PartyPlayer[];
};
const palette = [
  "#18ae90",
  "#f07764",
  "#9072ed",
  "#dbad46",
  "#5095dc",
  "#d15a9c",
  "#28a5ab",
  "#a67858",
  "#819b55",
  "#7068d5",
  "#de8951",
  "#527c96",
];
export function MafiaBoard({
  view: v,
  seat,
  lang,
  busy,
  move,
  spectator = false,
  players = [],
}: Props) {
  const fa = lang === "fa",
    txt = (en: string, faText: string) => (fa ? faText : en);
  const labels: Record<string, [string, string]> = {
    mafia: ["Mafia", "مافیا"],
    town: ["Citizen", "شهروند"],
    doctor: ["Doctor", "پزشک"],
    detective: ["Detective", "کارآگاه"],
    draw: ["Draw", "مساوی"],
  };
  const roles = (r: string) => labels[r]?.[fa ? 1 : 0] || r;
  const names = (s: number) =>
    s === seat && !spectator
      ? txt("You", "شما")
      : players.find((p) => p.seat === s)?.name ||
        txt("Player ", "بازیکن ") + (s + 1);
  const legal = spectator ? [] : v.legal || [],
    [selected, setSelected] = useState<number | null>(null),
    [message, setMessage] = useState("");
  useEffect(() => {
    setSelected(null);
    setMessage("");
  }, [v.phase, v.round]);
  const night = v.phase === "night",
    day = v.phase === "discussion",
    vote = v.phase === "vote",
    finished = v.phase === "finished";
  const living = (v.alive || []).filter(Boolean).length;
  const selectedAction = legal.find(
    (a) =>
      ["night-vote", "protect", "investigate", "day-vote"].includes(a.kind) &&
      a.to === selected,
  );
  const targets = legal.filter((a) =>
    ["night-vote", "protect", "investigate", "day-vote"].includes(a.kind),
  );
  const has = (kind: string) => legal.some((a) => a.kind === kind);
  const role = v.role;
  const title = finished
    ? txt("Game complete", "پایان بازی")
    : night
      ? txt("The city sleeps", "شهر در خواب است")
      : day
        ? txt("Daybreak · discussion", "طلوع · گفت‌وگو")
        : txt("Time to vote", "زمان رأی‌گیری");
  const phaseLabel = finished
    ? txt("Finished", "پایان")
    : night
      ? txt("Night", "شب")
      : day
        ? txt("Discussion", "گفت‌وگو")
        : txt("Vote", "رأی‌گیری");
  const actionText =
    role === "doctor" && night
      ? txt("Protect a player", "از یک بازیکن محافظت کن")
      : role === "detective" && night
        ? txt("Investigate a player", "یک بازیکن را بررسی کن")
        : role === "mafia" && night
          ? txt("Choose a target", "هدف را انتخاب کن")
          : txt("Vote to eliminate", "برای حذف رأی بده");
  const PhaseIcon = night ? Moon : day ? Sun : finished ? Trophy : Vote;
  return (
    <section
      className={
        "party-mafia " +
        (night
          ? "mafia-night"
          : day
            ? "mafia-day"
            : vote
              ? "mafia-vote"
              : "mafia-finished")
      }
      dir={fa ? "rtl" : "ltr"}
    >
      <header className="mafia-scene">
        <div className="mafia-sky" aria-hidden>
          <span />
          <span />
          <span />
          <span />
          <span />
          <span />
          <span />
          <span />
          <span />
          <span />
          <span />
          <span />
        </div>
        <span className="mafia-phase-orb">
          <PhaseIcon size={28} />
        </span>
        <div className="mafia-scene-text">
          <small>
            {txt("ROUND", "دور")} {v.round} · {phaseLabel}
          </small>
          <h2>{title}</h2>
          <p>
            {living}/{v.alive?.length || 0}{" "}
            {txt("players alive", "بازیکن زنده")}
          </p>
        </div>
        {spectator && (
          <span className="party-spectating">
            <Eye size={14} />
            {txt("Spectating", "تماشا")}
          </span>
        )}
      </header>
      {!spectator && role && (
        <div className="mafia-private-role">
          <span className={"mafia-role-icon role-" + role}>
            {role === "mafia" ? (
              <Moon />
            ) : role === "doctor" ? (
              <ShieldCheck />
            ) : role === "detective" ? (
              <Search />
            ) : (
              <Users />
            )}
          </span>
          <div>
            <small>
              <LockKeyhole size={12} />
              {txt("Your private role", "نقش محرمانهٔ شما")}
            </small>
            <strong>{roles(role)}</strong>
            <span>
              {role === "mafia"
                ? txt(
                    "Control half of the living city.",
                    "به تعداد شهروندان زنده برس.",
                  )
                : role === "doctor"
                  ? txt(
                      "Protect one player each night.",
                      "هر شب از یک نفر محافظت کن.",
                    )
                  : role === "detective"
                    ? txt(
                        "Learn if a player is Mafia.",
                        "هر شب نقش مافیا بودن یک نفر را بررسی کن.",
                      )
                    : txt(
                        "Find and eliminate the Mafia.",
                        "مافیا را شناسایی و حذف کن.",
                      )}
            </span>
          </div>
          {!!v.teammates?.length && (
            <div className="mafia-allies">
              <small>{txt("Your team", "هم‌تیمی‌ها")}</small>
              <b>{v.teammates.map(names).join(" · ")}</b>
            </div>
          )}
        </div>
      )}
      {v.lastEvent && (
        <div className="mafia-event" role="status">
          <span>
            {v.lastEvent.eliminated >= 0 ? (
              <Skull size={17} />
            ) : (
              <ShieldCheck size={17} />
            )}
          </span>
          <div>
            <b>
              {v.lastEvent.eliminated >= 0
                ? names(v.lastEvent.eliminated) +
                  " · " +
                  txt("eliminated", "حذف شد")
                : v.lastEvent.phase === "vote" && v.lastEvent.tied
                  ? txt("The vote ended in a tie", "آرا مساوی شد")
                  : txt("No player was eliminated", "هیچ بازیکنی حذف نشد")}
            </b>
            <small>
              {txt("Round", "دور")} {v.lastEvent.round} ·{" "}
              {v.lastEvent.phase === "night"
                ? txt("Night result", "نتیجهٔ شب")
                : txt("Day vote result", "نتیجهٔ رأی روز")}
            </small>
          </div>
        </div>
      )}
      {finished && (
        <div className="mafia-result" role="status">
          <Trophy size={22} />
          <b>
            {v.winningTeam === "draw"
              ? txt("The game ended in a draw", "بازی مساوی شد")
              : roles(v.winningTeam || "") + " · " + txt("wins!", "برنده شد!")}
          </b>
        </div>
      )}
      {!spectator && !!v.investigation?.length && (
        <details className="mafia-investigation">
          <summary>
            <Search size={16} />{" "}
            {txt("Private investigation log", "سوابق محرمانهٔ کارآگاه")}
          </summary>
          <ul>
            {v.investigation.map((r, i) => (
              <li key={i}>
                {txt("Round", "دور")} {r.round} · {names(r.seat)}:{" "}
                <strong>
                  {r.mafia
                    ? txt("Mafia", "مافیا")
                    : txt("Not Mafia", "غیرمافیا")}
                </strong>
              </li>
            ))}
          </ul>
        </details>
      )}
      <div className="mafia-game-area">
        <div className="mafia-roster">
          <div className="party-section-title">
            <h3>{txt("Town square", "میدان شهر")}</h3>
            {!night && !finished && (
              <small>
                {vote
                  ? (v.voteCount || 0) +
                    "/" +
                    living +
                    " " +
                    txt("voted", "رأی داده‌اند")
                  : (v.readyCount || 0) +
                    "/" +
                    (Math.floor(living / 2) + 1) +
                    " " +
                    txt("ready", "آماده‌اند")}
              </small>
            )}
          </div>
          <div className="mafia-people">
            {(v.alive || []).map((alive, i) => {
              const target = targets.some((a) => a.to === i),
                ally = !spectator && v.teammates?.includes(i),
                choice = !spectator && v.myChoice === i;
              return (
                <button
                  type="button"
                  className={
                    "mafia-person" +
                    (!alive ? " mafia-eliminated" : "") +
                    (target ? " mafia-target" : "") +
                    (selected === i || choice ? " mafia-selected" : "")
                  }
                  key={i}
                  style={
                    {
                      "--party-player-color": palette[i],
                    } as React.CSSProperties
                  }
                  disabled={busy || !target}
                  aria-label={
                    names(i) +
                    (alive ? "" : " · " + txt("eliminated", "حذف شده"))
                  }
                  aria-pressed={selected === i || choice}
                  onClick={() => setSelected(i)}
                >
                  <span className="mafia-avatar">
                    {alive ? i + 1 : <Skull size={21} />}
                  </span>
                  <b dir="auto">{names(i)}</b>
                  <small>
                    {v.revealedRoles && !spectator
                      ? roles(v.revealedRoles[i])
                      : !alive
                        ? txt("Eliminated", "حذف شده")
                        : ally
                          ? txt("Your ally", "هم‌تیمی")
                          : choice
                            ? txt("Your choice", "انتخاب شما")
                            : txt("Alive", "زنده")}
                  </small>
                  {v.lastEvent?.tally && v.lastEvent.tally[i] > 0 && (
                    <span className="mafia-tally">
                      {v.lastEvent.tally[i]} {txt("votes", "رأی")}
                    </span>
                  )}
                  {(selected === i || choice) && (
                    <Check className="mafia-check" size={16} />
                  )}
                </button>
              );
            })}
          </div>
        </div>
        {day || vote ? (
          <div className="mafia-discussion">
            <div className="party-section-title">
              <h3>
                <MessageCircle size={16} /> {txt("Discussion", "گفت‌وگو")}
              </h3>
              <small>{txt("Public", "عمومی")}</small>
            </div>
            <div className="mafia-messages" role="log" aria-live="polite">
              {(v.discussion || []).length === 0 && (
                <p>
                  {txt(
                    "Discuss suspects before voting.",
                    "قبل از رأی‌گیری دربارهٔ مظنون‌ها گفت‌وگو کنید.",
                  )}
                </p>
              )}
              {(v.discussion || []).slice(-20).map((m, i) => (
                <div key={i} className="mafia-message">
                  <i style={{ background: palette[m.seat] }} />
                  <div>
                    <b>{names(m.seat)}</b>
                    <span dir="auto">{m.text}</span>
                  </div>
                </div>
              ))}
            </div>
            {has("say") && (
              <form
                className="party-input"
                onSubmit={(e) => {
                  e.preventDefault();
                  const text = message.trim();
                  if (!busy && text) {
                    move({ kind: "say", card: text });
                    setMessage("");
                  }
                }}
              >
                <input
                  value={message}
                  onChange={(e) => setMessage(e.target.value)}
                  maxLength={180}
                  placeholder={txt("Make your case…", "استدلالت را بنویس…")}
                  aria-label={txt("Discussion message", "پیام گفت‌وگو")}
                  disabled={busy}
                />
                <button
                  type="submit"
                  className="primary"
                  disabled={busy || !message.trim()}
                  aria-label={txt(
                    "Send discussion message",
                    "ارسال پیام گفت‌وگو",
                  )}
                >
                  <Send size={17} />
                </button>
              </form>
            )}
          </div>
        ) : (
          <div className="mafia-night-panel">
            <PhaseIcon size={30} />
            <b>
              {night
                ? txt("Night is private", "شب محرمانه است")
                : txt("The city knows the truth", "شهر حقیقت را می‌داند")}
            </b>
            <p>
              {night
                ? txt(
                    "There is no public activity or role information while night actions resolve.",
                    "هنگام انجام کارهای شب، وضعیت یا نقش دیگران عمومی نمی‌شود.",
                  )
                : txt(
                    "All surviving teams and roles are decided.",
                    "نتیجهٔ نهایی بازی مشخص شده است.",
                  )}
            </p>
          </div>
        )}
      </div>
      {!finished && !spectator && (
        <div className="mafia-actions" aria-live="polite">
          {targets.length > 0 ? (
            <>
              <div>
                <b>{actionText}</b>
                <small>
                  {selected === null
                    ? txt("Select a player above.", "یک بازیکن را انتخاب کن.")
                    : names(selected)}
                </small>
              </div>
              <button
                className="primary"
                disabled={busy || !selectedAction}
                onClick={() => selectedAction && move(selectedAction)}
              >
                {txt("Confirm choice", "تأیید انتخاب")}
              </button>
            </>
          ) : has("ready") ? (
            <>
              <div>
                <b>{txt("Discuss and prepare", "گفت‌وگو و آمادگی")}</b>
                <small>
                  {txt(
                    "A majority starts voting.",
                    "اکثریت رأی‌گیری را آغاز می‌کند.",
                  )}
                </small>
              </div>
              <button
                className="primary"
                disabled={busy}
                onClick={() => move({ kind: "ready" })}
              >
                {txt("Ready to vote", "آمادهٔ رأی‌گیری")}
              </button>
            </>
          ) : (
            <>
              <Hourglass size={18} />
              <span>
                {!v.alive?.[seat]
                  ? txt(
                      "You have been eliminated. Watch the game.",
                      "حذف شدی. بازی را تماشا کن.",
                    )
                  : v.myChoice !== undefined
                    ? txt(
                        "Choice recorded. Wait for the round.",
                        "انتخاب ثبت شد. منتظر نتیجه بمان.",
                      )
                    : txt("Waiting for other players.", "منتظر سایر بازیکنان…")}
              </span>
            </>
          )}
          {has("abstain") && (
            <button
              className="secondary compact"
              disabled={busy}
              onClick={() => move({ kind: "abstain" })}
            >
              {txt("Abstain", "رأی ممتنع")}
            </button>
          )}
        </div>
      )}
    </section>
  );
}
export default MafiaBoard;
