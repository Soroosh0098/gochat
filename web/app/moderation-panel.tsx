"use client";
import { useEffect, useState } from "react";
import {
  Flag,
  ShieldCheck,
  Check,
  RotateCcw,
  Eye,
  UserX,
  LoaderCircle,
  RefreshCw,
  HardDrive,
  Activity,
} from "lucide-react";
import "./safety-admin.css";
type Lang = "fa" | "en";
async function api<T>(path: string, body?: object): Promise<T> {
  const res = await fetch("/api/v1/" + path, {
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
  const v = await res.json().catch(() => ({ error: "error" }));
  if (!res.ok) throw Error(v.error || "error");
  return v as T;
}
type Report = {
  id: number;
  reporter: string;
  target: string;
  targetId: string;
  targetRole: string;
  targetDisabled: boolean;
  conversationId: string;
  messageId: number;
  category: string;
  encrypted: boolean;
  status: string;
  createdAt: number;
  reviewedAt: number;
  reviewer?: string;
};
const labels: Record<string, [string, string]> = {
  open: ["Open", "باز"],
  reviewed: ["Reviewed", "بررسی‌شده"],
  resolved: ["Resolved", "حل‌شده"],
  dismissed: ["Dismissed", "رد‌شده"],
  spam: ["Spam", "هرزنامه"],
  harassment: ["Harassment", "آزار"],
  threats: ["Threats", "تهدید"],
  impersonation: ["Impersonation", "جعل هویت"],
  other: ["Other", "سایر"],
};
export function ModerationPanel({ lang }: { lang: Lang }) {
  const t = (en: string, fa: string) => (lang === "fa" ? fa : en),
    label = (k: string) => labels[k]?.[lang === "fa" ? 1 : 0] || k;
  const [status, setStatus] = useState("open"),
    [rows, setRows] = useState<Report[]>([]),
    [loading, setLoading] = useState(true),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [more, setMore] = useState(false),
    [reload, setReload] = useState(0);
  useEffect(() => {
    let alive = true;
    setLoading(true);
    setError("");
    api<Report[]>("admin/reports?status=" + encodeURIComponent(status))
      .then((data) => {
        if (alive) {
          setRows(data);
          setMore(data.length === 100);
        }
      })
      .catch(() => {
        if (alive)
          setError(t("Could not load reports.", "گزارش‌ها بارگذاری نشدند."));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [status, reload, lang]);
  async function action(r: Report, key: string) {
    if (
      !window.confirm(
        t(
          "Confirm this report status change? No account or message will be changed.",
          "تغییر وضعیت گزارش تأیید شود؟ هیچ حساب یا پیامی تغییر نمی‌کند.",
        ),
      )
    )
      return;
    setBusy(true);
    setError("");
    try {
      await api("admin/reports/" + r.id + "/action", {
        action: key,
        confirm: true,
      });
      setReload((x) => x + 1);
    } catch {
      setError(
        t(
          "Action failed. Refresh and retry.",
          "عملیات ناموفق بود. دوباره تلاش کنید.",
        ),
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="moderation-panel">
      <article className="admin-card moderation-notice">
        <ShieldCheck size={22} />
        <div>
          <h4>
            {t("Metadata-only moderation", "مدیریت گزارش فقط با فراداده")}
          </h4>
          <p>
            {t(
              "Reports are user-consented. No message contents or encrypted plaintext are available. Resolving a report never deletes messages, blocks contacts, or disables users automatically.",
              "گزارش‌ها با رضایت کاربر ثبت می‌شوند. متن پیام یا متن رمزگشایی‌شده در دسترس نیست. تغییر وضعیت گزارش هرگز به‌طور خودکار پیام حذف، تماس مسدود یا حساب غیرفعال نمی‌کند.",
            )}
          </p>
        </div>
      </article>
      <div className="moderation-filter">
        <label>
          {t("Report status", "وضعیت گزارش")}
          <select
            aria-label={t("Report status", "وضعیت گزارش")}
            value={status}
            onChange={(e) => setStatus(e.target.value)}
          >
            {["open", "reviewed", "resolved", "dismissed", ""].map((k) => (
              <option key={k} value={k}>
                {k ? label(k) : t("All reports", "همهٔ گزارش‌ها")}
              </option>
            ))}
          </select>
        </label>
        <button
          className="secondary"
          disabled={loading}
          onClick={() => setReload((x) => x + 1)}
        >
          <RefreshCw size={16} />
          {t("Refresh reports", "به‌روزرسانی گزارش‌ها")}
        </button>
      </div>
      {loading && (
        <p className="loading center">
          <LoaderCircle className="spin" />
          {t("Loading", "بارگذاری")}
        </p>
      )}
      {error && <p className="error">{error}</p>}
      {!loading && !rows.length && (
        <p className="muted">
          {t("No reports in this status.", "گزارشی با این وضعیت وجود ندارد.")}
        </p>
      )}
      <div className="moderation-list">
        {rows.map((r) => (
          <article className="admin-card" key={r.id}>
            <header>
              <span className="moderation-flag">
                <Flag size={18} />
              </span>
              <div>
                <b>
                  #{r.id} · {label(r.category)}
                </b>
                <small>
                  <span dir="ltr">@{r.reporter}</span> →{" "}
                  <span dir="ltr">@{r.target}</span>
                </small>
              </div>
              <span className="admin-badge">{label(r.status)}</span>
            </header>
            <div className="moderation-data">
              <small>
                {t("Conversation ID", "شناسه گفتگو")}:{" "}
                <code dir="ltr">{r.conversationId}</code>
              </small>
              <small>
                {t("Message ID", "شناسه پیام")}: {r.messageId || "—"}
              </small>
              <small>
                {r.encrypted
                  ? t("Encrypted chat", "گفتگوی رمزگذاری‌شده")
                  : t("Ordinary chat", "گفتگوی عادی")}
              </small>
              <small>
                {new Date(r.createdAt).toLocaleString(
                  lang === "fa" ? "fa-IR" : "en",
                )}
              </small>
              {r.reviewer && (
                <small>
                  {t("Reviewed by", "بررسی‌کننده")}: @{r.reviewer}
                </small>
              )}
            </div>
            <div className="moderation-actions">
              {r.status === "open" && (
                <button
                  className="secondary"
                  disabled={busy}
                  onClick={() => action(r, "review")}
                >
                  <Eye size={16} />
                  {t("Mark reviewed", "علامت بررسی")}
                </button>
              )}
              {(r.status === "open" || r.status === "reviewed") && (
                <>
                  <button
                    className="primary"
                    disabled={busy}
                    onClick={() => action(r, "resolve")}
                  >
                    <Check size={16} />
                    {t("Resolve", "حل شد")}
                  </button>
                  <button
                    className="secondary"
                    disabled={busy}
                    onClick={() => action(r, "dismiss")}
                  >
                    {t("Dismiss", "رد گزارش")}
                  </button>
                </>
              )}
              {(r.status === "resolved" || r.status === "dismissed") && (
                <button
                  className="secondary"
                  disabled={busy}
                  onClick={() => action(r, "reopen")}
                >
                  <RotateCcw size={16} />
                  {t("Reopen", "بازکردن دوباره")}
                </button>
              )}
              {r.targetRole !== "owner" && !r.targetDisabled && (
                <button
                  className="danger"
                  disabled={busy}
                  onClick={async () => {
                    if (
                      !window.confirm(
                        t(
                          "Explicitly disable @" +
                            r.target +
                            " and revoke its sessions? This is separate from the report status.",
                          "حساب @" +
                            r.target +
                            " صریحاً غیرفعال و از نشست‌ها خارج شود؟ این اقدام جدا از وضعیت گزارش است.",
                        ),
                      )
                    )
                      return;
                    setBusy(true);
                    try {
                      await api(
                        "admin/users/" +
                          encodeURIComponent(r.targetId) +
                          "/action",
                        { action: "disable" },
                      );
                      setReload((x) => x + 1);
                    } catch {
                      setError(
                        t("Account action failed.", "عملیات حساب ناموفق بود."),
                      );
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  <UserX size={16} />
                  {t("Disable account", "غیرفعال کردن حساب")}
                </button>
              )}
            </div>
          </article>
        ))}
      </div>
      {more && (
        <button
          className="secondary"
          disabled={busy}
          onClick={async () => {
            setBusy(true);
            try {
              const data = await api<Report[]>(
                "admin/reports?status=" +
                  encodeURIComponent(status) +
                  "&offset=" +
                  rows.length,
              );
              setRows((v) => [...v, ...data]);
              setMore(data.length === 100);
            } catch {
              setError(t("Load failed.", "بارگذاری ناموفق بود."));
            } finally {
              setBusy(false);
            }
          }}
        >
          {t("Load more", "بیشتر")}
        </button>
      )}
    </div>
  );
}
export function UserQuotaControl({
  lang,
  user,
  onSaved,
}: {
  lang: Lang;
  user: { id: string; quotaOverrideMiB: number; effectiveQuotaMiB: number };
  onSaved: () => void;
}) {
  const t = (en: string, fa: string) => (lang === "fa" ? fa : en),
    [value, setValue] = useState(String(user.quotaOverrideMiB || 0)),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  useEffect(
    () => setValue(String(user.quotaOverrideMiB || 0)),
    [user.quotaOverrideMiB],
  );
  return (
    <details className="user-quota-control">
      <summary>
        <HardDrive size={14} />
        {t("Storage quota", "سهمیه فضا")}: {user.effectiveQuotaMiB} MiB{" "}
        {user.quotaOverrideMiB ? "" : t("(default)", "(پیش‌فرض)")}
      </summary>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          const n = Number(value);
          if (!Number.isInteger(n) || (n !== 0 && (n < 12 || n > 1048576)))
            return;
          if (
            !window.confirm(
              t(
                "Apply this account quota? Existing data is not deleted. The global server quota remains in force.",
                "سهمیه حساب اعمال شود؟ داده‌های موجود پاک نمی‌شوند. سهمیه کل سرور همچنان برقرار است.",
              ),
            )
          )
            return;
          setBusy(true);
          setError("");
          try {
            await api("admin/users/" + encodeURIComponent(user.id) + "/quota", {
              quotaMiB: n,
              confirm: true,
            });
            onSaved();
          } catch {
            setError(t("Unable to save quota.", "سهمیه ذخیره نشد."));
          } finally {
            setBusy(false);
          }
        }}
      >
        <label>
          {t(
            "Override in MiB (0 = default)",
            "سهمیه اختصاصی مگابایت (۰ = پیش‌فرض)",
          )}
          <input
            type="number"
            min={0}
            max={1048576}
            value={value}
            aria-label={t("Account quota override", "سهمیه اختصاصی حساب")}
            onChange={(e) => setValue(e.target.value)}
          />
        </label>
        <button
          type="submit"
          className="secondary"
          disabled={
            busy || !value || (Number(value) !== 0 && Number(value) < 12)
          }
        >
          {t("Save account quota", "ذخیره سهمیه حساب")}
        </button>
      </form>
      {error && <small className="error">{error}</small>}
    </details>
  );
}
type Health = {
  at: number;
  databaseBytes: number;
  walBytes: number;
  payloadBytes: number;
  freeDiskBytes: number | null;
  heapBytes: number;
  goroutines: number;
  connections: number;
  requests: number;
  errors: number;
  avgMicros: number;
};
const mib = (n: number) => (n / (1 << 20)).toFixed(1) + " MiB";
export function HealthTrends({ lang }: { lang: Lang }) {
  const t = (en: string, fa: string) => (lang === "fa" ? fa : en);
  const [rows, setRows] = useState<Health[]>([]),
    [error, setError] = useState(false),
    [loading, setLoading] = useState(true),
    [seq, setSeq] = useState(0);
  useEffect(() => {
    let alive = true;
    setLoading(true);
    api<Health[]>("admin/health/history")
      .then((v) => {
        if (alive) {
          setRows(v);
          setError(false);
        }
      })
      .catch(() => {
        if (alive) setError(true);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [seq]);
  const graphs: {
    label: string;
    values: number[];
    format: (n: number) => string;
    color: string;
  }[] = [
    {
      label: t("Stored payload", "فضای محتوای ذخیره‌شده"),
      values: rows.map((r) => r.payloadBytes),
      format: mib,
      color: "#16a085",
    },
    {
      label: t("Database + WAL", "دیتابیس و WAL"),
      values: rows.map((r) => r.databaseBytes + r.walBytes),
      format: mib,
      color: "#6176dc",
    },
    {
      label: t("Heap memory", "حافظه هیپ"),
      values: rows.map((r) => r.heapBytes),
      format: mib,
      color: "#d98b42",
    },
    {
      label: t("Mean API latency", "میانگین زمان پاسخ API"),
      values: rows.map((r) => r.avgMicros / 1000),
      format: (n) => n.toFixed(1) + " ms",
      color: "#bc63a6",
    },
    {
      label: t("Requests / sample", "درخواست در هر نمونه"),
      values: rows.map((r) => r.requests),
      format: String,
      color: "#25a2d0",
    },
    {
      label: t("5xx responses", "پاسخ‌های 5xx"),
      values: rows.map((r) => r.errors),
      format: String,
      color: "#df6457",
    },
    {
      label: t("Connections over time", "روند اتصالات"),
      values: rows.map((r) => r.connections),
      format: String,
      color: "#7a66d6",
    },
    {
      label: t("Free disk", "فضای آزاد دیسک"),
      values: rows.map((r) => r.freeDiskBytes ?? 0),
      format: mib,
      color: "#7dad48",
    },
  ];
  return (
    <section className="admin-card health-trends">
      <header>
        <div>
          <h4>
            <Activity size={18} />
            {t("Performance & storage trends", "روند عملکرد و فضای ذخیره‌سازی")}
          </h4>
          <small>
            {t(
              "5-minute aggregate samples · last 24 hours · no message contents",
              "نمونه‌های تجمیعی ۵ دقیقه‌ای · ۲۴ ساعت اخیر · بدون محتوای پیام",
            )}
          </small>
        </div>
        <button
          className="icon"
          onClick={() => setSeq((v) => v + 1)}
          title={t("Refresh trends", "به‌روزرسانی روندها")}
          aria-label={t("Refresh trends", "به‌روزرسانی روندها")}
          disabled={loading}
        >
          <RefreshCw size={17} />
        </button>
      </header>
      {loading && <LoaderCircle className="spin" />}
      {error && (
        <p className="error">
          {t("Unable to load health history.", "سابقه سلامت دریافت نشد.")}
        </p>
      )}
      {!loading && !error && !rows.length && (
        <p className="muted">
          {t(
            "Waiting for the first health sample.",
            "در انتظار اولین نمونه سلامت.",
          )}
        </p>
      )}
      {!!rows.length && (
        <div className="health-grid">
          {graphs.map((g) => {
            const high = Math.max(...g.values, 1),
              low = Math.min(...g.values),
              range = Math.max(high - low, 1);
            const coords = g.values
              .map((n, i) =>
                [
                  g.values.length > 1 ? (i / (g.values.length - 1)) * 150 : 75,
                  40 - ((n - low) * 36) / range,
                ].join(","),
              )
              .join(" ");
            return (
              <article key={g.label}>
                <small>{g.label}</small>
                <b dir="ltr">{g.format(g.values[g.values.length - 1] || 0)}</b>
                <svg
                  viewBox="0 0 150 44"
                  aria-label={g.label}
                  role="img"
                  preserveAspectRatio="none"
                >
                  <path d="M0 43H150" stroke="currentColor" opacity=".15" />
                  {g.values.length === 1 ? (
                    <circle cx="75" cy="24" r="2" fill={g.color} />
                  ) : (
                    <polyline
                      points={coords}
                      fill="none"
                      stroke={g.color}
                      strokeWidth="2"
                      strokeLinejoin="round"
                      strokeLinecap="round"
                      vectorEffect="non-scaling-stroke"
                    />
                  )}
                </svg>
                <small dir="ltr">
                  {g.format(low)} · {g.format(high)}
                </small>
              </article>
            );
          })}
        </div>
      )}
    </section>
  );
}
