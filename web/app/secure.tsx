"use client";
import { MyDeviceQR, DeviceQRScanner } from "./device-qr";
import { ResumableDownload } from "./download";
import { downloadRecovery, strongRecoveryPassphrase } from "./key-recovery";
import { useCallback, useEffect, useRef, useState } from "react";
import { MediaViewer, safeDecryptedMime } from "./attachments";
import {
  Check,
  Copy,
  Download,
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
  type Pins,
  type LocalDevice,
  type SecureMetadata,
  type ClearMessage,
  readDevice,
  createLocalDevice,
  registerLocal,
  generateLocalDevice,
  storeReplacementDevice,
  restoreLocalDevice,
  renameDevice,
  ownDevices,
  chatDirectory,
  readPins,
  pinDevice,
  unpinDevice,
  revokeDevice,
  isTrusted,
  independentlyVerified,
  trustFirstContacts,
  normalizeFingerprint,
  decryptMessage,
} from "./crypto-client";
type Lang = "en" | "fa";
const labels = {
  en: {
    title: "Encrypted devices",
    recoveryOptIn: "Create a password-protected recovery file",
    recoveryHint: "Optional, only when generating new keys. Use a separate, strong passphrase of at least 14 characters. The encrypted file stays on this device and is never uploaded. Losing the passphrase means the file cannot be unlocked.",
    recoveryPassphraseLabel: "Recovery passphrase",
    recoveryRepeat: "Repeat recovery passphrase",
    recoverySeparate: "Use a recovery passphrase different from your account password.",
    recoveryExport: "Download recovery file",
    recoveryExportHint: "Keep the encrypted file somewhere safe, separate from its passphrase. Anyone with both can act as this cryptographic device.",
    recoveryUnavailable: "These existing private keys cannot be exported. You may opt into recovery when creating or replacing keys; replacement does not recover old messages.",
    recoveryRestoreTitle: "Restore a recovery file",
    recoveryRestorePassphrase: "Passphrase for the recovery file",
    recoveryPending: "Register this device before downloading its recovery file.",
    recoveryFile: "Local encrypted recovery file",
    recoveryRestore: "Restore this device identity",
    recoveryRestoreHint: "Use only if you control the old device or it is lost. Both copies have the same cryptographic identity and cannot be revoked separately. The original account, address and active registered keys must match.",
    recoveryConfirm: "I understand this restores the same device identity.",
    recovery_invalid: "Invalid or unsupported recovery file.",
    recovery_unlock_failed: "Could not unlock this file. Check the passphrase, account and server address.",
    recovery_passphrase: "Use a recovery passphrase of at least 14 characters.",
    recovery_device_present: "This browser already has keys for this account. They were not overwritten.",
    recovery_device_mismatch: "The backup does not match an active registered device on this account.",
    recovery_legacy_pin: "This older verification did not bind the account identity. Compare the fingerprint independently again.",
    fingerprintHidden: "Unverified fingerprint is not displayed here. Obtain it from the actual other device.",
    verifyConfirmed: "I compared the fingerprint with the person's actual device through an independent trusted channel.",

    chatTitle: "Verify chat devices",
    desc: "New default encrypted chats work automatically with a contact’s first-seen devices. Verification is optional unless a device changes, is added later, or you use strict verification. Scan a trusted QR code or compare fingerprints.",
    firstContact: "First contact · identity not verified",
    own: "My devices",
    roster: "Chat recipient devices",
    setup: "Create keys on this device",
    quickSetup: "Enable encrypted messaging",
    quickSetupHint: "Confirm your account password once to enable encrypted messaging on this browser. Your password and private keys are never shared with contacts.",
    setupAdvanced: "Advanced device and recovery options",
    otherOwnHint: "Your account has another active browser or device. Verify it from that device, or remove it if you no longer use it. This prevents a new device from silently receiving your messages.",
    manageOwn: "Manage my devices",
    missingHint: "Ask these contacts to open GoChat and sign in or enable encrypted messaging. No message is sent unencrypted while waiting.",
    register: "Register this device",
    label: "Device name",
    password: "Confirm account password",
    password_required: "Your account password is required for key changes.",
    invalid_credentials: "The account password is incorrect.",
    try_again: "Too many attempts. Wait briefly and try again.",
    rename: "Rename device",
    cancel: "Cancel",
    created: "Registered",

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
      "Private keys stay in this browser; optional encrypted recovery is only for newly generated keys. Verify devices independently. This preview has no forward secrecy or post-compromise security and is not independently audited.",
  },
  fa: {
    title: "دستگاه‌های رمزنگاری",
    recoveryOptIn: "ساخت فایل بازیابی رمز‌شده با گذرواژه",
    recoveryHint: "اختیاری و فقط هنگام تولید کلید جدید. از یک گذرواژهٔ مستقل و قوی با حداقل ۱۴ نویسه استفاده کنید. فایل رمز‌شده فقط روی دستگاه شماست و به سرور ارسال نمی‌شود. بدون گذرواژه، باز کردن فایل ممکن نیست.",
    recoveryPassphraseLabel: "گذرواژهٔ بازیابی",
    recoveryRepeat: "تکرار گذرواژهٔ بازیابی",
    recoverySeparate: "گذرواژهٔ بازیابی باید با رمز حساب متفاوت باشد.",
    recoveryExport: "دانلود فایل بازیابی",
    recoveryExportHint: "فایل رمز‌شده را در محل امنی جدا از گذرواژه نگه دارید. هرکس هردو را داشته باشد می‌تواند به‌جای این دستگاه رمزنگاری عمل کند.",
    recoveryUnavailable: "کلیدهای خصوصی موجود قابل استخراج نیستند. هنگام ساخت یا جایگزینی کلید می‌توانید بازیابی اختیاری را فعال کنید؛ جایگزینی، پیام‌های قدیمی را بازیابی نمی‌کند.",
    recoveryRestoreTitle: "بازیابی از فایل رمز‌شده",
    recoveryRestorePassphrase: "گذرواژهٔ فایل بازیابی",
    recoveryPending: "برای دانلود فایل بازیابی، ابتدا این دستگاه را ثبت کنید.",
    recoveryFile: "فایل بازیابی رمز‌شدهٔ محلی",
    recoveryRestore: "بازیابی هویت همین دستگاه",
    recoveryRestoreHint: "فقط اگر دستگاه قبلی گم شده یا تحت کنترل شماست بازیابی کنید. هردو نسخه هویت رمزنگاری یکسان دارند و جداگانه قابل لغو نیستند. حساب، آدرس سرور و کلیدهای ثبت‌شدهٔ فعال باید مطابقت داشته باشند.",
    recoveryConfirm: "می‌دانم این کار همان هویت دستگاه قبلی را بازیابی می‌کند.",
    recovery_invalid: "فایل بازیابی نامعتبر یا پشتیبانی‌نشده است.",
    recovery_unlock_failed: "باز کردن فایل ممکن نشد. گذرواژه، حساب و نشانی سرور را بررسی کنید.",
    recovery_passphrase: "گذرواژهٔ بازیابی باید حداقل ۱۴ نویسه باشد.",
    recovery_device_present: "در این مرورگر کلیدهای این حساب موجود است؛ تغییری نکرد.",
    recovery_device_mismatch: "فایل با دستگاه فعال ثبت‌شده در این حساب مطابقت ندارد.",
    recovery_legacy_pin: "تأیید قبلی هویت حساب را ثبت نکرده است. اثرانگشت را دوباره از راه مستقل تطبیق دهید.",
    fingerprintHidden: "اثرانگشت تأییدنشده اینجا نمایش داده نمی‌شود؛ آن را از دستگاه واقعی طرف مقابل بگیرید.",
    verifyConfirmed: "اثرانگشت را با دستگاه واقعی طرف مقابل از راهی مستقل و مورد اعتماد مقایسه کردم.",

    chatTitle: "تأیید دستگاه‌های گفتگو",
    desc: "در گفتگوهای رمزنگاری‌شدهٔ جدید، دستگاه‌های اولیهٔ مخاطب موقتاً پذیرفته می‌شوند. تأیید هویت اختیاری است مگر دستگاه جدید یا تغییریافته باشد یا حالت تأیید سخت‌گیرانه فعال باشد. کد QR مورد اعتماد را اسکن کنید یا اثرانگشت را تطبیق دهید.",
    firstContact: "اولین ارتباط · هویت تأیید نشده",
    own: "دستگاه‌های من",
    roster: "دستگاه‌های گیرنده",
    setup: "ساخت کلید در این دستگاه",
    quickSetup: "فعال‌سازی پیام‌رسانی رمز‌شده",
    quickSetupHint: "برای فعال‌کردن پیام‌رسانی رمز‌شده در این مرورگر، رمز حساب را یک بار تأیید کنید. رمز و کلیدهای خصوصی با مخاطبان به اشتراک گذاشته نمی‌شوند.",
    setupAdvanced: "تنظیمات پیشرفته دستگاه و بازیابی",
    otherOwnHint: "حساب شما یک مرورگر یا دستگاه فعال دیگر دارد. آن را از همان دستگاه تأیید کنید یا اگر دیگر استفاده نمی‌کنید، حذف کنید تا هیچ دستگاه جدیدی بی‌اجازه پیام‌ها را دریافت نکند.",
    manageOwn: "مدیریت دستگاه‌های من",
    missingHint: "از این مخاطبان بخواهید وارد گوچت شوند یا پیام‌رسانی رمز‌شده را فعال کنند. در زمان انتظار پیام بدون رمزنگاری ارسال نمی‌شود.",
    register: "ثبت این دستگاه",
    label: "نام دستگاه",
    password: "تأیید رمز عبور حساب",
    password_required: "برای تغییر کلیدها رمز عبور حساب ضروری است.",
    invalid_credentials: "رمز عبور حساب اشتباه است.",
    try_again: "تلاش‌های زیاد؛ کمی صبر کنید.",
    rename: "تغییر نام دستگاه",
    cancel: "انصراف",
    created: "زمان ثبت",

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
      "کلیدهای خصوصی در همین مرورگر می‌مانند؛ بازیابی رمز‌شده فقط برای کلیدهای تازه اختیاری است. دستگاه‌ها را مستقل تأیید کنید. این پیش‌نمایش محرمانگی پیشرو یا امنیت پس از نفوذ ندارد و مستقلاً ممیزی نشده است.",
  },
} as const;
type Key = keyof typeof labels.en;

export function cryptoError(lang: Lang, key: string) {
  return key in labels[lang] ? labels[lang][key as Key] : labels[lang].error;
}

export function useDeviceCrypto(account: string, chat: string) {
  const [local, setLocal] = useState<LocalDevice | null>(null),
    [own, setOwn] = useState<Device[]>([]),
    [directoryState, setDirectory] = useState<{
      account: string;
      chat: string;
      value: Directory;
    } | null>(null),
    [pins, setPins] = useState<Pins>({}),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const current = useRef({ account, chat });
  current.current = { account, chat };
  const directory =
    directoryState?.account === account && directoryState.chat === chat
      ? directoryState.value
      : null;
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
        if (current.current.account !== account || current.current.chat !== chat)return;
        const latest=await trustFirstContacts(account,key,d);
        if (current.current.account === account && current.current.chat === chat) {
          setPins(latest);
          setDirectory({ account, chat, value: d });
        }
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
    setBusy(false);
    setDirectory(null);
  }, [account]);
  useEffect(() => {
    setDirectory(null);
    if (account) void refresh();
  }, [account, chat, refresh]);
  useEffect(()=>{
    if(!account||!chat)return;
    let timer:ReturnType<typeof setTimeout>|undefined;
    const updated=()=>{if(timer)return;timer=setTimeout(()=>{timer=undefined;void refresh();},600);};
    window.addEventListener("gochat-sync",updated);
    window.addEventListener("online",updated);
    window.addEventListener("focus",updated);
    return()=>{clearTimeout(timer);window.removeEventListener("gochat-sync",updated);window.removeEventListener("online",updated);window.removeEventListener("focus",updated);};
  },[account,chat,refresh]);
  async function setup(label: string,password:string,recoveryPassphrase?:string) {
    if (!account || busy) return;
    setBusy(true);
    setError("");
    try {
      const key = await createLocalDevice(account, label.trim() || "Browser",recoveryPassphrase);

      if (current.current.account !== account) return;
      await registerLocal(key,password);
      await refresh();
      return true;
    } catch (e) {
      if (current.current.account === account) {
        // The local non-extractable identity may already exist after a failed
        // password confirmation; display its real state and retry registration.
        await refresh();
        setError((e as Error).message);
      }
      return false;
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
      await unpinDevice(account, d);
      if (current.current.account === account) setPins(await readPins(account));
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function revoke(d: Device,password:string) {
    setBusy(true);
    setError("");
    try {
      await revokeDevice(d.id,password);
      await refresh();
      return true;
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function rename(d:Device,label:string){
    if(busy)return false;setBusy(true);setError("");
    try{await renameDevice(d.id,label);await refresh();return true;}catch(e){setError((e as Error).message);return false;}finally{setBusy(false);}
  }
  async function replace(label: string,password:string,recoveryPassphrase?:string) {
    if (!local || busy) return false;
    setBusy(true);
    setError("");
    let enrolled:LocalDevice|null=null;
    let stored=false;
    try {
      const registered = own.find((d) => d.id === local.id);
      // Do not discard the old private key if reauthentication or registration fails.
      const key = await generateLocalDevice(label.trim() || "Browser",account,recoveryPassphrase);
      if (current.current.account !== account) return false;
      await registerLocal(key,password);
      enrolled=key;
      if (current.current.account !== account) return false;
      await storeReplacementDevice(account,key,local.id);
      stored=true;
      if (registered?.active) await revokeDevice(local.id,password);
      await refresh();
      return true;
    } catch (e) {
      if(enrolled&&!stored&&current.current.account===account){
        // Roll back only the just-created remote device if local persistence
        // failed; do not touch the previous private keys.
        await revokeDevice(enrolled.id,password).catch(()=>{});
      }
      if(current.current.account===account)setError((e as Error).message);
      return false;
    } finally {
      if(current.current.account===account)setBusy(false);
    }
  }
  async function restore(file:File,password:string){
    if(!account||busy)return false;
    setBusy(true);setError("");
    try{
      await restoreLocalDevice(account,file,password);
      if(current.current.account!==account)return false;
      await refresh();return true;
    }catch(e){if(current.current.account===account)setError((e as Error).message);return false;}
    finally{if(current.current.account===account)setBusy(false);}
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
    rename,
    replace,
    restore,
  };
}
export type CryptoState = ReturnType<typeof useDeviceCrypto>;

export function CryptoPanel({
  lang,
  crypto,
  chat,
  onClose,
  onManageOwn,
}: {
  lang: Lang;
  crypto: CryptoState;
  chat: boolean;
  onClose: () => void;
  onManageOwn?: () => void;
}) {
  const t = (k: Key) => labels[lang][k],
    [label, setLabel] = useState("Browser"),
    [verifyID, setVerifyID] = useState(""),
    [phrase, setPhrase] = useState(""),
    [copied, setCopied] = useState(""),[password,setPassword]=useState(""),[revokeID,setRevokeID]=useState(""),[revokePassword,setRevokePassword]=useState(""),[renameID,setRenameID]=useState(""),[newLabel,setNewLabel]=useState("");
  const [backupOptIn,setBackupOptIn]=useState(false),[backupPassword,setBackupPassword]=useState(""),[backupRepeat,setBackupRepeat]=useState("");
  const [restoreFile,setRestoreFile]=useState<File|null>(null),[restorePassword,setRestorePassword]=useState(""),[restoreConfirm,setRestoreConfirm]=useState(false);
  const [independent,setIndependent]=useState(false);
  const ownCurrent = crypto.own.find((d) => d.id === crypto.local?.id);
  const generatesNew=!crypto.local||!!(ownCurrent&&!ownCurrent.active);
  const validBackup=!generatesNew||!backupOptIn||strongRecoveryPassphrase(backupPassword)&&backupPassword===backupRepeat&&backupPassword!==password;

  useEffect(() => {
    void crypto.refresh();
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const devices = chat ? crypto.directory?.devices || [] : crypto.own;
  const needsOwn = chat && crypto.local && devices.some(d=>d.active&&d.userId===crypto.local?.ownerId&&d.id!==crypto.local?.id&&!isTrusted(d,crypto.local,crypto.pins,!!crypto.directory?.firstContact));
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
              {chat&&<p className="muted">{t("quickSetupHint")}</p>}
              <details open={!chat?true:undefined}><summary>{t("setupAdvanced")}</summary>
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
              {generatesNew&&<>
                <label className="secure-toggle"><input type="checkbox" checked={backupOptIn} onChange={e=>{setBackupOptIn(e.target.checked);setBackupPassword("");setBackupRepeat("");}}/>{t("recoveryOptIn")}</label>
                {backupOptIn&&<><p className="muted">{t("recoveryHint")}</p>
                  <label>{t("recoveryPassphraseLabel")}<input type="password" autoComplete="new-password" value={backupPassword} onChange={e=>setBackupPassword(e.target.value)} maxLength={256}/></label>
                  <label>{t("recoveryRepeat")}<input type="password" autoComplete="new-password" value={backupRepeat} onChange={e=>setBackupRepeat(e.target.value)} maxLength={256}/></label>
                  {backupPassword&&password===backupPassword&&<small role="alert">{t("recoverySeparate")}</small>}
                </>}
              </>}
              </details>
              <label>{t("password")}<input type="password" autoComplete="current-password" value={password} onChange={e=>setPassword(e.target.value)} maxLength={256}/></label>
              <button
                className="primary"
                disabled={crypto.busy||!password||!validBackup}
                onClick={async () => {
                  const recovery=generatesNew&&backupOptIn?backupPassword:undefined;
                  if (crypto.local && ownCurrent && !ownCurrent.active) {
                    if (window.confirm(t("confirmReset"))) await crypto.replace(label,password,recovery);
                  } else if(await crypto.setup(label,password,recovery)&&chat)onClose();
                  setPassword("");setBackupPassword("");setBackupRepeat("");setBackupOptIn(false);
                }}
              >
                {crypto.busy ? (
                  <LoaderCircle className="spin" size={18} />
                ) : (
                  <KeyRound size={18} />
                )}{" "}
                {t(
                  !crypto.local
                    ? (chat?"quickSetup":"setup")
                    : ownCurrent && !ownCurrent.active
                      ? "reset"
                      : "register",
                )}
              </button>
            </div>
          )}
          {!crypto.local&&!chat&&<form className="admin-card form" onSubmit={async e=>{
            e.preventDefault();
            if(!restoreFile||!restoreConfirm)return;
            if(await crypto.restore(restoreFile,restorePassword)){setRestoreFile(null);setRestoreConfirm(false);}
            setRestorePassword("");
          }}>
            <b>{t("recoveryRestoreTitle")}</b>
            <p className="muted">{t("recoveryRestoreHint")}</p>
            <label>{t("recoveryFile")}<input type="file" accept=".json,application/json" onChange={e=>setRestoreFile(e.target.files?.[0]||null)} /></label>
            <label>{t("recoveryRestorePassphrase")}<input type="password" autoComplete="off" value={restorePassword} onChange={e=>setRestorePassword(e.target.value)} maxLength={256}/></label>
            <label className="secure-toggle"><input type="checkbox" checked={restoreConfirm} onChange={e=>setRestoreConfirm(e.target.checked)}/>{t("recoveryConfirm")}</label>
            <button type="submit" className="secondary" disabled={crypto.busy||!restoreFile||!restoreConfirm||!strongRecoveryPassphrase(restorePassword)}>{crypto.busy?<LoaderCircle className="spin" size={18}/>:<KeyRound size={18}/>} {t("recoveryRestore")}</button>
          </form>}
          {crypto.local && (
            <div className="admin-card">
              <b>{t("current")}</b>
              <span dir="auto">{ownCurrent?.label||crypto.local.label}</span>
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
              {ownCurrent?.active&&<MyDeviceQR local={crypto.local} lang={lang}/>}
              {!chat&&(crypto.local.recovery&&ownCurrent?.active?<><p className="muted">{t("recoveryExportHint")}</p><button type="button" className="secondary" onClick={()=>downloadRecovery(crypto.local!.recovery!,crypto.local!.id)}><Download size={18}/>{t("recoveryExport")}</button></>:<p className="muted">{t(crypto.local.recovery?"recoveryPending":"recoveryUnavailable")}</p>)}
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
              <p>{t("missingHint")}</p>
            </div>
          )}
          {needsOwn&&<div className="admin-card"><p className="muted">{t("otherOwnHint")}</p>{onManageOwn&&<button type="button" className="secondary" onClick={onManageOwn}>{t("manageOwn")}</button>}</div>}
          {!devices.length && <p className="muted">{t("empty")}</p>}
          {devices.map((d) => {
            const verified = independentlyVerified(d, crypto.local, crypto.pins),
              provisional = !verified&&!!crypto.directory?.firstContact&&isTrusted(d, crypto.local, crypto.pins,true),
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
                          : provisional ? "firstContact" : "unverified",
                    )}
                  </span>
                </div>
                <small className="muted">{t("created")}: {new Date(d.createdAt).toLocaleString(lang==="fa"?"fa-IR":"en")}</small>
                <small className="muted" dir="ltr">@{d.username} · {d.userId}</small>
                {verified?<code dir="ltr" className="fingerprint">{d.fingerprint}</code>:<p className="muted">{t("fingerprintHidden")}</p>}
                {!verified&&crypto.pins[d.id]&&!crypto.pins[d.id].peerUserId&&<small className="muted">{t("recovery_legacy_pin")}</small>}
                <div className="row wrap-actions">
                  {chat && d.id !== crypto.local?.id && !verified && (
                    <button
                      className="secondary"
                      onClick={() => {
                        setVerifyID(d.id);
                        setPhrase("");
                        setIndependent(false);
                      }}
                    >
                      <ShieldCheck size={16} />
                      {t("verify")}
                    </button>
                  )}
                  {chat && d.id !== crypto.local?.id && (verified||provisional) && (
                    <button
                      className="secondary"
                      onClick={() => void crypto.forget(d)}
                    >
                      {t("forget")}
                    </button>
                  )}
                  {my&&d.active&&!chat&&<button className="secondary" disabled={crypto.busy} onClick={()=>{setRenameID(d.id);setNewLabel(d.label);setRevokeID("");}}>{t("rename")}</button>}
                  {my && d.active && !chat && (
                    <button
                      className="danger"
                      disabled={crypto.busy}
                      onClick={()=>{setRevokeID(d.id);setRevokePassword("");setRenameID("");}}
                    >
                      <Trash2 size={16} />
                      {t("revoke")}
                    </button>
                  )}
                </div>
                {renameID===d.id&&<form className="form" onSubmit={async e=>{e.preventDefault();if(await crypto.rename(d,newLabel)){setRenameID("");setNewLabel("");}}}><label>{t("label")}<input value={newLabel} maxLength={60} onChange={e=>setNewLabel(e.target.value)} required/></label><div className="row wrap-actions"><button className="primary" disabled={crypto.busy||!newLabel.trim()}>{t("rename")}</button><button type="button" className="secondary" onClick={()=>setRenameID("")}>{t("cancel")}</button></div></form>}
                {revokeID===d.id&&<form className="form" onSubmit={async e=>{e.preventDefault();if(await crypto.revoke(d,revokePassword))setRevokeID("");setRevokePassword("");}}><p className="muted">{t("confirmRevoke")}</p><label>{t("password")}<input type="password" autoComplete="current-password" value={revokePassword} onChange={e=>setRevokePassword(e.target.value)} required maxLength={256}/></label><div className="row wrap-actions"><button className="danger" disabled={crypto.busy||!revokePassword}>{t("revoke")}</button><button type="button" className="secondary" onClick={()=>{setRevokeID("");setRevokePassword("");}}>{t("cancel")}</button></div></form>}
                {verifyID === d.id && (
                  <form
                    className="form"
                    onSubmit={async (e) => {
                      e.preventDefault();
                      if(independent&&await crypto.verify(d, phrase)) {
                        setVerifyID("");
                        setPhrase("");
                        setIndependent(false);
                      }
                    }}
                  >
                    <p className="muted">{t("verifyHint")}</p>
                    <DeviceQRScanner key={d.id+":"+d.fingerprint} device={d} lang={lang} onMatch={fp=>{setPhrase(fp);setIndependent(false);}}/>
                    <label>
                      {t("verifyInput")}
                      <input
                        dir="ltr"
                        value={phrase}
                        onChange={(e) => {setPhrase(e.target.value);setIndependent(false);}}
                        required
                      />
                    </label>
                    <label className="secure-toggle"><input type="checkbox" checked={independent} onChange={e=>setIndependent(e.target.checked)} required/>{t("verifyConfirmed")}</label>
                    <button className="primary" disabled={!phrase.trim()||!independent}>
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
  const mime = safeDecryptedMime(file.data, file.mime, file.kind === "voice");
  useEffect(() => {
    const blob = new Blob([file.data as Uint8Array<ArrayBuffer>], {
      type: mime,
    });
    const u = URL.createObjectURL(blob);
    setURL(u);
    return () => URL.revokeObjectURL(u);
  }, [file, mime]);
  const mode = mime.startsWith("image/")
    ? "image"
    : mime.startsWith("audio/")
      ? "audio"
      : mime.startsWith("video/")
        ? "video"
        : "file";
  return url ? (
    <MediaViewer
      url={url}
      downloadURL={url}
      name={safeFileName(file.name)}
      mime={mime}
      kind={mode}
      size={file.size}
      voice={file.kind === "voice"}
      download={labels[lang].download}
      lang={lang}
      legacy={false}
    />
  ) : null;
}
export function SecureContent({
  lang,
  chat,
  meta,
  crypto,
  onVerify,
  onForward,
  onSearchText,
  lowBandwidth=false,
}: {
  lang: Lang;
  chat: string;
  meta: SecureMetadata;
  crypto: CryptoState;
  onVerify: () => void;
  onForward?: (clear:ClearMessage)=>void;
  onSearchText?:(chat:string,id:number,text:string|null)=>void;
  lowBandwidth?:boolean;
}) {
  const t = (k: Key) => labels[lang][k],
    [clearState, setClear] = useState<{binding:string;message:ClearMessage}|null>(null),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [requested, setRequested] = useState(false),
    [visible, setVisible] = useState(false),
    [retry, setRetry] = useState(0),
    [received,setReceived]=useState(0);
  const partial=useRef<ResumableDownload|null>(null);
  const placeholder = useRef<HTMLDivElement>(null);
  const sender = crypto.directory?.devices.find(
    (d) => d.id === meta.senderDeviceId,
  );
  const trusted = !!sender && sender.userId===meta.senderId && isTrusted(sender, crypto.local, crypto.pins,!!crypto.directory?.firstContact),
    small = (meta.encryptedBytes || 0) <= (lowBandwidth?24:96) * 1024;
  const binding=JSON.stringify([crypto.local?.ownerId,crypto.local?.id,chat,meta.id,meta.senderId,meta.senderDeviceId,meta.clientId,meta.replyTo||0,meta.encryptedBytes||0,sender?.userId,sender?.fingerprint]);
  const clear=trusted&&clearState?.binding===binding?clearState.message:null;
  useEffect(()=>{
    partial.current?.release();partial.current=null;setReceived(0);
    return()=>{partial.current?.release();partial.current=null;};
  },[binding,trusted]);
  useEffect(() => {
    if (!small || visible || !placeholder.current) return;
    if (!window.IntersectionObserver) {
      setVisible(true);
      return;
    }
    const node = placeholder.current;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setVisible(true);
          observer.disconnect();
        }
      },
      { root: node.closest(".message-scroll"), rootMargin: "180px" },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, [small, visible]);
  useEffect(() => {
    let alive = true;
    const controller = new AbortController();
    setClear(null);
    onSearchText?.(chat,meta.id,null);
    setError("");
    setBusy(false);
    if (
      !crypto.local ||
      !sender ||
      !trusted ||
      !(requested || (small && visible))
    )
      return;
    const local = crypto.local,
      pins = crypto.pins;
    const bytes=meta.encryptedBytes||0;
    if(bytes>96*1024&&!partial.current)partial.current=new ResumableDownload("/api/v1/chats/"+encodeURIComponent(chat)+"/encrypted/"+meta.id,bytes);
    const transfer=partial.current||undefined;
    setBusy(true);
    sequential(() =>
      alive
        ? decryptMessage(local, chat, meta, sender, pins, controller.signal,transfer,(n)=>{if(alive)setReceived(n)},!!crypto.directory?.firstContact)
        : Promise.reject(new Error("cancelled")),
    )
      .then((v) => {
        if (alive) {setClear({binding,message:v});onSearchText?.(chat,meta.id,[v.body,v.file?.name||""].filter(Boolean).join(" "));}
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
      onSearchText?.(chat,meta.id,null);
    };
  }, [
    binding,
    trusted,
    requested,
    visible,
    small,
    retry,
    chat,
  ]); // eslint-disable-line react-hooks/exhaustive-deps
  if (clear)
    return (
      <>
        {clear.forwarded&&<small className="forwarded-label">{lang==="fa"?"بازارسال شده":"Forwarded"}</small>}
        {clear.body && (
          <p dir="auto" className="secure-clear">
            {clear.body}
          </p>
        )}
        {clear.file && <ClearMedia lang={lang} file={clear.file} />}
        {onForward&&<button type="button" className="small-action secure-forward" onClick={()=>onForward(clear)}>{lang==="fa"?"بازارسال به گفتگوی رمزنگاری‌شده":"Forward securely"}</button>}
      </>
    );
  if (busy)
    return (
      <div className="secure-locked">
        <LoaderCircle className="spin" size={17} />
        {t("decrypting")}{(meta.encryptedBytes||0)>96*1024&&<> · {Math.round(received*100/(meta.encryptedBytes||1))}%</>}
      </div>
    );
  return (
    <div className="secure-locked" ref={placeholder}>
      <LockKeyhole size={17} />
      <div>
        <b>{t("locked")}</b>
        {error && <small>{cryptoError(lang, error)}{partial.current&&partial.current.offset>0&&<> · {Math.round(partial.current.offset*100/(meta.encryptedBytes||1))}%</>}</small>}
      </div>
      {!trusted || !crypto.local ? (
        <button className="small-action" onClick={onVerify}>
          {t("verify")}
        </button>
      ) : error || (!requested && (!small || !visible)) ? (
        <button className="small-action" onClick={() => {setRequested(true);setRetry(v=>v+1);}}>
          {t("decrypt")}
        </button>
      ) : null}
    </div>
  );
}
