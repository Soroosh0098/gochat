"use client";
import { useEffect, useRef, useState } from "react";
import {
  Bell,
  BellOff,
  ShieldAlert,
  ShieldCheck,
  Flag,
  Ban,
  X,
  Check,
  LoaderCircle,
} from "lucide-react";
import "./safety-admin.css";
type Lang = "en" | "fa";
type Safety = {
  notifications: "all" | "mentions" | "none";
  kind: string;
  muted: boolean;
  blockedByMe: boolean;
  directRestricted: boolean;
  peerId?: string;
};
export type SafetyTarget = {
  chat: string;
  title: string;
  targetId?: string;
  messageId?: number;
  reportOnly?: boolean;
};
const reasons = [
  ["spam", "Spam", "هرزنامه"],
  ["harassment", "Harassment", "آزار"],
  ["threats", "Threats", "تهدید"],
  ["impersonation", "Impersonation", "جعل هویت"],
  ["other", "Other", "سایر"],
] as const;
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
  const value = await res.json().catch(() => ({ error: "error" }));
  if (!res.ok) throw Error(value.error || "error");
  return value as T;
}
export function SafetyPanel({
  lang,
  target,
  onClose,
  onChanged,
}: {
  lang: Lang;
  target: SafetyTarget;
  onClose: () => void;
  onChanged: () => void;
}) {
  const fa = lang === "fa",
    t = (en: string, p: string) => (fa ? p : en),
    base = "chats/" + encodeURIComponent(target.chat);
  const [safety, setSafety] = useState<Safety | null>(null),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [category, setCategory] = useState(""),
    [consent, setConsent] = useState(false),
    [showReport, setShowReport] = useState(!!target.reportOnly);
  const live = useRef(true);
  useEffect(() => {
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopImmediatePropagation();
        onClose();
      }
    };
    window.addEventListener("keydown", esc, true);
    return () => window.removeEventListener("keydown", esc, true);
  }, [onClose]);

  useEffect(() => {
    live.current = true;
    setSafety(null);
    setError("");
    void api<Safety>(base + "/safety")
      .then((data) => {
        if (live.current) setSafety(data);
      })
      .catch((e) => {
        if (live.current) setError(e.message);
      });
    return () => {
      live.current = false;
    };
  }, [base]);
  async function change(action: string) {
    const confirm = action === "block" || action === "unblock";
    if (
      confirm &&
      !window.confirm(
        action === "block"
          ? t(
              "Block this direct contact both ways, including encrypted chats, and end any direct call? Pending scheduled drafts remain held even after unblocking; shared groups and existing history remain.",
              "ارتباط مستقیم دوطرفه، از جمله گفتگوهای رمزگذاری‌شده، مسدود و تماس مستقیم پایان یابد؟ پیش‌نویس‌های زمان‌بندی‌شده حتی پس از رفع مسدودی متوقف می‌مانند؛ گروه‌ها و سوابق حفظ می‌شوند.",
            )
          : t(
              "Remove your direct-contact block?",
              "مسدودسازی ارتباط مستقیم شما برداشته شود؟",
            ),
      )
    )
      return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const data = await api<Safety>(base + "/safety", { action, confirm });
      if (live.current) {
        setSafety(data);
        setNotice(t("Saved", "ذخیره شد"));
        onChanged();
      }
    } catch (e) {
      if (live.current) setError((e as Error).message);
    } finally {
      if (live.current) setBusy(false);
    }
  }
  async function report() {
    if (!consent || !category || busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await api(base + "/reports", {
        targetId:
          target.targetId || (!target.messageId ? safety?.peerId : undefined),
        messageId: target.messageId,
        category,
        confirm: true,
      });
      if (live.current) {
        setNotice(
          t(
            "Report submitted for owner review. No automatic account action was taken.",
            "گزارش برای بررسی مدیر ثبت شد؛ هیچ اقدامی به‌صورت خودکار انجام نشد.",
          ),
        );
        setConsent(false);
        setCategory("");
        setShowReport(false);
      }
    } catch (e) {
      if (live.current) setError((e as Error).message);
    } finally {
      if (live.current) setBusy(false);
    }
  }
  return (
    <div className="overlay safety-overlay">
      <section
        className="dialog safety-dialog"
        role="dialog"
        aria-modal="true"
        aria-label={
          target.reportOnly
            ? t("Report", "گزارش")
            : t("Chat safety", "امنیت گفتگو")
        }
      >
        <header className="safety-head">
          <span className="safety-mark">
            <ShieldAlert size={24} />
          </span>
          <div>
            <h3>
              {target.reportOnly
                ? t("Report", "گزارش")
                : t("Chat safety", "امنیت گفتگو")}
            </h3>
            <small dir="auto">{target.title}</small>
          </div>
          <button
            className="icon"
            aria-label={t("Close", "بستن")}
            onClick={onClose}
          >
            <X size={21} />
          </button>
        </header>
        {!safety && !error && (
          <p className="loading center">
            <LoaderCircle className="spin" />
            {t("Loading", "در حال بارگذاری")}
          </p>
        )}
        {error && (
          <p className="error" role="alert">
            {error === "report_already_open"
              ? t(
                  "This report is already awaiting review.",
                  "این گزارش در انتظار بررسی است.",
                )
              : t("Could not complete the action.", "عملیات انجام نشد.")}
          </p>
        )}
        {notice && (
          <p className="profile-saved" role="status">
            <Check size={17} />
            {notice}
          </p>
        )}
        {safety && !target.reportOnly && (
          <div className="safety-options">
            <article>
              <span>
                {safety.notifications === "none" ? <BellOff /> : <Bell />}
              </span>
              <div>
                <b>{t("Conversation notifications", "اعلان‌های گفتگو")}</b>
                <small>
                  {t(
                    "Same notification setting as chat organization. Choose a mode explicitly; unread messages and settings remain.",
                    "همان تنظیم اعلانِ سازماندهی گفتگو؛ پیام‌های خوانده‌نشده و تنظیمات دیگر حفظ می‌شوند.",
                  )}
                </small>
                <select
                  aria-label={t(
                    "Conversation notifications",
                    "اعلان‌های گفتگو",
                  )}
                  value={safety.notifications}
                  disabled={busy}
                  onChange={(e) =>
                    void change("notifications-" + e.target.value)
                  }
                >
                  <option value="all">
                    {t("All messages", "همه پیام‌ها")}
                  </option>
                  <option value="mentions">
                    {t("Mentions only", "فقط اشاره به من")}
                  </option>
                  <option value="none">{t("Muted", "بی‌صدا")}</option>
                </select>
              </div>
            </article>
            {safety.kind === "direct" && (
              <article>
                <span>
                  <Ban />
                </span>
                <div>
                  <b>{t("Block direct contact", "مسدود کردن ارتباط مستقیم")}</b>
                  <small>
                    {t(
                      "Stops direct messages, typing, calls, polls and games. Pending scheduled messages are held, not deleted. Existing history and shared groups stay available.",
                      "پیام مستقیم، تایپ، تماس، نظرسنجی و بازی متوقف می‌شوند. پیام‌های زمان‌بندی‌شده نگه داشته می‌شوند؛ حذف نمی‌شوند. سوابق و گروه‌های مشترک باقی می‌مانند.",
                    )}
                  </small>
                </div>
                <button
                  className={safety.blockedByMe ? "secondary" : "danger"}
                  disabled={busy}
                  onClick={() =>
                    change(safety.blockedByMe ? "unblock" : "block")
                  }
                >
                  {safety.blockedByMe
                    ? t("Unblock", "رفع مسدودی")
                    : t("Block", "مسدود کردن")}
                </button>
              </article>
            )}
            {safety.directRestricted && (
              <p className="safety-state">
                <Ban size={15} />
                {t(
                  "Direct contact is currently unavailable.",
                  "ارتباط مستقیم در حال حاضر در دسترس نیست.",
                )}
              </p>
            )}
            {safety.kind === "direct" && !showReport && (
              <button
                className="secondary"
                disabled={busy}
                onClick={() => setShowReport(true)}
              >
                <Flag size={17} />
                {t("Report this account", "گزارش این حساب")}
              </button>
            )}
            {safety.kind === "group" && (
              <small className="muted">
                {t(
                  "Report a specific message or member from the conversation.",
                  "یک پیام یا عضو مشخص را از گفتگو گزارش کنید.",
                )}
              </small>
            )}
          </div>
        )}
        {safety && showReport && (
          <form
            className="form safety-report-form"
            onSubmit={(e) => {
              e.preventDefault();
              void report();
            }}
          >
            <h4>
              <Flag size={17} />
              {target.messageId
                ? t("Report selected message", "گزارش پیام انتخاب‌شده")
                : t("Report selected account", "گزارش حساب انتخاب‌شده")}
            </h4>
            <p>
              {t(
                "The server owner receives only the reported account, reporter, conversation/message IDs, encryption flag and category. No message text, attachments, ciphertext, or encryption keys are included.",
                "مدیر سرور فقط حساب گزارش‌شده، گزارش‌دهنده، شناسهٔ گفتگو/پیام، وضعیت رمزگذاری و دسته‌بندی را دریافت می‌کند. متن، فایل، دادهٔ رمزگذاری‌شده یا کلید ارسال نمی‌شود.",
              )}
            </p>
            <label>
              {t("Category", "دسته‌بندی")}
              <select
                aria-label={t("Report category", "دستهٔ گزارش")}
                required
                value={category}
                onChange={(e) => setCategory(e.target.value)}
              >
                <option value="">
                  {t("Choose a category", "انتخاب کنید")}
                </option>
                {reasons.map(([key, en, fa]) => (
                  <option key={key} value={key}>
                    {lang === "fa" ? fa : en}
                  </option>
                ))}
              </select>
            </label>
            <label className="safety-consent">
              <input
                type="checkbox"
                checked={consent}
                onChange={(e) => setConsent(e.target.checked)}
              />
              <span>
                {t(
                  "I agree to send this report metadata to the server owner for review.",
                  "با ارسال فرادادهٔ این گزارش برای بررسی مدیر سرور موافقم.",
                )}
              </span>
            </label>
            <button
              className="primary"
              type="submit"
              disabled={!consent || !category || busy}
            >
              {busy ? <LoaderCircle className="spin" /> : <Flag size={17} />}{" "}
              {t("Submit report", "ارسال گزارش")}
            </button>
          </form>
        )}
      </section>
    </div>
  );
}
type Blocked = {
  id: string;
  name: string;
  username: string;
  createdAt: number;
};
export function BlockedUsers({
  lang,
  onChanged,
}: {
  lang: Lang;
  onChanged: () => void;
}) {
  const t = (en: string, fa: string) => (lang === "fa" ? fa : en);
  const [open, setOpen] = useState(false),
    [rows, setRows] = useState<Blocked[]>([]),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const refresh = async () => {
    setBusy(true);
    setError("");
    try {
      setRows(await api("safety/blocked"));
    } catch {
      setError(
        t(
          "Unable to load blocked accounts.",
          "حساب‌های مسدودشده بارگذاری نشدند.",
        ),
      );
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="safety-blocked">
      <button
        type="button"
        className="secondary"
        onClick={() => {
          setOpen((v) => !v);
          if (!open) void refresh();
        }}
      >
        <Ban size={17} />
        {t("Blocked accounts", "حساب‌های مسدودشده")}
      </button>
      {open && (
        <div className="safety-blocked-list">
          {error && <p className="error">{error}</p>}
          {busy && <LoaderCircle className="spin" />}
          {!busy && !rows.length && (
            <small>{t("No blocked accounts.", "هیچ حسابی مسدود نیست.")}</small>
          )}
          {rows.map((r) => (
            <article key={r.id}>
              <div>
                <b dir="auto">{r.name}</b>
                <small dir="ltr">@{r.username}</small>
              </div>
              <button
                className="secondary"
                disabled={busy}
                onClick={async () => {
                  if (
                    !window.confirm(
                      t(
                        "Remove this direct-contact block?",
                        "رفع مسدودی ارتباط مستقیم؟",
                      ),
                    )
                  )
                    return;
                  setBusy(true);
                  try {
                    await api(
                      "safety/blocked/" + encodeURIComponent(r.id) + "/remove",
                      { confirm: true },
                    );
                    setRows((v) => v.filter((x) => x.id !== r.id));
                    onChanged();
                  } catch {
                    setError(
                      t("Unable to remove the block.", "رفع مسدودی انجام نشد."),
                    );
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                {t("Unblock", "رفع مسدودی")}
              </button>
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
