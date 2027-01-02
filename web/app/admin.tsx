"use client";
import {ModerationPanel,UserQuotaControl,HealthTrends} from "./moderation-panel";
import { useCallback, useEffect, useRef, useState, FormEvent } from "react";
import {
  Activity,
  Users,
  MailPlus,
  Database,
  HardDrive,
  ClipboardList,
  X,
  LoaderCircle,
  RefreshCw,
  ShieldCheck,
  Copy,
  Check,
  Search,
  Trash2,
  UserCheck,
  UserX,
  LogOut,
  AlertTriangle,
} from "lucide-react";
type Lang = "en" | "fa";
type Settings = {
  userQuotaMiB: number;
  serverQuotaMiB: number;
  retentionDays: number;
};
type Overview = {
  version: string;
  users: number;
  disabled: number;
  sessions: number;
  chats: number;
  messages: number;
  attachmentBytes: number;
  databaseBytes: number;
  eligible: number;
  settings: Settings;
  uptimeSeconds:number;memoryBytes:number;freeDiskBytes:number|null;connections:number;goroutines:number;backupBytes:number;backupPolicy:BackupPolicy;

};
type User = {
  id: string;
  username: string;
  name: string;
  role: string;
  createdAt: number;
  disabledAt: number;
  sessions: number;
  attachmentBytes: number;
  quotaOverrideMiB:number;effectiveQuotaMiB:number;
};
type Invitation = {
  id: string;
  expiresAt: number;
  usedBy?: string;
  status: "active" | "used" | "expired";
};
type BackupPolicy={intervalHours:number;keepCount:number;nextDue:number;lastAttempt:number;lastSuccess:number;lastError:string};
type Backup = { name: string; size: number; createdAt: number; automatic:boolean };
type BackupState = {
  items: Backup[];
  running: boolean;
  error?: string;
  limit: number;
  manualCount:number;policy:BackupPolicy;
};
type Audit = {
  id: number;
  actor: string;
  action: string;
  target: string;
  createdAt: number;
};
type Tab = "overview" | "users" | "invites" | "policy" | "backups" | "audit" | "moderation";
const copy = {
  en: {
    heading: "Server administration",
    sub: "Manage this self-hosted GoChat instance. Message contents are not shown here.",
    overview: "Overview",
    moderation:"Moderation",
    dryRunBackup:"Rehearse restore",
    dryRunVerified:"Restore rehearsal verified",
    users: "Accounts",
    invites: "Invitations",
    policy: "Storage & retention",
    backups: "Backups",
    audit: "Activity",
    close: "Close",
    refresh: "Refresh",
    loading: "Loading",
    error: "Action failed",
    saved: "Saved",
    usersCount: "Accounts",
    disabled: "Disabled",
    sessions: "Active sessions",
    chats: "Conversations",
    messages: "Live messages",
    attachments: "Attachment bytes",
    database: "Database bytes",
    version: "Server version",
    search: "Search accounts",
    more: "Load more",
    owner: "Owner",
    member: "Member",
    active: "Active",
    used: "Used",
    expired: "Expired",
    disable: "Disable account",
    enable: "Enable account",
    revokeSessions: "Revoke sessions",
    confirmDisable: "Disable this account and sign out all its devices?",
    confirmRevoke: "Sign out all devices for this account?",
    confirmEnable: "Enable this account again?",
    empty: "Nothing here yet",
    newInvite: "Create invitation",
    expires: "Expires",
    copy: "Copy",
    copied: "Copied",
    revoke: "Revoke invitation",
    confirmInvite: "Revoke this unused invitation?",
    userQuota: "Per-account file quota (MiB)",
    serverQuota: "Server file quota (MiB)",
    retention: "Message retention (days)",
    retentionHint:
      "0 = keep forever; otherwise 7–3650 days. Every hour, up to 500 eligible messages have their text, reactions and file payloads cleared. IDs and timestamps remain, and backups are not erased.",
    quotaHint:
      "Quotas cap live attachment bytes, not database or backup file size. Lowering a quota does not delete existing files.",
    save: "Save policy",
    confirmRetention:
      "Enable or change scheduled removal of old message contents? This cannot be undone without a previous backup.",
    eligible: "Eligible messages",
    applyRetention: "Remove eligible content now",
    confirmPurge:
      "Permanently clear up to 500 old message contents and attachments under your current retention policy?",
    purged: "Messages cleared",
    createBackup: "Create verified backup",
    backupRunning: "Creating and checking the snapshot…",
    backupHint:
      "Backups are stored locally in the server data directory under backups/. They contain private data and are not downloadable from the web panel. Copy them through your server's secure operator access.",
    backupLimit: "Manual backup limit",
    automaticBackups:"Automatic backups",
    backupInterval:"Backup interval (hours)",
    backupKeep:"Automatic snapshots to keep",
    automaticHint:"Only automatic snapshots are pruned, after a new verified snapshot succeeds. Manual and upgrade backups are never removed by this policy.",
    nextBackup:"Next automatic backup",
    lastBackup:"Last successful automatic backup",
    lastAttempt:"Last attempt",
    automatic:"Automatic",
    manual:"Manual",
    verifyBackup:"Verify backup",
    backupVerified:"Backup integrity verified",
    backup_prune_failed:"Backup succeeded; automatic retention could not finish.",
    backup_policy_updated:"Backup schedule updated",
    uptime:"Uptime (hours)",
    diskFree:"Available disk",
    memory:"Go heap memory",
    sockets:"Live connections",
    runtimeTasks:"Go runtime tasks",
    backupBytes:"Local backup bytes",
    rollback:"Rollback to the previous verified binary",
    rollbackHint:"Installer-managed services only. A rollback preserves the live database and stores a new verified snapshot; it never restores older data automatically.",

    deleteBackup: "Delete backup",
    confirmBackup: "Permanently delete this backup file?",
    restore: "Restore (server operator)",
    restoreHint:
      "Stop the GoChat service before restoring. A verified pre-restore snapshot is retained; all sessions and unused invitations are invalidated. Start GoChat again afterward.",
    auditHint:
      "Security and administration actions only; no message bodies, passwords or invitation secrets.",
    actor: "Actor",
    what: "Action",
    target: "Target",
    date: "Date",
    forbidden: "Administrator permission required.",
    backup_busy: "A backup is already running.",
    backup_limit:
      "Backup limit reached. Delete an unwanted backup or move it using operator access.",
    backup_failed:
      "The backup failed verification or could not be written. Review server logs.",
    confirm_retention: "Confirm retention before saving.",
    confirm_backup_delete: "Confirm backup deletion.",
    invalid_input: "Check the values entered.",
    not_found: "This item is no longer available.",
    invite_created: "Invitation created",
    invite_revoked: "Invitation revoked",
    user_disable: "Account disabled",
    user_enable: "Account enabled",
    user_revoke_sessions: "Sessions revoked",
    settings_updated: "Policy updated",
    retention_purged: "Retention cleanup",
    backup_created: "Backup created",
    backup_deleted: "Backup deleted",
  },
  fa: {
    heading: "مدیریت سرور",
    sub: "مدیریت این نمونهٔ خودمیزبان گوچت، بدون نمایش محتوای پیام‌ها.",
    overview: "نمای کلی",
    moderation:"مدیریت گزارش‌ها",
    dryRunBackup:"آزمایش بازیابی",
    dryRunVerified:"آزمایش بازیابی تأیید شد",
    users: "کاربران",
    invites: "دعوت‌نامه‌ها",
    policy: "فضا و نگهداری",
    backups: "بکاپ‌ها",
    audit: "فعالیت‌ها",
    close: "بستن",
    refresh: "به‌روزرسانی",
    loading: "در حال بارگذاری",
    error: "عملیات ناموفق بود",
    saved: "ذخیره شد",
    usersCount: "کاربران",
    disabled: "غیرفعال",
    sessions: "نشست‌های فعال",
    chats: "گفتگوها",
    messages: "پیام‌های موجود",
    attachments: "حجم فایل‌ها",
    database: "حجم دیتابیس",
    version: "نسخهٔ سرور",
    search: "جست‌وجوی کاربران",
    more: "نمایش بیشتر",
    owner: "مدیر",
    member: "عضو",
    active: "فعال",
    used: "استفاده شده",
    expired: "منقضی",
    disable: "غیرفعال‌کردن حساب",
    enable: "فعال‌کردن حساب",
    revokeSessions: "خروج همه دستگاه‌ها",
    confirmDisable: "حساب غیرفعال و همه دستگاه‌های آن خارج شوند؟",
    confirmRevoke: "همه دستگاه‌های این حساب خارج شوند؟",
    confirmEnable: "این حساب دوباره فعال شود؟",
    empty: "هنوز موردی نیست",
    newInvite: "ساخت دعوت‌نامه",
    expires: "انقضا",
    copy: "کپی",
    copied: "کپی شد",
    revoke: "لغو دعوت‌نامه",
    confirmInvite: "این دعوت‌نامهٔ استفاده‌نشده لغو شود؟",
    userQuota: "سهمیه فایل هر حساب (MiB)",
    serverQuota: "سهمیه فایل سرور (MiB)",
    retention: "مدت نگهداری پیام (روز)",
    retentionHint:
      "۰ یعنی نگهداری نامحدود؛ در غیر این صورت ۷ تا ۳۶۵۰ روز. هر ساعت حداکثر محتوای ۵۰۰ پیام واجد شرایط و واکنش‌ها و فایل‌ها حذف می‌شوند. شناسه و زمان باقی می‌ماند و بکاپ‌ها حذف نمی‌شوند.",
    quotaHint:
      "سهمیه بر حجم فایل‌های موجود اعمال می‌شود، نه اندازهٔ دیتابیس و بکاپ. کاهش سهمیه فایل‌های قبلی را حذف نمی‌کند.",
    save: "ذخیره سیاست",
    confirmRetention:
      "حذف زمان‌بندی‌شدهٔ محتوای پیام‌های قدیمی فعال یا تغییر کند؟ بدون بکاپ قبلی قابل برگشت نیست.",
    eligible: "پیام‌های واجد شرایط",
    applyRetention: "حذف محتوای واجد شرایط",
    confirmPurge: "محتوا و فایل حداکثر ۵۰۰ پیام قدیمی طبق سیاست فعلی حذف شود؟",
    purged: "پیام پاک‌سازی شد",
    createBackup: "ایجاد بکاپ تأییدشده",
    backupRunning: "در حال ساخت و بررسی بکاپ…",
    backupHint:
      "بکاپ‌ها در پوشهٔ backups/ در مسیر دادهٔ سرور ذخیره می‌شوند. حاوی اطلاعات خصوصی هستند و از پنل وب دانلود نمی‌شوند. از دسترسی امن سرور آن‌ها را دریافت کنید.",
    backupLimit: "سقف بکاپ دستی",
    automaticBackups:"بکاپ خودکار",
    backupInterval:"فاصلهٔ بکاپ (ساعت)",
    backupKeep:"تعداد بکاپ خودکار قابل نگهداری",
    automaticHint:"فقط بکاپ‌های خودکار قدیمی بعد از ایجاد بکاپ تأییدشدهٔ جدید پاک می‌شوند؛ بکاپ دستی و ارتقا حذف نمی‌شوند.",
    nextBackup:"بکاپ خودکار بعدی",
    lastBackup:"آخرین بکاپ خودکار موفق",
    lastAttempt:"آخرین تلاش",
    automatic:"خودکار",
    manual:"دستی",
    verifyBackup:"بررسی سلامت بکاپ",
    backupVerified:"سلامت بکاپ تأیید شد",
    backup_prune_failed:"بکاپ موفق بود، اما پاک‌سازی خودکار کامل نشد.",
    backup_policy_updated:"زمان‌بندی بکاپ تغییر کرد",
    uptime:"مدت فعالیت (ساعت)",
    diskFree:"فضای آزاد دیسک",
    memory:"حافظهٔ هیپ گو",
    sockets:"اتصال‌های زنده",
    runtimeTasks:"وظایف داخلی گو",
    backupBytes:"حجم بکاپ‌های محلی",
    rollback:"بازگشت به باینری تأییدشدهٔ قبلی",
    rollbackHint:"فقط سرویس نصب‌شده با نصاب. بازگشت، دیتابیس زنده را حفظ و از آن بکاپ جدید می‌گیرد؛ دادهٔ قدیمی خودکار بازیابی نمی‌شود.",

    deleteBackup: "حذف بکاپ",
    confirmBackup: "این فایل بکاپ برای همیشه حذف شود؟",
    restore: "بازیابی (اپراتور سرور)",
    restoreHint:
      "قبل از بازیابی سرویس گوچت را متوقف کنید. بکاپ تأییدشدهٔ قبل از بازیابی نگهداری می‌شود؛ تمام نشست‌ها و دعوت‌نامه‌های استفاده‌نشده باطل می‌شوند. سپس سرویس را راه‌اندازی کنید.",
    auditHint:
      "فقط عملیات امنیتی و مدیریتی؛ بدون متن پیام، گذرواژه یا کد دعوت.",
    actor: "انجام‌دهنده",
    what: "عملیات",
    target: "هدف",
    date: "زمان",
    forbidden: "دسترسی مدیر لازم است.",
    backup_busy: "یک بکاپ در حال اجراست.",
    backup_limit:
      "به سقف تعداد بکاپ رسیده‌اید. بکاپ غیرضروری را حذف یا از طریق سرور جابه‌جا کنید.",
    backup_failed: "ساخت یا بررسی بکاپ ناموفق بود؛ لاگ سرور را بررسی کنید.",
    confirm_retention: "تغییر نگهداری داده را تأیید کنید.",
    confirm_backup_delete: "حذف بکاپ را تأیید کنید.",
    invalid_input: "مقادیر را بررسی کنید.",
    not_found: "این مورد دیگر در دسترس نیست.",
    invite_created: "ساخت دعوت‌نامه",
    invite_revoked: "لغو دعوت‌نامه",
    user_disable: "غیرفعال‌سازی حساب",
    user_enable: "فعال‌سازی حساب",
    user_revoke_sessions: "باطل‌کردن نشست‌ها",
    settings_updated: "تغییر سیاست",
    retention_purged: "پاک‌سازی نگهداری",
    backup_created: "ایجاد بکاپ",
    backup_deleted: "حذف بکاپ",
  },
} as const;
type Key = keyof typeof copy.en;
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
  const data = await res.json().catch(() => ({ error: "error" }));
  if (!res.ok) throw new Error(data.error || "error");
  return data as T;
}
function bytes(n: number) {
  return n >= 1073741824
    ? (n / 1073741824).toFixed(2) + " GiB"
    : n >= 1048576
      ? (n / 1048576).toFixed(1) + " MiB"
      : n >= 1024
        ? Math.round(n / 1024) + " KiB"
        : n + " B";
}
export default function Admin({
  lang,
  onClose,
  onExpired,
}: {
  lang: Lang;
  onClose: () => void;
  onExpired: () => void;
}) {
  const t = (k: Key) => copy[lang][k],
    fmt = (n: number) =>
      new Intl.NumberFormat(lang === "fa" ? "fa-IR" : "en").format(n),
    date = (n: number) =>
      new Date(n).toLocaleString(lang === "fa" ? "fa-IR" : "en");
  const [tab, setTab] = useState<Tab>("overview"),
    [overview, setOverview] = useState<Overview | null>(null),
    [users, setUsers] = useState<User[]>([]),
    [query, setQuery] = useState(""),
    [more, setMore] = useState(false),
    [invites, setInvites] = useState<Invitation[]>([]),
    [token, setToken] = useState(""),[inviteHours,setInviteHours]=useState(48),
    [copied, setCopied] = useState(false),
    [policy, setPolicy] = useState<Settings | null>(null),
    [backups, setBackups] = useState<BackupState | null>(null),
 [backupDraft,setBackupDraft]=useState<{intervalHours:number;keepCount:number}|null>(null),
    [audit, setAudit] = useState<Audit[]>([]),
    [busy, setBusy] = useState(false),
    [loading, setLoading] = useState(true),
    [error, setError] = useState(""),
    [notice, setNotice] = useState("");
  const [moderationReload,setModerationReload]=useState(0);
  const mounted = useRef(true),
    seq = useRef(0);
  const backupDirty=useRef(false);
  const close = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    mounted.current = true;
    close.current?.focus();
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("keydown", esc);
    return () => {
      mounted.current = false;
      window.removeEventListener("keydown", esc);
    };
  }, [onClose]);
  const showError = useCallback(
    (e: unknown) => {
      if (!mounted.current) return;
      const s = (e as Error).message;
      if (s === "unauthorized") {
        onExpired();
        return;
      }
      setError(s);
    },
    [onExpired],
  );
  const readOverview = useCallback(async () => {
    const v = await api<Overview>("admin/overview");
    if (mounted.current) {
      setOverview(v);
      setPolicy((p) => p ?? v.settings);
    }
    return v;
  }, []);
  const readBackups = useCallback(async () => {
    const v = await api<BackupState>("admin/backups");
    if (mounted.current){setBackups(v);if(!backupDirty.current)setBackupDraft({intervalHours:v.policy.intervalHours,keepCount:v.policy.keepCount});}
    return v;
  }, []);
  const load = useCallback(
    async (which: Tab, q = query) => {
      const requestId = ++seq.current;
      setLoading(true);
      setError("");
      setNotice("");
      try {
        if (which === "overview" || which === "policy") {
          await readOverview();
        } else if (which === "users") {
          const v = await api<User[]>("admin/users?q=" + encodeURIComponent(q));
          if (mounted.current && requestId === seq.current) {
            setUsers(v);
            setMore(v.length === 100);
          }
        } else if (which === "invites") {
          const v = await api<Invitation[]>("admin/invites");
          if (mounted.current && requestId === seq.current) setInvites(v);
        } else if (which === "backups") {
          await readBackups();
        } else if(which==="moderation"){setModerationReload(v=>v+1)} else if (which === "audit") {
          const v = await api<Audit[]>("admin/audit");
          if (mounted.current && requestId === seq.current) setAudit(v);
        }
      } catch (e) {
        if (requestId === seq.current) showError(e);
      } finally {
        if (mounted.current && requestId === seq.current) setLoading(false);
      }
    },
    [query, readOverview, readBackups, showError],
  );
  useEffect(() => {
    const timer = setTimeout(() => void load(tab), tab === "users" ? 180 : 0);
    return () => clearTimeout(timer);
  }, [tab, load]);
  useEffect(() => {
    if (tab !== "backups") return;
    const timer = setInterval(() => void readBackups().catch(showError), backups?.running?1500:15000);
    return () => clearInterval(timer);
  }, [tab, backups?.running, readBackups, showError]);
  useEffect(()=>{if(tab!=="overview")return;const timer=setInterval(()=>void readOverview().catch(showError),30000);return()=>clearInterval(timer);},[tab,readOverview,showError]);
  async function act(fn: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await fn();
    } catch (e) {
      showError(e);
    } finally {
      if (mounted.current) setBusy(false);
    }
  }
  async function userAction(
    u: User,
    action: "disable" | "enable" | "revoke_sessions",
  ) {
    if (
      !window.confirm(
        t(
          action === "disable"
            ? "confirmDisable"
            : action === "enable"
              ? "confirmEnable"
              : "confirmRevoke",
        ) +
          " @" +
          u.username,
      )
    )
      return;
    await act(async () => {
      await api("admin/users/" + encodeURIComponent(u.id) + "/action", {
        action,
      });
      await load("users");
    });
  }
  async function savePolicy(e: FormEvent) {
    e.preventDefault();
    if (!policy) return;
    const changed =
      policy.retentionDays > 0 &&
      policy.retentionDays !== overview?.settings.retentionDays;
    if (changed && !window.confirm(t("confirmRetention"))) return;
    await act(async () => {
      const v = await api<Settings>("admin/settings", {
        ...policy,
        confirmRetention: changed,
      });
      setPolicy(v);
      await readOverview();
      setNotice(t("saved"));
    });
  }
  const button = (
    label: Key,
    fn: () => void,
    Icon: typeof RefreshCw,
    cls = "secondary",
    disabled = false,
  ) => (
    <button
      type="button"
      className={cls}
      disabled={busy || disabled}
      onClick={fn}
    >
      {busy ? <LoaderCircle className="spin" size={16} /> : <Icon size={16} />}{" "}
      {t(label)}
    </button>
  );
  const tabs: [Tab, typeof Activity][] = [
    ["overview", Activity],
    ["users", Users],
    ["moderation",ShieldCheck],
    ["invites", MailPlus],
    ["policy", HardDrive],
    ["backups", Database],
    ["audit", ClipboardList],
  ];
  return (
    <div className="admin-overlay">
      <section
        className="admin-shell"
        role="dialog"
        aria-modal="true"
        aria-label={t("heading")}
      >
        <header className="admin-head">
          <div className="admin-mark">
            <ShieldCheck size={25} />
          </div>
          <div>
            <h2>{t("heading")}</h2>
            <p>{t("sub")}</p>
          </div>
          <button
            ref={close}
            className="icon"
            title={t("close")}
            aria-label={t("close")}
            onClick={onClose}
          >
            <X size={23} />
          </button>
        </header>
        <div className="admin-main">
          <nav className="admin-nav" aria-label={t("heading")}>
            {tabs.map(([v, I]) => (
              <button
                key={v}
                className={v === tab ? "admin-tab chosen" : "admin-tab"}
                onClick={() => {
                  setToken("");
                  setTab(v);
                }}
                aria-current={v === tab ? "page" : undefined}
              >
                <I size={18} />
                {t(v)}
              </button>
            ))}
          </nav>
          <div className="admin-content">
            <div className="admin-content-head">
              <h3>{t(tab)}</h3>
              {button(
                "refresh",
                () => void load(tab),
                RefreshCw,
                "secondary",
                loading,
              )}
            </div>
            {error && (
              <div className="error" role="alert">
                <AlertTriangle size={18} />
                {error in copy[lang] ? t(error as Key) : t("error")}
              </div>
            )}
            {notice && (
              <p className="profile-saved" role="status">
                <Check size={16} />
                {notice}
              </p>
            )}
            {loading && (
              <p className="loading center">
                <LoaderCircle className="spin" size={20} />
                {t("loading")}
              </p>
            )}
            {tab==="moderation"&&<ModerationPanel key={moderationReload} lang={lang}/>}
            {tab === "overview" && overview && (
              <>
                <div className="admin-stats">
                  {(
                    [
                      [t("usersCount"), fmt(overview.users), Users],
                      [t("disabled"), fmt(overview.disabled), UserX],
                      [t("sessions"), fmt(overview.sessions), Activity],
                      [t("chats"), fmt(overview.chats), MailPlus],
                      [t("messages"), fmt(overview.messages), ClipboardList],
                      [
                        t("attachments"),
                        bytes(overview.attachmentBytes),
                        HardDrive,
                      ],
                      [t("database"), bytes(overview.databaseBytes), Database],
                      [t("version"), overview.version, ShieldCheck],
                      [t("uptime"), (overview.uptimeSeconds/3600).toFixed(1), Activity],
                      [t("diskFree"), overview.freeDiskBytes==null?"—":bytes(overview.freeDiskBytes),HardDrive],
                      [t("memory"),bytes(overview.memoryBytes),Activity],
                      [t("sockets"),fmt(overview.connections),Users],
                      [t("runtimeTasks"),fmt(overview.goroutines),Activity],
                      [t("backupBytes"),bytes(overview.backupBytes),Database],

                    ] as [string, string, typeof Activity][]
                  ).map(([label, value, I]) => (
                    <div className="admin-stat" key={label}>
                      <I size={21} />
                      <small>{label}</small>
                      <strong dir="ltr">{value}</strong>
                    </div>
                  ))}
                </div>
                <HealthTrends lang={lang}/>
                <div className="admin-card">
                  <h4>{t("policy")}</h4>
                  <p>
                    {t("userQuota")}:{" "}
                    <b>{fmt(overview.settings.userQuotaMiB)}</b>
                  </p>
                  <p>
                    {t("serverQuota")}:{" "}
                    <b>{fmt(overview.settings.serverQuotaMiB)}</b>
                  </p>
                  <p>
                    {t("retention")}:{" "}
                    <b>{fmt(overview.settings.retentionDays)}</b>
                  </p>
                </div>
              </>
            )}
            {tab === "users" && (
              <>
                <div className="search">
                  <Search size={18} />
                  <input
                    aria-label={t("search")}
                    placeholder={t("search")}
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                  />
                </div>
                <div className="admin-list">
                  {users.map((u) => (
                    <div className="admin-row" key={u.id}>
                      <div className="admin-person">
                        <span className="admin-initial">
                          {Array.from(u.name)[0]?.toUpperCase()}
                        </span>
                        <div>
                          <b dir="auto">{u.name}</b>
                          <small dir="ltr">@{u.username}</small>
                        </div>
                      </div>
                      <div className="admin-meta">
                        <span
                          className={
                            u.disabledAt
                              ? "admin-badge danger-text"
                              : "admin-badge"
                          }
                        >
                          {t(
                            u.role === "owner"
                              ? "owner"
                              : u.disabledAt
                                ? "disabled"
                                : "active",
                          )}
                        </span>
                        <small>
                          {t("sessions")}: {fmt(u.sessions)} ·{" "}
                          {bytes(u.attachmentBytes)}
                        </small>
                      </div>
                      <UserQuotaControl lang={lang} user={u} onSaved={()=>void load("users")}/>
                      {u.role !== "owner" && (
                        <div className="admin-row-actions">
                          {button(
                            u.disabledAt ? "enable" : "disable",
                            () =>
                              void userAction(
                                u,
                                u.disabledAt ? "enable" : "disable",
                              ),
                            u.disabledAt ? UserCheck : UserX,
                            "secondary",
                          )}
                          {button(
                            "revokeSessions",
                            () => void userAction(u, "revoke_sessions"),
                            LogOut,
                            "secondary",
                            !u.sessions,
                          )}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
                {!loading && !users.length && (
                  <p className="muted">{t("empty")}</p>
                )}
                {more &&
                  button(
                    "more",
                    () =>
                      void act(async () => {
                        const v = await api<User[]>(
                          "admin/users?q=" +
                            encodeURIComponent(query) +
                            "&offset=" +
                            users.length,
                        );
                        setUsers((a) => [...a, ...v]);
                        setMore(v.length === 100);
                      }),
                    RefreshCw,
                  )}
              </>
            )}
            {tab === "invites" && (
              <>
                <div className="admin-card">
                  <label>{lang==="fa"?"مدت اعتبار":"Expiration"}<select value={inviteHours} onChange={e=>setInviteHours(Number(e.target.value))}>{[1,6,24,48,168].map(h=><option key={h} value={h}>{h} {lang==="fa"?"ساعت":"hours"}</option>)}</select></label>
                  {button(
                    "newInvite",
                    () =>
                      void act(async () => {
                        const v = await api<{ token: string }>("invites", {hours:inviteHours});
                        setToken(v.token);
                        setCopied(false);
                        await load("invites");
                      }),
                    MailPlus,
                    "primary",
                  )}
                  {token && (
                    <div className="token">
                      <input
                        readOnly
                        value={token}
                        dir="ltr"
                        aria-label={t("invites")}
                      />
                      <button
                        className="icon"
                        aria-label={t("copy")}
                        onClick={() =>
                          void navigator.clipboard
                            .writeText(token)
                            .then(() => setCopied(true))
                            .catch(showError)
                        }
                      >
                        {copied ? <Check size={18} /> : <Copy size={18} />}
                      </button>
                    </div>
                  )}
                </div>
                <div className="admin-list">
                  {invites.map((v) => (
                    <div className="admin-row" key={v.id}>
                      <div className="admin-meta">
                        <b className="admin-badge">{t(v.status)}</b>
                        <small>
                          {t("expires")}: {date(v.expiresAt * 1000)}
                        </small>
                      </div>
                      {v.usedBy && <span dir="ltr">@{v.usedBy}</span>}
                      {v.status !== "used" &&
                        button(
                          "revoke",
                          () => {
                            if (window.confirm(t("confirmInvite")))
                              void act(async () => {
                                await api(
                                  "admin/invites/" + v.id + "/revoke",
                                  {},
                                );
                                setToken("");
                                await load("invites");
                              });
                          },
                          X,
                        )}
                    </div>
                  ))}
                </div>
                {!loading && !invites.length && (
                  <p className="muted">{t("empty")}</p>
                )}
              </>
            )}
            {tab === "policy" && policy && overview && (
              <>
                <form className="form admin-card" onSubmit={savePolicy}>
                  <label>
                    {t("userQuota")}
                    <input
                      type="number"
                      min={12}
                      max={1048576}
                      required
                      value={policy.userQuotaMiB}
                      onChange={(e) =>
                        setPolicy({
                          ...policy,
                          userQuotaMiB: Number(e.target.value),
                        })
                      }
                    />
                  </label>
                  <label>
                    {t("serverQuota")}
                    <input
                      type="number"
                      min={policy.userQuotaMiB}
                      max={1048576}
                      required
                      value={policy.serverQuotaMiB}
                      onChange={(e) =>
                        setPolicy({
                          ...policy,
                          serverQuotaMiB: Number(e.target.value),
                        })
                      }
                    />
                  </label>
                  <p className="muted">{t("quotaHint")}</p>
                  <label>
                    {t("retention")}
                    <input
                      type="number"
                      min={0}
                      max={3650}
                      required
                      value={policy.retentionDays}
                      onChange={(e) =>
                        setPolicy({
                          ...policy,
                          retentionDays: Number(e.target.value),
                        })
                      }
                    />
                  </label>
                  <p className="muted">{t("retentionHint")}</p>
                  <button className="primary" type="submit" disabled={busy}>
                    {busy ? (
                      <LoaderCircle className="spin" size={18} />
                    ) : (
                      <Check size={18} />
                    )}{" "}
                    {t("save")}
                  </button>
                </form>
                <div className="admin-card">
                  <p>
                    {t("eligible")}: <b>{fmt(overview.eligible)}</b>
                  </p>
                  {button(
                    "applyRetention",
                    () => {
                      if (window.confirm(t("confirmPurge")))
                        void act(async () => {
                          const v = await api<{ purged: number }>(
                            "admin/retention",
                            { confirm: true },
                          );
                          await readOverview();
                          setNotice(fmt(v.purged) + " " + t("purged"));
                        });
                    },
                    Trash2,
                    "danger",
                    !overview.settings.retentionDays || !overview.eligible,
                  )}
                </div>
              </>
            )}
            {tab === "backups" && (
              <>
                <div className="admin-card">
                  <p>{t("backupHint")}</p>
                  {backupDraft&&backups&&<form className="form" onSubmit={e=>{e.preventDefault();void act(async()=>{await api("admin/backup-policy",backupDraft);backupDirty.current=false;await readBackups();setNotice(t("saved"));});}}>
                    <h4>{t("automaticBackups")}</h4>
                    <label>{t("backupInterval")}<select value={backupDraft.intervalHours} onChange={e=>{backupDirty.current=true;setBackupDraft({...backupDraft,intervalHours:Number(e.target.value)});}}>{[0,6,12,24,48,168].map(h=><option key={h} value={h}>{h|| (lang==="fa"?"غیرفعال":"Disabled")}</option>)}</select></label>
                    <label>{t("backupKeep")}<input type="number" min={1} max={10} value={backupDraft.keepCount} onChange={e=>{backupDirty.current=true;setBackupDraft({...backupDraft,keepCount:Number(e.target.value)});}} required/></label>
                    <small>{t("automaticHint")}</small>
                    <small>{t("nextBackup")}: {backups.policy.nextDue?date(backups.policy.nextDue*1000):"—"}</small>
                    <small>{t("lastBackup")}: {backups.policy.lastSuccess?date(backups.policy.lastSuccess*1000):"—"}</small>
                    <small>{t("lastAttempt")}: {backups.policy.lastAttempt?date(backups.policy.lastAttempt*1000):"—"}</small>
                    {!!backups.policy.lastError&&<p className="error">{t(backups.policy.lastError==="backup_prune_failed"?"backup_prune_failed":"backup_failed")}</p>}
                    <button className="primary" type="submit" disabled={busy||backups.running}>{t("save")}</button>
                  </form>}

                  {button(
                    "createBackup",
                    () =>
                      void act(async () => {
                        await api("admin/backups", {});
                        await readBackups();
                      }),
                    Database,
                    "primary",
                    !!backups?.running ||
                      !!(backups && backups.manualCount >= backups.limit),
                  )}
                  {backups?.running && (
                    <p className="loading">
                      <LoaderCircle className="spin" size={17} />
                      {t("backupRunning")}
                    </p>
                  )}
                  {backups?.error && (
                    <p role="alert" className="error">
                      {t("backup_failed")}
                    </p>
                  )}
                  <small>
                    {t("backupLimit")}: {backups?.manualCount ?? 0}/
                    {backups?.limit ?? 10}
                  </small>
                </div>
                <div className="admin-list">
                  {backups?.items.map((b) => (
                    <div key={b.name} className="admin-row">
                      <div className="admin-meta">
                        <b dir="ltr">{b.name}</b>
                        <small>
                          {date(b.createdAt)} · {bytes(b.size)} · {t(b.automatic?"automatic":"manual")}
                        </small>
                      </div>
                      {button("verifyBackup",()=>void act(async()=>{await api("admin/backups/"+encodeURIComponent(b.name)+"/verify",{});setNotice(t("backupVerified"));}),ShieldCheck,"secondary",!!backups?.running)}
                      {button("dryRunBackup",()=>{if(window.confirm(lang==="fa"?"بازیابی را فقط در یک دیتابیس موقت جداگانه آزمایش کنیم؟ اطلاعات فعلی تغییر نمی‌کند.":"Rehearse this restore on an isolated temporary database only? Live data will not change."))void act(async()=>{const v=await api<{users:number;chats:number;messages:number;heldScheduled:number}>("admin/backups/"+encodeURIComponent(b.name)+"/dry-run",{confirm:true});setNotice(t("dryRunVerified")+" · "+fmt(v.users)+" "+t("usersCount")+" · "+fmt(v.chats)+" "+t("chats")+" · "+fmt(v.messages)+" "+t("messages")+" · "+fmt(v.heldScheduled)+" "+(lang==="fa"?"پیش‌نویس متوقف":"held schedules"));});},ShieldCheck,"secondary",!!backups?.running)}

                      {button(
                        "deleteBackup",
                        () => {
                          if (
                            window.confirm(t("confirmBackup") + "\n" + b.name)
                          )
                            void act(async () => {
                              await api(
                                "admin/backups/" +
                                  encodeURIComponent(b.name) +
                                  "/delete",
                                { confirm: true },
                              );
                              await readBackups();
                            });
                        },
                        Trash2,
                        "danger",
                        !!backups?.running,
                      )}
                    </div>
                  ))}
                </div>
                <div className="admin-card">
                  <h4>{t("restore")}</h4>
                  <p>{t("restoreHint")}</p>
                  <code dir="ltr">
                    gochat verify-backup --from snapshot.sqlite
                  </code>
                  <code dir="ltr">gochat restore-dry-run --from snapshot.sqlite</code>
                  <code dir="ltr">
                    gochat restore --from snapshot.sqlite --confirm
                  </code>
                  <h4>{t("rollback")}</h4><p>{t("rollbackHint")}</p>
                  <code dir="ltr">sudo /usr/local/lib/gochat/gochat rollback</code>
                </div>
              </>
            )}
            {tab === "audit" && (
              <>
                <p className="muted">{t("auditHint")}</p>
                <div className="admin-list">
                  {audit.map((e) => (
                    <div key={e.id} className="admin-row">
                      <div className="admin-meta">
                        <b>
                          {e.action in copy[lang]
                            ? t(e.action as Key)
                            : e.action}
                        </b>
                        <small>
                          {t("actor")}: {e.actor} · {date(e.createdAt)}
                        </small>
                      </div>
                      {e.target && (
                        <span className="admin-target" dir="auto">
                          {e.target}
                        </span>
                      )}
                    </div>
                  ))}
                </div>
                {!loading && !audit.length && (
                  <p className="muted">{t("empty")}</p>
                )}
              </>
            )}
          </div>
        </div>
      </section>
    </div>
  );
}
