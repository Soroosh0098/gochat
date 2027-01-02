"use client";
import {
  useEffect,
  useRef,
  useState,
  type ReactNode,
  type KeyboardEvent,
} from "react";
import {
  UserRound,
  SlidersHorizontal,
  ShieldCheck,
  Smartphone,
  Server,
  ChevronRight,
  QrCode,
  Share2,
  X,
} from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
import "./settings-workspace.css";

export type SettingsSection =
  "profile" | "preferences" | "privacy" | "app" | "server";
type Lang = "en" | "fa";
const entries = [
  {
    id: "profile",
    icon: UserRound,
    en: "Profile",
    fa: "پروفایل",
    desc: [
      "Your identity, contact ID and personal information.",
      "شناسهٔ تماس و اطلاعات شخصی شما.",
    ],
  },
  {
    id: "preferences",
    icon: SlidersHorizontal,
    en: "Preferences",
    fa: "تنظیمات",
    desc: [
      "Make GoChat feel right for your device and connection.",
      "گوچت را با دستگاه و اتصال خود هماهنگ کنید.",
    ],
  },
  {
    id: "privacy",
    icon: ShieldCheck,
    en: "Privacy & security",
    fa: "حریم خصوصی",
    desc: [
      "Review encrypted devices, blocked users and active sessions.",
      "دستگاه‌های رمزنگاری، کاربران مسدود و نشست‌های فعال.",
    ],
  },
  {
    id: "app",
    icon: Smartphone,
    en: "App & updates",
    fa: "برنامه و نسخه",
    desc: [
      "Install GoChat and keep your web app up to date.",
      "گوچت را نصب کنید و وب‌اپ را به‌روز نگه دارید.",
    ],
  },
  {
    id: "server",
    icon: Server,
    en: "Server & invites",
    fa: "سرور و دعوت",
    desc: [
      "Invite people and manage your self-hosted server.",
      "دعوت کاربران و مدیریت سرور شخصی.",
    ],
  },
] as const;
export function SettingsWorkspace({
  lang,
  owner,
  active,
  onSelect,
  summary,
  panes,
  error,
}: {
  lang: Lang;
  owner: boolean;
  active: SettingsSection;
  onSelect: (id: SettingsSection) => void;
  summary: ReactNode;
  panes: Record<SettingsSection, ReactNode>;
  error: ReactNode;
}) {
  const tabs = entries.filter((s) => owner || s.id !== "server");
  const current = tabs.find((s) => s.id === active) || tabs[0];
  const layout = useRef<HTMLDivElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const buttons = useRef<Record<string, HTMLButtonElement | null>>({});
  const [narrow, setNarrow] = useState(false);
  useEffect(() => {
    const m = window.matchMedia("(max-width: 650px)");
    const change = () => setNarrow(m.matches);
    change();
    m.addEventListener("change", change);
    return () => m.removeEventListener("change", change);
  }, []);
  useEffect(() => {
    if (content.current) content.current.scrollTop = 0;
  }, [current.id]);
  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null;
    const dialog = layout.current?.closest<HTMLElement>(".settings-dialog");
    if (!dialog) return;
    const frame = requestAnimationFrame(() =>
      buttons.current.profile?.focus({ preventScroll: true }),
    );
    const trap = (e: KeyboardEvent | globalThis.KeyboardEvent) => {
      if (e.key !== "Tab") return;
      const visible = Array.from(
        dialog.querySelectorAll<HTMLElement>(
          "button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), a[href], [tabindex='0']",
        ),
      ).filter((el) => el.tabIndex >= 0 && el.getClientRects().length > 0);
      if (!visible.length) return;
      const first = visible[0],
        last = visible[visible.length - 1];
      if (
        e.shiftKey &&
        (document.activeElement === first ||
          !dialog.contains(document.activeElement))
      ) {
        e.preventDefault();
        last.focus();
      } else if (
        !e.shiftKey &&
        (document.activeElement === last ||
          !dialog.contains(document.activeElement))
      ) {
        e.preventDefault();
        first.focus();
      }
    };
    document.addEventListener("keydown", trap);
    return () => {
      cancelAnimationFrame(frame);
      document.removeEventListener("keydown", trap);
      requestAnimationFrame(() => {
        if (
          opener?.isConnected &&
          !document.querySelector('[aria-modal="true"]')
        )
          opener.focus({ preventScroll: true });
      });
    };
  }, []);
  function navigate(e: KeyboardEvent<HTMLButtonElement>, i: number) {
    let next = i;
    if (e.key === "Home") next = 0;
    else if (e.key === "End") next = tabs.length - 1;
    else if (
      e.key === "ArrowDown" ||
      e.key === (lang === "fa" ? "ArrowLeft" : "ArrowRight")
    )
      next = (i + 1) % tabs.length;
    else if (
      e.key === "ArrowUp" ||
      e.key === (lang === "fa" ? "ArrowRight" : "ArrowLeft")
    )
      next = (i + tabs.length - 1) % tabs.length;
    else return;
    e.preventDefault();
    onSelect(tabs[next].id);
    buttons.current[tabs[next].id]?.focus();
  }
  return (
    <div ref={layout} className="settings-workspace">
      <aside className="settings-sidebar">
        {summary}
        <div
          role="tablist"
          aria-label={lang === "fa" ? "بخش‌های تنظیمات" : "Settings sections"}
          aria-orientation={narrow ? "horizontal" : "vertical"}
          className="settings-tabs"
          style={{ "--settings-tabs": tabs.length } as React.CSSProperties}
        >
          {tabs.map((s, i) => (
            <button
              type="button"
              ref={(el) => {
                buttons.current[s.id] = el;
              }}
              id={"settings-tab-" + s.id}
              aria-controls={"settings-pane-" + s.id}
              role="tab"
              aria-selected={current.id === s.id}
              tabIndex={current.id === s.id ? 0 : -1}
              key={s.id}
              onClick={() => onSelect(s.id)}
              onKeyDown={(e) => navigate(e, i)}
            >
              <s.icon size={19} aria-hidden="true" />
              <span>{s[lang]}</span>
              <ChevronRight
                className="settings-tab-chevron"
                size={15}
                aria-hidden="true"
              />
            </button>
          ))}
        </div>
        <div className="settings-side-note">
          <ShieldCheck size={16} aria-hidden="true" />
          <span>
            {lang === "fa"
              ? "حریم خصوصی، تحت کنترل شما"
              : "Your server. Your privacy."}
          </span>
        </div>
      </aside>
      <div
        ref={content}
        className="settings-content"
        role="tabpanel"
        id={"settings-pane-" + current.id}
        aria-labelledby={"settings-tab-" + current.id}
        tabIndex={0}
      >
        <div className="settings-heading">
          <span className="settings-heading-icon">
            <current.icon size={26} aria-hidden="true" />
          </span>
          <div>
            <h3>{current[lang]}</h3>
            <p>{current.desc[lang === "fa" ? 1 : 0]}</p>
          </div>
        </div>
        <div className="settings settings-pane">
          {panes[current.id]}
          {error}
        </div>
      </div>
    </div>
  );
}

/** Exact private contact ID only; no external QR service and no navigation. */
export function ContactShare({ id, lang }: { id: string; lang: Lang }) {
  const [show, setShow] = useState(false);
  const [canShare, setCanShare] = useState(false);
  useEffect(() => setCanShare(typeof navigator.share === "function"), []);
  if (!id) return null;
  return (
    <div className="contact-share">
      <div className="contact-share-actions">
        <button
          type="button"
          className="contact-share-button"
          aria-expanded={show}
          aria-controls="contact-qr"
          onClick={() => setShow((v) => !v)}
        >
          <QrCode size={17} />
          {lang === "fa" ? "نمایش QR شناسه" : "Show contact QR"}
        </button>
        {canShare && (
          <button
            type="button"
            className="contact-share-button"
            onClick={() => void navigator.share({ text: id }).catch(() => {})}
          >
            <Share2 size={17} />
            {lang === "fa" ? "اشتراک شناسه" : "Share ID"}
          </button>
        )}
      </div>
      {show && (
        <div id="contact-qr" className="contact-qr">
          <div className="contact-qr-paper">
            <QRCodeSVG
              value={JSON.stringify([
                "gochat-contact-v1",
                window.location.origin,
                id,
              ])}
              size={160}
              level="M"
              marginSize={4}
              title={lang === "fa" ? "شناسهٔ تماس خصوصی" : "Private contact ID"}
            />
          </div>
          <div>
            <b>
              {lang === "fa"
                ? "شناسهٔ تماس، نه کلید رمزنگاری"
                : "Contact ID, not an encryption key"}
            </b>
            <p>
              {lang === "fa"
                ? "فقط با افرادی که می‌خواهید به شما پیام بدهند به اشتراک بگذارید."
                : "Share only with the people you want to reach you."}
            </p>
          </div>
          <button
            type="button"
            className="icon"
            aria-label={lang === "fa" ? "بستن QR" : "Hide QR"}
            onClick={() => setShow(false)}
          >
            <X size={17} />
          </button>
        </div>
      )}
    </div>
  );
}
