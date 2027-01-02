"use client";
import { useEffect, useState } from "react";
import { Bell, LoaderCircle } from "lucide-react";
import "./notification-opt-in.css";

type Lang = "en" | "fa";
const copy = {
  en: {
    title: "Stay in the loop",
    detail: "Get private alerts for new messages while GoChat is open.",
    enable: "Enable notifications",
    later: "Not now",
    blocked: "Notifications are blocked. Allow them in your browser’s site permissions, then try again.",
    unavailable: "Notifications need a supported browser and HTTPS (or localhost). On iPhone or iPad, add GoChat to your Home Screen first.",
    active: "Notifications are enabled on this browser.",
  },
  fa: {
    title: "از پیام‌های جدید باخبر شوید",
    detail: "هنگام باز بودن گوچت، بدون نمایش محتوای پیام اعلان دریافت کنید.",
    enable: "فعال‌کردن اعلان‌ها",
    later: "فعلاً نه",
    blocked: "اعلان‌ها مسدود شده‌اند. در مجوزهای سایت مرورگر آن‌ها را فعال کنید و دوباره تلاش کنید.",
    unavailable: "اعلان‌ها به مرورگر سازگار و HTTPS (یا localhost) نیاز دارند. در آیفون یا آیپد ابتدا گوچت را به صفحهٔ اصلی اضافه کنید.",
    active: "اعلان‌ها در این مرورگر فعال هستند.",
  },
} as const;

export function browserNotificationState(): NotificationPermission | "unavailable" {
  if (
    typeof window === "undefined" ||
    !window.isSecureContext ||
    typeof Notification === "undefined" ||
    typeof Notification.requestPermission !== "function"
  ) return "unavailable";
  return Notification.permission;
}

function seen(account: string) {
  try {
    return localStorage.getItem("gochat-notify-prompt:" + account) === "1";
  } catch {
    return false;
  }
}
export function rememberNotificationChoice(account: string) {
  try {
    localStorage.setItem("gochat-notify-prompt:" + account, "1");
  } catch {}
}

export function NotificationOptIn({
  account, lang, enabled, enable,
}: {
  account: string;
  lang: Lang;
  enabled: boolean;
  enable: () => Promise<boolean>;
}) {
  const [state, setState] = useState<{ account: string; show: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const t = copy[lang];
  useEffect(() => {
    setBusy(false);
    if (!account) { setState(null); return; }
    const permission = browserNotificationState();
    setState({
      account,
      show: permission !== "unavailable" && permission !== "denied" &&
        !enabled && !seen(account),
    });
  }, [account, enabled]);
  if (!account || enabled || state?.account !== account || !state.show) return null;
  const dismiss = () => {
    rememberNotificationChoice(account);
    setState({ account, show: false });
  };
  return (
    <section className="notification-opt-in" aria-label={t.title}>
      <Bell size={18} aria-hidden="true" />
      <div>
        <strong>{t.title}</strong>
        <p>{t.detail}</p>
        <div className="notification-opt-in-actions">
          <button type="button" className="notification-enable" disabled={busy} onClick={async () => {
            if (busy) return;
            setBusy(true);
            // The browser call runs in the actual user gesture, not a startup effect.
            try { await enable(); } finally { dismiss(); setBusy(false); }
          }}>
            {busy && <LoaderCircle className="notification-spinner" size={14} aria-hidden="true" />}
            {t.enable}
          </button>
          <button type="button" className="notification-later" onClick={dismiss} disabled={busy}>{t.later}</button>
        </div>
      </div>
    </section>
  );
}

export function NotificationStatus({lang, enabled}: {lang: Lang; enabled: boolean}) {
  const [permission, setPermission] = useState<ReturnType<typeof browserNotificationState>>("unavailable");
  useEffect(() => {
    const refresh = () => setPermission(browserNotificationState());
    refresh();
    window.addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      window.removeEventListener("focus", refresh);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [enabled]);
  const t = copy[lang];
  if (permission === "unavailable" || permission === "denied")
    return <small role="status">{t[permission === "denied" ? "blocked" : "unavailable"]}</small>;
  if (enabled && permission === "granted") return <small role="status">{t.active}</small>;
  return null;
}
