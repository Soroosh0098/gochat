"use client";
import {useBandwidth,type BandwidthMode} from "./network-mode";
import {canOptimizeMedia,optimizeMedia} from "./media-optimize";
import "./network-mode.css";
import Admin from "./admin";
import {SafetyPanel,BlockedUsers,type SafetyTarget} from "./safety-panel";
import {ChatPreferencesPanel,ScheduledMessagesPanel,PollComposer,PollCard,type Poll,type ChatPreferences} from "./messaging-more";
import "./presence.css";
import { cancelResumable } from "./resumable";
import { useAppVersion, AppVersionPanel, AppVersionLabel, type UpdatePhase } from "./app-version";
import { NotificationOptIn, NotificationStatus, browserNotificationState, rememberNotificationChoice } from "./notification-opt-in";
import { SettingsWorkspace, ContactShare, type SettingsSection } from "./settings-workspace";
import ContactQRInput from "./contact-qr";
import { GameCenter, GameButton, useGames } from "./games";
import { useCalls, CallButton, CallPanel } from "./calls";
import { GameInviteCard, type GameInvitation } from "./game-invite";
import {
  CryptoPanel,
  SecureContent,
  useDeviceCrypto,
  cryptoError,
} from "./secure";
import {
  encryptMessage,
  provisionLoginDevice,
  isTrusted,
  independentlyVerified,
  uploadEncrypted,
  maxSecureFile,
  type ClearMessage,
} from "./crypto-client";
import { Fragment, useState, useEffect, useLayoutEffect, useRef, useCallback, FormEvent } from "react";
import "./chat-workspace.css";
import {
  MediaAttachment,
  FilePreview,
  VoiceRecorder,
  attachmentURL,
  maxFileSize,
  humanSize,
  type Attachment,
} from "./attachments";
import {
  loadLocal,
  saveDrafts,
  queueMessage,
  upgradePendingEncryption,
  acknowledgeMessage,
  clearPendingChat,
  clearLocal,
  clearAllLocal,
  type Pending,
} from "./local-state";
import {
  ArrowDownToLine,
  ArrowLeft,
  ArrowRight,
  Check,
  CheckCheck,
  MoreHorizontal,
  Forward,
  Pin,
  ArrowDown,
  Reply,
  Pencil,
  Trash2,
  UserPlus,
  ChevronDown,
  CircleAlert,
  Copy,
  Globe2,
  KeyRound,
  LoaderCircle,
  LockKeyhole,
  LogOut,
  MessageCircle,
  MessageSquarePlus,
  Moon,
  Plus,
  Paperclip,
  Bell,
  Folder, Archive, CalendarClock, ChartNoAxesColumn,
  Search,
  Send,
  Settings2,
  ShieldCheck,
  ShieldAlert,
  Flag,
  Ban,
  Sun,
  Users,
  Wifi,
  WifiOff,
  X,
} from "lucide-react";

type User = {
  id: string;
  username: string;
  name: string;
  role: string;
  bio?: string;
};
type Chat = {
  directRestricted?:boolean;
  id: string;
  kind: "direct" | "group";
  title: string;
  preview: string;
  previewDeleted?: boolean;
  previewKind?: string;
  encrypted?: boolean;
  firstContact?: boolean;
  updatedAt: number;
  unread: number;
  readThrough: number;
  deliveredThrough: number;
  firstUnread: number;
  pinnedCount:number;
  canPin:boolean;
  revision: number;
  lastMessageId: number;
  onlineCount?: number;
  preferences?:ChatPreferences;
};
type Msg = {
  poll?:Poll;
  forwarded?:boolean;
  pinned?:boolean;
  id: number;
  senderId: string;
  senderName: string;
  body: string;
  createdAt: number;
  clientId: string;
  replyTo?: number;
  replyBody?: string;
  replyName?: string;
  replyDeleted?: boolean;
  editedAt?: number;
  deletedAt?: number;
  reactions?: { emoji: string; count: number; mine: number }[];
  attachment?: Attachment;
  secure?: boolean;
  senderDeviceId?: string;
  encryptedBytes?: number;
  gameInvite?: GameInvitation;
};
type Person = { id: string; username: string; name: string };
type ChatMember = Person & { role: "admin" | "member"; bio?: string; online?: boolean };
type ChatPresence = { onlineCount: number; onlineIds?: string[] };
const emojis = ["👍", "❤️", "😂", "😮", "😢", "🔥"];
type Theme = "light" | "dark" | "system";
type InstallEvent = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: string }>;
};

const words = {
  en: {
    gameInvitation: "Game invitation",
    chatMore: "More chat options",
    composeMore: "More message options",
    jumpLatest: "Jump to latest messages",
    yesterday: "Yesterday",
    unreadDivider: "Unread messages",
    encryptedChat: "End-to-end encrypted (preview)",
    encryptedHint:
      "Encryption is required. New active devices are provisionally trusted automatically; optional independent verification strengthens identity assurance. Old clear-text history remains readable.",
    legacyHistory:"Previous unencrypted message · server-readable history",
    plainWarning:"Unencrypted messages are readable by the server.",
    plainChatHint:"Unencrypted conversation · the server can read messages",
    plainStartSecure:"Start encrypted chat",
    securityPreparing:"Preparing encryption",
    securitySetup:"Set up encryption on this device",
    securityMissing:"Waiting for recipients to set up encryption",
    securityNeedsVerify:"New or changed device · verify identity before sending",
    securityProvisional:"Encrypted · identity not independently verified",
    securityDetails:"Security",
    securityStrictBadge:"Strict identity",
    securityLegacy:"Use automatic first-contact chat",
    securityLegacyHint:"Starts a separate encrypted conversation with automatic first-contact trust. The old chat and its verification policy remain unchanged.",
    securityReady:"Encrypted · verified devices",
    identityAdvanced:"Advanced identity verification",
    identityMode:"Identity verification",
    identityFirst:"Automatic device trust (not independently verified)",
    identityStrict:"Require independent confirmation",
    identityManualSetup:"Set up encryption manually (advanced recovery options)",
    encryptedMessage: "Encrypted message",
    encryptedPending: "Encrypted message queued",
    cryptoDevices: "Encrypted devices",
    verifyDevices: "Verify devices",
    sealing: "Encrypting on this device",
    encryption_required: "This conversation only accepts encrypted messages.",
    encrypted_action_unavailable:
      "This action is unavailable in encrypted conversations.",
    secure_file_too_large: "Encrypted files must be 6 MiB or smaller.",
    serverReadable: "Server-readable chat",
    secureChatHint: "Verified device keys required · no plaintext fallback",

    outbox_full: "Too many pending messages. Retry or discard some first.",
    profileSaved: "Profile saved",
    attach: "Attach a file (up to 12 MB)",
    download: "Download",
    voice: "Record voice message",
    voiceNote: "Voice message",
    stop: "Stop recording",
    recording: "Recording",
    file_too_large: "Files must be 12 MB or smaller.",
    storage_quota: "Attachment storage quota reached.",
    chat_unavailable:"Direct contact is currently unavailable.",
    unsupported_audio: "This recording format is not supported.",
    voice_unavailable:
      "Microphone or voice recording is unavailable. Check your browser permissions.",
    queued: "Queued offline. Will retry when connected.",
    discard: "Discard local retry",
    uploading: "Uploading",
    savingLocal: "Saving to outbox",
    storage_unavailable:
      "Local storage unavailable. Pending messages may not survive closing the app.",
    profile: "Edit profile",
    adminConsole: "Server administration",
    bio: "About me",
    notifications: "Browser notifications",
    notifyHint:
      "While GoChat is open. Notifications never show message contents.",
    enable: "Enable",
    disable: "Disable",
    notifyDenied: "Notifications are blocked or unavailable in this browser.",
    newMessages: "You have new GoChat messages.",
    chatPreferences:"Chat organization",folderFilter:"Filter by folder",allFolders:"All folders",archivedChats:"Archived chats",activeChats:"Active chats",scheduleMessage:"Schedule message",createPoll:"Create poll",poll_read_only:"Poll questions cannot be edited once published.",mentionPicker:"Mention a member",localSecureSearch:"Search only decrypted messages currently loaded on this device. Nothing is sent to the server.",localSearchMissing:"No matches among opened/decrypted messages.",folder_limit:"Maximum 20 folders.",scheduled_limit:"Schedule limit reached.",poll_closed:"Poll is closed.",already_delivered:"This scheduled message was already sent.",

    reply: "Reply",
    edit: "Edit message",
    delete: "Delete message",
    deleted: "Message deleted",
    edited: "edited",
    read: "Read by all recipients",
    stored: "Sent · saved on server",
    delivered: "Delivered to all recipients",
    retrying: "Waiting to retry automatically",
    forward: "Forward message",
    forwarded: "Forwarded",
    forwardHint: "Choose a conversation to send a copy.",
    secureForwardHint: "Encrypted messages can only be forwarded to encrypted chats.",
    pin: "Pin message",
    unpin: "Unpin message",
    pins: "Pinned messages",
    pinned: "Pinned",
    pins_full: "A conversation can hold up to 20 pinned messages.",
    firstUnread: "Jump to first unread message",
    jumpMessage: "Show in conversation",
    typing: "Typing…",
    forwardQueued: "Forward queued",

    upload_queue_full: "Upload queue is busy. Retrying shortly.",
    actions: "Message actions",
    reactions: "Reactions",
    confirmDelete: "Delete for everyone?",
    deleteChat: "Delete conversation",
    deleteChatSelf: "Delete for me only",
    deleteChatBoth: "Delete for both of us",
    deleteChatSelfHint: "Your history, drafts and local unsent messages will be cleared. Other participants keep their history. A new message can bring this conversation back without old messages.",
    deleteChatBothHint: "This permanently removes the entire private conversation, shared files and games from the server for both participants. Copies or previous backups cannot be erased. You can start a new conversation afterward.",
    deleteChatBusy: "Wait for active sends to finish before deleting the conversation.",
    delete_both_direct_only: "Deleting for both is only available in private conversations.",
    chat_cleared: "This message belongs to conversation history you cleared.",
    confirmChatDelete: "Confirm deletion",
    searchMessages: "Search messages",
    messageSearchHint: "Search this conversation",
    members: "Chat members",
    addMember: "Add member",
    removeMember: "Remove member",
    memberHistory: "New members can read earlier group messages.",
    memberUsername: "Username to add",
    save: "Save",
    not_found: "This conversation or message is no longer available.",
    forbidden: "You don't have permission for this action.",
    invalid_reply: "The original message is no longer available.",
    message_deleted: "This message has been deleted.",
    group_full: "The group already has 50 members.",
    invalid_member: "Enter a valid user ID other than your own.",
    brand: "Your space. Your conversations.",
    setup: "Set up GoChat",
    login: "Welcome back",
    register: "Join GoChat",
    setupHint: "Create the first administrator for this server.",
    loginHint: "Sign in to your private workspace.",
    registerHint: "Use the invitation provided by your administrator.",
    username: "Username",
    name: "Display name",
    password: "Password",
    setupToken: "Setup token",
    inviteToken: "Invitation token",
    create: "Create account",
    signin: "Sign in",
    join: "Have an invitation?",
    back: "Back to sign in",
    passwordHint: "At least 12 characters",
    chats: "Messages",
    search: "Search chats",
    newChat: "New chat",
    emptyTitle: "Make space for connection",
    emptyText:
      "Start a private conversation or create a group with your people.",
    newFirst: "Start a conversation",
    noChats: "No conversations yet",
    noResults: "No matching conversations",
    newMessage: "Write a message…",
    send: "Send",
    online: "Connected",
    presenceOnline: "Online",
    presenceOffline: "Offline",
    presenceUnknown: "Status unavailable",
    onlineMembers: "Online members",
    allMembers: "All members",
    noOnline: "No members online",
    offline: "Reconnecting",
    group: "Group",
    direct: "Private chat",
    people: "People",
    groupName: "Group name",
    choose: "Choose people",
    searchPeople: "Find by name, username or ID",
    exactUserID: "Enter the complete user ID",
    myUserID: "Your unique user ID",
    idHint: "Share this ID privately with people you want to chat with.",
    copyID: "Copy user ID",
    addUserID: "User ID to add",
    createChat: "Create conversation",
    cancel: "Cancel",
    settings: "Settings",
    invite: "Create invitation",
    inviteInfo: "Single-use · choose expiration",
    inviteHours:"Expires after",
    sessions:"Active sessions",
    currentSession:"This session",
    revokeSession:"Sign out this session",
    session_limit:"Too many active sessions. Sign out an existing session first.",
    sessionCreated:"Signed in",
    sessionExpires:"Expires",
    sessionRevokeConfirm:"Sign out this other session?",

    copy: "Copy",
    copied: "Copied",
    logout: "Sign out",
    devices: "Other sessions",
    revoke: "Sign out other devices",
    install: "Install GoChat",
    theme: "Appearance",
    language: "Language",
    noMessages: "Say hello!",
    older: "Load earlier messages",
    newer: "Newer messages",
    newest: "Latest messages",
    previousChats: "Previous chats",
    nextChats: "More chats",
    waiting: "Sending",
    failed: "Not sent. Tap to retry.",
    error: "Something went wrong",
    serverDown:
      "Cannot reach this server. Check your connection and try again.",
    retry: "Try again",
    insecureHTTP: "HTTP mode: passwords and legacy history are not protected in transit. New messaging, voice recording and PWA installation require HTTPS or trustworthy localhost.",
    httpsNeeded: "HTTPS or localhost is required for this feature.",
    privacy:
      "Self-hosted · new chats encrypted by default; ordinary chats remain server-readable",
    you: "You",
    all: "All",
    groups: "Groups",
    private: "Private",
    connection: "Connection",
    dataMode: "Data saver",
    dataAuto: "Automatic",
    dataOn: "Always on",
    dataOff: "Off",
    dataHint: "Limits background requests and waits for you to load media. Automatic uses available network hints and sync latency.",
    dataActive: "Data saver active",
    slowConnection: "Slow connection",
    reconnecting: "Reconnecting",
    offlineConnection: "Offline",
    goodConnection: "Connected",
    optimizingMedia: "Preparing smaller media",
    originalMedia: "Original file",
    smallerMedia: "Optimized file",
    attachmentQuality: "Attachment quality",
    compressionHint: "Optimized locally, before sending or encryption. You can keep the original.",
    originalTooLarge: "Original exceeds the file limit; select the optimized file if it fits.",

    settingsHint: "Make GoChat yours.",
    admin: "Administrator",
    member: "Member",
    light: "Light",
    dark: "Dark",
    system: "System",
    fresh: "Just now",
    min: "min ago",
    today: "Today",
    inviteError: "Could not create an invitation",
    tokenCopied: "Invitation copied",
    none: "No users found",
    loading: "Loading",
    invalid_credentials: "Username or password is incorrect.",
    invalid_setup: "Check the setup token and account details.",
    invalid_invite: "Invitation is invalid or expired.",
    username_taken: "That username is already in use.",
    try_again: "Too many attempts. Try again shortly.",
    invalid_input: "Please check the entered information.",
    already_configured: "This server is already configured.",
    unauthorized: "Session expired. Please sign in again.",
  },
  fa: {
    chatMore: "گزینه‌های بیشتر گفتگو",
    composeMore: "گزینه‌های بیشتر پیام",
    jumpLatest: "پرش به آخرین پیام‌ها",
    yesterday: "دیروز",
    unreadDivider: "پیام‌های خوانده‌نشده",
    gameInvitation: "دعوت به بازی",
    encryptedChat: "رمزنگاری سرتاسری (پیش‌نمایش)",
    encryptedHint:"رمزنگاری اجباری است. دستگاه‌های فعال جدید به‌صورت موقت خودکار پذیرفته می‌شوند؛ تأیید مستقل هویت اختیاری است. تاریخچهٔ بدون رمزنگاری قبلی خواندنی می‌ماند.",
    legacyHistory:"پیام قدیمی بدون رمزنگاری · تاریخچه قابل خواندن در سرور",
    plainWarning:"پیام‌های بدون رمزنگاری برای سرور خواندنی هستند.",
    plainChatHint:"گفت‌وگوی بدون رمزنگاری · سرور پیام‌ها را می‌خواند",
    plainStartSecure:"شروع گفت‌وگوی رمزنگاری‌شده",
    securityPreparing:"در حال آماده‌سازی رمزنگاری",
    securitySetup:"راه‌اندازی رمزنگاری در این دستگاه",
    securityMissing:"در انتظار راه‌اندازی رمزنگاری گیرندگان",
    securityNeedsVerify:"دستگاه جدید یا تغییرکرده · پیش از ارسال هویت را تأیید کنید",
    securityProvisional:"رمزنگاری‌شده · هویت به‌طور مستقل تأیید نشده",
    securityDetails:"امنیت",
    securityStrictBadge:"تأیید هویت سخت‌گیرانه",
    securityLegacy:"گفتگوی رمز‌شده با ارتباط اولیهٔ خودکار",
    securityLegacyHint:"گفتگوی جداگانه با اعتماد اولیهٔ خودکار ایجاد می‌شود؛ گفتگوی قبلی و سیاست تأیید آن تغییر نمی‌کند.",
    securityReady:"رمزنگاری‌شده · دستگاه‌های تأییدشده",
    identityAdvanced:"تأیید هویت پیشرفته",
    identityMode:"تأیید هویت",
    identityFirst:"اعتماد خودکار به دستگاه‌ها (بدون تأیید مستقل)",
    identityStrict:"الزام تأیید مستقل",
    identityManualSetup:"راه‌اندازی دستی رمزنگاری (گزینه‌های پیشرفتهٔ بازیابی)",
    encryptedMessage: "پیام رمز‌شده",
    encryptedPending: "پیام رمز‌شده در صف",
    cryptoDevices: "دستگاه‌های رمزنگاری",
    verifyDevices: "تأیید دستگاه‌ها",
    sealing: "رمزنگاری روی این دستگاه",
    encryption_required: "این گفتگو فقط پیام رمز‌شده می‌پذیرد.",
    encrypted_action_unavailable:
      "این عملیات در گفتگوهای رمز‌شده فعلاً در دسترس نیست.",
    secure_file_too_large: "فایل رمز‌شده حداکثر ۶ مگابایت است.",
    serverReadable: "گفتگوی قابل خواندن برای سرور",
    secureChatHint: "نیازمند تأیید کلیدها · بدون ارسال متن خام",

    outbox_full:
      "پیام‌های زیادی در صف انتظار است؛ ابتدا برخی را ارسال یا حذف کنید.",
    profileSaved: "پروفایل ذخیره شد",
    attach: "پیوست فایل (حداکثر ۱۲ مگابایت)",
    download: "دانلود",
    voice: "ضبط پیام صوتی",
    voiceNote: "پیام صوتی",
    stop: "پایان ضبط",
    recording: "در حال ضبط",
    file_too_large: "حجم فایل باید حداکثر ۱۲ مگابایت باشد.",
    chat_unavailable:"ارتباط مستقیم در حال حاضر در دسترس نیست.",
    storage_quota: "سهمیهٔ ذخیره‌سازی فایل پر شده است.",
    unsupported_audio: "فرمت ضبط صوت پشتیبانی نمی‌شود.",
    voice_unavailable:
      "میکروفن یا ضبط صدا در دسترس نیست. مجوز مرورگر را بررسی کنید.",
    queued: "در صف آفلاین؛ پس از اتصال دوباره تلاش می‌شود.",
    discard: "حذف از صف ارسال محلی",
    uploading: "در حال بارگذاری",
    savingLocal: "ذخیره در صف ارسال",
    storage_unavailable:
      "حافظهٔ محلی در دسترس نیست. پیام‌های در صف ممکن است پس از بستن برنامه باقی نمانند.",
    profile: "ویرایش پروفایل",
    adminConsole: "مدیریت سرور",
    bio: "دربارهٔ من",
    notifications: "اعلان‌های مرورگر",
    notifyHint: "هنگام باز بودن گوچت؛ بدون نمایش محتوای پیام.",
    enable: "فعال‌کردن",
    disable: "غیرفعال‌کردن",
    notifyDenied: "اعلان‌ها در این مرورگر مسدود یا غیرفعال هستند.",
    newMessages: "پیام جدیدی در گوچت دارید.",
    chatPreferences:"سازماندهی گفتگو",folderFilter:"فیلتر پوشه",allFolders:"همه پوشه‌ها",archivedChats:"گفتگوهای بایگانی‌شده",activeChats:"گفتگوهای فعال",scheduleMessage:"زمان‌بندی پیام",createPoll:"ایجاد نظرسنجی",poll_read_only:"سؤال نظرسنجی پس از انتشار قابل ویرایش نیست.",mentionPicker:"اشاره به عضو گفتگو",localSecureSearch:"جستجو فقط در پیام‌های رمزگشایی‌شدهٔ همین صفحه و همین دستگاه است؛ چیزی به سرور ارسال نمی‌شود.",localSearchMissing:"در پیام‌های بازشده و رمزگشایی‌شده نتیجه‌ای نیست.",folder_limit:"حداکثر ۲۰ پوشه مجاز است.",scheduled_limit:"ظرفیت پیام‌های زمان‌بندی‌شده پر شده است.",poll_closed:"نظرسنجی بسته شده است.",already_delivered:"این پیام زمان‌بندی‌شده قبلاً ارسال شده است.",

    reply: "پاسخ",
    edit: "ویرایش پیام",
    delete: "حذف پیام",
    deleted: "پیام حذف شده",
    edited: "ویرایش‌شده",
    read: "خوانده‌شده توسط همهٔ گیرندگان",
    stored: "ارسال‌شده و ثبت‌شده روی سرور",
    delivered: "تحویل‌شده به همهٔ گیرندگان",
    retrying: "در انتظار تلاش خودکار",
    forward: "بازارسال پیام",
    forwarded: "بازارسال شده",
    forwardHint: "یک گفت‌وگو برای ارسال نسخه‌ای از پیام انتخاب کنید.",
    secureForwardHint: "پیام رمزنگاری‌شده فقط به گفت‌وگوی رمزنگاری‌شده بازفرستاده می‌شود.",
    pin: "سنجاق کردن پیام",
    unpin: "برداشتن سنجاق",
    pins: "پیام‌های سنجاق‌شده",
    pinned: "سنجاق‌شده",
    pins_full: "حداکثر ۲۰ پیام قابل سنجاق کردن است.",
    firstUnread: "رفتن به اولین پیام خوانده‌نشده",
    jumpMessage: "نمایش در گفت‌وگو",
    typing: "در حال نوشتن…",
    forwardQueued: "بازارسال در صف قرار گرفت",

    upload_queue_full: "صف بارگذاری مشغول است.",
    actions: "عملیات پیام",
    reactions: "واکنش‌ها",
    confirmDelete: "برای همه حذف شود؟",
    deleteChat: "حذف گفتگو",
    deleteChatSelf: "حذف فقط برای من",
    deleteChatBoth: "حذف برای هر دو طرف",
    deleteChatSelfHint: "تمام تاریخچه، پیش‌نویس و پیام‌های ارسال‌نشدهٔ شما پاک می‌شود. طرف مقابل تاریخچه‌اش را حفظ می‌کند. با پیام جدید گفتگو بدون پیام‌های قدیمی دوباره نمایش داده می‌شود.",
    deleteChatBothHint: "این کار تمام گفتگوی خصوصی، فایل‌ها و بازی‌های مشترک را برای هر دو طرف از سرور حذف می‌کند. نسخه‌های ذخیره‌شده یا بکاپ‌های قبلی قابل حذف نیستند. بعداً می‌توانید گفتگوی جدیدی بسازید.",
    deleteChatBusy: "قبل از حذف گفتگو، صبر کنید تا ارسال‌های در حال انجام تمام شوند.",
    delete_both_direct_only: "حذف دوطرفه فقط در گفتگوهای خصوصی امکان‌پذیر است.",
    chat_cleared: "این پیام متعلق به تاریخچه‌ای است که حذف کرده‌اید.",
    confirmChatDelete: "تأیید حذف",
    searchMessages: "جست‌وجوی پیام‌ها",
    messageSearchHint: "جست‌وجو در این گفتگو",
    members: "اعضای گفتگو",
    addMember: "افزودن عضو",
    removeMember: "حذف عضو",
    memberHistory: "اعضای جدید می‌توانند پیام‌های قبلی گروه را بخوانند.",
    memberUsername: "نام کاربری عضو جدید",
    save: "ذخیره",
    not_found: "این گفتگو یا پیام دیگر در دسترس نیست.",
    forbidden: "دسترسی لازم برای این عملیات را ندارید.",
    invalid_reply: "پیام اصلی دیگر در دسترس نیست.",
    message_deleted: "این پیام حذف شده است.",
    group_full: "گروه ۵۰ عضو دارد.",
    invalid_member: "شناسهٔ معتبر کاربر دیگری را وارد کنید.",
    brand: "فضای شما، گفت‌وگوهای شما",
    setup: "راه‌اندازی گوچت",
    login: "خوش برگشتی",
    register: "عضویت در گوچت",
    setupHint: "اولین مدیر این سرور را بسازید.",
    loginHint: "وارد فضای گفت‌وگوی خود شوید.",
    registerHint: "از دعوت‌نامه‌ای که مدیر به شما داده استفاده کنید.",
    username: "نام کاربری",
    name: "نام نمایشی",
    password: "گذرواژه",
    setupToken: "کد راه‌اندازی",
    inviteToken: "کد دعوت",
    create: "ساخت حساب",
    signin: "ورود",
    join: "دعوت‌نامه دارید؟",
    back: "بازگشت به ورود",
    passwordHint: "حداقل ۱۲ کاراکتر",
    chats: "پیام‌ها",
    search: "جست‌وجوی گفتگوها",
    newChat: "گفتگوی جدید",
    emptyTitle: "فضایی برای ارتباط",
    emptyText: "یک گفتگوی خصوصی شروع کنید یا با دوستانتان گروه بسازید.",
    newFirst: "شروع گفتگو",
    noChats: "هنوز گفتگویی ندارید",
    noResults: "گفتگوی منطبق یافت نشد",
    newMessage: "پیام بنویسید…",
    send: "ارسال",
    online: "متصل",
    presenceOnline: "آنلاین",
    presenceOffline: "آفلاین",
    presenceUnknown: "وضعیت نامشخص",
    onlineMembers: "اعضای آنلاین",
    allMembers: "همه اعضا",
    noOnline: "هیچ عضوی آنلاین نیست",
    offline: "در حال اتصال مجدد",
    group: "گروه",
    direct: "گفتگوی خصوصی",
    people: "افراد",
    groupName: "نام گروه",
    choose: "انتخاب افراد",
    searchPeople: "جست‌وجوی نام، نام کاربری یا شناسه",
    exactUserID: "شناسهٔ یکتای کامل کاربر را وارد کنید",
    myUserID: "شناسهٔ یکتای شما",
    idHint: "این شناسه را فقط با افرادی که می‌خواهید گفتگو کنید به اشتراک بگذارید.",
    copyID: "کپی شناسه",
    addUserID: "شناسهٔ یکتای عضو جدید",
    createChat: "ایجاد گفتگو",
    cancel: "انصراف",
    settings: "تنظیمات",
    invite: "ساخت دعوت‌نامه",
    inviteInfo: "یک‌بار مصرف · مدت اعتبار قابل انتخاب",
    inviteHours:"مدت اعتبار",
    sessions:"نشست‌های فعال",
    currentSession:"نشست فعلی",
    revokeSession:"خروج از این نشست",
    session_limit:"تعداد نشست‌های فعال زیاد است. ابتدا یک نشست دیگر را ببندید.",
    sessionCreated:"زمان ورود",
    sessionExpires:"انقضا",
    sessionRevokeConfirm:"از این نشست دیگر خارج شود؟",

    copy: "کپی",
    copied: "کپی شد",
    logout: "خروج",
    devices: "نشست‌های دیگر",
    revoke: "خروج از سایر دستگاه‌ها",
    install: "نصب گوچت",
    theme: "ظاهر",
    language: "زبان",
    noMessages: "سلام کنید!",
    older: "پیام‌های قبلی",
    newer: "پیام‌های جدیدتر",
    newest: "آخرین پیام‌ها",
    previousChats: "گفتگوهای قبلی",
    nextChats: "گفتگوهای بیشتر",
    waiting: "در حال ارسال",
    failed: "ارسال نشد. برای تلاش مجدد بزنید.",
    error: "خطایی رخ داد",
    serverDown: "اتصال به سرور برقرار نشد. دوباره تلاش کنید.",
    retry: "تلاش مجدد",
    insecureHTTP: "حالت HTTP: گذرواژه و تاریخچهٔ قبلی در مسیر محافظت نمی‌شوند. ارسال پیام جدید، ضبط صدا و نصب PWA نیازمند HTTPS یا localhost مورداعتماد است.",
    httpsNeeded: "این قابلیت به HTTPS یا localhost نیاز دارد.",
    privacy:
      "خودمیزبان · گفتگوهای جدید به‌صورت پیش‌فرض رمزنگاری می‌شوند؛ گفتگوهای عادی برای سرور خواناست",
    you: "شما",
    all: "همه",
    groups: "گروه‌ها",
    private: "خصوصی",
    connection: "اتصال",
    dataMode: "صرفه‌جویی در مصرف اینترنت",
    dataAuto: "خودکار",
    dataOn: "همیشه روشن",
    dataOff: "خاموش",
    dataHint: "درخواست‌های پس‌زمینه را کاهش می‌دهد و رسانه را فقط با انتخاب شما بارگیری می‌کند؛ حالت خودکار از وضعیت شبکه و زمان همگام‌سازی استفاده می‌کند.",
    dataActive: "حالت کم‌مصرف فعال",
    slowConnection: "اتصال کند",
    reconnecting: "در حال اتصال مجدد",
    offlineConnection: "آفلاین",
    goodConnection: "متصل",
    optimizingMedia: "آماده‌سازی رسانه کم‌حجم‌تر",
    originalMedia: "فایل اصلی",
    smallerMedia: "فایل بهینه‌شده",
    attachmentQuality: "کیفیت فایل پیوست",
    compressionHint: "بهینه‌سازی روی دستگاه و قبل از ارسال یا رمزنگاری انجام می‌شود. می‌توانید نسخه اصلی را نگه دارید.",
    originalTooLarge: "نسخهٔ اصلی از سقف حجم مجاز بیشتر است؛ در صورت امکان نسخهٔ بهینه را انتخاب کنید.",

    settingsHint: "گوچت را شخصی‌سازی کنید.",
    admin: "مدیر",
    member: "عضو",
    light: "روشن",
    dark: "تاریک",
    system: "سیستم",
    fresh: "همین حالا",
    min: "دقیقه پیش",
    today: "امروز",
    inviteError: "ساخت دعوت‌نامه ناموفق بود",
    tokenCopied: "دعوت‌نامه کپی شد",
    none: "کاربری یافت نشد",
    loading: "در حال بارگذاری",
    invalid_credentials: "نام کاربری یا گذرواژه اشتباه است.",
    invalid_setup: "کد راه‌اندازی و مشخصات حساب را بررسی کنید.",
    invalid_invite: "دعوت‌نامه نامعتبر یا منقضی است.",
    username_taken: "این نام کاربری قبلاً استفاده شده است.",
    try_again: "تعداد تلاش‌ها زیاد است. کمی بعد دوباره امتحان کنید.",
    invalid_input: "اطلاعات واردشده را بررسی کنید.",
    already_configured: "این سرور از قبل راه‌اندازی شده است.",
    unauthorized: "نشست منقضی شده. دوباره وارد شوید.",
  },
} as const;
type Lang = keyof typeof words;
type Word = keyof typeof words.en;

async function api<T>(route: string, body?: object, signal?: AbortSignal): Promise<T> {
  const res = await fetch("/api/v1/" + route, {
    credentials: "same-origin",
    cache: "no-store",
    signal,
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
const initials = (s: string) =>
  s
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((x) => Array.from(x)[0] || "")
    .join("")
    .toUpperCase();
function Avatar({ name, kind }: { name: string; kind?: string }) {
  const hue = Array.from(name).reduce((a, c) => a + c.codePointAt(0)!, 0) % 360;
  return (
    <span className="avatar" style={{ "--hue": hue } as React.CSSProperties}>
      {kind === "group" ? <Users size={20} /> : initials(name) || "?"}
    </span>
  );
}
function Brand() {
  return (
    <div className="brand">
      <div className="mark">
        <MessageCircle size={23} strokeWidth={2.6} />
      </div>
      <b>
        Go<span>Chat</span>
      </b>
    </div>
  );
}
function Spin() {
  return <LoaderCircle className="spin" size={18} />;
}
function Button({
  children,
  busy = false,
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & { busy?: boolean }) {
  return (
    <button
      {...props}
      disabled={busy || props.disabled}
      className={props.className || "primary"}
    >
      {busy ? <Spin /> : null}
      {children}
    </button>
  );
}
function localDay(n:number) {
  const d=new Date(n);
  return [d.getFullYear(),d.getMonth(),d.getDate()].join("-");
}
function DayLabel({n,lang}:{n:number;lang:Lang}) {
  const yesterday=new Date(); yesterday.setDate(yesterday.getDate()-1);
  const day=localDay(n),now=Date.now();
  const label=day===localDay(now)?words[lang].today:day===localDay(yesterday.getTime())?words[lang].yesterday:
    new Intl.DateTimeFormat(lang==="fa"?"fa-IR":"en",{month:"short",day:"numeric",year:new Date(n).getFullYear()!==new Date().getFullYear()?"numeric":undefined}).format(new Date(n));
  return <div className="day-divider"><time dateTime={new Date(n).toISOString()}>{label}</time></div>;
}
function ClockStamp({ n, lang }: { n: number; lang: Lang }) {
  return (
    <span>
      {new Intl.DateTimeFormat(lang === "fa" ? "fa-IR" : "en", {
        hour: "2-digit",
        minute: "2-digit",
      }).format(new Date(n))}
    </span>
  );
}

function newClientID() {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  return [...crypto.getRandomValues(new Uint8Array(24))].map(x => x.toString(16).padStart(2, "0")).join("");
}
async function copyText(value: string) {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(value);
    return;
  }
  // HTTP browsers do not expose the async Clipboard API. A user-triggered
  // legacy copy is best-effort; the original read-only input stays selectable.
  const input = document.createElement("textarea");
  input.value = value;
  input.style.position = "fixed";
  input.style.opacity = "0";
  input.setAttribute("readonly", "");
  document.body.appendChild(input);
  try {
    input.select();
    if (!document.execCommand("copy")) throw new Error("copy_failed");
  } finally { input.remove(); }
}

export default function Home() {
  const appVersion = useAppVersion();
  const bandwidth=useBandwidth();
  const [syncLatency,setSyncLatency]=useState(0);
  const lowBandwidth=bandwidth.mode==="on"||(bandwidth.mode==="auto"&&(bandwidth.hint||syncLatency>=1800));
  const lowBandwidthRef=useRef(lowBandwidth);
  lowBandwidthRef.current=lowBandwidth;
  const [secureContext, setSecureContext] = useState<boolean | null>(null);
  const [lang, setLang] = useState<Lang>("en"),
    [theme, setTheme] = useState<Theme>("system");
  const t = (key: Word) => words[lang][key];
  const [manualCryptoSetup,setManualCryptoSetup]=useState(false);
  const [user, setUser] = useState<User | null>(null),
    [screen, setScreen] = useState<
      "loading" | "setup" | "login" | "register" | "chat" | "error"
    >("loading");
  const [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [form, setForm] = useState({
      username: "",
      name: "",
      password: "",
      token: "",
    });
  useEffect(() => {
    if (screen !== "chat") return;
    const root = document.documentElement;
    root.classList.add("chat-viewport");
    const viewport = window.visualViewport;
    let frame = 0;
    const sync = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        if (viewport && Math.abs(viewport.scale - 1) < 0.01) {
          root.style.setProperty("--chat-visual-height", viewport.height + "px");
          root.style.setProperty("--chat-visual-top", viewport.offsetTop + "px");
        }
      });
    };
    sync();
    viewport?.addEventListener("resize", sync);
    viewport?.addEventListener("scroll", sync);
    window.addEventListener("resize", sync);
    return () => {
      cancelAnimationFrame(frame);
      viewport?.removeEventListener("resize", sync);
      viewport?.removeEventListener("scroll", sync);
      window.removeEventListener("resize", sync);
      root.classList.remove("chat-viewport");
      root.style.removeProperty("--chat-visual-height");
      root.style.removeProperty("--chat-visual-top");
    };
  }, [screen]);
  const [chats, setChats] = useState<Chat[]>([]),
    [selectedMetadata, setSelectedMetadata] = useState<Chat | null>(null),
    [chatPage, setChatPage] = useState(0),
    [loadingChats, setLoadingChats] = useState(false),
    [selected, setSelected] = useState(""),
    [messages, setMessages] = useState<Msg[]>([]),
    [loadingMessages, setLoadingMessages] = useState(false),
    [loadingOlder, setLoadingOlder] = useState(false),
    [hasOlder, setHasOlder] = useState(false),
    [historyDepth, setHistoryDepth] = useState(0);
  const [workspaceMenu, setWorkspaceMenu] = useState<"chat" | "compose" | null>(null);
  const [showLatest, setShowLatest] = useState(false);
  const [folders,setFolders]=useState<string[]>([]),[folderFilter,setFolderFilter]=useState(""),[archiveFilter,setArchiveFilter]=useState<"0"|"1">("0");
  const [search, setSearch] = useState(""),
    [filter, setFilter] = useState<"all" | "group" | "direct">("all"),
    [drafts, setDrafts] = useState<Record<string, string>>({}),
    [pending, setPending] = useState<Pending[]>([]),
    [sending, setSending] = useState<string[]>([]),
    [connected, setConnected] = useState(false);
  const [adminOpen, setAdminOpen] = useState(false);
  const [safetyTarget,setSafetyTarget]=useState<SafetyTarget|null>(null);
  const [gamesOpen, setGamesOpen] = useState(false);
  const [initialGameRoom, setInitialGameRoom] = useState("");
  const games = useGames(user?.id || "",lowBandwidth);
  const calls = useCalls(user?.id || "", secureContext === true, lang, lowBandwidth);
  const inviteCount = games.rooms.filter(
    (r) =>
      (r.status === "invited" && !r.players.find((p) => p.id === user?.id)?.accepted)||(r.status==="active"&&r.turn===r.seat),
  ).length;
  const [cryptoPanel, setCryptoPanel] = useState<"own" | "chat" | null>(null),
    [strictNew,setStrictNew] = useState(false),
    [sealing, setSealing] = useState(false);
  const knownSecure = useRef(new Set<string>()),
    sealBusy = useRef(false);
  const closeAdmin = useCallback(() => setAdminOpen(false), []);
  const [modal, setModal] = useState<
      "new" | "settings" | "search" | "members" | "deleteChat" | "forward" | "pins" | "chatPreferences" | "scheduleMessage" | "createPoll" | null
    >(null),
    [settingsTab, setSettingsTab] = useState<SettingsSection>("profile"),
    [people, setPeople] = useState<Person[]>([]),
    [selectedPeople, setSelectedPeople] = useState<Person[]>([]),
    [idCopied, setIDCopied] = useState(false),
    [personSearch, setPersonSearch] = useState(""),
    [chosen, setChosen] = useState<string[]>([]),
    [kind, setKind] = useState<"direct" | "group">("direct"),
    [groupName, setGroupName] = useState(""),
    [loadingPeople, setLoadingPeople] = useState(false),
    [invite, setInvite] = useState(""),[inviteHours,setInviteHours]=useState(48),[inviteExpiry,setInviteExpiry]=useState(0),
    [sessionList,setSessionList]=useState<{id:string;label:string;current:boolean;createdAt:number;expiresAt:number}[]>([]),[sessionsLoading,setSessionsLoading]=useState(false),
    [copied, setCopied] = useState(false),
    [actBusy, setActBusy] = useState(false),
    [installEvent, setInstallEvent] = useState<InstallEvent | null>(null);
  const [forwardSource,setForwardSource]=useState<{chat:string;message:Msg;clear?:ClearMessage}|null>(null),
    [forwardTargets,setForwardTargets]=useState<Chat[]>([]),
    [forwardQuery,setForwardQuery]=useState(""),[forwardPage,setForwardPage]=useState(0),
    [forwardLoading,setForwardLoading]=useState(false),[forwardTarget,setForwardTarget]=useState<Chat|null>(null),
    [pins,setPins]=useState<Msg[]>([]),[pinsLoading,setPinsLoading]=useState(false),
    [unreadAnchor,setUnreadAnchor]=useState(0),[focusID,setFocusID]=useState(0),
    [typingPeople,setTypingPeople]=useState<{name:string;expiresAt:number}[]>([]);
  const typingSent=useRef<{chat:string;at:number}>({chat:"",at:0});
  const [chatDeleteScope, setChatDeleteScope] = useState<"self" | "both">("self");
  const clearingChats = useRef(new Set<string>());
  const discardedClients = useRef(new Set<string>());
  const [replying, setReplying] = useState<Msg | null>(null),
    [editing, setEditing] = useState<Msg | null>(null),
    [editText, setEditText] = useState(""),
    [actionMenu, setActionMenu] = useState<number | null>(null),
    [confirmDelete, setConfirmDelete] = useState<number | null>(null),
    [messageBusy, setMessageBusy] = useState<number | null>(null),
    [messageQuery, setMessageQuery] = useState(""),
    [searchResults, setSearchResults] = useState<Msg[]>([]),
    [searchLoading, setSearchLoading] = useState(false),
    [searchMore, setSearchMore] = useState(false),
    [searchBefore, setSearchBefore] = useState(0),
    [chatMembers, setChatMembers] = useState<ChatMember[]>([]),
    [membersOnlineOnly, setMembersOnlineOnly] = useState(false),
    [addUsername, setAddUsername] = useState(""),
    [membersLoading, setMembersLoading] = useState(false);
  const [secureIndex,setSecureIndex]=useState<Record<number,string>>({});
  const [mentionToken,setMentionToken]=useState<{start:number;end:number;query:string}|null>(null),[mentionPeople,setMentionPeople]=useState<ChatMember[]>([]);
  const [pickedFile, setPickedFile] = useState<{
      file: File;
      kind: "file" | "voice";
      original?:File;
      optimized?:File;
      optimizing?:boolean;
    } | null>(null),
    [recording, setRecording] = useState(false),
    [uploadProgress, setUploadProgress] = useState<Record<string, number>>({}),
    [pendingErrors, setPendingErrors] = useState<Record<string, string>>({}),
    [storing, setStoring] = useState<string[]>([]),
    [loadedLocal, setLoadedLocal] = useState(""),
    [storageFailed, setStorageFailed] = useState(false),
    [profileSaved, setProfileSaved] = useState(false),
    [profileName, setProfileName] = useState(""),
    [profileBio, setProfileBio] = useState(""),
    [notifyEnabled, setNotifyEnabled] = useState(false);
  const localOwner = useRef(""),
    fileInput = useRef<HTMLInputElement>(null),
    uploadControllers = useRef(new Map<string, AbortController>()),
    notificationLatest = useRef<number|null>(null), notificationSeq=useRef(0),
    notifyRef = useRef(false),
    languageRef = useRef<Lang>("en");
  notifyRef.current = notifyEnabled;
  languageRef.current = lang;
  const chatsRef = useRef<Chat[]>([]);
  const metadataCache = useRef(new Map<string,{etag:string;rows:Chat[]}>());
  const messagesRef=useRef<Msg[]>([]);
  messagesRef.current=messages;
  const presenceSeq = useRef(0);
  const modalRef = useRef(modal);
  modalRef.current = modal;
  const listOptions = useRef({ page: chatPage, search, filter,folderFilter,archiveFilter });
  listOptions.current = { page: chatPage, search, filter,folderFilter,archiveFilter };
  const serverRevisions = useRef<Record<string, number>>({}),
    syncedRevision = useRef<Record<string, number>>({});
  const serverLatest = useRef<Record<string, number>>({}),
    syncedLatest = useRef<Record<string, number>>({});
  const historyStack = useRef<number[]>([]),
    messageRequest = useRef<AbortController | null>(null);
  const messageEpoch = useRef(0);
  const chatRefreshSeq = useRef(0);
  const timelineView = useRef<{chat:string; depth:number; anchor:string; offset:number; atBottom:boolean}>({chat:"",depth:0,anchor:"",offset:0,atBottom:true});
  const timelineContent = useRef<HTMLDivElement>(null);
  const chatMenuWrap = useRef<HTMLDivElement>(null), composeMenuWrap = useRef<HTMLDivElement>(null);
  const timeline = useRef<HTMLDivElement>(null),
    end = useRef<HTMLDivElement>(null),
    composer = useRef<HTMLTextAreaElement>(null),
    selectedRef = useRef(""),
    activeUser = useRef<User | null>(null),
    generation = useRef(0),
    lastRead = useRef<Record<string, number>>({}),
    lastDelivered = useRef<Record<string, number>>({}),
    retrySchedule = useRef(new Map<string,{attempt:number;at:number}>()),
    pendingRef = useRef<Pending[]>([]),
    sendFn = useRef<(p:Pending)=>Promise<void>>(async()=>{}),
    sendBusy = useRef(new Set<string>()),
    storingRef = useRef(new Set<string>()),
    refreshPending = useRef(false);
  pendingRef.current = pending;
  const active = chats.find((c) => c.id === selected) ||
    (selectedMetadata?.id === selected ? selectedMetadata : undefined);
  const presenceLabel = (c: Chat) => c.onlineCount === undefined ? t("presenceUnknown") :
    c.kind === "group" ? `${c.onlineCount.toLocaleString(lang === "fa" ? "fa-IR" : "en-US")} ${t("presenceOnline")}` :
    t(c.onlineCount > 0 ? "presenceOnline" : "presenceOffline");
  const visiblePending = historyDepth ? [] : pending.filter((p) =>
    p.chat === selected && !messages.some((m) => m.senderId===user?.id && m.clientId === p.clientId),
  ).slice(-100);
  const remainingSlots = 100 - visiblePending.length;
  const visibleMessages = remainingSlots ? messages.slice(-remainingSlots) : [];
  // Messaging is encrypted-only even while an old cached chat list refreshes.
  const activeSecure = !!selected;
  const localResults=activeSecure&&messageQuery.trim()?visibleMessages.filter(m=>m.secure&&!m.deletedAt&&(secureIndex[m.id]||"").toLocaleLowerCase().includes(messageQuery.trim().toLocaleLowerCase())).map(m=>({...m,body:secureIndex[m.id]})): [];
  const displaySearchResults=activeSecure?localResults:searchResults;
  const onSearchText=useCallback((chat:string,id:number,text:string|null)=>{
    if(activeUser.current?.id!==user?.id||selectedRef.current!==chat)return;
    setSecureIndex(old=>{if(text===null){if(!(id in old))return old;const next={...old};delete next[id];return next;}if(old[id]===text)return old;return {...old,[id]:text};});
  },[user?.id]);

  const deviceCrypto = useDeviceCrypto(
    secureContext ? user?.id || "" : "",
    secureContext && activeSecure ? selected : "",
  );
  const currentDevice=deviceCrypto.own.find(d=>d.id===deviceCrypto.local?.id&&d.active);
  const secureDirectory=deviceCrypto.directory;
  const secureDevices=secureDirectory?.devices.filter(d=>d.active)||[];
  const secureStatus:Word=!secureContext?"httpsNeeded":
    !deviceCrypto.local||!currentDevice?"securitySetup":
    !secureDirectory?"securityPreparing":
    secureDirectory.members.some(m=>!secureDevices.some(d=>d.userId===m.id))?"securityMissing":
    secureDevices.some(d=>!isTrusted(d,deviceCrypto.local,deviceCrypto.pins,secureDirectory.firstContact))?"securityNeedsVerify":
    secureDevices.some(d=>!independentlyVerified(d,deviceCrypto.local,deviceCrypto.pins))?"securityProvisional":"securityReady";
  async function startEncryptedChat(){
    if(!user||!active||!secureContext||(activeSecure&&(!secureDirectory||secureDirectory.firstContact)))return;
    if(activeSecure&&!window.confirm(t("securityLegacyHint")))return;
    const source=active.id,gen=generation.current;
    setError("");setActBusy(true);
    try{
      const members=await api<ChatMember[]>("chats/"+encodeURIComponent(source)+"/members");
      if(gen!==generation.current||selectedRef.current!==source)return;
      const result=await api<{id:string}>("chats",{kind:active.kind,title:active.kind==="group"?active.title:"",members:members.filter(m=>m.id!==user.id).map(m=>m.id),encrypted:true,firstContact:true});
      if(gen!==generation.current||selectedRef.current!==source)return;
      knownSecure.current.add(result.id);await refreshChats();choose(result.id);
    }catch(e){if(gen===generation.current)setError((e as Error).message);}
    finally{if(gen===generation.current)setActBusy(false);}
  }
  const clearPresence = useCallback(() => {
    chatsRef.current = chatsRef.current.map((c) => ({...c, onlineCount: undefined}));
    setChats(chatsRef.current);
    setSelectedMetadata((c) => c ? {...c, onlineCount: undefined} : c);
    setChatMembers((v) => v.map((m) => ({...m, online: undefined})));
  }, []);
  const persistDrafts = (v: Record<string, string>) =>
    Object.fromEntries(
      Object.entries(v).filter(([id]) => !knownSecure.current.has(id)),
    );
  // Updating can never silently lose an in-memory encrypted draft. Such
  // drafts may belong to a different, currently hidden conversation. The
  // user can explicitly confirm discarding them without persisting plaintext.
  // In-flight work and unsaved management forms still block a reload.
  const updateBlocked = calls.room || calls.busy
    ? (lang==="fa"?"ابتدا تماس را پایان دهید.":"End the active call before updating.")
    : recording || sealing || sending.length || storing.length || pickedFile?.optimizing
      ? (lang==="fa"?"منتظر پایان ضبط، رمزنگاری، ارسال یا ذخیره بمانید.":"Wait for recording, encryption, sending or saving to finish.")
      : busy || actBusy || messageBusy!==null
        ? (lang==="fa"?"منتظر پایان عملیات جاری بمانید.":"Wait for the current operation to finish.")
        : modal==="scheduleMessage" || modal==="createPoll" || modal==="chatPreferences" || modal==="forward"
          ? (lang==="fa"?"ابتدا فرم باز را ببندید.":"Close the open form before updating.")
          : user?.id && loadedLocal!==user.id
            ? (lang==="fa"?"منتظر بارگذاری داده‌های محلی بمانید.":"Wait for local data to load.")
            : "";
  const privateDrafts=Object.entries(drafts).filter(([id,value])=>value.trim()&&knownSecure.current.has(id)).sort(([a],[b])=>a.localeCompare(b));
  const draftNotice=privateDrafts.length||pickedFile||editing
    ? (lang==="fa"?"پیش‌نویس‌های رمزنگاری‌شده یا فایل‌های ارسال‌نشده فقط با تأیید شما هنگام به‌روزرسانی حذف می‌شوند.":"Unsent encrypted drafts or selected files are lost on reload only if you confirm.")
    : "";
  const updateSnapshot = useRef({ blocked:updateBlocked, userID:user?.id||"", loadedLocal, drafts:persistDrafts(drafts), privateDrafts, pending, pickedFile, editing:editing?.id||0, editText:editing?editText:"" });
  updateSnapshot.current={blocked:updateBlocked,userID:user?.id||"",loadedLocal,drafts:persistDrafts(drafts),privateDrafts,pending,pickedFile,editing:editing?.id||0,editText:editing?editText:""};
  const updateConsent=useRef<typeof updateSnapshot.current|null>(null);
  const sameTransient=(a:typeof updateSnapshot.current,b:typeof updateSnapshot.current)=>
    a.userID===b.userID && a.pickedFile===b.pickedFile && a.editing===b.editing && a.editText===b.editText &&
    JSON.stringify(a.privateDrafts)===JSON.stringify(b.privateDrafts);
  async function beforeUpdateReload(phase:UpdatePhase) {
    if(phase==="prepare")updateConsent.current=null;
    const current=updateSnapshot.current;
    if(current.blocked)return false;
    if((current.privateDrafts.length||current.pickedFile||current.editing)&&
      (!updateConsent.current||!sameTransient(current,updateConsent.current))){
      const count=current.privateDrafts.length;
      const prompt=lang==="fa"
        ? `با به‌روزرسانی، ${count} پیش‌نویس رمزنگاری‌شده و هر فایل یا ویرایش ارسال‌نشده از بین می‌رود. پیام‌های ارسال‌شده، صف ذخیره‌شده و کلیدها حفظ می‌شوند. ادامه می‌دهید؟`
        : `Updating reloads GoChat and discards ${count} unsent encrypted draft(s) and any selected file or unsaved edit. Sent messages, the saved outbox and encryption keys are preserved. Continue?`;
      if(!window.confirm(prompt))return false;
      updateConsent.current=current;
    }
    if(current.userID){
      if(current.loadedLocal!==current.userID)return false;
      // Save only non-secure drafts, then verify that pending messages have
      // actually reached IndexedDB; a failed earlier write cannot be ignored.
      await saveDrafts(current.userID,current.drafts);
      const durable=await loadLocal(current.userID);
      if(current.pending.some(item=>!durable.pending.some(saved=>saved.clientId===item.clientId&&saved.chat===item.chat)))throw Error("unsaved");
    }
    const latest=updateSnapshot.current;
    return !latest.blocked&&sameTransient(current,latest)&&
      JSON.stringify(current.drafts)===JSON.stringify(latest.drafts)&&
      current.pending.map(p=>p.clientId).join(",")===latest.pending.map(p=>p.clientId).join(",");
  }
  function errorText(s: string) {
    return s && s in words[lang]
      ? t(s as Word)
      : /crypto|device|encrypted|envelope|fingerprint|unverified/.test(s)
        ? cryptoError(lang, s)
        : t("error");
  }
  useEffect(() => {
    setSecureContext(window.isSecureContext && Boolean(window.crypto?.subtle));
    const l = localStorage.getItem("gochat-lang");
    if (l === "fa" || l === "en") setLang(l);
    const th = localStorage.getItem("gochat-theme");
    if (th === "light" || th === "dark" || th === "system") setTheme(th);
    const install = (e: Event) => {
      e.preventDefault();
      setInstallEvent(e as InstallEvent);
    };
    window.addEventListener("beforeinstallprompt", install);
    return () => window.removeEventListener("beforeinstallprompt", install);
  }, []);
  useEffect(() => {
    document.documentElement.lang = lang;
    document.documentElement.dir = lang === "fa" ? "rtl" : "ltr";
    localStorage.setItem("gochat-lang", lang);
  }, [lang]);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    localStorage.setItem("gochat-theme", theme);
  }, [theme]);
  const reset = useCallback((keepOutbox = false) => {
    const previous = activeUser.current?.id;
    if (previous && !keepOutbox) void clearLocal(previous).catch(() => {});
    for (const controller of uploadControllers.current.values())
      controller.abort();
    uploadControllers.current.clear();
    localOwner.current = "";
    notificationLatest.current = null;notificationSeq.current++;
    setSecureIndex({});setMentionToken(null);setMentionPeople([]);setMessageQuery("");setFolders([]);setFolderFilter("");setArchiveFilter("0");
    setLoadedLocal("");
    setStorageFailed(false);
    setPendingErrors({});
    setForwardSource(null);setForwardTargets([]);setForwardTarget(null);setPins([]);setTypingPeople([]);setUnreadAnchor(0);setFocusID(0);
    storingRef.current.clear();
    setStoring([]);
    setUploadProgress({});
    setPickedFile(null);
    setRecording(false);
    setNotifyEnabled(false);
    notifyRef.current = false;
    generation.current++;
    activeUser.current = null;
    selectedRef.current = "";
    setUser(null);
    setAdminOpen(false);
    setSafetyTarget(null);
    setGamesOpen(false);
    setCryptoPanel(null);
    knownSecure.current.clear();
    sealBusy.current = false;
    setSealing(false);
    setMessageBusy(null);
    setSearchLoading(false);
    setMembersLoading(false);
    setReplying(null);
    setEditing(null);
    setActionMenu(null);
    setConfirmDelete(null);
    setChatMembers([]);
    setSearchResults([]);
    historyStack.current = [];
    setHistoryDepth(0);
    messageRequest.current?.abort();
    messageRequest.current = null;
    serverRevisions.current = {};
    syncedRevision.current = {};
    serverLatest.current = {};
    syncedLatest.current = {};
    messageEpoch.current++;
    setSelected("");
    setUnreadAnchor(0);setFocusID(0);setTypingPeople([]);setForwardSource(null);setPins([]);
    setSelectedMetadata(null);
    setMessages([]);
    setChats([]);
    chatsRef.current = [];
    metadataCache.current.clear();
    messagesRef.current=[];
    setSyncLatency(0);
    setChatPage(0);
    setDrafts({});
    setPending([]);
    setSending([]);
    setModal(null);
    setInvite("");setInviteExpiry(0);setSessionList([]);
    setConnected(false);
    setError("");
    lastRead.current = {};
    lastDelivered.current = {};
    retrySchedule.current.clear();
    sendBusy.current.clear();
    clearingChats.current.clear();
    discardedClients.current.clear();
    setScreen("login");
  }, []);
  const onAuth = useCallback((u: User) => {
    generation.current++;
    activeUser.current = u;
    notificationLatest.current = null;notificationSeq.current++;
    setSecureIndex({});setMentionToken(null);setMentionPeople([]);setMessageQuery("");setFolders([]);setFolderFilter("");setArchiveFilter("0");
    setUser(u);
    setScreen("chat");
    setForm({ username: "", name: "", password: "", token: "" });
    setManualCryptoSetup(false);
    setError("");
  }, []);
  useEffect(() => {
    if (!user?.id) return;
    const id = user.id;
    let stopped = false;
    localOwner.current = id;
    setLoadedLocal("");
    setStorageFailed(false);
    try {
      setNotifyEnabled(browserNotificationState() === "granted" && localStorage.getItem("gochat-notify:" + id) === "1");
    } catch {}
    loadLocal(id)
      .then((v) => {
        if (!stopped && localOwner.current === id) {
          setDrafts(v.drafts);
          setPending(v.pending);
        }
      })
      .catch(() => {
        if (!stopped) setStorageFailed(true);
      })
      .finally(() => {
        if (!stopped && localOwner.current === id) setLoadedLocal(id);
      });
    return () => {
      stopped = true;
    };
  }, [user?.id]);
  useEffect(() => {
    if (!user?.id || loadedLocal !== user.id || localOwner.current !== user.id)
      return;
    void saveDrafts(user.id, persistDrafts(drafts)).catch(
      () => setStorageFailed(true),
    );
  }, [user?.id, loadedLocal, drafts]);
  async function enableNotifications() {
    const account = activeUser.current?.id;
    const gen = generation.current;
    if (!account) return false;
    rememberNotificationChoice(account);
    const permission = browserNotificationState();
    if (permission === "unavailable") {
      setError("notifyDenied");
      return false;
    }
    // A user may have just changed browser site permissions. Re-check via
    // requestPermission on explicit Enable clicks, even if the cached
    // permission reads "denied"; the browser still controls the prompt.
    try {
      // Only a user click reaches this function. Do not request permission on mount.
      const result = permission === "granted" ? permission : await Notification.requestPermission();
      if (gen !== generation.current || activeUser.current?.id !== account) return false;
      if (result !== "granted") {
        setError("notifyDenied");
        return false;
      }
      localStorage.setItem("gochat-notify:" + account, "1");
      setNotifyEnabled(true);
      setError("");
      return true;
    } catch {
      if (gen === generation.current) setError("notifyDenied");
      return false;
    }
  }
  async function toggleNotifications() {
    const account = activeUser.current?.id;
    if (!account) return;
    if (notifyEnabled) {
      rememberNotificationChoice(account);
      setNotifyEnabled(false);
      notifyRef.current = false;
      try { localStorage.removeItem("gochat-notify:" + account); } catch {}
      return;
    }
    await enableNotifications();
  }
  async function saveProfile(e: FormEvent) {
    e.preventDefault();
    setActBusy(true);
    setError("");
    const gen = generation.current;
    try {
      const next = await api<User>("me/profile", {
        name: profileName,
        bio: profileBio,
      });
      if (gen !== generation.current) return;
      activeUser.current = next;
      setUser(next);
      setProfileSaved(true);
      void refreshChats();
    } catch (e) {
      if (gen === generation.current) setError((e as Error).message);
    } finally {
      if (gen === generation.current) setActBusy(false);
    }
  }
  const boot = useCallback(async () => {
    setScreen("loading");
    setError("");
    try {
      const status = await api<{ needsSetup: boolean }>("status");
      if (status.needsSetup) {
        void clearAllLocal().catch(() => {});
        setScreen("setup");
        return;
      }
      try {
        onAuth(await api<User>("me"));
      } catch (e) {
        if ((e as Error).message === "unauthorized") {
          setScreen("login");
        } else throw e;
      }
    } catch {
      setScreen("error");
    }
  }, [onAuth]);
  useEffect(() => {
    void boot();
  }, [boot]);
  useEffect(()=>{ if(screen!=="error")return;const retry=()=>void boot();window.addEventListener("online",retry);return()=>window.removeEventListener("online",retry);},[screen,boot]);
  async function submitAuth(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const path =
        screen === "setup"
          ? "setup"
          : screen === "register"
            ? "register"
            : "login";
      const gen=generation.current;
      const authenticated=await api<User>(path,form);
      // The submitted password is already the user's current authentication
      // proof. Enroll this browser if needed, never store the password.
      // An existing/revoked key is never silently replaced.
      try{if(!manualCryptoSetup)await provisionLoginDevice(authenticated.id,form.password,()=>generation.current===gen);}
      catch{/* Login succeeded. Encryption setup remains available in settings. */}
      if(generation.current===gen)onAuth(authenticated);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  const refreshChats = useCallback(async () => {
    const gen = generation.current;
    const requestId = ++chatRefreshSeq.current;
    const opts = listOptions.current;
    const params = new URLSearchParams({ offset: String(opts.page * 100), q: opts.search.trim(), kind: opts.filter === "all" ? "" : opts.filter,folder:opts.folderFilter,archive:opts.archiveFilter });
    const started=performance.now();
    const load=async(route:string)=>{
      const cache=metadataCache.current.get(route);
      const response=await fetch("/api/v1/"+route,{credentials:"same-origin",cache:"no-store",
        headers:cache?.etag?{"If-None-Match":cache.etag}:{}});
      if(response.status===304&&cache)return cache.rows;
      const data=await response.json().catch(()=>({error:"error"}));
      if(!response.ok)throw Error(data.error||"error");
      const rows=data as Chat[],etag=response.headers.get("etag");
      if(etag&&gen===generation.current&&requestId===chatRefreshSeq.current){
        const m=metadataCache.current;
        m.delete(route);m.set(route,{etag,rows});while(m.size>6)m.delete(m.keys().next().value!);
      }
      return rows;
    };
    try {
      const v = await load("chats?" + params);
      const id = selectedRef.current;
      const selectedChat = id && (v.find((c) => c.id === id) ||
        (await load("chats?id=" + encodeURIComponent(id)))[0]);
      if (
        gen === generation.current &&
        activeUser.current &&
        requestId === chatRefreshSeq.current &&
        opts.page === listOptions.current.page && opts.search === listOptions.current.search && opts.filter === listOptions.current.filter && opts.folderFilter===listOptions.current.folderFilter && opts.archiveFilter===listOptions.current.archiveFilter
      ) {
        setSyncLatency(old=>old?Math.round(old*.7+(performance.now()-started)*.3):Math.round(performance.now()-started));
        const all = selectedChat ? [...v, selectedChat] : v;
        for (const c of all) if (c.encrypted) knownSecure.current.add(c.id);
        chatsRef.current = v;
        setChats(v);
        if (selectedRef.current === id) setSelectedMetadata(selectedChat || null);
        serverRevisions.current = Object.fromEntries(
          all.map((c) => [c.id, c.revision]),
        );
        serverLatest.current = Object.fromEntries(all.map((c) => [c.id, c.lastMessageId]));
        if (
          id && selectedRef.current === id && !selectedChat
        ) {
          selectedRef.current = "";
          setSecureIndex({});setMentionToken(null);setMentionPeople([]);setMessageQuery("");
          setSelected("");
          setMessages([]);
          setReplying(null);
          setEditing(null);
          setModal(null);
          setSearchResults([]);
          setChatMembers([]);
          messageEpoch.current++;
          messageRequest.current?.abort();
          historyStack.current = [];
          setHistoryDepth(0);
        }
      }
    } catch (e) {
      if (gen === generation.current && (e as Error).message === "unauthorized")
        reset(true);
      else if (gen === generation.current && requestId === chatRefreshSeq.current) clearPresence();
    }
  }, [reset, clearPresence]);
  const refreshNotificationCursor=useCallback(async()=>{
    if(!notifyRef.current||typeof Notification==="undefined"||Notification.permission!=="granted"||!activeUser.current){notificationLatest.current=null;return;}
    const gen=generation.current,seq=++notificationSeq.current;
    try{
      const data=await api<{latest:number}>("chat-notifications");
      if(gen!==generation.current||seq!==notificationSeq.current||!notifyRef.current)return;
      const previous=notificationLatest.current;
      notificationLatest.current=Math.max(previous||0,data.latest);
      if(previous===null||data.latest<=previous||document.visibilityState!=="hidden")return;
      const body=words[languageRef.current].newMessages;
      try{const reg=await navigator.serviceWorker?.getRegistration();if(gen!==generation.current||!notifyRef.current)return;
        if(reg)await reg.showNotification("GoChat",{body,tag:"gochat-unread",icon:"/icon-192.png"});
        else new Notification("GoChat",{body,tag:"gochat-unread",icon:"/icon-192.png"});
      }catch{}
    }catch{}
  },[]);
  const refreshFolders=useCallback(async()=>{const gen=generation.current;try{const rows=await api<string[]>("chat-folders");if(gen===generation.current){setFolders(rows);setFolderFilter(f=>f&&!rows.includes(f)?"":f);}}catch{}},[]);
  useEffect(()=>{if(user?.id)void refreshFolders();},[user?.id,refreshFolders]);
  useEffect(()=>{if(notifyEnabled)void refreshNotificationCursor();else {notificationLatest.current=null;notificationSeq.current++;}},[notifyEnabled,refreshNotificationCursor]);
  const refreshPresence = useCallback(async () => {
    const gen = generation.current;
    const request = ++presenceSeq.current;
    const memberChat = modalRef.current === "members" ? selectedRef.current : "";
    const ids = [...new Set([...chatsRef.current.map((c) => c.id), selectedRef.current].filter(Boolean))];
    if (!ids.length || !activeUser.current) return;
    try {
      const params = new URLSearchParams({ ids: ids.join(","), memberChat });
      const result = await api<Record<string, ChatPresence>>("chats/presence?" + params);
      if (gen !== generation.current || request !== presenceSeq.current) return;
      const apply = (c: Chat) => result[c.id] ? {...c, onlineCount: result[c.id].onlineCount} : c;
      chatsRef.current = chatsRef.current.map(apply);
      setChats(chatsRef.current);
      setSelectedMetadata((c) => c ? apply(c) : c);
      if (memberChat && selectedRef.current === memberChat && modalRef.current === "members" && result[memberChat]) {
        const online = new Set(result[memberChat].onlineIds || []);
        setChatMembers((v) => v.map((m) => ({...m, online: online.has(m.id)})));
      }
    } catch { if (gen === generation.current && request === presenceSeq.current) clearPresence(); }
  }, [clearPresence]);
  useEffect(() => {
    if (!user) return;
    setLoadingChats(true);
    const timer = setTimeout(() => { void refreshChats().finally(() => setLoadingChats(false)); }, 180);
    return () => clearTimeout(timer);
  }, [user, chatPage, search, filter, folderFilter, archiveFilter, refreshChats]);
  const fetchMessages = useCallback(
    async (id: string, navigate = false) => {
      const gen = generation.current;
      const epoch = messageEpoch.current;
      const before = historyStack.current.at(-1);
      const revision = serverRevisions.current[id] || 0;
      const latest = serverLatest.current[id] || 0;
      if (!navigate && syncedRevision.current[id] === revision &&
          (before !== undefined || (syncedLatest.current[id] === latest && (lastDelivered.current[id] || 0) >= latest &&
            (document.visibilityState !== "visible" || (lastRead.current[id] || 0) >= latest)))) return;
      if (messageRequest.current && !navigate) return;
      messageRequest.current?.abort();
      const controller = new AbortController();
      messageRequest.current = controller;
      try {
        const base="chats/"+encodeURIComponent(id)+"/messages";
        const fetched=syncedLatest.current[id]||0;
        const deltaEligible=!navigate&&before===undefined&&syncedRevision.current[id]===revision&&fetched>0&&latest>=fetched;
        let delta=deltaEligible;
        let next:Msg[];
        if(delta){
          // For unchanged revision, new messages are append-only. A read receipt
          // can be retried without refetching old messages. Large backlogs fall
          // back to the latest bounded page, never an unbounded catch-up loop.
          next=latest>fetched?await api<Msg[]>(base+"?after="+fetched,undefined,controller.signal):[];
          if(next.length===100&&(next.at(-1)?.id||0)<latest){delta=false;next=await api<Msg[]>(base,undefined,controller.signal);}
        }else next=await api<Msg[]>(base+(before?"?before="+before:""),undefined,controller.signal);
        if (
          gen !== generation.current ||
          selectedRef.current !== id ||
          epoch !== messageEpoch.current || controller.signal.aborted
        )
          return;
        if (navigate && before && !next.length && historyStack.current.length) {
          historyStack.current.pop();
          setHistoryDepth(historyStack.current.length);
          setHasOlder(false);
          return true;
        }
        syncedRevision.current[id] = revision;
        const actualMax=next.at(-1)?.id||0;
        if (before===undefined) syncedLatest.current[id]=delta?Math.max(fetched,actualMax):actualMax;
        if(delta){
          // A send may already have inserted the same message optimistically.
          if(next.length){
            setMessages(previous=>{
              const map=new Map(previous.map(m=>[m.id,m]));
              for(const m of next)map.set(m.id,m);
              return [...map.values()].sort((a,b)=>a.id-b.id).slice(-100);
            });
            if(messagesRef.current.length+next.length>100||next.length===100)setHasOlder(true);
          }
        }else{
          setHasOlder(next.length===100);
          setMessages(next);
        }
        const max = delta?Math.max(fetched,actualMax):actualMax;
        if (before === undefined && max > (lastDelivered.current[id] || 0)) {
          lastDelivered.current[id] = max;
          void api("chats/"+encodeURIComponent(id)+"/delivered", {through:max}).catch(()=>{ delete lastDelivered.current[id]; });
        }
        if (
          before === undefined && max > (lastRead.current[id] || 0) &&
          document.visibilityState === "visible"
        ) {
          lastRead.current[id] = max;
          api("chats/" + encodeURIComponent(id) + "/read", {
            through: lastRead.current[id],
          })
            .then(refreshChats)
            .catch(() => {
              delete lastRead.current[id];
            });
        }
        return true;
      } catch (e) {
        if (gen !== generation.current || epoch !== messageEpoch.current || controller.signal.aborted)
          return;
        if ((e as Error).message === "unauthorized") reset(true);
        else if (selectedRef.current === id) {
          if ((e as Error).message === "not_found") {
            selectedRef.current = "";
            setSecureIndex({});setMentionToken(null);setMentionPeople([]);setMessageQuery("");
            setSelected("");
            setMessages([]);
            setModal(null);
            setSearchResults([]);
            setChatMembers([]);
            setSelectedMetadata(null);
            historyStack.current = [];
            setHistoryDepth(0);
            messageEpoch.current++;
            void refreshChats();
          } else setError("serverDown");
        }
      } finally { if (messageRequest.current === controller) messageRequest.current = null; }
    },
    [refreshChats, reset],
  );
  useEffect(() => {
    if (!user) return;
    let closed = false,
      socket: WebSocket | null = null,
      timer: ReturnType<typeof setTimeout>,
      backoff = 500;
    let presenceTimer: ReturnType<typeof setTimeout> | undefined;
    let dataSyncTimer:ReturnType<typeof setTimeout>|undefined;
    let queued = false;
    const sync = async () => {
      if (closed) return;
      if (refreshPending.current) {
        queued = true;
        return;
      }
      refreshPending.current = true;
      try {
        await refreshChats();
        void refreshNotificationCursor();
        if (modalRef.current === "members") void refreshPresence();
        if (selectedRef.current) await fetchMessages(selectedRef.current);
      } finally {
        refreshPending.current = false;
        if (queued && !closed) {
          queued = false;
          void sync();
        }
      }
    };
    const connect = () => {
      if (closed) return;
      socket = new WebSocket(
        (location.protocol === "https:" ? "wss://" : "ws://") +
          location.host +
          "/ws",
      );
      socket.onopen = () => {
        setConnected(true);
        backoff = 500;
        void sync();
      };
      socket.onmessage = (event) => {
        try {
          const eventType=JSON.parse(event.data).type;
          if(eventType==="typing"){if(!lowBandwidthRef.current)window.dispatchEvent(new Event("gochat-typing"));return;}
          if (eventType === "presence") {
            if (!presenceTimer) presenceTimer = setTimeout(() => { presenceTimer = undefined; if (!closed) void refreshPresence(); }, lowBandwidthRef.current?2500:180);
            return;
          }
        } catch { /* backwards-compatible generic sync */ }
        window.dispatchEvent(new Event("gochat-sync"));
        if(lowBandwidthRef.current){
          if(!dataSyncTimer)dataSyncTimer=setTimeout(()=>{dataSyncTimer=undefined;void sync();},400);
        }else void sync();
      };
      socket.onerror = () => socket?.close();
      socket.onclose = () => {
        if (!closed) {
          setConnected(false);
          timer = setTimeout(connect, backoff);
          backoff = Math.min(backoff * 2, 15000);
        }
      };
    };
    connect();
    const reconnect = () => {
      if (closed) return;
      if (!socket || socket.readyState === WebSocket.CLOSED) { clearTimeout(timer); connect(); }
      void sync();
    };
    window.addEventListener("online",reconnect);
    const onVisible = () => {
      if (document.visibilityState === "visible") void sync();
    };
    document.addEventListener("visibilitychange", onVisible);
    let poll:ReturnType<typeof setTimeout>;
    const schedulePoll=()=>{
      poll=setTimeout(()=>{
        if(closed)return;
        void sync();schedulePoll();
      },lowBandwidthRef.current&&socket?.readyState===WebSocket.OPEN?60000:15000);
    };
    schedulePoll();
    return () => {
      closed = true;
      clearTimeout(timer);
      clearTimeout(presenceTimer);
      clearTimeout(poll);
      clearTimeout(dataSyncTimer);
      document.removeEventListener("visibilitychange", onVisible);
      window.removeEventListener("online",reconnect);
      socket?.close();
    };
  }, [user, refreshChats, fetchMessages, refreshPresence, refreshNotificationCursor]);
  const choose = useCallback(
    (id: string) => {
      messageRequest.current?.abort();
      messageRequest.current = null;
      selectedRef.current = id;
      timelineView.current={chat:id,depth:0,anchor:"",offset:0,atBottom:true};
      setShowLatest(false);setWorkspaceMenu(null);
      setSecureIndex({});setMentionToken(null);setMentionPeople([]);setMessageQuery("");setSearchResults([]);
      setUnreadAnchor(chatsRef.current.find(c=>c.id===id)?.firstUnread||0);setFocusID(0);setTypingPeople([]);setForwardSource(null);setPins([]);
      setSelectedMetadata(chatsRef.current.find((c) => c.id === id) || null);
      setPickedFile(null);
      setRecording(false);
      messageEpoch.current++;
      historyStack.current = [];
      setHistoryDepth(0);
      setLoadingOlder(false);
      delete syncedRevision.current[id];
      delete syncedLatest.current[id];
      setReplying(null);
      setEditing(null);
      setActionMenu(null);
      setConfirmDelete(null);
      setSelected(id);
      setMessages([]);
      setHasOlder(true);
      delete lastRead.current[id];
      setError("");
      setLoadingMessages(true);
      if (!chatsRef.current.some((c) => c.id === id)) void refreshChats();
      fetchMessages(id, true).finally(() => {
        if (selectedRef.current === id) setLoadingMessages(false);
      });
    },
    [fetchMessages, refreshChats],
  );
  function closeChat() {
    messageEpoch.current++;
    messageRequest.current?.abort();
    messageRequest.current = null;
    selectedRef.current = "";
    timelineView.current={chat:"",depth:0,anchor:"",offset:0,atBottom:true};
    setShowLatest(false);setWorkspaceMenu(null);
    setSecureIndex({});setMentionToken(null);setMentionPeople([]);setMessageQuery("");
    setSelected("");
    setSelectedMetadata(null);
    setMessages([]);
    setSearchResults([]);
    setModal(null);
    setCryptoPanel(null);
    setReplying(null);
    setEditing(null);
    historyStack.current = [];
    setHistoryDepth(0);
  }
  async function deleteConversation() {
    const chat = selectedRef.current, owner = activeUser.current?.id;
    if (!chat || !owner || actBusy || clearingChats.current.has(chat)) return;
    if (loadedLocal!==owner || sealBusy.current || recording || pending.some(p=>p.chat===chat && (sendBusy.current.has(p.clientId)||storingRef.current.has(p.clientId)))) {
      setError("deleteChatBusy"); return;
    }
    clearingChats.current.add(chat);
    setActBusy(true); setError("");
    try {
      await api("chats/"+encodeURIComponent(chat)+"/delete",{scope:chatDeleteScope});
      if(activeUser.current?.id!==owner) return;
      for(const p of pending) if(p.chat===chat) discardedClients.current.add(p.clientId);
      void clearPendingChat(owner,chat).catch(()=>setStorageFailed(true));
      setPending(v=>v.filter(p=>p.chat!==chat));
      setDrafts(v=>{const next={...v};delete next[chat];return next});
      setPendingErrors(v=>{const next={...v};for(const p of pending) if(p.chat===chat) delete next[p.clientId];return next});
      if (selectedRef.current===chat) {
        setPickedFile(null); setRecording(false); setActionMenu(null); setConfirmDelete(null);
        closeChat();
      }
      void refreshChats();
    } catch(e) {
      if(activeUser.current?.id===owner) setError((e as Error).message);
    } finally { clearingChats.current.delete(chat); if(activeUser.current?.id===owner) setActBusy(false); }
  }
  async function navigateMessages(direction: "older" | "newer" | "latest") {
    if (!selected || loadingOlder) return;
    const id = selected;
    const previous = [...historyStack.current];
    if (direction === "older") {
      const before = visibleMessages[0]?.id || ((messages.at(-1)?.id || 0) + 1);
      if (before < 2) return;
      historyStack.current.push(before);
    } else if (direction === "newer") historyStack.current.pop();
    else historyStack.current = [];
    setHistoryDepth(historyStack.current.length);
    setLoadingOlder(true);
    messageEpoch.current++;
    const ok = await fetchMessages(id, true);
    if (selectedRef.current === id) {
      if (!ok) { historyStack.current = previous; setHistoryDepth(previous.length); }
      setLoadingOlder(false);
    }
  }
  // Only follow the bottom while the reader is already near it. If reading an
  // earlier part of the current page, anchor the first visible message by ID
  // (not by pixel scrollHeight, which is wrong when the 100-item window rotates).
  const rememberTimeline = useCallback(() => {
    const box=timeline.current;
    if(!box||!selectedRef.current||loadingOlder||loadingMessages)return;
    const rect=box.getBoundingClientRect();
    const atBottom=box.scrollHeight-box.scrollTop-box.clientHeight<=72;
    const node=Array.from(box.querySelectorAll<HTMLElement>("[data-message-id]"))
      .find(el=>el.getBoundingClientRect().bottom>=rect.top+4);
    timelineView.current={chat:selectedRef.current,depth:historyDepth,
      anchor:node?.dataset.messageId||"",offset:node?node.getBoundingClientRect().top-rect.top:0,atBottom};
    setShowLatest(!atBottom&&!historyDepth);
  },[historyDepth,loadingOlder,loadingMessages]);
  const keepTimeline = useCallback(() => {
    const box=timeline.current;
    if(!box||loadingOlder||loadingMessages||!selected||focusID)return;
    const view=timelineView.current;
    if(view.chat!==selected||view.depth!==historyDepth){
      box.scrollTop=historyDepth?0:box.scrollHeight;
    }else if(!historyDepth&&view.atBottom){
      box.scrollTop=box.scrollHeight;
    }else if(view.anchor){
      const node=box.querySelector<HTMLElement>('[data-message-id="'+view.anchor+'"]');
      if(node)box.scrollTop+=node.getBoundingClientRect().top-box.getBoundingClientRect().top-view.offset;
      // If the oldest row was rotated out of the bounded page, clamp to the
      // closest remaining position without unexpectedly jumping to the bottom.
      else box.scrollTop=Math.min(box.scrollTop,Math.max(0,box.scrollHeight-box.clientHeight));
    }
    rememberTimeline();
  },[historyDepth,loadingOlder,loadingMessages,rememberTimeline,selected,focusID]);
  useLayoutEffect(()=>{
    keepTimeline();
  },[messages,visiblePending.length,historyDepth,keepTimeline]);
  useEffect(()=>{
    const box=timeline.current,content=timelineContent.current;
    if(!box||!content||typeof ResizeObserver==="undefined")return;
    // Media decoding, decrypted content and virtual keyboard resizes can all
    // change the timeline's height without a new message or network request.
    const observer=new ResizeObserver(()=>keepTimeline());
    observer.observe(box);observer.observe(content);
    return()=>observer.disconnect();
  },[selected,loadingMessages,loadingOlder,keepTimeline]);
  function jumpToLatest(){
    if(historyDepth){void navigateMessages("latest");return;}
    const box=timeline.current;
    if(box){box.scrollTop=box.scrollHeight;rememberTimeline();}
  }
  useEffect(()=>{
    if(!workspaceMenu)return;
    const closeOutside=(event:PointerEvent)=>{
      const wrap=workspaceMenu==="chat"?chatMenuWrap.current:composeMenuWrap.current;
      if(wrap&&!wrap.contains(event.target as Node))setWorkspaceMenu(null);
    };
    const closeOnEscape=(event:KeyboardEvent)=>{
      if(event.key!=="Escape")return;
      event.stopPropagation();
      const wrap=workspaceMenu==="chat"?chatMenuWrap.current:composeMenuWrap.current;
      setWorkspaceMenu(null);
      wrap?.querySelector<HTMLButtonElement>(".workspace-menu-toggle")?.focus();
    };
    document.addEventListener("pointerdown",closeOutside);
    document.addEventListener("keydown",closeOnEscape,true);
    return()=>{
      document.removeEventListener("pointerdown",closeOutside);
      document.removeEventListener("keydown",closeOnEscape,true);
    };
  },[workspaceMenu]);
  useEffect(()=>{setWorkspaceMenu(null);},[modal,cryptoPanel,safetyTarget,gamesOpen,selected]);
  async function focusMessage(mid:number) {
    if(!selectedRef.current||!mid)return;
    const id=selectedRef.current;
    setModal(null);setFocusID(mid);setUnreadAnchor(v=>v===mid?0:v);
    if(visibleMessages.some(m=>m.id===mid)) return;
    historyStack.current=[mid+1];setHistoryDepth(1);setLoadingOlder(true);
    messageEpoch.current++;
    await fetchMessages(id,true);
    if(selectedRef.current===id)setLoadingOlder(false);
  }
  useEffect(()=>{
    if(!focusID||loadingMessages||loadingOlder)return;
    const frame=requestAnimationFrame(()=>{
      const node=timeline.current?.querySelector('[data-message-id="'+focusID+'"]');
      node?.scrollIntoView({block:"center",behavior:"instant"});
    });
    const timer=setTimeout(()=>setFocusID(0),3000);
    return()=>{cancelAnimationFrame(frame);clearTimeout(timer);};
  },[focusID,loadingMessages,loadingOlder,messages]);
  function notifyTyping(chat:string,active:boolean){
    if(!chat||!navigator.onLine||!activeUser.current||(active&&lowBandwidthRef.current))return;
    const previous=typingSent.current;
    if(active && previous.chat===chat && Date.now()-previous.at<3000)return;
    if(!active && previous.chat!==chat)return;
    typingSent.current=active?{chat,at:Date.now()}:{chat:"",at:0};
    void api("chats/"+encodeURIComponent(chat)+"/typing",{active}).catch(()=>{});
  }
  useEffect(()=>{
    if(!selected||!user?.id||lowBandwidth){setTypingPeople([]);return;}
    let live=true;
    const id=selected;
    const refresh=async()=>{
      try{const values=await api<{name:string;expiresAt:number}[]>("chats/"+encodeURIComponent(id)+"/typing");if(live&&selectedRef.current===id)setTypingPeople(values.map(v=>({...v,expiresAt:Date.now()+Math.min(7000,Math.max(0,v.expiresAt))})));}catch{}
    };
    void refresh();
    window.addEventListener("gochat-typing",refresh);
    const expiry=setInterval(()=>setTypingPeople(v=>v.filter(x=>x.expiresAt>Date.now())),1000);
    return()=>{live=false;window.removeEventListener("gochat-typing",refresh);clearInterval(expiry);notifyTyping(id,false);};
  },[selected,user?.id,connected,lowBandwidth]);
  function openForward(message:Msg,clear?:ClearMessage){
    if(!selected||message.deletedAt||message.gameInvite||message.secure&&!clear)return;
    setForwardSource({chat:selected,message,clear});setForwardQuery("");setForwardPage(0);setForwardTarget(null);setForwardTargets([]);setError("");setActionMenu(null);setModal("forward");
  }
  useEffect(()=>{
    if(modal!=="forward"){setForwardSource(null);setForwardTarget(null);return;}
    let live=true;setForwardLoading(true);
    const timer=setTimeout(()=>{
      api<Chat[]>("chats?archive=all&q="+encodeURIComponent(forwardQuery)+"&offset="+(forwardPage*100)).then(v=>{if(live)setForwardTargets(v);}).catch(e=>{if(live)setError(e.message);}).finally(()=>{if(live)setForwardLoading(false);});
    },150);
    return()=>{live=false;clearTimeout(timer)};
  },[modal,forwardQuery,forwardPage]);
  useEffect(()=>{
    if(modal!=="pins"||!selected)return;
    let live=true;setPinsLoading(true);
    api<Msg[]>("chats/"+encodeURIComponent(selected)+"/pins").then(v=>{if(live)setPins(v);}).catch(e=>{if(live)setError(e.message);}).finally(()=>{if(live)setPinsLoading(false);});
    return()=>{live=false};
  },[modal,selected,active?.revision]);
  async function performForward(){
    const source=forwardSource,target=forwardTarget,owner=activeUser.current?.id,gen=generation.current;
    if(!source||!target||!owner||actBusy||loadedLocal!==owner||pendingRef.current.length>=100)return;
    if(!target.encrypted){setError("encryption_required");return;}
    setActBusy(true);setError("");
    try{
      let file:File|undefined,kind:"file"|"voice"|undefined;
      const body=source.clear?.body??source.message.body;
      if(source.clear?.file){
        const f=source.clear.file;kind=f.kind;
        file=new File([f.data as Uint8Array<ArrayBuffer>],f.name,{type:f.mime});
      }else if(source.message.attachment){
        const f=source.message.attachment;
        const response=await fetch(attachmentURL(source.chat,f.id),{credentials:"same-origin",cache:"no-store"});
        if(!response.ok)throw new Error("not_found");
        const blob=await response.blob();if(blob.size!==f.size||blob.size>maxFileSize)throw new Error("file_too_large");
        file=new File([blob],f.name,{type:f.mime});kind=f.kind==="voice"?"voice":"file";
      }
      if(file&&pendingRef.current.filter(p=>p.file||p.encrypted).length>=6)throw new Error("outbox_full");
      let item:Pending={chat:target.id,clientId:newClientID(),body,file,kind,forwarded:true};
      {
        if(!secureContext||!deviceCrypto.local)throw new Error("crypto_unavailable");
        const encrypted=await encryptMessage(deviceCrypto.local,owner,target.id,item.clientId,body,undefined,deviceCrypto.pins,file,kind,true);
        item={chat:target.id,clientId:item.clientId,body:"",encrypted};
      }
      if(gen!==generation.current)return;
      storingRef.current.add(item.clientId);setStoring(v=>[...v,item.clientId]);pendingRef.current=[...pendingRef.current,item];setPending(v=>[...v,item]);
      await queueMessage(owner,item,persistDrafts(drafts)).catch(()=>setStorageFailed(true));
      storingRef.current.delete(item.clientId);setStoring(v=>v.filter(x=>x!==item.clientId));
      if(gen!==generation.current)return;
      setForwardSource(null);setModal(null);choose(target.id);
    }catch(e){if(gen===generation.current)setError((e as Error).message);}
    finally{if(gen===generation.current)setActBusy(false);}
  }
  async function sendPending(item: Pending) {
    if (
      sendBusy.current.has(item.clientId) ||
      storingRef.current.has(item.clientId) ||
      clearingChats.current.has(item.chat) ||
      discardedClients.current.has(item.clientId)
    )
      return;
    const gen = generation.current;
    const owner=activeUser.current?.id;
    if (!owner || !pendingRef.current.some(p=>p.clientId===item.clientId)) return;
    // A legacy pending draft waits for local keys rather than transmitting or
    // entering a permanent failure state before the crypto directory loads.
    if(!item.encrypted&&(!secureContext||!deviceCrypto.local))return;
    sendBusy.current.add(item.clientId);
    setSending((v) => [...v, item.clientId]);
    setPendingErrors((v) => ({ ...v, [item.clientId]: "" }));
    const controller = new AbortController();
    const textTimeout=!item.file&&!item.encrypted ? setTimeout(()=>controller.abort(),30000):undefined;
    uploadControllers.current.set(item.clientId, controller);
    try {
      if(!item.encrypted){
        // Old clients could leave plaintext queued before an upgrade. Never
        // POST it, even to a stale cached room. Seal locally, then atomically
        // replace the persisted queue item before any network write.
        if(!secureContext||!deviceCrypto.local)throw new Error("encryption_required");
        const sealed=await encryptMessage(deviceCrypto.local,owner,item.chat,item.clientId,item.body,item.replyTo,deviceCrypto.pins,item.file,item.kind,item.forwarded);
        if(gen!==generation.current||discardedClients.current.has(item.clientId))return;
        const upgraded=await upgradePendingEncryption(owner,{chat:item.chat,clientId:item.clientId,replyTo:item.replyTo,body:"",encrypted:sealed});
        if(!upgraded||gen!==generation.current||discardedClients.current.has(item.clientId))return;
        item=upgraded;
        pendingRef.current=pendingRef.current.map(p=>p.clientId===item.clientId?item:p);
        setPending(v=>v.map(p=>p.clientId===item.clientId?item:p));
      }
      if(!item.encrypted)throw new Error("encryption_required");
      const msg=await uploadEncrypted<Msg>(
        item.chat,{clientId:item.clientId,replyTo:item.replyTo,...item.encrypted},
        n=>{if(gen===generation.current)setUploadProgress(v=>({...v,[item.clientId]:n}));},
        controller.signal,
      );
      if (gen !== generation.current) return;
      retrySchedule.current.delete(item.clientId);
      await acknowledgeMessage(owner,item.clientId).catch(()=>setStorageFailed(true));
      if(gen !== generation.current) return;
      setPending((v) => v.filter((x) => x.clientId !== item.clientId));
      if (selectedRef.current === item.chat && !historyStack.current.length)
        setMessages((v) =>
          v.some((m) => m.id === msg.id)
            ? v
            : [...v, msg].sort((a, b) => a.id - b.id).slice(-100),
        );
      void refreshChats();
    } catch (e) {
      if (gen !== generation.current) return;
      if ((e as Error).message === "unauthorized") reset(true);
      else if (["not_found","chat_cleared"].includes((e as Error).message)) {
        discardedClients.current.add(item.clientId);
        void acknowledgeMessage(owner,item.clientId).catch(()=>setStorageFailed(true));
        setPending(v=>v.filter(x=>x.clientId!==item.clientId));
      } else {
        const code = e instanceof TypeError || (e as Error).name==="AbortError" ? "serverDown" : (e as Error).message;
        const transient = ["serverDown","server_error","error","try_again","upload_expired","upload_queue_full","upload_offset"].includes(code);
        const attempt=(retrySchedule.current.get(item.clientId)?.attempt||0)+1;
        retrySchedule.current.set(item.clientId,{attempt,at:transient ? Date.now()+Math.min(60_000,1000*2**Math.min(attempt,6)) : Infinity});
        setPendingErrors(v=>({...v,[item.clientId]:code}));
      }
    } finally {
      clearTimeout(textTimeout);
      uploadControllers.current.delete(item.clientId);
      sendBusy.current.delete(item.clientId);
      if (gen === generation.current) {
        setSending((v) => v.filter((x) => x !== item.clientId));
        setUploadProgress((v) => {
          const next = { ...v };
          delete next[item.clientId];
          return next;
        });
      }
    }
  }
  async function send(e?: FormEvent) {
    e?.preventDefault();
    if(active?.directRestricted){setError("chat_unavailable");return;}
    if(selectedRef.current) notifyTyping(selectedRef.current,false);
    if (editing) {
      if (editText.trim() || editing.attachment)
        void actOnMessage(editing, "edit", { body: editText.trim() });
      return;
    }
    if (
      !selected ||
      clearingChats.current.has(selected) ||
      sealBusy.current ||
      recording ||
      pickedFile?.optimizing ||
      (pickedFile&&pickedFile.file.size>(activeSecure?maxSecureFile:maxFileSize)) ||
      loadedLocal !== user?.id ||
      (!drafts[selected]?.trim() && !pickedFile)
    )
      return;
    if (
      pending.length >= 100 ||
      (pickedFile && pending.filter((p) => p.file || p.encrypted).length >= 6)
    ) {
      setError("outbox_full");
      return;
    }
    let item: Pending = {
      chat: selected,
      body: (drafts[selected] || "").trim(),
      clientId: newClientID(),
      replyTo: replying?.id,
      file: pickedFile?.file,
      kind: pickedFile?.kind,
    };
    {
      if (!secureContext) { setError("httpsNeeded"); return; }
      const local = deviceCrypto.local,
        account = user?.id,
        chat = selected,
        gen = generation.current;
      if (!local || !account) {
        setError("crypto_unavailable");
        setCryptoPanel("chat");
        return;
      }
      sealBusy.current = true;
      setSealing(true);
      setError("");
      try {
        const encrypted = await encryptMessage(
          local,
          account,
          chat,
          item.clientId,
          item.body,
          item.replyTo,
          deviceCrypto.pins,
          item.file,
          item.kind,
        );
        if (gen !== generation.current || selectedRef.current !== chat) return;
        // Never put encrypted-chat plaintext or the original File into persistent outbox.
        item = {
          chat,
          clientId: item.clientId,
          replyTo: item.replyTo,
          body: "",
          encrypted,
        };
      } catch (e) {
        if (gen === generation.current && selectedRef.current === chat) {
          setError((e as Error).message);
          setCryptoPanel("chat");
        }
        return;
      } finally {
        if (gen === generation.current) {
          sealBusy.current = false;
          setSealing(false);
        }
      }
    }
    setMentionToken(null);
    storingRef.current.add(item.clientId);
    setStoring((v) => [...v, item.clientId]);
    setReplying(null);
    setPickedFile(null);
    const nextDrafts = { ...drafts, [selected]: "" },
      nextPending = [...pendingRef.current, item];
    setDrafts(nextDrafts);
    pendingRef.current=nextPending;
    setPending(v=>[...v,item]);
    const id = user?.id;
    if (id)
      void queueMessage(id,item,persistDrafts(nextDrafts))
        .catch(() => setStorageFailed(true))
        .finally(() => {
          storingRef.current.delete(item.clientId);
          if (activeUser.current?.id === id) {
            setStoring((v) => v.filter((x) => x !== item.clientId));
            // The serial outbox worker picks up this durably queued message.
          }
        });
  }
  function pickFile(f: File, kind: "file" | "voice" = "file") {
    if (!selectedRef.current || editing) return;
    const limit=activeSecure?maxSecureFile:maxFileSize;
    const eligible=canOptimizeMedia(f,kind==="voice");
    if (!f.size || (f.size>limit&&!eligible)) {
      setError(f.size?(activeSecure?"secure_file_too_large":"file_too_large"):"invalid_input");return;
    }
    setError("");
    setPickedFile({file:f,kind,original:eligible?f:undefined,optimizing:eligible});
    if(eligible){
      const chat=selectedRef.current,gen=generation.current,preferSmall=lowBandwidth||f.size>limit;
      void optimizeMedia(f,kind==="voice",lowBandwidth).then(opt=>{
        if(selectedRef.current!==chat||generation.current!==gen)return;
        setPickedFile(p=>p?.original===f?{...p,file:opt&&preferSmall&&opt.size<=limit?opt:f,optimized:opt||undefined,optimizing:false}:p);
      });
    }
    composer.current?.focus();
  }
  async function actOnMessage(m: Msg, action: string, fields: object = {}) {
    if (!selected || messageBusy !== null) return;
    const chat = selected,
      gen = generation.current;
    setMessageBusy(m.id);
    setError("");
    messageEpoch.current++;
    try {
      const changed = await api<Msg>(
        "chats/" + encodeURIComponent(chat) + "/messages/" + m.id + "/action",
        { action, ...fields },
      );
      if (gen !== generation.current || selectedRef.current !== chat) return;
      messageEpoch.current++;
      setMessages((v) =>
        v.map((x) =>
          x.id === changed.id
            ? changed
            : x.replyTo === changed.id
              ? {
                  ...x,
                  replyBody: (
                    changed.body ||
                    changed.attachment?.name ||
                    ""
                  ).slice(0, 160),
                  replyDeleted: !!changed.deletedAt,
                }
              : x,
        ),
      );
      delete syncedRevision.current[chat];
      setActionMenu(null);
      setConfirmDelete(null);
      setEditing(null);
      void refreshChats();
      void fetchMessages(chat);
    } catch (e) {
      if (gen === generation.current && selectedRef.current === chat)
        setError((e as Error).message);
    } finally {
      if (gen === generation.current) setMessageBusy(null);
    }
  }
  useEffect(() => {
    if (modal !== "search" || !selected) return;
    let cancelled = false;
    setSearchResults([]);
    setSearchMore(false);
    setSearchBefore(0);
    if (activeSecure || !messageQuery.trim()) {
      setSearchLoading(false);
      return;
    }
    setSearchLoading(true);
    const timer = setTimeout(() => {
      api<Msg[]>(
        "chats/" +
          encodeURIComponent(selected) +
          "/messages?q=" +
          encodeURIComponent(messageQuery.trim()),
      )
        .then((v) => {
          if (!cancelled) {
            setSearchResults(v);
            setSearchMore(v.length === 100);
          }
        })
        .catch((e) => {
          if (!cancelled) setError((e as Error).message);
        })
        .finally(() => {
          if (!cancelled) setSearchLoading(false);
        });
    }, 250);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [modal, selected, messageQuery,activeSecure]);
  const searchRequest = useRef({ chat: selected, q: messageQuery, modal });
  searchRequest.current = { chat: selected, q: messageQuery, modal };
  async function loadMoreSearch(newest = false) {
    if (activeSecure || !selected || !searchResults.length) return;
    const chat = selected,
      q = messageQuery.trim(),
      gen = generation.current;
    setSearchLoading(true);
    try {
      const v = await api<Msg[]>(
        "chats/" +
          encodeURIComponent(chat) +
          "/messages?q=" +
          encodeURIComponent(q) +
          (newest ? "" : "&before=" + searchResults[0].id),
      );
      if (
        gen === generation.current &&
        selectedRef.current === chat &&
        searchRequest.current.q.trim() === q &&
        searchRequest.current.modal === "search"
      ) {
        if (v.length || newest) {
          setSearchResults(v);
          setSearchBefore(newest ? 0 : searchResults[0].id);
        }
        setSearchMore(v.length === 100);
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSearchLoading(false);
    }
  }
  useEffect(()=>{
    if(activeSecure||!selected||!mentionToken){setMentionPeople([]);return;}
    const gen=generation.current,chat=selected;let live=true;
    const timer=setTimeout(()=>{api<ChatMember[]>("chats/"+encodeURIComponent(chat)+"/members").then(rows=>{if(live&&gen===generation.current&&selectedRef.current===chat)setMentionPeople(rows.filter(m=>m.id!==activeUser.current?.id));}).catch(()=>{});},150);
    return()=>{live=false;clearTimeout(timer);};
  },[selected,activeSecure,!!mentionToken]);
  function updateMention(text:string,caret:number){
    if(activeSecure||editing){setMentionToken(null);return;}
    const match=/(?:^|[^a-zA-Z0-9_.@-])@([a-zA-Z0-9_.-]{0,32})$/.exec(text.slice(0,caret));
    if(match){setMentionToken({start:caret-match[1].length-1,end:caret,query:match[1].toLowerCase()});}else setMentionToken(null);
  }
  function insertMention(username:string){
    if(!mentionToken||activeSecure||!selected)return;
    const text=drafts[selected]||"",replacement="@"+username+" ";
    setDrafts(v=>({...v,[selected]:text.slice(0,mentionToken.start)+replacement+text.slice(mentionToken.end)}));
    const caret=mentionToken.start+replacement.length;setMentionToken(null);
    requestAnimationFrame(()=>{composer.current?.focus();composer.current?.setSelectionRange(caret,caret);});
  }
  function afterPollChange(chat:string,owner:string,close=false){
    if(activeUser.current?.id!==owner||selectedRef.current!==chat)return;
    if(close)setModal(null);
    delete syncedRevision.current[chat];
    void refreshChats().then(()=>fetchMessages(chat,true));
  }
  async function loadMembers(chat: string) {
    const gen = generation.current;
    setMembersLoading(true);
    try {
      const v = await api<ChatMember[]>(
        "chats/" + encodeURIComponent(chat) + "/members",
      );
      if (gen === generation.current && selectedRef.current === chat)
        setChatMembers(v);
    } catch (e) {
      if (gen === generation.current) setError((e as Error).message);
    } finally {
      if (gen === generation.current) setMembersLoading(false);
    }
  }
  useEffect(() => {
    if (modal === "members" && selected) void loadMembers(selected);
  }, [modal, selected]);
  async function changeMember(action: string, username: string) {
    const chat = selected;
    setActBusy(true);
    setError("");
    try {
      await api("chats/" + encodeURIComponent(chat) + "/members", {
        action,
        username,
      });
      setAddUsername("");
      await loadMembers(chat);
      void refreshChats();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setActBusy(false);
    }
  }
  sendFn.current = sendPending;
  useEffect(() => {
    if (!loadedLocal || loadedLocal !== user?.id) return;
    const owner=loadedLocal;
    let cancelled=false;
    const pump=()=>{
      if(cancelled || !navigator.onLine || activeUser.current?.id!==owner || sendBusy.current.size) return;
      const item=pendingRef.current.find(p=>!storingRef.current.has(p.clientId)&&!clearingChats.current.has(p.chat)&&!discardedClients.current.has(p.clientId)&&(retrySchedule.current.get(p.clientId)?.at||0)<=Date.now());
      if(item) void sendFn.current(item);
    };
    const immediate=()=>{for(const r of retrySchedule.current.values()) if(Number.isFinite(r.at)) r.at=0; pump();};
    const timer=setInterval(pump,1000);
    window.addEventListener("online",immediate);
    document.addEventListener("visibilitychange",pump);
    if(connected) immediate(); else pump();
    return()=>{cancelled=true;clearInterval(timer);window.removeEventListener("online",immediate);document.removeEventListener("visibilitychange",pump);};
  }, [connected,loadedLocal,user?.id]);
  function discardItem(p:Pending) {
    discardedClients.current.add(p.clientId);
    retrySchedule.current.delete(p.clientId);
    const owner=activeUser.current?.id;
    if(owner) void acknowledgeMessage(owner,p.clientId).catch(()=>setStorageFailed(true));
    if(p.file||p.encrypted) void cancelResumable(p.chat,p.clientId).catch(()=>{});
    setPending(v=>v.filter(x=>x.clientId!==p.clientId));
  }

  useEffect(() => {
    if (modal !== "new") return;
    let stop = false;
    setPeople([]);
    if (user?.role !== "owner" && personSearch.trim().length !== 24) {
      setLoadingPeople(false);
      return;
    }
    setLoadingPeople(true);
    const timer = setTimeout(() => {
      api<Person[]>("users?q=" + encodeURIComponent(personSearch))
        .then((v) => {
          if (!stop) setPeople(v);
        })
        .catch(() => {
          if (!stop) setError("serverDown");
        })
        .finally(() => {
          if (!stop) setLoadingPeople(false);
        });
    }, 180);
    return () => {
      stop = true;
      clearTimeout(timer);
    };
  }, [modal, personSearch, user?.role]);
  useEffect(() => {
    if (!modal) return;
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setModal(null);
        setError("");
      }
    };
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, [modal]);
  function openNew() {
    setModal("new");
    setStrictNew(false);
    setKind("direct");
    setPersonSearch("");
    setPeople([]);
    setSelectedPeople([]);
    setChosen([]);
    setGroupName("");
    setError("");
  }
  function openSettings() {
    setSettingsTab("profile");
    setProfileSaved(false);
    setIDCopied(false);
    setProfileName(user?.name || "");
    setProfileBio(user?.bio || "");
    setModal("settings");
    setError("");
    setInvite("");
    setCopied(false);
  }
  async function createChat(e: FormEvent) {
    e.preventDefault();
    setActBusy(true);
    setError("");
    try {
      if(!secureContext){setError("httpsNeeded");return;}
      const result = await api<{ id: string }>("chats", {
        kind,
        title: groupName,
        members: chosen,
        encrypted: true,
        firstContact:!strictNew,
      });
      knownSecure.current.add(result.id);
      await refreshChats();
      choose(result.id);
      setModal(null);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setActBusy(false);
    }
  }
  async function newInvite() {
    setActBusy(true);
    setError("");
    try {
      const v = await api<{ token: string;expiresAt:number }>("invites", {hours:inviteHours});
      setInvite(v.token);setInviteExpiry(v.expiresAt);
      setCopied(false);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setActBusy(false);
    }
  }
  async function signout() {
    setActBusy(true);
    try {
      await api("logout", {});
      const id = activeUser.current?.id;
      if (id) await clearLocal(id).catch(() => {});
      reset();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setActBusy(false);
    }
  }
  async function loadSessions(){
    const gen=generation.current;setSessionsLoading(true);
    try{const values=await api<typeof sessionList>("sessions");if(gen===generation.current)setSessionList(values);}catch(e){if(gen===generation.current)setError((e as Error).message)}finally{if(gen===generation.current)setSessionsLoading(false);}
  }
  useEffect(()=>{if(modal==="settings"&&settingsTab==="privacy"&&user?.id)void loadSessions();},[modal,settingsTab,user?.id]);
  async function revokeSession(id:string){
    if(actBusy||!window.confirm(t("sessionRevokeConfirm")))return;
    setActBusy(true);setError("");
    try{await api("sessions/"+encodeURIComponent(id)+"/revoke",{confirm:true});await loadSessions();}catch(e){setError((e as Error).message)}finally{setActBusy(false);}
  }
  async function revoke() {
    setActBusy(true);
    try {
      await api("sessions/revoke-others", {});
      await loadSessions();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setActBusy(false);
    }
  }
  const shown = chats;
  const toggleLang = () => setLang(lang === "en" ? "fa" : "en");
  const modalTitle: Word =
    modal === "forward" ? "forward" : modal==="pins" ? "pins" : modal === "deleteChat" ? "deleteChat" : modal==="chatPreferences" ? "chatPreferences" : modal==="scheduleMessage" ? "scheduleMessage" : modal==="createPoll" ? "createPoll" :
    modal === "new"
      ? "newChat"
      : modal === "search"
        ? "searchMessages"
        : modal === "members"
          ? "members"
          : "settings";
  const visibleError = error && (
    <div className="error" role="alert">
      <CircleAlert size={18} />
      {errorText(error)}
    </div>
  );
  const langButton = (
    <button
      className="icon"
      title={t("language")}
      aria-label={t("language")}
      onClick={toggleLang}
    >
      <Globe2 size={19} />
      <span className="lang-label">{lang === "en" ? "FA" : "EN"}</span>
    </button>
  );
  const themeButton = (
    <button
      className="icon"
      title={t("theme")}
      aria-label={t("theme")}
      onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
    >
      {theme === "dark" ? <Sun size={20} /> : <Moon size={20} />}
    </button>
  );
  if (screen !== "chat")
    return (
      <main className="auth-page">
        <header className="auth-header">
          <Brand />
          <div className="row">
            {langButton}
            {themeButton}
          </div>
        </header>
        <div className="auth-grid">
          <section className="auth-art">
            <div className="art-glow" />
            <div className="art-card art-one">
              <Avatar name="GoChat" />
              <div>
                <div className="skeleton-line wide" />
                <div className="skeleton-line" />
              </div>
              <span className="art-dot" />
            </div>
            <div className="art-card art-two">
              <MessageCircle size={24} />
              <div className="skeleton-line wide" />
            </div>
            <div className="art-card art-three">
              <ShieldCheck size={24} />
              <span>Self-hosted, by design.</span>
            </div>
            <div className="art-content">
              <span className="eyebrow">
                <span className="status-dot" /> OPEN SOURCE MESSAGING
              </span>
              <h1>{t("brand")}</h1>
              <p>
                {lang === "en"
                  ? "A calm place for the people who matter. Hosted on your own terms."
                  : "فضایی آرام برای آدم‌های مهم زندگی‌تان، روی سرور خودتان."}
              </p>
            </div>
          </section>
          <section className="auth-panel">
            <div className="auth-box">
              {secureContext === false && <p className="http-mode-warning" role="status">{t("insecureHTTP")}</p>}
              {screen === "loading" ? (
                <div className="loading center">
                  <Spin />
                  {t("loading")}
                </div>
              ) : screen === "error" ? (
                <>
                  <div className="form-icon">
                    <WifiOff />
                  </div>
                  <h2>{t("serverDown")}</h2>
                  <Button onClick={boot}>{t("retry")}</Button>
                </>
              ) : (
                <>
                  <div className="form-icon">
                    {screen === "setup" ? (
                      <ShieldCheck />
                    ) : screen === "register" ? (
                      <KeyRound />
                    ) : (
                      <MessageCircle />
                    )}
                  </div>
                  <h2>{t(screen)}</h2>
                  <p className="muted">
                    {t(
                      screen === "setup"
                        ? "setupHint"
                        : screen === "register"
                          ? "registerHint"
                          : "loginHint",
                    )}
                  </p>
                  <form className="form" onSubmit={submitAuth}>
                    {screen !== "login" && (
                      <label>
                        {t("name")}
                        <input
                          autoComplete="name"
                          required
                          maxLength={80}
                          value={form.name}
                          onChange={(e) =>
                            setForm({ ...form, name: e.target.value })
                          }
                        />
                      </label>
                    )}
                    <label>
                      {t("username")}
                      <input
                        autoComplete="username"
                        dir="ltr"
                        required
                        value={form.username}
                        onChange={(e) =>
                          setForm({ ...form, username: e.target.value })
                        }
                        placeholder="soroosh"
                      />
                    </label>
                    <label>
                      {t("password")}
                      <input
                        type="password"
                        dir="ltr"
                        autoComplete={
                          screen === "login"
                            ? "current-password"
                            : "new-password"
                        }
                        required
                        minLength={screen === "login" ? 1 : 12}
                        maxLength={256}
                        placeholder={
                          screen === "login"
                            ? "••••••••••••"
                            : t("passwordHint")
                        }
                        value={form.password}
                        onChange={(e) =>
                          setForm({ ...form, password: e.target.value })
                        }
                      />
                    </label>
                    {screen !== "login" && (
                      <label>
                        {t(screen === "setup" ? "setupToken" : "inviteToken")}
                        <input
                          type="password"
                          autoComplete="off"
                          dir="ltr"
                          required
                          value={form.token}
                          onChange={(e) =>
                            setForm({ ...form, token: e.target.value })
                          }
                        />
                      </label>
                    )}
                    {secureContext&&<details><summary>{t("identityAdvanced")}</summary><label className="secure-toggle"><input type="checkbox" checked={manualCryptoSetup} onChange={e=>setManualCryptoSetup(e.target.checked)}/>{t("identityManualSetup")}</label></details>}
                    {visibleError}
                    <Button busy={busy} type="submit">
                      {t(screen === "login" ? "signin" : "create")}
                      {!busy && <ArrowRight size={17} />}
                    </Button>
                  </form>
                  {screen !== "setup" && (
                    <button
                      className="text-button"
                      onClick={() => {
                        setScreen(screen === "login" ? "register" : "login");
                        setError("");
                        setForm({
                          username: "",
                          name: "",
                          password: "",
                          token: "",
                        });
                      }}
                    >
                      {t(screen === "login" ? "join" : "back")}
                    </button>
                  )}
                </>
              )}
              <AppVersionPanel lang={lang} app={appVersion} blocked={updateBlocked} draftNotice={draftNotice} beforeReload={beforeUpdateReload} compact />
              <AppVersionLabel />
              <p className="privacy">
                <LockKeyhole size={13} />
                {t("privacy")}
              </p>
            </div>
          </section>
        </div>
      </main>
    );
  return (
    <main className={"workspace " + (selected ? "chat-open" : "")}>
      <aside className="rail">
        <Brand />
        <div className="rail-actions">
          <button
            title={t("chats")}
            className="icon active-icon"
            onClick={closeChat}
          >
            <MessageCircle />
          </button>
          <button title={t("newChat")} className="icon" onClick={openNew}>
            <MessageSquarePlus />
          </button>
        </div>
        <div className="rail-bottom">
          {user?.role === "owner" && (
            <button
              className="icon"
              title={t("adminConsole")}
              aria-label={t("adminConsole")}
              onClick={() => setAdminOpen(true)}
            >
              <ShieldCheck size={20} />
            </button>
          )}
          {themeButton}
          {langButton}
          <button className="icon" title={t("settings")} onClick={openSettings}>
            <Settings2 />
          </button>
          <button
            className="profile-button"
            title={t("settings")}
            onClick={openSettings}
          >
            <Avatar name={user?.name || "GoChat"} />
          </button>
        </div>
      </aside>
      <aside className="sidebar">
        {secureContext === false && <div className="http-mode-warning" role="status">{t("insecureHTTP")}</div>}
        <AppVersionPanel lang={lang} app={appVersion} blocked={updateBlocked} draftNotice={draftNotice} beforeReload={beforeUpdateReload} compact />
        <header className="sidebar-head">
          <div>
            <p className="eyebrow">
              {lang === "en" ? "WORKSPACE" : "فضای گفتگو"}
            </p>
            <h1>{t("chats")}</h1>
          </div>
          <div className="row sidebar-actions">
            <GameButton
              lang={lang}
              count={inviteCount}
              onClick={() => {setInitialGameRoom("");setGamesOpen(true);}}
            />
            <button
              className="square"
              title={t("newChat")}
              aria-label={t("newChat")}
              onClick={openNew}
            >
              <Plus size={22} />
            </button>
          </div>
        </header>
        {user && <NotificationOptIn key={user.id} account={user.id} lang={lang} enabled={notifyEnabled} enable={enableNotifications} />}
        <div className="search">
          <Search size={18} />
          <input
            aria-label={t("search")}
            placeholder={t("search")}
            value={search}
            onChange={(e) => { setSearch(e.target.value); setChatPage(0); }}
            maxLength={200}
          />
        </div>
        <div className="filters">
          {(
            [
              ["all", "all"],
              ["direct", "private"],
              ["group", "groups"],
            ] as const
          ).map(([v, k]) => (
            <button
              key={v}
              className={filter === v ? "chosen" : ""}
              onClick={() => { setFilter(v); setChatPage(0); }}
            >
              {t(k)}
            </button>
          ))}
        </div>
        <div className="mm-chat-filters">
          <label><Folder size={14}/><select aria-label={t("folderFilter")} value={folderFilter} onFocus={()=>void refreshFolders()} onChange={e=>{setFolderFilter(e.target.value);setChatPage(0);}}><option value="">{t("allFolders")}</option>{folders.map(f=><option key={f} value={f}>{f}</option>)}</select></label>
          <button type="button" className={archiveFilter==="1"?"chosen":""} aria-pressed={archiveFilter==="1"} aria-label={t("archivedChats")} title={t(archiveFilter==="1"?"activeChats":"archivedChats")} onClick={()=>{setArchiveFilter(v=>v==="0"?"1":"0");setChatPage(0);}}><Archive size={16}/><span>{t(archiveFilter==="1"?"archivedChats":"activeChats")}</span></button>
        </div>
        <div className="chat-list">
          {loadingChats && !shown.length ? <div className="loading center"><Spin />{t("loading")}</div> : shown.length ? (
            shown.map((c) => (
              <button
                key={c.id}
                className={"chat-row " + (c.id === selected ? "selected" : "")}
                onClick={() => choose(c.id)}
              >
                <span className="presence-avatar">
                  <Avatar name={c.title} kind={c.kind} />
                  {c.kind === "direct" && <span className={"presence-dot avatar-presence " + (c.onlineCount ? "is-online" : "")} title={presenceLabel(c)} aria-label={presenceLabel(c)} role="img" />}
                </span>
                <div className="chat-label">
                  <b dir="auto">
                    {c.encrypted && (
                      <LockKeyhole size={13} className="chat-lock" />
                    )}
                    {c.title}
                    {c.preferences?.notifications==="none"&&<span className="mm-muted-badge"><Bell size={12}/></span>}
                  </b>
                  <span dir="auto">
                    {c.encrypted&&c.firstContact===false&&<span className="strict-identity-badge" title={t("identityStrict")}>{t("securityStrictBadge")} · </span>}
                    {c.previewDeleted
                      ? t("deleted")
                      : c.previewKind === "game_invite" ? t("gameInvitation")
                      : c.previewKind === "encrypted"
                        ? t("encryptedMessage")
                        : c.previewKind === "voice"
                          ? t("voiceNote")
                          : c.preview || t("noMessages")}
                  </span>
                </div>
                <div className="chat-meta">
                  <ClockStamp n={c.updatedAt} lang={lang} />
                  {c.kind === "group" && c.onlineCount !== undefined && <span className={"presence-count " + (c.onlineCount ? "is-online" : "")}><i className="presence-dot" aria-hidden="true" />{presenceLabel(c)}</span>}
                  {c.unread > 0 && (
                    <span className="unread">
                      {c.unread > 99 ? "99+" : c.unread}
                    </span>
                  )}
                </div>
              </button>
            ))
          ) : (
            <div className="list-empty">
              <MessageCircle size={25} />
              <p>{t(search ? "noResults" : "noChats")}</p>
            </div>
          )}
          {(chatPage > 0 || shown.length === 100) && <div className="row wrap-actions">
            {chatPage > 0 && <Button className="secondary" busy={loadingChats} onClick={() => setChatPage((p) => Math.max(0, p-1))}>{t("previousChats")}</Button>}
            {shown.length === 100 && <Button className="secondary" busy={loadingChats} onClick={() => setChatPage((p) => p+1)}>{t("nextChats")}</Button>}
          </div>}
        </div>
        <footer className="side-foot">
          <span className={"status-dot " + (connected ? "" : "offline")} />
          {t(connected ? "online" : "offline")}
          <button
            className="icon mobile-settings"
            onClick={openSettings}
            title={t("settings")}
          >
            <Settings2 size={18} />
          </button>
        </footer>
      </aside>
      <section className="chat-pane">
        {!active ? (
          <div className="empty">
            <div className="empty-orbit">
              <div className="empty-icon">
                <MessageCircle size={56} strokeWidth={1.5} />
              </div>
              <span className="orbit-dot" />
              <span className="orbit-small" />
            </div>
            <h2>{t("emptyTitle")}</h2>
            <p>{t("emptyText")}</p>
            <Button onClick={openNew}>
              <MessageSquarePlus size={18} />
              {t("newFirst")}
            </Button>
          </div>
        ) : (
          <>
            <header className="chat-head">
              <button
                className="icon back"
                aria-label="Back"
                onClick={closeChat}
              >
                {lang === "fa" ? <ArrowRight /> : <ArrowLeft />}
              </button>
              <Avatar name={active.title} kind={active.kind} />
              <div className="chat-title">
                <b dir="auto">{active.title}</b>
                <div className={"chat-subtitle "+(typingPeople.length?"has-typing":"")}>
                <button className={"presence-header " + (active.onlineCount ? "is-online" : "")} title={activeSecure ? t("encryptedChat") + " · " + presenceLabel(active) : t("members") + " · " + presenceLabel(active)}
                  aria-label={t("onlineMembers") + " · " + presenceLabel(active)} onClick={() => {setChatMembers([]);setAddUsername("");setError("");setMembersOnlineOnly(true);setModal("members");}}>
                  {activeSecure && <LockKeyhole size={12} aria-hidden="true" />}
                  <i className="presence-dot" aria-hidden="true" />
                  <span>{presenceLabel(active)}</span>
                </button>
                {typingPeople.length>0&&<div className="typing-indicator" role="status"><span>•••</span><b dir="auto">{active.kind==="group"?typingPeople.slice(0,3).map(p=>p.name).join("، "):""}</b> {t("typing")}</div>}
                </div>
              </div>
              <button
                className="icon chat-primary-search"
                title={t("searchMessages")}
                aria-label={t("searchMessages")}
                onClick={() => {
                  setWorkspaceMenu(null);
                  setMessageQuery("");
                  setSearchResults([]);
                  setError("");
                  setModal("search");
                }}
              >
                <Search size={20} />
              </button>
              {!active.directRestricted&&<CallButton calls={calls} chat={active.id} lang={lang} />}
              <GameButton
                lang={lang}
                count={
                  games.rooms.filter(
                    (r) =>
                      r.chat === active.id &&
                      ((r.status === "invited" && !r.players.find((p) => p.id === user?.id)?.accepted)||(r.status==="active"&&r.turn===r.seat)),
                  ).length
                }
                onClick={() => {setInitialGameRoom("");setGamesOpen(true);}}
                chat
              />
              <div className="workspace-menu-wrap" ref={chatMenuWrap}>
                <button type="button" className="icon workspace-menu-toggle" data-network={!bandwidth.online?"offline":!connected||bandwidth.hint||syncLatency>=1800?"slow":"good"} title={t("chatMore")} aria-label={t("chatMore")} aria-expanded={workspaceMenu==="chat"} aria-controls="chat-options" onClick={()=>setWorkspaceMenu(v=>v==="chat"?null:"chat")}><MoreHorizontal size={23}/></button>
                {workspaceMenu==="chat"&&<div className="workspace-menu chat-options" id="chat-options" role="group" aria-label={t("chatMore")}>
                  {activeSecure&&<button type="button" className="mm-verify" aria-label={t("verifyDevices")} onClick={()=>{setWorkspaceMenu(null);setCryptoPanel("chat");}}><ShieldCheck size={18}/>{t("verifyDevices")}</button>}
                  <button type="button" aria-label={t("members")} onClick={()=>{setWorkspaceMenu(null);setChatMembers([]);setAddUsername("");setError("");setMembersOnlineOnly(false);setModal("members");}}><Users size={18}/>{t("members")}</button>
                  <button type="button" className="mm-chat-preferences" aria-label={t("chatPreferences")} onClick={()=>{setWorkspaceMenu(null);setError("");setModal("chatPreferences");}}><Folder size={18}/>{t("chatPreferences")}</button>
                  <button type="button" className="safety-launch" aria-label={lang==="fa"?"امنیت گفتگو":"Chat safety"} onClick={()=>{setWorkspaceMenu(null);setSafetyTarget({chat:active.id,title:active.title});}}><ShieldAlert size={18}/>{lang==="fa"?"امنیت گفتگو":"Chat safety"}</button>
                  <button type="button" className="network-quality" data-quality={!bandwidth.online?"offline":!connected?"slow":bandwidth.hint||syncLatency>=1800?"slow":"good"} aria-label={t("dataMode")} onClick={()=>{setWorkspaceMenu(null);openSettings();}}>
                    {connected&&bandwidth.online?<Wifi size={18}/>:<WifiOff size={18}/>}<span>{t(!bandwidth.online?"offlineConnection":!connected?"reconnecting":bandwidth.hint||syncLatency>=1800?"slowConnection":"goodConnection")}</span>
                  </button>
                  <button type="button" className="workspace-danger" aria-label={t("deleteChat")} onClick={()=>{setWorkspaceMenu(null);setError("");setChatDeleteScope("self");setModal("deleteChat");}}><Trash2 size={18}/>{t("deleteChat")}</button>
                </div>}
              </div>
            </header>
            {lowBandwidth&&<button type="button" className="data-mode-active" onClick={openSettings}>{t("dataActive")} · {t("dataMode")}</button>}
            {secureContext === false && <div className="http-mode-warning" title={t("insecureHTTP")}>{lang === "fa" ? "اتصال HTTP، بدون رمزنگاری مسیر" : "HTTP connection, not encrypted in transit"}</div>}
            <div className="app-version-mobile-only"><AppVersionPanel lang={lang} app={appVersion} blocked={updateBlocked} draftNotice={draftNotice} beforeReload={beforeUpdateReload} compact /></div>
            {activeSecure && (
              <div className="secure-banner">
                <LockKeyhole size={15} />
                <span>{t(secureStatus)}</span>
                <button
                  className="text-button"
                  onClick={() => setCryptoPanel("chat")}
                >
                  {t(secureStatus==="securitySetup"?"securitySetup":secureStatus==="securityNeedsVerify"?"verifyDevices":"securityDetails")}
                </button>
                {secureStatus==="securityNeedsVerify"&&!active.directRestricted&&secureDirectory&&!secureDirectory.firstContact&&<button type="button" className="text-button" disabled={actBusy} title={t("securityLegacyHint")} onClick={()=>void startEncryptedChat()}>{t("securityLegacy")}</button>}
              </div>
            )}
            {!activeSecure&&<div className="secure-banner"><ShieldAlert size={15}/><span>{t("plainChatHint")}</span>{secureContext&&!active.directRestricted&&<button type="button" className="text-button" disabled={actBusy} onClick={()=>void startEncryptedChat()}>{t("plainStartSecure")}</button>}</div>}
            {(active.pinnedCount>0||unreadAnchor>0)&&<div className="timeline-tools">
              {active.pinnedCount>0&&<button type="button" onClick={()=>{setError("");setModal("pins");}}><Pin size={15}/>{t("pins")} ({active.pinnedCount})</button>}
              {unreadAnchor>0&&<button type="button" onClick={()=>void focusMessage(unreadAnchor)}><ArrowDown size={15}/>{t("firstUnread")}</button>}
            </div>}
            <div className="timeline-viewport">
            <div ref={timeline} className="message-scroll" onScroll={rememberTimeline} aria-label={t("chats")}>
              <div ref={timelineContent} className="message-stack" role="log" aria-live="polite" aria-relevant="additions text">
              {loadingMessages || loadingOlder ? (
                <div className="loading center">
                  <Spin />
                  {t("loading")}
                </div>
              ) : (
                <>
                  {(hasOlder || messages.length > visibleMessages.length) && messages.length > 0 && (
                    <Button
                      className="older"
                      busy={loadingOlder}
                      onClick={() => void navigateMessages("older")}
                    >
                      {t("older")}
                    </Button>
                  )}
                  {historyDepth > 0 && <div className="row wrap-actions">
                    <Button className="secondary" onClick={() => void navigateMessages("newer")}>{t("newer")}</Button>
                    {historyDepth > 1 && <Button className="secondary" onClick={() => void navigateMessages("latest")}>{t("newest")}</Button>}
                  </div>}
                  {!messages.length &&
                    !pending.some((p) => p.chat === selected) && (
                      <div className="chat-empty">
                        <span>
                          <MessageCircle size={24} />
                        </span>
                        {t("noMessages")}
                      </div>
                    )}
                  {visibleMessages.map((m, i) => {
                    const mine = m.senderId === user?.id;
                    const prior = visibleMessages[i - 1];
                    const repeat =
                      prior?.senderId === m.senderId &&
                      localDay(prior.createdAt)===localDay(m.createdAt) &&
                      m.id!==unreadAnchor &&
                      m.createdAt - prior.createdAt < 120000;
                    return (
                      <Fragment key={selected + ":" + m.id}>
                      {(!prior||localDay(prior.createdAt)!==localDay(m.createdAt))&&<DayLabel n={m.createdAt} lang={lang}/>}
                      {m.id===unreadAnchor&&<div className="unread-divider"><span>{t("unreadDivider")}</span></div>}
                      <div
                        data-message-id={m.id}
                        className={
                          "message " +
                          (mine ? "mine" : "theirs") +
                          (repeat ? " repeat" : "")+(focusID===m.id?" message-focus":"")
                        }
                      >
                        {!mine && !repeat ? (
                          <Avatar name={m.senderName} />
                        ) : !mine ? (
                          <span className="avatar-spacer" />
                        ) : null}
                        <div className="bubble">
                          {!mine && !repeat && active.kind === "group" && (
                            <b className="sender" dir="auto">
                              {m.senderName}
                            </b>
                          )}
                          {!m.deletedAt&&m.forwarded&&<small className="forwarded-label"><Forward size={13}/>{t("forwarded")}</small>}
                          {!m.deletedAt&&m.pinned&&<small className="forwarded-label"><Pin size={13}/>{t("pinned")}</small>}
                          {!m.deletedAt && !!m.replyTo && !!m.replyName && (
                            <button type="button" className="quoted quote-jump" onClick={()=>void focusMessage(m.replyTo!)}>
                              <b dir="auto">{m.replyName}</b>
                              <span dir="auto">
                                {m.replyDeleted
                                  ? t("deleted")
                                  : m.replyBody ||
                                    (m.secure ? t("encryptedMessage") : "")}
                              </span>
                            </button>
                          )}
                          {!m.deletedAt && !m.secure && !m.gameInvite && <small className="muted">{t("legacyHistory")}</small>}
                          {!m.deletedAt && m.gameInvite ? (
                            <GameInviteCard invitation={m.gameInvite} sender={m.senderName} lang={lang} onOpen={(id)=>{
                              setInitialGameRoom(id); setGamesOpen(true);
                            }}/>
                          ) : !m.deletedAt && m.poll ? (
                            <PollCard blocked={!!active.directRestricted} poll={m.poll} chat={selected} lang={lang} onUpdate={()=>afterPollChange(selected,user?.id||"")}/>
                          ) : !m.deletedAt && m.secure ? (
                            <SecureContent
                              lang={lang}
                              chat={selected}
                              meta={m}
                              crypto={deviceCrypto}
                              lowBandwidth={lowBandwidth}
                              onVerify={() => setCryptoPanel("chat")}
                              onForward={(clear)=>openForward(m,clear)}
                              onSearchText={onSearchText}
                            />
                          ) : (
                            <p
                              dir="auto"
                              className={m.deletedAt ? "deleted-message" : ""}
                            >
                              {m.deletedAt ? t("deleted") : m.body}
                            </p>
                          )}
                          {!m.deletedAt && m.attachment && (
                            <MediaAttachment
                              chat={selected}
                              file={m.attachment}
                              download={t("download")}
                              lang={lang}
                              lowBandwidth={lowBandwidth}
                            />
                          )}
                          {!m.deletedAt && !!m.reactions?.length && (
                            <div className="reaction-row">
                              {m.reactions.map((r) => (
                                <button
                                  type="button"
                                  key={r.emoji}
                                  aria-pressed={!!r.mine}
                                  disabled={messageBusy !== null}
                                  onClick={() =>
                                    void actOnMessage(m, "react", {
                                      emoji: r.emoji,
                                      active: !r.mine,
                                    })
                                  }
                                >
                                  {r.emoji} {r.count}
                                </button>
                              ))}
                            </div>
                          )}
                          <div className="message-time">
                            {!!m.editedAt && !m.deletedAt && (
                              <span>{t("edited")}</span>
                            )}
                            <ClockStamp n={m.createdAt} lang={lang} />
                            {mine &&
                              (active.readThrough >= m.id ? (
                                <span title={t("read")} aria-label={t("read")} className="delivery-read">
                                  <CheckCheck size={15} />
                                </span>
                              ) : active.deliveredThrough >= m.id ? (
                                <span title={t("delivered")} aria-label={t("delivered")} className="delivery-received"><CheckCheck size={15} /></span>
                              ) : (
                                <span
                                  title={t("stored")}
                                  aria-label={t("stored")}
                                >
                                  <Check size={14} />
                                </span>
                              ))}
                            {!m.deletedAt && !m.gameInvite && (
                              <button
                                className="message-more"
                                title={t("actions")}
                                aria-label={t("actions")}
                                aria-expanded={actionMenu === m.id}
                                onClick={() => {
                                  setActionMenu(
                                    actionMenu === m.id ? null : m.id,
                                  );
                                  setConfirmDelete(null);
                                }}
                              >
                                <MoreHorizontal size={17} />
                              </button>
                            )}
                          </div>
                          {!m.deletedAt && !m.gameInvite && actionMenu === m.id && (
                            <div className="message-actions">
                              {!m.secure && (
                                <div
                                  className="reaction-row"
                                  aria-label={t("reactions")}
                                >
                                  {emojis.map((emoji) => (
                                    <button
                                      type="button"
                                      key={emoji}
                                      aria-label={emoji}
                                      aria-pressed={
                                        !!m.reactions?.find(
                                          (r) => r.emoji === emoji && r.mine,
                                        )
                                      }
                                      disabled={messageBusy !== null}
                                      onClick={() =>
                                        void actOnMessage(m, "react", {
                                          emoji,
                                          active: !m.reactions?.find(
                                            (r) => r.emoji === emoji && r.mine,
                                          ),
                                        })
                                      }
                                    >
                                      {emoji}
                                    </button>
                                  ))}
                                </div>
                              )}
                              <div className="row wrap-actions">
                                <button
                                  type="button"
                                  className="small-action"
                                  onClick={() => {
                                    setReplying(m);
                                    setEditing(null);
                                    setActionMenu(null);
                                    composer.current?.focus();
                                  }}
                                >
                                  <Reply size={15} />
                                  {t("reply")}
                                </button>
                                {!mine&&<button type="button" className="small-action" onClick={()=>{setActionMenu(null);setSafetyTarget({chat:active.id,title:m.senderName,messageId:m.id,reportOnly:true});}}><Flag size={15}/>{lang==="fa"?"گزارش پیام":"Report message"}</button>}
                                {!m.secure&&!m.poll&&<button type="button" className="small-action" onClick={()=>openForward(m)}><Forward size={15}/>{t("forward")}</button>}
                                {active.canPin&&<button type="button" className="small-action" disabled={messageBusy!==null} onClick={()=>void actOnMessage(m,"pin",{active:!m.pinned})}><Pin size={15}/>{t(m.pinned?"unpin":"pin")}</button>}
                                {mine && (
                                  <>
                                    {!activeSecure && !m.secure && !m.poll && (
                                      <button
                                        type="button"
                                        className="small-action"
                                        onClick={() => {
                                          setEditing(m);
                                          setEditText(m.body);
                                          setReplying(null);
                                          setActionMenu(null);
                                          composer.current?.focus();
                                        }}
                                      >
                                        <Pencil size={15} />
                                        {t("edit")}
                                      </button>
                                    )}
                                    <button
                                      type="button"
                                      className="small-action"
                                      disabled={messageBusy !== null}
                                      onClick={() => setConfirmDelete(m.id)}
                                    >
                                      <Trash2 size={15} />
                                      {t("delete")}
                                    </button>
                                  </>
                                )}
                              </div>
                              {confirmDelete === m.id && (
                                <div className="row wrap-actions">
                                  <span>{t("confirmDelete")}</span>
                                  <Button
                                    className="danger"
                                    busy={messageBusy === m.id}
                                    onClick={() =>
                                      void actOnMessage(m, "delete")
                                    }
                                  >
                                    {t("delete")}
                                  </Button>
                                  <button
                                    className="small-action"
                                    onClick={() => setConfirmDelete(null)}
                                  >
                                    {t("cancel")}
                                  </button>
                                </div>
                              )}
                              {messageBusy === m.id && <Spin />}
                            </div>
                          )}
                        </div>
                      </div>
                      </Fragment>
                    );
                  })}
                  {visiblePending
                    .map((p) => (
                      <div key={p.clientId} className="message mine pending">
                        <div className="bubble">
                          <p dir="auto">
                            {p.encrypted ? t("encryptedPending") : p.body}
                          </p>
                          {p.file && (
                            <div className="pending-file">
                              <Paperclip size={16} />
                              <span dir="auto">
                                {p.file.name} · {humanSize(p.file.size)}
                              </span>
                            </div>
                          )}
                          {storing.includes(p.clientId) ? (
                            <small>
                              <Spin />
                              {t("savingLocal")}
                            </small>
                          ) : sending.includes(p.clientId) ? (
                            <small>
                              <Spin />
                              {p.file || p.encrypted
                                ? t("uploading") +
                                  " " +
                                  (uploadProgress[p.clientId] || 0) +
                                  "%"
                                : t("waiting")}
                            </small>
                          ) : (
                            <div className="row wrap-actions">
                              <button
                                className="retry"
                                onClick={() => { retrySchedule.current.delete(p.clientId); if(!sendBusy.current.size) void sendPending(p); }}
                              >
                                {!connected
                                  ? t("queued")
                                  : retrySchedule.current.get(p.clientId)?.at !== Infinity && pendingErrors[p.clientId]
                                    ? t("retrying")
                                    : pendingErrors[p.clientId]
                                    ? errorText(pendingErrors[p.clientId]) +
                                      " · " +
                                      t("retry")
                                    : t("failed")}
                              </button>
                              <button
                                className="small-action"
                                onClick={() => discardItem(p)}
                              >
                                {t("discard")}
                              </button>
                            </div>
                          )}
                        </div>
                      </div>
                    ))}
                  <div ref={end} className="timeline-end" />
                </>
              )}
              </div>
            </div>
            {!loadingMessages&&!loadingOlder&&!historyDepth&&showLatest&&<button type="button" className="jump-latest" title={t("jumpLatest")} aria-label={t("jumpLatest")} onClick={jumpToLatest}><ArrowDown size={18}/></button>}
            </div>
            {error && !modal && (
              <div className="composer-error">
                {visibleError}
                <button className="icon" onClick={() => setError("")}>
                  <X size={15} />
                </button>
              </div>
            )}
            {(editing || replying) && (
              <div className="compose-context">
                <div>
                  <b>{t(editing ? "edit" : "reply")}</b>
                  <span dir="auto">
                    {(editing || replying)?.body ||
                      (editing || replying)?.attachment?.name ||
                      ((editing || replying)?.secure
                        ? t("encryptedMessage")
                        : "")}
                  </span>
                </div>
                <button
                  className="icon"
                  aria-label={t("cancel")}
                  onClick={() => {
                    setEditing(null);
                    setReplying(null);
                  }}
                >
                  <X size={19} />
                </button>
              </div>
            )}
            {storageFailed && (
              <div className="local-warning" role="status">
                {t("storage_unavailable")}
              </div>
            )}
            {pickedFile && !editing && (
              <div className="optimized-attachment">
                <FilePreview file={pickedFile.file} voice={pickedFile.kind==="voice"} cancel={t("cancel")} lang={lang} onCancel={()=>setPickedFile(null)}/>
                {pickedFile.optimizing?<small className="optimize-status"><Spin/>{t("optimizingMedia")}</small>:pickedFile.original&&pickedFile.optimized&&
                  <div className="optimize-choice"><label>{t("attachmentQuality")} <select aria-label={t("attachmentQuality")} value={pickedFile.file===pickedFile.optimized?"optimized":"original"} onChange={e=>{
                    const choice=e.target.value;
                    setPickedFile(p=>p?{...p,file:(choice==="optimized"?p.optimized:p.original)||p.file}:p);
                  }}>
                    <option value="original">{t("originalMedia")} · {humanSize(pickedFile.original.size)}</option>
                    <option value="optimized">{t("smallerMedia")} · {humanSize(pickedFile.optimized.size)}</option>
                  </select></label><small>{t("compressionHint")}</small></div>}
                {pickedFile.file.size>(activeSecure?maxSecureFile:maxFileSize)&&<small className="optimize-error">{t("originalTooLarge")}</small>}
              </div>
            )}
            {mentionToken&&!activeSecure&&mentionPeople.filter(m=>m.username.startsWith(mentionToken.query)).length>0&&<div className="mm-mentions" aria-label={t("mentionPicker")}>
              {mentionPeople.filter(m=>m.username.startsWith(mentionToken.query)).slice(0,8).map(m=><button type="button" key={m.id} onMouseDown={e=>e.preventDefault()} onClick={()=>insertMention(m.username)}><b dir="auto">{m.name}</b><small dir="ltr">@{m.username}</small></button>)}
            </div>}
            {active.directRestricted?<div className="chat-blocked-banner" role="status"><Ban size={17}/><span>{t("chat_unavailable")}</span><button className="text-button" onClick={()=>setSafetyTarget({chat:active.id,title:active.title})}>{lang==="fa"?"امنیت گفتگو":"Chat safety"}</button></div>:<form
              className="composer"
              onSubmit={send}
              onDragOver={(e) => {
                if (!editing && !recording) e.preventDefault();
              }}
              onDrop={(e) => {
                if (!editing && !recording) {
                  e.preventDefault();
                  const f = e.dataTransfer.files[0];
                  if (f) pickFile(f);
                }
              }}
            >
              {!editing && (
                <>
                  <input
                    ref={fileInput}
                    type="file"
                    className="hidden-input"
                    tabIndex={-1}
                    aria-label={t("attach")}
                    onChange={(e) => {
                      const f = e.target.files?.[0];
                      if (f) pickFile(f);
                      e.target.value = "";
                    }}
                  />
                  <div className="workspace-menu-wrap compose-options-wrap" ref={composeMenuWrap}>
                    <button type="button" className="icon workspace-menu-toggle compose-menu-toggle" title={t("composeMore")} aria-label={t("composeMore")} aria-expanded={workspaceMenu==="compose"} aria-controls="compose-options" onClick={()=>setWorkspaceMenu(v=>v==="compose"?null:"compose")}><Plus size={22}/></button>
                    {workspaceMenu==="compose"&&<div className="workspace-menu compose-options" id="compose-options" role="group" aria-label={t("composeMore")}>
                      <button type="button" aria-label={t("scheduleMessage")} onClick={()=>{setWorkspaceMenu(null);setMentionToken(null);setModal("scheduleMessage");}}><CalendarClock size={18}/>{t("scheduleMessage")}</button>
                      <button type="button" aria-label={t("createPoll")} disabled={!!active.directRestricted} onClick={()=>{setWorkspaceMenu(null);setMentionToken(null);setModal("createPoll");}}><ChartNoAxesColumn size={18}/>{t("createPoll")}</button>
                    </div>}
                  </div>
                  <button
                    type="button"
                    className="icon attach-button"
                    disabled={recording || sealing || loadedLocal !== user?.id}
                    title={t("attach")}
                    aria-label={t("attach")}
                    onClick={() => fileInput.current?.click()}
                  >
                    <Paperclip size={22} />
                  </button>
                  <VoiceRecorder
                    key={selected}
                    disabled={
                      !secureContext || !!pickedFile || sealing || loadedLocal !== user?.id
                    }
                    onRecording={setRecording}
                    onFile={(f) => pickFile(f, "voice")}
                    onError={setError}
                    labels={{
                      voice: t("voice"),
                      stop: t("stop"),
                      cancel: t("cancel"),
                      recording: t("recording"),
                    }}
                  />
                </>
              )}

              <textarea
                ref={composer}
                rows={1}
                maxLength={8000}
                dir="auto"
                aria-label={t("newMessage")}
                placeholder={t("newMessage")}
                disabled={recording || sealing || loadedLocal !== user?.id}
                onPaste={(e) => {
                  if (!editing && !recording && e.clipboardData.files[0]) {
                    e.preventDefault();
                    pickFile(e.clipboardData.files[0]);
                  }
                }}
                value={editing ? editText : drafts[selected] || ""}
                onChange={(e) => {
                  if(editing) setEditText(e.target.value);
                  else {setDrafts(v=>({...v,[selected]:e.target.value}));notifyTyping(selected,!!e.target.value.trim());updateMention(e.target.value,e.target.selectionStart);}
                }}
                onBlur={()=>notifyTyping(selected,false)}
                onKeyDown={(e) => {
                  if(e.key==="Escape"&&mentionToken){e.preventDefault();e.stopPropagation();setMentionToken(null);return;}
                  if (
                    e.key === "Enter" &&
                    !e.shiftKey &&
                    !e.nativeEvent.isComposing
                  ) {
                    e.preventDefault();
                    send();
                  }
                }}
              />
              <button
                type="submit"
                className="send"
                disabled={
                  editing
                    ? (!editText.trim() && !editing.attachment) ||
                      messageBusy !== null
                    : recording ||
                      sealing ||
                      !!pickedFile?.optimizing ||
                      !!(pickedFile&&pickedFile.file.size>(activeSecure?maxSecureFile:maxFileSize)) ||
                      loadedLocal !== user?.id ||
                      (!drafts[selected]?.trim() && !pickedFile)
                }
                title={t(sealing ? "sealing" : editing ? "save" : "send")}
                aria-label={t(sealing ? "sealing" : editing ? "save" : "send")}
              >
                {sealing ? (
                  <Spin />
                ) : editing ? (
                  messageBusy !== null ? (
                    <Spin />
                  ) : (
                    <Check size={21} />
                  )
                ) : (
                  <Send size={21} />
                )}
              </button>
            </form>}
          </>
        )}
      </section>
      {safetyTarget&&user&&<SafetyPanel key={safetyTarget.chat+":"+String(safetyTarget.messageId||safetyTarget.targetId||"")} lang={lang} target={safetyTarget} onClose={()=>setSafetyTarget(null)} onChanged={()=>{metadataCache.current.clear();void refreshFolders();void refreshChats();void refreshNotificationCursor();void games.refresh();}}/>}
      <CallPanel calls={calls} lang={lang} />
      {gamesOpen && user && (
        <GameCenter
          lang={lang}
          user={user.id}
          chat={active}
          initialRoomId={initialGameRoom}
          rooms={games.rooms}
          loading={games.loading}
          refresh={games.refresh}
          onClose={() => {setGamesOpen(false);setInitialGameRoom("");}}
        />
      )}
      {cryptoPanel && user && (
        <CryptoPanel
          key={cryptoPanel}
          lang={lang}
          crypto={deviceCrypto}
          chat={cryptoPanel === "chat"}
          onClose={() => setCryptoPanel(null)}
          onManageOwn={() => setCryptoPanel("own")}
        />
      )}
      {adminOpen && user?.role === "owner" && (
        <Admin lang={lang} onClose={closeAdmin} onExpired={reset} />
      )}
      {modal && (
        <div
          className="overlay"
          onClick={() => {
            if (!actBusy) {
              setModal(null);
              setError("");
            }
          }}
        >
          <section
            role="dialog"
            aria-modal="true"
            aria-label={t(modalTitle)}
            className={"dialog" + (modal==="settings" ? " settings-dialog" : "")}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="dialog-head">
              <div>
                <p className="eyebrow">GOCHAT</p>
                <h2>{t(modalTitle)}</h2>
              </div>
              <button
                className="icon"
                title={t("cancel")}
                onClick={() => {
                  setModal(null);
                  setError("");
                }}
              >
                <X />
              </button>
            </div>
            {modal==="chatPreferences"&&active&&user ? (
              <ChatPreferencesPanel key={user.id+":"+selected} chat={selected} lang={lang} secure={activeSecure} initial={active.preferences||{folder:"",archived:false,notifications:"all"}} onDone={()=>{if(activeUser.current?.id!==user.id||selectedRef.current!==selected)return;setModal(null);metadataCache.current.clear();void refreshFolders();void refreshChats();}}/>
            ) : modal==="scheduleMessage"&&active&&user ? (
              <ScheduledMessagesPanel blocked={!!active.directRestricted} key={user.id+":"+selected} chat={selected} lang={lang} secure={activeSecure} initialBody={activeSecure||pickedFile||replying?"":drafts[selected]||""} onSent={(body)=>{if(activeUser.current?.id!==user.id||selectedRef.current!==selected)return;setDrafts(v=>(v[selected]||"").trim()===body&&!pickedFile&&!replying?{...v,[selected]:""}:v);}}/>
            ) : modal==="createPoll"&&active&&user ? (
              <PollComposer blocked={!!active.directRestricted} key={user.id+":"+selected} chat={selected} lang={lang} secure={activeSecure} onDone={()=>afterPollChange(selected,user.id,true)}/>
            ) : modal === "deleteChat" ? (
              <form className="form" onSubmit={(e)=>{e.preventDefault();void deleteConversation();}}>
                <b dir="auto">{active?.title}</b>
                <label className="secure-toggle" style={{alignItems:"start"}}>
                  <input type="radio" name="delete-chat-scope" checked={chatDeleteScope==="self"} disabled={actBusy} onChange={()=>setChatDeleteScope("self")}/>
                  <span><b>{t("deleteChatSelf")}</b><small>{t("deleteChatSelfHint")}</small></span>
                </label>
                {active?.kind==="direct" && <label className="secure-toggle" style={{alignItems:"start"}}>
                  <input type="radio" name="delete-chat-scope" checked={chatDeleteScope==="both"} disabled={actBusy} onChange={()=>setChatDeleteScope("both")}/>
                  <span><b>{t("deleteChatBoth")}</b><small>{t("deleteChatBothHint")}</small></span>
                </label>}
                {visibleError}
                <Button className="danger" busy={actBusy}><Trash2 size={17}/>{t("confirmChatDelete")} · {t(chatDeleteScope==="self"?"deleteChatSelf":"deleteChatBoth")}</Button>
                <Button className="secondary" type="button" disabled={actBusy} onClick={()=>{setModal(null);setError("");}}>{t("cancel")}</Button>
              </form>
            ) : modal === "new" ? (
              <form className="form" onSubmit={createChat}>
                <div className="segmented">
                  <button
                    type="button"
                    className={kind === "direct" ? "chosen" : ""}
                    onClick={() => {
                      setKind("direct");
                      setChosen([]);
                    }}
                  >
                    <MessageCircle size={18} />
                    {t("direct")}
                  </button>
                  <button
                    type="button"
                    className={kind === "group" ? "chosen" : ""}
                    onClick={() => {
                      setKind("group");
                      setChosen([]);
                    }}
                  >
                    <Users size={18} />
                    {t("group")}
                  </button>
                </div>
                <div className="secure-toggle" role="status">
                  <LockKeyhole size={18} />
                  <span><b>{t("encryptedChat")}</b><small>{t(secureContext?"encryptedHint":"httpsNeeded")}</small></span>
                </div>
                {secureContext&&<details><summary>{t("identityAdvanced")}</summary><label>{t("identityMode")}<select value={strictNew?"strict":"first"} onChange={e=>setStrictNew(e.target.value==="strict")}><option value="first">{t("identityFirst")}</option><option value="strict">{t("identityStrict")}</option></select></label></details>}
                {kind === "group" && (
                  <label>
                    {t("groupName")}
                    <input
                      value={groupName}
                      required
                      maxLength={80}
                      onChange={(e) => setGroupName(e.target.value)}
                    />
                  </label>
                )}
                <div className="search">
                  <Search size={18} />
                  <input
                    aria-label={t(user?.role === "owner" ? "searchPeople" : "exactUserID")}
                    autoComplete="off" autoCapitalize="none" spellCheck={false} dir="ltr"
                    value={personSearch}
                    onChange={(e) => setPersonSearch(e.target.value)}
                    placeholder={t(user?.role === "owner" ? "searchPeople" : "exactUserID")}
                  />
                </div>
                <ContactQRInput lang={lang} own={user?.id||""} onContact={id=>setPersonSearch(id)}/>
                <div className="people-list">
                  {loadingPeople ? (
                    <div className="loading center">
                      <Spin />
                    </div>
                  ) : (people.length || selectedPeople.some(p => chosen.includes(p.id))) ? (
                    [...selectedPeople.filter(p => chosen.includes(p.id) && !people.some(q => q.id === p.id)), ...people].map((p) => (
                      <button
                        type="button"
                        key={p.id}
                        className={
                          "person " +
                          (chosen.includes(p.id) ? "person-selected" : "")
                        }
                        onClick={() => {
                          setSelectedPeople(v => v.some(x => x.id === p.id) ? v : [...v, p]);
                          setChosen((v) =>
                            kind === "direct"
                              ? [p.id]
                              : v.includes(p.id)
                                ? v.filter((x) => x !== p.id)
                                : [...v, p.id],
                          );
                        }}
                      >
                        <Avatar name={p.name} />
                        <span>
                          <b dir="auto">{p.name}</b>
                          <small dir="ltr">@{p.username}</small>
                        </span>
                        {chosen.includes(p.id) ? (
                          <Check size={20} />
                        ) : (
                          <Plus size={17} />
                        )}
                      </button>
                    ))
                  ) : (
                    <p className="muted center">{t(user?.role !== "owner" && personSearch.trim().length !== 24 ? "exactUserID" : "none")}</p>
                  )}
                </div>
                {visibleError}
                <Button
                  busy={actBusy}
                  disabled={
                    !chosen.length || (kind === "group" && !groupName.trim()) || !secureContext
                  }
                >
                  {t("createChat")} ({chosen.length})
                </Button>
              </form>
            ) : modal === "forward" ? (
              <div className="form">
                <p className="muted">{t(forwardSource?.message.secure?"secureForwardHint":"forwardHint")}</p>
                <div className="search"><Search size={18}/><input aria-label={t("search")} placeholder={t("search")} value={forwardQuery} onChange={e=>{setForwardQuery(e.target.value);setForwardPage(0);}}/></div>
                {forwardLoading?<div className="loading center"><Spin/></div>:<div className="people-list">
                  {forwardTargets.filter(c=>!forwardSource?.message.secure||c.encrypted).map(c=><button type="button" className={"person "+(forwardTarget?.id===c.id?"person-selected":"")} key={c.id} onClick={()=>setForwardTarget(c)} disabled={actBusy}><Avatar name={c.title} kind={c.kind}/><span><b dir="auto">{c.title}</b>{c.encrypted&&<small>{t("encryptedChat")} · {c.firstContact===false?t("securityStrictBadge"):t("identityFirst")}</small>}</span>{forwardTarget?.id===c.id&&<Check size={18}/>}</button>)}
                </div>}
                <div className="row wrap-actions">{forwardPage>0&&<Button className="secondary" disabled={actBusy} onClick={()=>setForwardPage(v=>v-1)}>{t("newer")}</Button>}{forwardTargets.length===100&&<Button className="secondary" disabled={actBusy} onClick={()=>setForwardPage(v=>v+1)}>{t("older")}</Button>}</div>
                {visibleError}<Button busy={actBusy} disabled={!forwardTarget} onClick={()=>void performForward()}><Forward size={16}/>{t("forward")}</Button>
              </div>
            ) : modal === "pins" ? (
              <div className="form">{pinsLoading?<div className="loading center"><Spin/></div>:<div className="search-results">{pins.map(m=><button type="button" key={m.id} className="search-result jump-result" onClick={()=>void focusMessage(m.id)}><b dir="auto">{m.senderName}</b><p dir="auto">{m.secure?t("encryptedMessage"):m.body||m.attachment?.name}</p><small>{t("jumpMessage")}</small></button>)}{!pins.length&&<p className="muted">{t("none")}</p>}</div>}{visibleError}</div>
            ) : modal === "search" ? (
              <div className="form">
                {activeSecure&&<p className="mm-notice"><LockKeyhole size={15}/>{t("localSecureSearch")}</p>}
                <div className="search">
                  <Search size={18} />
                  <input
                    autoFocus
                    aria-label={t("messageSearchHint")}
                    placeholder={t("messageSearchHint")}
                    value={messageQuery}
                    maxLength={200}
                    onChange={(e) => setMessageQuery(e.target.value)}
                  />
                </div>
                {searchLoading && (
                  <div className="loading center">
                    <Spin />
                  </div>
                )}
                {searchMore && (
                  <Button
                    busy={searchLoading}
                    className="secondary"
                    onClick={() => void loadMoreSearch()}
                  >
                    {t("older")}
                  </Button>
                )}
                {searchBefore > 0 && <Button busy={searchLoading} className="secondary" onClick={() => void loadMoreSearch(true)}>{t("newest")}</Button>}
                <div className="search-results">
                  {displaySearchResults.map((m) => (
                    <button type="button" key={m.id} className="search-result jump-result" onClick={()=>void focusMessage(m.id)}>
                      <b dir="auto">{m.senderName}</b>
                      <p dir="auto">{m.body || m.attachment?.name}</p>
                      <small>
                        {new Date(m.createdAt).toLocaleString(
                          lang === "fa" ? "fa-IR" : "en",
                        )}
                      </small>
                    </button>
                  ))}
                  {!searchLoading &&
                    messageQuery.trim() &&
                    !displaySearchResults.length && (
                      <p className="muted">{t(activeSecure?"localSearchMissing":"noResults")}</p>
                    )}
                </div>
                {visibleError}
              </div>
            ) : modal === "members" ? (
              <div className="form">
                <div className="presence-filters" aria-label={t("members")}>
                  <button type="button" className={!membersOnlineOnly ? "chosen" : ""} aria-pressed={!membersOnlineOnly} onClick={() => setMembersOnlineOnly(false)}>{t("allMembers")} ({chatMembers.length})</button>
                  <button type="button" className={membersOnlineOnly ? "chosen" : ""} aria-pressed={membersOnlineOnly} onClick={() => setMembersOnlineOnly(true)}><i className="presence-dot is-online" aria-hidden="true" />{t("onlineMembers")} ({chatMembers.filter((m) => m.online).length})</button>
                </div>
                {membersLoading ? (
                  <div className="loading center">
                    <Spin />
                  </div>
                ) : (
                  <div className="people-list">
                    {membersOnlineOnly && !chatMembers.some((m) => m.online) && <p className="muted">{t(chatMembers.some((m) => m.online === undefined) ? "presenceUnknown" : "noOnline")}</p>}
                    {[...chatMembers].filter((m) => !membersOnlineOnly || m.online).sort((a,b) => Number(!!b.online) - Number(!!a.online)).map((m) => (
                      <div key={m.id} className="person">
                        <span className="presence-avatar"><Avatar name={m.name} /><span className={"presence-dot avatar-presence " + (m.online ? "is-online" : "")} aria-hidden="true" /></span>
                        <span>
                          <b dir="auto">{m.name}</b>
                          <small dir="ltr">
                            @{m.username} · {t(m.role)}
                          </small>
                          <small className={"member-presence " + (m.online ? "is-online" : "")}><i className="presence-dot" aria-hidden="true" />{t(m.online === undefined ? "presenceUnknown" : m.online ? "presenceOnline" : "presenceOffline")}</small>
                          {m.bio && (
                            <small className="member-bio" dir="auto">
                              {m.bio}
                            </small>
                          )}
                        </span>
                        {m.id!==user?.id&&active&&<button className="icon" title={lang==="fa"?"گزارش حساب":"Report account"} aria-label={(lang==="fa"?"گزارش حساب ":"Report account ")+m.name} onClick={()=>{setModal(null);setSafetyTarget({chat:active.id,title:m.name,targetId:m.id,reportOnly:true});}}><Flag size={16}/></button>}
                        {active?.kind === "group" &&
                          chatMembers.find((x) => x.id === user?.id)?.role ===
                            "admin" &&
                          m.role === "member" && (
                            <button
                              className="icon"
                              title={t("removeMember")}
                              aria-label={t("removeMember") + " " + m.name}
                              disabled={actBusy}
                              onClick={() => {
                                if (
                                  window.confirm(
                                    t("removeMember") + " " + m.name + "?",
                                  )
                                )
                                  void changeMember("remove", m.id);
                              }}
                            >
                              <Trash2 size={18} />
                            </button>
                          )}
                      </div>
                    ))}
                  </div>
                )}
                {active?.kind === "group" &&
                  chatMembers.find((m) => m.id === user?.id)?.role ===
                    "admin" && (
                    <form
                      className="form"
                      onSubmit={(e) => {
                        e.preventDefault();
                        void changeMember("add", addUsername);
                      }}
                    >
                      <p className="muted">{t("memberHistory")}</p>
                      <label>
                        {t(user?.role === "owner" ? "memberUsername" : "addUserID")}
                        <input
                          dir="ltr"
                          value={addUsername}
                          onChange={(e) => setAddUsername(e.target.value)}
                          required
                        />
                      </label>
                      <Button busy={actBusy} disabled={!addUsername.trim()}>
                        <UserPlus size={18} />
                        {t("addMember")}
                      </Button>
                    </form>
                  )}
                {visibleError}
              </div>
            ) : (
              <SettingsWorkspace
                lang={lang}
                owner={user?.role === "owner"}
                active={settingsTab}
                onSelect={(section) => {
                  setSettingsTab(section);
                  setError("");
                }}
                error={visibleError}
                summary={
                  <div className="settings-profile">
                    <Avatar name={user?.name || "GoChat"} />
                    <div>
                      <b dir="auto">{user?.name}</b>
                      <p dir="ltr">@{user?.username}</p>
                      <span className="settings-role">{t(user?.role === "owner" ? "admin" : "member")}</span>
                    </div>
                  </div>
                }
                panes={{
                  profile: (
                    <>
                      <div className="form profile-form">
                        <label>
                          {t("myUserID")}
                          <div className="token">
                            <input
                              aria-label={t("myUserID")}
                              value={user?.id || ""}
                              readOnly
                              dir="ltr"
                            />
                            <button
                              className="icon"
                              title={t("copyID")}
                              aria-label={t("copyID")}
                              onClick={async () => {
                                try {
                                  await copyText(user?.id || "");
                                  setIDCopied(true);
                                } catch {
                                  setError("error");
                                }
                              }}
                            >
                              {idCopied ? <Check size={18} /> : <Copy size={18} />}
                            </button>
                          </div>
                        </label>
                        <small className="muted">{t(idCopied ? "copied" : "idHint")}</small>
                        <ContactShare id={user?.id || ""} lang={lang} />
                      </div>{" "}
                      <form className="form profile-form" onSubmit={saveProfile}>
                        <b>{t("profile")}</b>
                        <label>
                          {t("name")}
                          <input
                            value={profileName}
                            maxLength={80}
                            required
                            onChange={(e) => {
                              setProfileName(e.target.value);
                              setProfileSaved(false);
                            }}
                          />
                        </label>
                        <label>
                          {t("bio")}
                          <textarea
                            value={profileBio}
                            rows={2}
                            maxLength={240}
                            onChange={(e) => {
                              setProfileBio(e.target.value);
                              setProfileSaved(false);
                            }}
                          />
                        </label>
                        <Button
                          className="secondary"
                          busy={actBusy}
                          disabled={
                            !profileName.trim() ||
                            (profileName.trim() === user?.name &&
                              profileBio.trim() === (user?.bio || ""))
                          }
                        >
                          <Pencil size={16} />
                          {t("save")}
                        </Button>
                        {profileSaved && (
                          <small role="status" className="profile-saved">
                            <Check size={15} />
                            {t("profileSaved")}
                          </small>
                        )}
                      </form>
                    </>
                  ),
                  preferences: (
                    <>
                      <div className="setting-section">
                        <div>
                          <b className="settings-card-title">
                            {lang === "fa" ? "ظاهر و زبان" : "Appearance & language"}
                          </b>
                        </div>{" "}
                        <div className="setting-item">
                          <span>{t("theme")}</span>
                          <select
                            aria-label={t("theme")}
                            value={theme}
                            onChange={(e) => setTheme(e.target.value as Theme)}
                          >
                            {(["light", "dark", "system"] as const).map((v) => (
                              <option key={v} value={v}>
                                {t(v)}
                              </option>
                            ))}
                          </select>
                        </div>
                        <div className="setting-item">
                          <span>{t("language")}</span>
                          <select
                            aria-label={t("language")}
                            value={lang}
                            onChange={(e) => setLang(e.target.value as Lang)}
                          >
                            <option value="en">English</option>
                            <option value="fa">فارسی</option>
                          </select>
                        </div>
                      </div>{" "}
                      <div className="setting-section">
                        <div>
                          <b>{t("notifications")}</b>
                          <small>{t("notifyHint")}</small>
                          <NotificationStatus lang={lang} enabled={notifyEnabled} />
                        </div>
                        <Button className="secondary" onClick={toggleNotifications}>
                          <Bell size={17} />
                          {t(notifyEnabled ? "disable" : "enable")}
                        </Button>
                      </div>
                      <div className="setting-section">
                        <b className="settings-card-title">
                          {lang === "fa" ? "شبکه و مصرف داده" : "Network & data"}
                        </b>{" "}
                        <div className="network-settings">
                          <label className="setting-item">
                            <span>{t("dataMode")}</span>
                            <select
                              aria-label={t("dataMode")}
                              value={bandwidth.mode}
                              onChange={(e) =>
                                bandwidth.setMode(e.target.value as BandwidthMode)
                              }
                            >
                              <option value="auto">{t("dataAuto")}</option>
                              <option value="on">{t("dataOn")}</option>
                              <option value="off">{t("dataOff")}</option>
                            </select>
                          </label>
                          <small>{t("dataHint")}</small>
                          {lowBandwidth && <small role="status">{t("dataActive")}</small>}
                        </div>
                      </div>
                    </>
                  ),
                  privacy: (
                    <>
                      <div className="setting-section">
                        <div>
                          <b className="settings-card-title">
                            {lang === "fa" ? "رمزنگاری" : "Encryption"}
                          </b>
                          <p className="settings-card-caption">
                            {lang === "fa"
                              ? "دستگاه‌های خود را مدیریت و هویت آن‌ها را بررسی کنید."
                              : "Manage and verify the devices that can access your encrypted chats."}
                          </p>
                        </div>{" "}
                        <Button
                          className="secondary"
                          disabled={!secureContext}
                          onClick={() => {
                            setModal(null);
                            setCryptoPanel("own");
                          }}
                        >
                          <KeyRound size={18} />
                          {t("cryptoDevices")}
                        </Button>
                      </div>{" "}
                      <BlockedUsers
                        lang={lang}
                        onChanged={() => {
                          metadataCache.current.clear();
                          void refreshChats();
                          void games.refresh();
                        }}
                      />
                      <div className="setting-section session-section">
                        <b>
                          {t("sessions")} ({sessionList.length})
                        </b>
                        {sessionsLoading ? (
                          <div className="loading center">
                            <Spin />
                          </div>
                        ) : (
                          sessionList.map((s) => (
                            <div className="session-row" key={s.id}>
                              <div>
                                <b dir="auto">{s.label}</b>
                                {s.current && (
                                  <small className="session-current">
                                    {t("currentSession")}
                                  </small>
                                )}
                                <small>
                                  {t("sessionCreated")}:{" "}
                                  {new Date(s.createdAt * 1000).toLocaleString(
                                    lang === "fa" ? "fa-IR" : "en",
                                  )}
                                </small>
                                <small>
                                  {t("sessionExpires")}:{" "}
                                  {new Date(s.expiresAt * 1000).toLocaleString(
                                    lang === "fa" ? "fa-IR" : "en",
                                  )}
                                </small>
                              </div>
                              {!s.current && (
                                <Button
                                  className="secondary"
                                  busy={actBusy}
                                  onClick={() => void revokeSession(s.id)}
                                >
                                  {t("revokeSession")}
                                </Button>
                              )}
                            </div>
                          ))
                        )}
                      </div>
                      <Button className="secondary" busy={actBusy} onClick={revoke}>
                        <ShieldCheck size={17} />
                        {t("revoke")}
                      </Button>
                      <div className="setting-section">
                        <b>{lang === "fa" ? "دسترسی حساب" : "Account access"}</b>
                        <div className="settings-account-actions">
                          {" "}
                          <Button className="danger" busy={actBusy} onClick={signout}>
                            <LogOut size={17} />
                            {t("logout")}
                          </Button>
                        </div>
                      </div>{" "}
                      <p className="privacy">
                        <LockKeyhole size={13} />
                        {t("privacy")}
                      </p>
                    </>
                  ),
                  app: (
                    <>
                      {" "}
                      <AppVersionPanel
                        lang={lang}
                        app={appVersion}
                        blocked={updateBlocked}
                        draftNotice={draftNotice}
                        beforeReload={beforeUpdateReload}
                      />
                      {installEvent && (
                        <Button
                          className="secondary"
                          onClick={async () => {
                            await installEvent.prompt();
                            await installEvent.userChoice;
                            setInstallEvent(null);
                          }}
                        >
                          <ArrowDownToLine size={17} />
                          {t("install")}
                        </Button>
                      )}
                    </>
                  ),
                  server: (
                    <>
                      {" "}
                      {user?.role === "owner" && (
                        <Button
                          className="secondary"
                          onClick={() => {
                            setModal(null);
                            setAdminOpen(true);
                          }}
                        >
                          <ShieldCheck size={18} />
                          {t("adminConsole")}
                        </Button>
                      )}
                      {user?.role === "owner" && (
                        <div className="setting-section">
                          <div>
                            <b>{t("invite")}</b>
                            <small>{t("inviteInfo")}</small>
                            <label>
                              {t("inviteHours")}
                              <select
                                value={inviteHours}
                                onChange={(e) => setInviteHours(Number(e.target.value))}
                              >
                                {[1, 6, 24, 48, 168].map((h) => (
                                  <option key={h} value={h}>
                                    {h} {lang === "fa" ? "ساعت" : "hours"}
                                  </option>
                                ))}
                              </select>
                            </label>
                          </div>
                          <Button className="secondary" busy={actBusy} onClick={newInvite}>
                            <Plus size={17} />
                            {t("invite")}
                          </Button>
                          {inviteExpiry > 0 && (
                            <small>
                              {t("sessionExpires")}:{" "}
                              {new Date(inviteExpiry * 1000).toLocaleString(
                                lang === "fa" ? "fa-IR" : "en",
                              )}
                            </small>
                          )}
                          {invite && (
                            <div className="token">
                              <input
                                aria-label={t("inviteToken")}
                                readOnly
                                value={invite}
                                dir="ltr"
                              />
                              <button
                                className="icon"
                                onClick={async () => {
                                  try {
                                    await copyText(invite);
                                    setCopied(true);
                                  } catch {
                                    setError("error");
                                  }
                                }}
                                title={t("copy")}
                              >
                                {copied ? <Check size={18} /> : <Copy size={18} />}
                              </button>
                            </div>
                          )}
                        </div>
                      )}
                    </>
                  ),
                }}
              />
            )}
          </section>
        </div>
      )}
    </main>
  );
}
