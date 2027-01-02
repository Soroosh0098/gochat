"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowDownToLine, CheckCircle2, LoaderCircle, RefreshCw, WifiOff } from "lucide-react";
import { version as APP_VERSION } from "../package.json";
import "./app-version.css";

type Status = "checking" | "current" | "update" | "unknown";
export type UpdatePhase = "prepare" | "commit";
export type AppVersion = {
  status: Status;
  server: string;
  busy: boolean;
  failed: boolean;
  check: () => Promise<void>;
  update: (beforeReload: (phase: UpdatePhase) => Promise<boolean>) => Promise<void>;
};

async function serverVersion(signal: AbortSignal) {
  const response = await fetch("/healthz", { cache: "no-store", credentials: "same-origin", signal });
  if (!response.ok) throw new Error("unavailable");
  const body: unknown = await response.json();
  if (!body || typeof body !== "object" || !("version" in body) ||
      typeof body.version !== "string" || !/^\d+\.\d+\.\d+(?:[-+][\w.-]+)?$/.test(body.version))
    throw new Error("unavailable");
  return body.version;
}

export function useAppVersion(): AppVersion {
  const [status, setStatus] = useState<Status>("checking");
  const [server, setServer] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const registration = useRef<ServiceWorkerRegistration | null>(null);
  const running = useRef(false);
  const updating = useRef(false);
  const alive = useRef(true);
  const request = useRef<AbortController | null>(null);

  const check = useCallback(async () => {
    if (running.current || updating.current || !alive.current) return;
    running.current = true;
    const controller = new AbortController();
    request.current = controller;
    const timeout = setTimeout(() => controller.abort(), 6500);
    try {
      const latest = await serverVersion(controller.signal);
      if (!alive.current || controller.signal.aborted) return;
      setServer(latest);
      setStatus(latest !== APP_VERSION || !!registration.current?.waiting ? "update" : "current");
      if (latest !== APP_VERSION) void registration.current?.update().catch(() => {});
    } catch {
      if (alive.current) setStatus("unknown");
    } finally {
      clearTimeout(timeout);
      running.current = false;
      if (request.current === controller) request.current = null;
    }
  }, []);

  useEffect(() => {
    alive.current = true;
    let disposed = false;
    let reg: ServiceWorkerRegistration | null = null;
    const workerListeners: Array<() => void> = [];
    const observe = (worker: ServiceWorker | null) => {
      if (!worker) return;
      const changed = () => {
        if (worker.state === "installed" && navigator.serviceWorker.controller && !updating.current) {
          setStatus("update");
          void check();
        }
      };
      worker.addEventListener("statechange", changed);
      workerListeners.push(() => worker.removeEventListener("statechange", changed));
      changed();
    };
    const updateFound = () => observe(reg?.installing || null);
    const focus = () => { if (document.visibilityState === "visible") void check(); };
    if (window.isSecureContext && "serviceWorker" in navigator) {
      navigator.serviceWorker.register("/sw.js", { updateViaCache: "none" }).then((registered) => {
        if (disposed) return;
        reg = registered;
        registration.current = registered;
        reg.addEventListener("updatefound", updateFound);
        observe(reg.installing);
        if (reg.waiting) setStatus("update");
        void check();
      }).catch(() => {});
      navigator.serviceWorker.addEventListener("controllerchange", focus);
    }
    void check();
    window.addEventListener("online", focus);
    window.addEventListener("focus", focus);
    document.addEventListener("visibilitychange", focus);
    const poll = setInterval(focus, 120000);
    return () => {
      disposed = true;
      alive.current = false;
      request.current?.abort();
      clearInterval(poll);
      window.removeEventListener("online", focus);
      window.removeEventListener("focus", focus);
      document.removeEventListener("visibilitychange", focus);
      if ("serviceWorker" in navigator) navigator.serviceWorker.removeEventListener("controllerchange", focus);
      reg?.removeEventListener("updatefound", updateFound);
      workerListeners.forEach((remove) => remove());
    };
  }, [check]);

  const update = useCallback(async (beforeReload: (phase: UpdatePhase) => Promise<boolean>) => {
    if (updating.current || !alive.current) return;
    updating.current = true;
    setBusy(true);
    setFailed(false);
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 7000);
    try {
      const target = await serverVersion(controller.signal);
      if (!alive.current) return;
      setServer(target);
      if (!await beforeReload("prepare")) return;
      let reg = registration.current;
      if (!reg && "serviceWorker" in navigator && window.isSecureContext)
        reg = await navigator.serviceWorker.getRegistration() || null;
      if (reg) {
        // The worker is deliberately activated only on explicit user action.
        // Never clear user data or purge the old shell while offline.
        await Promise.race([reg.update().catch(() => null), new Promise(resolve => setTimeout(resolve, 4000))]);
        const worker = reg.waiting || reg.installing;
        if (worker) {
          await new Promise<void>((resolve) => {
            let finished = false;
            const finish = () => {
              if (finished) return;
              finished = true;
              clearTimeout(timer);
              worker.removeEventListener("statechange", state);
              navigator.serviceWorker.removeEventListener("controllerchange", finish);
              resolve();
            };
            const state = () => {
              if (worker.state === "installed") worker.postMessage({ type: "GOCHAT_ACTIVATE" });
              if (worker.state === "activated" || worker.state === "redundant") finish();
            };
            const timer = setTimeout(finish, 8500);
            worker.addEventListener("statechange", state);
            navigator.serviceWorker.addEventListener("controllerchange", finish);
            state();
          });
        }
      }
      // Check the server again before reloading. A failed transfer must not
      // turn an active chat into an offline shell just because Update was tapped.
      const last = new AbortController();
      const lastTimeout = setTimeout(() => last.abort(), 5000);
      try { await serverVersion(last.signal); } finally { clearTimeout(lastTimeout); }
      if (!await beforeReload("commit")) return;
      window.location.reload();
    } catch {
      if (alive.current) setFailed(true);
    } finally {
      clearTimeout(timeout);
      updating.current = false;
      if (alive.current) setBusy(false);
    }
  }, []);

  return { status, server, busy, failed, check, update };
}

const words = {
  en: {
    title: "App updates", installed: "Installed version", server: "Server version",
    current: "You're up to date", update: "Update available", unknown: "Server version unavailable",
    checking: "Checking version…", check: "Check for updates", apply: "Update app",
    wait: "Finish recording, sending or saving your draft before updating.",
    failed: "Couldn't update safely. Check your connection or finish saving, then try again.",
  },
  fa: {
    title: "به‌روزرسانی برنامه", installed: "نسخهٔ فعلی", server: "نسخهٔ سرور",
    current: "آخرین نسخه را دارید", update: "نسخهٔ جدید آماده است", unknown: "نسخهٔ سرور در دسترس نیست",
    checking: "در حال بررسی نسخه…", check: "بررسی به‌روزرسانی", apply: "به‌روزرسانی برنامه",
    wait: "قبل از به‌روزرسانی، ارسال، ضبط صدا یا ذخیرهٔ پیش‌نویس را تمام کنید.",
    failed: "به‌روزرسانی انجام نشد. اتصال یا ذخیرهٔ پیش‌نویس را بررسی کنید و دوباره تلاش کنید.",
  },
};
export function AppVersionPanel({ lang, app, blocked, draftNotice, beforeReload, compact = false }: {
  lang: "en" | "fa"; app: AppVersion; blocked: string; draftNotice?: string; beforeReload: (phase: UpdatePhase) => Promise<boolean>; compact?: boolean;
}) {
  const t = words[lang];
  if (compact && app.status !== "update") return null;
  const icon = app.busy || app.status === "checking" ? <LoaderCircle className="spin" size={17} /> :
    app.status === "current" ? <CheckCircle2 size={17} /> : app.status === "unknown" ? <WifiOff size={17} /> : <ArrowDownToLine size={17} />;
  return <section className={"app-version-panel" + (compact ? " app-version-compact" : "")} aria-label={t.title}>
    {!compact && <b>{t.title}</b>}
    <div className="app-version-status" aria-live="polite">
      {icon}<span>{app.status === "checking" ? t.checking : t[app.status]}</span>
    </div>
    <div className="app-version-details">
      <span>{t.installed}: <b dir="ltr">v{APP_VERSION}</b></span>
      {app.server && <span>{t.server}: <b dir="ltr">v{app.server}</b></span>}
    </div>
    <div className="app-version-actions">
      {app.status === "update" && <button className="app-update-action" disabled={!!blocked || app.busy}
        onClick={() => void app.update(beforeReload)}>{app.busy ? <LoaderCircle className="spin" size={16}/> : <ArrowDownToLine size={16}/>} {t.apply}</button>}
      {!compact && <button className="app-version-check" disabled={app.busy || app.status === "checking"} onClick={() => void app.check()}><RefreshCw size={15}/>{t.check}</button>}
    </div>
    {app.status === "update" && blocked && <small role="status">{blocked}</small>}
    {app.status === "update" && !blocked && draftNotice && <small>{draftNotice}</small>}
    {app.failed && <small role="alert">{t.failed}</small>}
  </section>;
}
export function AppVersionLabel() { return <small dir="ltr" className="app-version-label">GoChat v{APP_VERSION}</small>; }
