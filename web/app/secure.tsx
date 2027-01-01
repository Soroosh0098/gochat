"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Check,
  Copy,
  Download,
  FileText,
  KeyRound,
  LoaderCircle,
  LockKeyhole,
  RefreshCw,
  ShieldCheck,
  ShieldAlert,
  X,
  Trash2,
} from "lucide-react";
import {
  type Device,
  type Directory,
  type LocalDevice,
  type SecureMetadata,
  type ClearMessage,
  readDevice,
  createLocalDevice,
  registerLocal,
  removeDevice,
  ownDevices,
  chatDirectory,
  readPins,
  pinDevice,
  unpinDevice,
  revokeDevice,
  isTrusted,
  normalizeFingerprint,
  decryptMessage,
} from "./crypto-client";
type Lang = "en" | "fa";
const labels = {
  en: {
    title: "Encrypted devices",
    chatTitle: "Verify chat devices",
    desc: "New encrypted chats use this device's keys. Verify fingerprints with the other person through an independent channel before sending.",
    own: "My devices",
    roster: "Chat recipient devices",
    setup: "Create keys on this device",
    register: "Register this device",
    label: "Device name",
    current: "This browser",
    verified: "Verified",
    unverified: "Not verified",
    revoked: "Revoked / not a current recipient",
    copy: "Copy fingerprint",
    copied: "Copied",
    verify: "Verify fingerprint",
    verifyInput: "Fingerprint confirmed independently",
    verifyHint:
      "Enter the fingerprint shown on the other person's actual device, not the value from this server.",
    forget: "Forget verification",
    revoke: "Revoke device",
    confirmRevoke:
      "Revoke this device? It will not receive new encrypted messages.",
    reset: "Replace this browser's keys",
    confirmReset:
      "Old messages addressed only to these local private keys will no longer be readable here. Revoke them and replace the keys?",
    refresh: "Refresh",
    close: "Close",
    empty: "No devices registered yet",
    missing: "Members without an active device",
    load: "Loading encryption keys",
    unverified_devices: "Verify every active recipient device first.",
    device_roster_changed:
      "One or more recipients lack verified active devices, or membership changed. Refresh devices and try again.",
    unverified_sender: "Verify the sender device to read this message.",
    not_for_device: "This message was not encrypted for this device.",
    invalid_device: "Invalid device key.",
    device_limit:
      "Device limit reached (four active devices). Revoke an unused device.",
    device_conflict:
      "This device is revoked or its recorded keys have changed. Replace local keys if needed.",
    crypto_storage_unavailable: "Secure local key storage is unavailable.",
    crypto_unavailable: "Encryption is unavailable in this browser.",
    crypto_invalid: "The encrypted message failed authentication.",
    fingerprint_mismatch: "Fingerprint did not match.",
    secure_file_too_large: "Encrypted files are limited to 6 MiB.",
    decrypt: "Open encrypted message",
    locked: "Encrypted message",
    decrypting: "Decrypting on this device",
    download: "Download decrypted file",
    error: "Encryption operation failed",
    notice:
      "Private keys stay in this browser. Losing or deleting them can make old messages unreadable. A new device must be independently verified; this preview is not a Signal-grade ratchet and is not independently audited.",
  },
  fa: {
    title: "دستگاه‌های رمزنگاری",
    chatTitle: "تأیید دستگاه‌های گفتگو",
    desc: "گفتگوهای رمز‌شده جدید از کلیدهای همین دستگاه استفاده می‌کنند. قبل از ارسال، اثرانگشت را با دستگاه طرف مقابل از راهی مستقل تطبیق دهید.",
    own: "دستگاه‌های من",
    roster: "دستگاه‌های گیرنده",
    setup: "ساخت کلید در این دستگاه",
    register: "ثبت این دستگاه",
    label: "نام دستگاه",
    current: "این مرورگر",
    verified: "تأییدشده",
    unverified: "تأییدنشده",
    revoked: "لغوشده / گیرنده فعلی نیست",
    copy: "کپی اثرانگشت",
    copied: "کپی شد",
    verify: "تأیید اثرانگشت",
    verifyInput: "اثرانگشت تأییدشده از راه مستقل",
    verifyHint:
      "اثرانگشت دستگاه واقعی طرف مقابل را وارد کنید، نه صرفاً مقداری که سرور نمایش می‌دهد.",
    forget: "لغو تأیید",
    revoke: "لغو دستگاه",
    confirmRevoke:
      "دستگاه لغو شود؟ پیام‌های رمز‌شده جدید را دریافت نخواهد کرد.",
    reset: "جایگزینی کلیدهای این مرورگر",
    confirmReset:
      "پیام‌های قبلی که فقط با این کلیدها قابل خواندن بودند، دیگر اینجا قابل خواندن نخواهند بود. کلیدها لغو و جایگزین شوند؟",
    refresh: "به‌روزرسانی",
    close: "بستن",
    empty: "هنوز دستگاهی ثبت نشده",
    missing: "اعضای بدون دستگاه فعال",
    load: "در حال بارگذاری کلیدها",
    unverified_devices: "ابتدا همه دستگاه‌های فعال گیرنده را تأیید کنید.",
    device_roster_changed:
      "یک یا چند عضو دستگاه فعال و تأییدشده ندارند یا اعضا تغییر کرده‌اند؛ دستگاه‌ها را به‌روزرسانی کنید.",
    unverified_sender: "برای خواندن این پیام، دستگاه فرستنده را تأیید کنید.",
    not_for_device: "این پیام برای این دستگاه رمز نشده است.",
    invalid_device: "کلید دستگاه نامعتبر است.",
    device_limit:
      "سقف چهار دستگاه فعال رسیده است؛ یک دستگاه غیرضروری را لغو کنید.",
    device_conflict:
      "این دستگاه لغو شده یا کلیدهای ثبت‌شده تغییر کرده‌اند؛ در صورت نیاز کلید محلی را جایگزین کنید.",
    crypto_storage_unavailable: "حافظهٔ امن محلی کلید در دسترس نیست.",
    crypto_unavailable: "رمزنگاری در این مرورگر در دسترس نیست.",
    crypto_invalid: "اعتبارسنجی پیام رمز‌شده ناموفق بود.",
    fingerprint_mismatch: "اثرانگشت مطابقت ندارد.",
    secure_file_too_large: "حداکثر حجم فایل رمز‌شده ۶ مگابایت است.",
    decrypt: "باز کردن پیام رمز‌شده",
    locked: "پیام رمز‌شده",
    decrypting: "در حال رمزگشایی روی این دستگاه",
    download: "دانلود فایل رمزگشایی‌شده",
    error: "عملیات رمزنگاری ناموفق بود",
    notice:
      "کلیدهای خصوصی در همین مرورگر می‌مانند. حذف یا گم شدن آن‌ها ممکن است پیام‌های قبلی را غیرقابل‌خواندن کند. دستگاه جدید باید مستقل تأیید شود. این پیش‌نمایش، پروتکل چرخش کلید Signal یا ممیزی امنیتی مستقل ندارد.",
  },
} as const;
type Key = keyof typeof labels.en;
type Pins = Record<string, string>;
export function cryptoError(lang: Lang, key: string) {
  return key in labels[lang] ? labels[lang][key as Key] : labels[lang].error;
}

export function useDeviceCrypto(account: string, chat: string) {
  const [local, setLocal] = useState<LocalDevice | null>(null),
    [own, setOwn] = useState<Device[]>([]),
    [directoryState, setDirectory] = useState<{account: string; chat: string; value: Directory} | null>(null),
    [pins, setPins] = useState<Pins>({}),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const current = useRef({ account, chat });
  current.current = { account, chat };
  const directory = directoryState?.account === account && directoryState.chat === chat ? directoryState.value : null;
  const refresh = useCallback(async () => {
    if (!account) return;
    try {
      const [key, trust, registered] = await Promise.all([
        readDevice(account),
        readPins(account),
        ownDevices(),
      ]);
      if (current.current.account !== account) return;
      setLocal(key);
      setPins(trust);
      setOwn(registered);
      if (chat) {
        const d = await chatDirectory(chat);
        if (
          current.current.account === account &&
          current.current.chat === chat
        )
          setDirectory({account, chat, value: d});
      }
    } catch (e) {
      if (current.current.account === account) setError((e as Error).message);
    }
  }, [account, chat]);
  useEffect(() => {
    setLocal(null);
    setOwn([]);
    setPins({});
    setError("");
    setDirectory(null);
  }, [account]);
  useEffect(() => {
    setDirectory(null);
    if (account) void refresh();
  }, [account, chat, refresh]);
  async function setup(label: string) {
    if (!account || busy) return;
    setBusy(true);
    setError("");
    try {
      const key = await createLocalDevice(account, label.trim() || "Browser");
      if (current.current.account !== account) return;
      await registerLocal(key);
      await refresh();
    } catch (e) {
      if (current.current.account === account) setError((e as Error).message);
    } finally {
      if (current.current.account === account) setBusy(false);
    }
  }
  async function verify(d: Device, phrase: string) {
    if (normalizeFingerprint(phrase) !== normalizeFingerprint(d.fingerprint)) {
      setError("fingerprint_mismatch");
      return false;
    }
    try {
      await pinDevice(account, d);
      if (current.current.account === account) {
        setPins(await readPins(account));
        setError("");
      }
      return true;
    } catch (e) {
      setError((e as Error).message);
      return false;
    }
  }
  async function forget(d: Device) {
    try {
      await unpinDevice(account, d.id);
      if (current.current.account === account) setPins(await readPins(account));
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function revoke(d: Device) {
    setBusy(true);
    setError("");
    try {
      await revokeDevice(d.id);
      await refresh();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function replace(label: string) {
    if (!local || busy) return;
    setBusy(true);
    setError("");
    try {
      const registered = own.find((d) => d.id === local.id);
      if (registered?.active) await revokeDevice(local.id);
      await removeDevice(account);
      const key = await createLocalDevice(account, label.trim() || "Browser");
      await registerLocal(key);
      await refresh();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return {
    local,
    own,
    directory,
    pins,
    busy,
    error,
    refresh,
    setup,
    verify,
    forget,
    revoke,
    replace,
  };
}
export type CryptoState = ReturnType<typeof useDeviceCrypto>;

export function CryptoPanel({
  lang,
  crypto,
  chat,
  onClose,
}: {
  lang: Lang;
  crypto: CryptoState;
  chat: boolean;
  onClose: () => void;
}) {
  const t = (k: Key) => labels[lang][k],
    [label, setLabel] = useState("Browser"),
    [verifyID, setVerifyID] = useState(""),
    [phrase, setPhrase] = useState(""),
    [copied, setCopied] = useState("");
  const ownCurrent = crypto.own.find((d) => d.id === crypto.local?.id);
  useEffect(() => {
    void crypto.refresh();
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const devices = chat ? crypto.directory?.devices || [] : crypto.own;
  const missing = chat
    ? crypto.directory?.members.filter(
        (m) => !devices.some((d) => d.active && d.userId === m.id),
      ) || []
    : [];
  return (
    <div className="overlay secure-overlay">
      <section
        className="dialog secure-dialog"
        role="dialog"
        aria-modal="true"
        aria-label={t(chat ? "chatTitle" : "title")}
      >
        <header className="dialog-head">
          <div>
            <p className="eyebrow">
              <LockKeyhole size={15} /> GOCHAT E2EE
            </p>
            <h2>{t(chat ? "chatTitle" : "title")}</h2>
          </div>
          <button
            className="icon"
            title={t("close")}
            aria-label={t("close")}
            onClick={onClose}
          >
            <X size={22} />
          </button>
        </header>
        <div className="form">
          <p className="muted">{t("desc")}</p>
          <div className="security-notice">
            <ShieldAlert size={19} />
            <span>{t("notice")}</span>
          </div>
          {crypto.error && (
            <div className="error" role="alert">
              {cryptoError(lang, crypto.error)}
            </div>
          )}
          {(!crypto.local || !ownCurrent || !ownCurrent.active) && (
            <div className="admin-card">
              {!crypto.local ? (
                <label>
                  {t("label")}
                  <input
                    value={label}
                    maxLength={60}
                    onChange={(e) => setLabel(e.target.value)}
                  />
                </label>
              ) : null}
              <button
                className="primary"
                disabled={crypto.busy}
                onClick={() => {
                  if (crypto.local && ownCurrent && !ownCurrent.active) {
                    if (window.confirm(t("confirmReset")))
                      void crypto.replace(label);
                  } else void crypto.setup(label);
                }}
              >
                {crypto.busy ? (
                  <LoaderCircle className="spin" size={18} />
                ) : (
                  <KeyRound size={18} />
                )}{" "}
                {t(
                  !crypto.local
                    ? "setup"
                    : ownCurrent && !ownCurrent.active
                      ? "reset"
                      : "register",
                )}
              </button>
            </div>
          )}
          {crypto.local && (
            <div className="admin-card">
              <b>{t("current")}</b>
              <span dir="auto">{crypto.local.label}</span>
              <code dir="ltr" className="fingerprint" data-current-fingerprint>
                {crypto.local.fingerprint}
              </code>
              <button
                className="secondary"
                onClick={() =>
                  void navigator.clipboard
                    .writeText(crypto.local!.fingerprint)
                    .then(() => setCopied(crypto.local!.id))
                    .catch(() => {})
                }
              >
                {copied === crypto.local.id ? (
                  <Check size={17} />
                ) : (
                  <Copy size={17} />
                )}{" "}
                {t(copied === crypto.local.id ? "copied" : "copy")}
              </button>
            </div>
          )}
          <div className="admin-content-head">
            <b>{t(chat ? "roster" : "own")}</b>
            <button className="secondary" onClick={() => void crypto.refresh()}>
              <RefreshCw size={17} />
              {t("refresh")}
            </button>
          </div>
          {missing.length > 0 && (
            <div className="error">
              <AlertTriangleFallback />
              {t("missing")}: {missing.map((x) => x.name).join("، ")}
            </div>
          )}
          {!devices.length && <p className="muted">{t("empty")}</p>}
          {devices.map((d) => {
            const verified = isTrusted(d, crypto.local, crypto.pins),
              my =
                d.userId === ownCurrent?.userId ||
                crypto.own.some((x) => x.id === d.id);
            return (
              <article
                className="admin-card crypto-device"
                key={d.id}
                data-device={d.id}
              >
                <div className="admin-content-head">
                  <div>
                    <b dir="auto">{d.name}</b>
                    <small dir="auto" className="muted">
                      {" "}
                      · {d.label}
                    </small>
                  </div>
                  <span className="admin-badge">
                    {t(
                      !d.active
                        ? "revoked"
                        : verified
                          ? "verified"
                          : "unverified",
                    )}
                  </span>
                </div>
                <code dir="ltr" className="fingerprint">
                  {d.fingerprint}
                </code>
                <div className="row wrap-actions">
                  <button
                    className="secondary"
                    onClick={() =>
                      void navigator.clipboard
                        .writeText(d.fingerprint)
                        .then(() => setCopied(d.id))
                        .catch(() => {})
                    }
                  >
                    {copied === d.id ? <Check size={16} /> : <Copy size={16} />}{" "}
                    {t(copied === d.id ? "copied" : "copy")}
                  </button>
                  {chat && d.id !== crypto.local?.id && !verified && (
                    <button
                      className="secondary"
                      onClick={() => {
                        setVerifyID(d.id);
                        setPhrase("");
                      }}
                    >
                      <ShieldCheck size={16} />
                      {t("verify")}
                    </button>
                  )}
                  {chat && d.id !== crypto.local?.id && verified && (
                    <button
                      className="secondary"
                      onClick={() => void crypto.forget(d)}
                    >
                      {t("forget")}
                    </button>
                  )}
                  {my && d.active && !chat && (
                    <button
                      className="danger"
                      disabled={crypto.busy}
                      onClick={() => {
                        if (window.confirm(t("confirmRevoke")))
                          void crypto.revoke(d);
                      }}
                    >
                      <Trash2 size={16} />
                      {t("revoke")}
                    </button>
                  )}
                </div>
                {verifyID === d.id && (
                  <form
                    className="form"
                    onSubmit={async (e) => {
                      e.preventDefault();
                      if (await crypto.verify(d, phrase)) {
                        setVerifyID("");
                        setPhrase("");
                      }
                    }}
                  >
                    <p className="muted">{t("verifyHint")}</p>
                    <label>
                      {t("verifyInput")}
                      <input
                        dir="ltr"
                        value={phrase}
                        onChange={(e) => setPhrase(e.target.value)}
                        required
                      />
                    </label>
                    <button className="primary" disabled={!phrase.trim()}>
                      <ShieldCheck size={18} />
                      {t("verify")}
                    </button>
                  </form>
                )}
              </article>
            );
          })}
        </div>
      </section>
    </div>
  );
}
function AlertTriangleFallback() {
  return <ShieldAlert size={18} />;
}
let decryptQueue: Promise<unknown> = Promise.resolve();
function sequential<T>(work: () => Promise<T>) {
  const p = decryptQueue.catch(() => {}).then(work);
  decryptQueue = p.catch(() => {});
  return p;
}
function safeFileName(s: string) {
  return (
    s
      .replace(/[/\\]/g, "_")
      .replace(/[\p{C}]/gu, "")
      .trim()
      .slice(0, 160) || "attachment"
  );
}
function ClearMedia({
  lang,
  file,
}: {
  lang: Lang;
  file: NonNullable<ClearMessage["file"]>;
}) {
  const [url, setURL] = useState("");
  const mime = file.mime.toLowerCase().split(";")[0];
  const image = ["image/png", "image/jpeg", "image/gif", "image/webp"].includes(
    mime,
  );
  const voice =
    file.kind === "voice" &&
    [
      "audio/webm",
      "audio/ogg",
      "audio/mp4",
      "audio/wav",
      "audio/x-wav",
      "audio/mpeg",
    ].includes(mime);
  useEffect(() => {
    const b = new Blob([file.data as Uint8Array<ArrayBuffer>], {
      type: image || voice ? mime : "application/octet-stream",
    });
    const u = URL.createObjectURL(b);
    setURL(u);
    return () => URL.revokeObjectURL(u);
  }, [file, image, voice, mime]);
  const name = safeFileName(file.name);
  return (
    <div className="media-attachment">
      {url && image && <img src={url} alt={name} />}
      {url && voice && (
        <audio controls preload="metadata" src={url} aria-label={name} />
      )}
      {url && (
        <a
          className="file-card"
          href={url}
          download={name}
          title={labels[lang].download}
        >
          <span className="file-icon">
            <FileText size={19} />
          </span>
          <span className="file-info">
            <b dir="auto">{name}</b>
            <small>{(file.size / 1024).toFixed(1)} KB</small>
          </span>
          <Download size={18} />
        </a>
      )}
    </div>
  );
}
export function SecureContent({
  lang,
  chat,
  meta,
  crypto,
  onVerify,
}: {
  lang: Lang;
  chat: string;
  meta: SecureMetadata;
  crypto: CryptoState;
  onVerify: () => void;
}) {
  const t = (k: Key) => labels[lang][k],
    [clear, setClear] = useState<ClearMessage | null>(null),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [requested, setRequested] = useState(false),
    [visible, setVisible] = useState(false);
  const placeholder = useRef<HTMLDivElement>(null);
  const sender = crypto.directory?.devices.find(
    (d) => d.id === meta.senderDeviceId,
  );
  const trusted = !!sender && isTrusted(sender, crypto.local, crypto.pins),
    small = (meta.encryptedBytes || 0) <= 96 * 1024;
  useEffect(() => {
    if (!small || visible || !placeholder.current) return;
    if (!window.IntersectionObserver) { setVisible(true); return; }
    const node = placeholder.current;
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) {
        setVisible(true);
        observer.disconnect();
      }
    }, { root: node.closest(".message-scroll"), rootMargin: "180px" });
    observer.observe(node);
    return () => observer.disconnect();
  }, [small, visible]);
  useEffect(() => {
    let alive = true;
    const controller = new AbortController();
    setClear(null);
    setError("");
    setBusy(false);
    if (!crypto.local || !sender || !trusted || !(requested || (small && visible))) return;
    const local = crypto.local,
      pins = crypto.pins;
    setBusy(true);
    sequential(() =>
      alive
        ? decryptMessage(local, chat, meta, sender, pins, controller.signal)
        : Promise.reject(new Error("cancelled")),
    )
      .then((v) => {
        if (alive) setClear(v);
      })
      .catch((e) => {
        if (alive) setError((e as Error).message);
      })
      .finally(() => {
        if (alive) setBusy(false);
      });
    return () => {
      alive = false;
      controller.abort();
    };
  }, [
    meta.id,
    meta.encryptedBytes,
    crypto.local?.id,
    sender?.fingerprint,
    trusted,
    requested,
    visible,
    chat,
  ]); // eslint-disable-line react-hooks/exhaustive-deps
  if (clear)
    return (
      <>
        {clear.body && (
          <p dir="auto" className="secure-clear">
            {clear.body}
          </p>
        )}
        {clear.file && <ClearMedia lang={lang} file={clear.file} />}
      </>
    );
  if (busy)
    return (
      <div className="secure-locked">
        <LoaderCircle className="spin" size={17} />
        {t("decrypting")}
      </div>
    );
  return (
    <div className="secure-locked" ref={placeholder}>
      <LockKeyhole size={17} />
      <div>
        <b>{t("locked")}</b>
        {error && <small>{cryptoError(lang, error)}</small>}
      </div>
      {!trusted || !crypto.local ? (
        <button className="small-action" onClick={onVerify}>
          {t("verify")}
        </button>
      ) : !requested && (!small || !visible) ? (
        <button className="small-action" onClick={() => setRequested(true)}>
          {t("decrypt")}
        </button>
      ) : null}
    </div>
  );
}
