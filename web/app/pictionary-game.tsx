"use client";
import { useEffect, useRef, useState } from "react";
import {
  Brush,
  Undo2,
  Trash2,
  Eraser,
  Send,
  LockKeyhole,
  Eye,
  Clock,
  ChevronRight,
  Check,
  Trophy,
  ArrowRight,
} from "lucide-react";
import "./party-games.css";
type Action = {
  kind: string;
  from?: number;
  to?: number;
  card?: string;
  suit?: string;
};
type Player = { seat: number; name: string };
type Point = [number, number];
type Stroke = { color: string; width: number; points: Point[] };
type PictureView = {
  phase: string;
  round: number;
  totalRounds: number;
  drawer: number;
  score: number[];
  strokes?: Stroke[];
  guesses?: { seat: number; text: string }[];
  deadline: number;
  serverNow?: number;
  word?: { en: string; fa: string };
  lastAnswer?: { en: string; fa: string };
  wordLength?: number[];
  category?: string;
  lastResultPublic?: {
    round: number;
    drawer: number;
    guesser: number;
    passed: boolean;
  };
  legal?: Action[];
};
type Props = {
  view: PictureView;
  seat: number;
  lang: "en" | "fa";
  busy: boolean;
  move: (a: Action) => void;
  spectator?: boolean;
  players?: Player[];
};
const paints = [
  "#1f2937",
  "#dc2626",
  "#ea580c",
  "#eab308",
  "#16a34a",
  "#0ea5e9",
  "#1d4ed8",
  "#9333ea",
  "#ffffff",
];
const playerColors = [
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
];
const maxPoints = 80;
function DrawingStroke({ stroke }: { stroke: Stroke }) {
  if (!stroke.points?.length) return null;
  const coords = stroke.points.map(([x, y]) => x + "," + y * 0.62).join(" ");
  const first = stroke.points[0];
  return stroke.points.length === 1 ? (
    <circle
      cx={first[0]}
      cy={first[1] * 0.62}
      r={stroke.width / 2}
      fill={stroke.color}
    />
  ) : (
    <polyline
      points={coords}
      fill="none"
      stroke={stroke.color}
      strokeWidth={stroke.width}
      strokeLinecap="round"
      strokeLinejoin="round"
    />
  );
}
export function PictionaryBoard({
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
  const names = (s: number) =>
    s === seat && !spectator
      ? txt("You", "شما")
      : players.find((p) => p.seat === s)?.name ||
        txt("Player ", "بازیکن ") + (s + 1);
  const legal = spectator ? [] : v.legal || [],
    has = (kind: string) => legal.some((a) => a.kind === kind);
  const drawing = v.phase === "drawing",
    review = v.phase === "review",
    finished = v.phase === "finished",
    drawer = !spectator && v.drawer === seat;
  const [color, setColor] = useState(paints[0]),
    [width, setWidth] = useState(7),
    [guess, setGuess] = useState(""),
    [draft, setDraft] = useState<Stroke | null>(null),
    [pending, setPending] = useState<Stroke | null>(null),
    [now, setNow] = useState(() => Date.now());
  const canvas = useRef<SVGSVGElement>(null),
    active = useRef<{ id: number; stroke: Stroke } | null>(null),
    pendingCount = useRef(0),
    wasBusy = useRef(false);
  useEffect(() => {
    setNow(Date.now());
    if (!drawing) return;
    const id = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(id);
  }, [drawing, v.deadline]);
  useEffect(() => {
    active.current = null;
    setDraft(null);
    setPending(null);
    setGuess("");
  }, [v.round, v.phase]);
  useEffect(() => {
    if (!pending) return;
    if (busy) wasBusy.current = true;
    if (
      (v.strokes?.length || 0) > pendingCount.current ||
      (!busy && wasBusy.current)
    ) {
      setPending(null);
      wasBusy.current = false;
      return;
    }
    const timer = setTimeout(() => {
      setPending(null);
      wasBusy.current = false;
    }, 4000);
    return () => clearTimeout(timer);
  }, [busy, v.strokes?.length, pending]);
  // Server's clock is authoritative; compensate device clock drift on each
  // room refresh so a slow/fast mobile clock doesn't prematurely disable play.
  const clockOffset = useRef({
    server: v.serverNow,
    offset: v.serverNow ? v.serverNow - Date.now() : 0,
  });
  if (v.serverNow !== clockOffset.current.server) {
    clockOffset.current = {
      server: v.serverNow,
      offset: v.serverNow ? v.serverNow - Date.now() : 0,
    };
  }
  const remaining = Math.max(
    0,
    Math.ceil((v.deadline - now - clockOffset.current.offset) / 1000),
  );
  const canDraw =
    drawing && drawer && !busy && !pending && has("draw") && remaining > 0;
  const prompt = v.word;
  const point = (e: { clientX: number; clientY: number }): Point => {
    const rect = canvas.current?.getBoundingClientRect();
    if (!rect || !rect.width || !rect.height) return [0, 0];
    const clamp = (n: number) => Math.max(0, Math.min(1000, Math.round(n)));
    return [
      clamp(((e.clientX - rect.left) * 1000) / rect.width),
      clamp(((e.clientY - rect.top) * 1000) / rect.height),
    ];
  };
  function addPoint(p: Point) {
    const a = active.current;
    if (!a) return;
    let points = a.stroke.points,
      last = points[points.length - 1];
    if (Math.hypot(p[0] - last[0], p[1] - last[1]) < 4) return;
    if (points.length >= maxPoints)
      points = points.filter((_, i) => i % 2 === 0);
    a.stroke = { ...a.stroke, points: [...points, p] };
    setDraft(a.stroke);
  }
  function finishDrawing(e: React.PointerEvent<SVGSVGElement>) {
    const a = active.current;
    if (!a || a.id !== e.pointerId) return;
    addPoint(point(e));
    active.current = null;
    setDraft(null);
    if (!drawing || !drawer || busy || !has("draw") || remaining <= 0) return;
    pendingCount.current = v.strokes?.length || 0;
    wasBusy.current = false;
    setPending(a.stroke);
    move({ kind: "draw", card: JSON.stringify([a.stroke]) });
  }
  const clock =
    String(Math.floor(remaining / 60)) +
    ":" +
    String(remaining % 60).padStart(2, "0");
  const cats: Record<string, [string, string]> = {
    nature: ["Nature", "طبیعت"],
    animal: ["Animals", "حیوانات"],
    object: ["Objects", "اشیا"],
    transport: ["Transport", "وسایل نقلیه"],
    food: ["Food", "خوراکی‌ها"],
    place: ["Places", "مکان‌ها"],
  };
  return (
    <section className="party-draw" dir={fa ? "rtl" : "ltr"}>
      <header className="draw-top">
        <div className="draw-round">
          <Brush size={21} />
          <div>
            <small>
              {txt("ROUND", "دور")} {v.round}/{v.totalRounds}
            </small>
            <b>
              {finished
                ? txt("Game complete", "پایان بازی")
                : review
                  ? txt("Round complete", "پایان دور")
                  : drawer
                    ? txt("Your turn to draw!", "نوبت نقاشی شماست!")
                    : txt("Guess the drawing", "نقاشی را حدس بزن")}
            </b>
          </div>
        </div>
        {drawing && (
          <div
            className={"draw-timer" + (remaining < 20 ? " draw-timer-low" : "")}
            aria-label={txt("Time remaining", "زمان باقی‌مانده")}
          >
            <Clock size={17} />
            <b dir="ltr">{clock}</b>
            <i
              style={
                {
                  "--time-progress": Math.min(1, remaining / 120) * 100 + "%",
                } as React.CSSProperties
              }
            />
          </div>
        )}
        {spectator && (
          <span className="party-spectating">
            <Eye size={14} />
            {txt("Spectating", "تماشا")}
          </span>
        )}
      </header>
      <div className="draw-players">
        {(v.score || []).map((points, i) => (
          <div
            key={i}
            className={
              "draw-player" + (v.drawer === i ? " draw-player-drawer" : "")
            }
            style={
              { "--party-player-color": playerColors[i] } as React.CSSProperties
            }
          >
            <i>{i + 1}</i>
            <span>
              <b dir="auto">{names(i)}</b>
              <small>
                {v.drawer === i && drawing ? (
                  <>
                    <Brush size={11} /> {txt("Drawing", "نقاشی")}
                  </>
                ) : (
                  txt("Points", "امتیاز")
                )}
              </small>
            </span>
            <strong>{points}</strong>
          </div>
        ))}
      </div>
      {prompt && drawer && !spectator && drawing ? (
        <div className="draw-secret">
          <LockKeyhole size={19} />
          <div>
            <small>
              {txt(
                "Your secret word · only you can see this",
                "کلمهٔ محرمانه · فقط شما می‌بینید",
              )}
            </small>
            <b dir="auto">{fa ? prompt.fa : prompt.en}</b>
            <span dir="auto">{fa ? prompt.en : prompt.fa}</span>
          </div>
        </div>
      ) : (
        drawing && (
          <div className="draw-clue">
            <Brush size={18} />
            <b>
              {names(v.drawer)} {txt("is drawing", "در حال نقاشی است")}
            </b>
            {v.category && (
              <small>{cats[v.category]?.[fa ? 1 : 0] || v.category}</small>
            )}
            {v.wordLength && (
              <span>
                {txt("Letters", "حروف")}: {v.wordLength[fa ? 1 : 0]}
              </span>
            )}
          </div>
        )
      )}
      {(review || finished) && v.lastResultPublic && (
        <div className="draw-result" role="status">
          {finished ? <Trophy size={25} /> : <Check size={23} />}
          <div>
            <b>
              {v.lastResultPublic.passed
                ? txt("Round passed", "دور رد شد")
                : names(v.lastResultPublic.guesser) +
                  " · " +
                  txt("guessed correctly!", "درست حدس زد!")}
            </b>
            {v.lastAnswer && !spectator && (
              <small>
                {txt("The word was", "کلمه این بود")}:{" "}
                <strong dir="auto">
                  {fa ? v.lastAnswer.fa : v.lastAnswer.en}
                </strong>
              </small>
            )}
          </div>
        </div>
      )}
      <div className="draw-game-area">
        <div className="draw-board-wrap">
          {drawer && drawing && !spectator && (
            <div
              className="draw-toolbar"
              role="group"
              aria-label={txt("Drawing tools", "ابزار نقاشی")}
            >
              <div className="draw-paints">
                {paints.map((p, i) => (
                  <button
                    type="button"
                    key={p}
                    className={"draw-swatch" + (color === p ? " selected" : "")}
                    style={{ background: p }}
                    aria-label={
                      p === "#ffffff"
                        ? txt("Eraser", "پاک‌کن")
                        : txt("Color", "رنگ") + " " + (i + 1)
                    }
                    title={p === "#ffffff" ? txt("Eraser", "پاک‌کن") : p}
                    aria-pressed={color === p}
                    disabled={busy}
                    onClick={() => setColor(p)}
                  >
                    {p === "#ffffff" ? <Eraser size={16} /> : null}
                  </button>
                ))}
              </div>
              <div className="draw-widths">
                {[3, 7, 14].map((w) => (
                  <button
                    type="button"
                    key={w}
                    className={"draw-width" + (width === w ? " selected" : "")}
                    aria-label={txt("Brush width", "ضخامت قلم") + " " + w}
                    aria-pressed={width === w}
                    disabled={busy}
                    onClick={() => setWidth(w)}
                  >
                    <i
                      style={{ width: Math.max(4, w), height: Math.max(4, w) }}
                    />
                  </button>
                ))}
              </div>
              <div className="draw-tools">
                <button
                  className="icon"
                  title={txt("Undo stroke", "خط قبلی")}
                  aria-label={txt("Undo stroke", "خط قبلی")}
                  disabled={busy || !has("undo")}
                  onClick={() => move({ kind: "undo" })}
                >
                  <Undo2 size={18} />
                </button>
                <button
                  className="icon"
                  title={txt("Clear board", "پاک کردن صفحه")}
                  aria-label={txt("Clear board", "پاک کردن صفحه")}
                  disabled={busy || !has("clear")}
                  onClick={() => move({ kind: "clear" })}
                >
                  <Trash2 size={18} />
                </button>
              </div>
            </div>
          )}
          <svg
            ref={canvas}
            className={"draw-canvas" + (canDraw ? " draw-canvas-active" : "")}
            viewBox="0 0 1000 620"
            preserveAspectRatio="none"
            role="img"
            aria-label={
              drawer
                ? txt(
                    "Drawing canvas, use pointer or touch",
                    "صفحه نقاشی، با ماوس یا لمس",
                  )
                : txt("Live drawing", "نقاشی زنده")
            }
            onPointerDown={(e) => {
              if (!canDraw || (e.button !== 0 && e.pointerType === "mouse"))
                return;
              e.preventDefault();
              e.currentTarget.setPointerCapture(e.pointerId);
              const stroke: Stroke = { color, width, points: [point(e)] };
              active.current = { id: e.pointerId, stroke };
              setDraft(stroke);
            }}
            onPointerMove={(e) => {
              if (active.current?.id !== e.pointerId) return;
              const events = e.nativeEvent.getCoalescedEvents?.() || [];
              if (events.length) {
                for (const p of events) addPoint(point(p));
              } else addPoint(point(e));
            }}
            onPointerUp={finishDrawing}
            onPointerCancel={() => {
              active.current = null;
              setDraft(null);
            }}
          >
            <rect width="1000" height="620" fill="#ffffff" />
            {(v.strokes || []).map((stroke, i) => (
              <DrawingStroke stroke={stroke} key={i} />
            ))}
            {pending && (v.strokes?.length || 0) <= pendingCount.current && (
              <DrawingStroke stroke={pending} />
            )}
            {draft && <DrawingStroke stroke={draft} />}
            {!drawer && !v.strokes?.length && drawing && (
              <text
                x="500"
                y="310"
                textAnchor="middle"
                fill="#9ca3af"
                fontSize="30"
                dominantBaseline="middle"
              >
                {txt("Waiting for the first stroke…", "در انتظار اولین خط…")}
              </text>
            )}
          </svg>
          <small className="draw-canvas-caption">
            {drawer
              ? txt(
                  "Draw with your finger or pointer. Finished strokes sync to every player.",
                  "با انگشت یا ماوس بکش؛ خطوط تکمیل‌شده با همه همگام می‌شوند.",
                )
              : txt(
                  "The drawer's strokes appear live.",
                  "خطوط نقاش به‌صورت زنده نمایش داده می‌شوند.",
                )}
          </small>
        </div>
        <div className="draw-guess-area">
          <div className="party-section-title">
            <h3>{txt("Guesses", "حدس‌ها")}</h3>
            <small>{txt("Public", "عمومی")}</small>
          </div>
          <div className="draw-guess-list" role="log" aria-live="polite">
            {!(v.guesses || []).length && (
              <p>{txt("No guesses yet", "هنوز حدسی ثبت نشده")}</p>
            )}
            {(v.guesses || []).slice(-12).map((g, i) => (
              <div className="draw-guess" key={i}>
                <i style={{ background: playerColors[g.seat] }} />
                <span>
                  <b>{names(g.seat)}</b>
                  <span dir="auto">{g.text}</span>
                </span>
              </div>
            ))}
          </div>
          {has("guess") && (
            <form
              className="party-input"
              onSubmit={(e) => {
                e.preventDefault();
                const answer = guess.trim();
                if (!busy && answer) {
                  move({ kind: "guess", card: answer });
                  setGuess("");
                }
              }}
            >
              <input
                value={guess}
                onChange={(e) => setGuess(e.target.value)}
                disabled={busy}
                maxLength={80}
                placeholder={txt("Type your guess…", "حدست را بنویس…")}
                aria-label={txt("Your guess", "حدس شما")}
              />
              <button
                className="primary"
                disabled={busy || !guess.trim()}
                type="submit"
                aria-label={txt("Submit guess", "ثبت حدس")}
              >
                <Send size={17} />
              </button>
            </form>
          )}
          {drawing &&
            !drawer &&
            !spectator &&
            !has("guess") &&
            !has("skip") && (
              <p className="draw-wait">
                {txt(
                  "No guesses remain this round.",
                  "حدس‌های این دور به پایان رسیده‌اند.",
                )}
              </p>
            )}
        </div>
      </div>
      {!spectator && !finished && (
        <div className="draw-actions">
          {has("next") && (
            <button
              className="primary"
              disabled={busy}
              onClick={() => move({ kind: "next" })}
            >
              {txt("Next round", "دور بعد")} <ArrowRight size={17} />
            </button>
          )}
          {has("pass") && (
            <button
              className="secondary compact"
              disabled={busy}
              onClick={() => move({ kind: "pass" })}
            >
              {txt("Pass word", "رد کردن کلمه")} <ChevronRight size={15} />
            </button>
          )}
          {has("skip") && (
            <button
              className="primary"
              disabled={busy}
              onClick={() => move({ kind: "skip" })}
            >
              {txt("Time is up · end round", "زمان تمام شد · پایان دور")}
            </button>
          )}
          {drawing && drawer && !has("draw") && !has("skip") && (
            <small>
              {txt(
                "Drawing limit reached. Undo or clear to continue.",
                "سقف نقاشی پر شد. یک خط را پاک کن یا صفحه را خالی کن.",
              )}
            </small>
          )}
        </div>
      )}
    </section>
  );
}
export default PictionaryBoard;
