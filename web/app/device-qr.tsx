"use client";
import { useEffect, useRef, useState } from "react";
import { QRCodeSVG } from "qrcode.react";
import {
  normalizeFingerprint,
  type LocalDevice,
  type Device,
} from "./crypto-client";

type Lang = "en" | "fa";
const words = {
  en: {
    show: "Show my QR code",
    hide: "Hide QR code",
    hint: "Show this code directly to the person you know. It contains only your public identity and fingerprint.",
    scan: "Scan QR with camera",
    photo: "Read QR from a photo",
    stop: "Stop camera",
    mismatch: "This QR does not match the selected device and server.",
    noCode: "No QR code found. Try a clearer photo.",
    camera: "Camera unavailable. Use a photo or the fingerprint instead.",
    ready:
      "QR matched. Confirm you obtained it independently before verifying.",
  },
  fa: {
    show: "نمایش کد QR من",
    hide: "پنهان کردن QR",
    hint: "این کد را مستقیماً به فرد مورد اعتماد نشان دهید. فقط شناسه‌های عمومی و اثرانگشت شما در آن است.",
    scan: "اسکن QR با دوربین",
    photo: "خواندن QR از عکس",
    stop: "توقف دوربین",
    mismatch: "این کد QR با دستگاه انتخاب‌شده و سرور مطابقت ندارد.",
    noCode: "کد QR پیدا نشد. عکس واضح‌تری امتحان کنید.",
    camera: "دوربین در دسترس نیست. از عکس یا اثرانگشت استفاده کنید.",
    ready:
      "کد مطابقت دارد. پیش از تأیید، دریافت آن از راه مستقل را تأیید کنید.",
  },
} as const;

function verificationPayload(local: LocalDevice) {
  return JSON.stringify([
    "gochat-device-v1",
    window.location.origin,
    local.ownerId,
    local.id,
    normalizeFingerprint(local.fingerprint),
  ]);
}
export function matchDeviceQR(
  raw: string,
  device: Device,
  origin: string,
): string | null {
  if (raw.length > 1024) return null;
  try {
    const value: unknown = JSON.parse(raw);
    if (
      !Array.isArray(value) ||
      value.length !== 5 ||
      value[0] !== "gochat-device-v1" ||
      value[1] !== origin ||
      value[2] !== device.userId ||
      value[3] !== device.id ||
      typeof value[4] !== "string" ||
      !/^[a-f0-9]{64}$/.test(value[4]) ||
      value[4] !== normalizeFingerprint(device.fingerprint)
    )
      return null;
    return value[4];
  } catch {
    return null;
  }
}
export function MyDeviceQR({
  local,
  lang,
}: {
  local: LocalDevice;
  lang: Lang;
}) {
  const [open, setOpen] = useState(false),
    t = words[lang];
  return (
    <div className="device-qr form">
      <button
        type="button"
        className="secondary"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
      >
        {open ? t.hide : t.show}
      </button>
      {open && (
        <>
          <p className="muted">{t.hint}</p>
          <div className="device-qr-code">
            <QRCodeSVG
              value={verificationPayload(local)}
              title={t.show}
              size={240}
              marginSize={4}
              level="M"
            />
          </div>
        </>
      )}
    </div>
  );
}
export function DeviceQRScanner({
  device,
  lang,
  onMatch,
}: {
  device: Device;
  lang: Lang;
  onMatch: (fp: string) => void;
}) {
  const t = words[lang];
  const [status, setStatus] = useState(""),
    [camera, setCamera] = useState(false),
    [busy, setBusy] = useState(false);
  const vid = useRef<HTMLVideoElement>(null),
    stream = useRef<MediaStream | null>(null),
    frame = useRef<number>(0),
    op = useRef(0);
  const latest = useRef(onMatch);
  latest.current = onMatch;
  const live = useRef(true);
  function stop() {
    ++op.current;
    cancelAnimationFrame(frame.current);
    stream.current?.getTracks().forEach((x) => x.stop());
    stream.current = null;
    if (vid.current) vid.current.srcObject = null;
  }
  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
      stop();
    };
  }, []);
  function accept(raw: string) {
    const fp = matchDeviceQR(raw, device, window.location.origin);
    stop();
    setCamera(false);
    setBusy(false);
    if (fp) {
      latest.current(fp);
      setStatus(t.ready);
    } else setStatus(t.mismatch);
  }
  async function photo(file: File) {
    stop();
    setCamera(false);
    setStatus("");
    setBusy(true);
    const ticket = op.current;
    let url = "";
    try {
      if (file.size > 20 * 1024 * 1024) throw Error();
      const { default: decode } = await import("jsqr");
      url = URL.createObjectURL(file);
      const img = new Image();
      img.src = url;
      await img.decode();
      if (!live.current || ticket !== op.current) return;
      const factor = Math.min(
        1,
        1600 / Math.max(img.naturalWidth, img.naturalHeight),
      );
      const canvas = document.createElement("canvas");
      canvas.width = Math.max(1, Math.round(img.naturalWidth * factor));
      canvas.height = Math.max(1, Math.round(img.naturalHeight * factor));
      const ctx = canvas.getContext("2d", { willReadFrequently: true });
      if (!ctx) throw Error();
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
      const pixels = ctx.getImageData(0, 0, canvas.width, canvas.height),
        qr = decode(pixels.data, pixels.width, pixels.height);
      if (qr) accept(qr.data);
      else setStatus(t.noCode);
    } catch {
      if (live.current && ticket === op.current) setStatus(t.noCode);
    } finally {
      if (url) URL.revokeObjectURL(url);
      if (live.current && ticket === op.current) setBusy(false);
    }
  }
  async function scan() {
    stop();
    setStatus("");
    setCamera(true);
    setBusy(true);
    const ticket = op.current;
    try {
      const media = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: { ideal: "environment" } },
        audio: false,
      });
      if (!live.current || ticket !== op.current) {
        media.getTracks().forEach((x) => x.stop());
        return;
      }
      stream.current = media;
      const { default: decode } = await import("jsqr");
      if (!live.current || ticket !== op.current) return;
      const v = vid.current;
      if (!v) throw Error();
      v.srcObject = media;
      await v.play();
      if (!live.current || ticket !== op.current) return;
      const canvas = document.createElement("canvas"),
        ctx = canvas.getContext("2d", { willReadFrequently: true });
      if (!ctx) throw Error();
      let last = 0;
      function tick(time: number) {
        if (!live.current || ticket !== op.current || !v || !ctx) return;
        if (time - last > 170 && v.videoWidth && v.videoHeight) {
          last = time;
          const scale = Math.min(
            1,
            800 / Math.max(v.videoWidth, v.videoHeight),
          );
          canvas.width = Math.max(1, Math.round(v.videoWidth * scale));
          canvas.height = Math.max(1, Math.round(v.videoHeight * scale));
          try {
            ctx.drawImage(v, 0, 0, canvas.width, canvas.height);
            const pixels = ctx.getImageData(0, 0, canvas.width, canvas.height),
              qr = decode(pixels.data, pixels.width, pixels.height);
            if (qr) {
              accept(qr.data);
              return;
            }
          } catch {
            stop();
            setCamera(false);
            setBusy(false);
            setStatus(t.camera);
            return;
          }
        }
        frame.current = requestAnimationFrame(tick);
      }
      setBusy(false);
      frame.current = requestAnimationFrame(tick);
    } catch {
      if (live.current && ticket === op.current) {
        stop();
        setCamera(false);
        setBusy(false);
        setStatus(t.camera);
      }
    }
  }
  return (
    <div className="device-qr form">
      <div className="row wrap-actions">
        <button
          type="button"
          className="secondary"
          onClick={() => {
            if (camera) {
              stop();
              setCamera(false);
              setBusy(false);
            } else void scan();
          }}
          disabled={busy && !camera}
        >
          {camera ? t.stop : t.scan}
        </button>
        <label className="secondary qr-photo-label">
          {t.photo}
          <input
            aria-label={t.photo}
            type="file"
            accept="image/*"
            disabled={busy}
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = "";
              if (file) void photo(file);
            }}
          />
        </label>
      </div>
      <video
        ref={vid}
        muted
        playsInline
        hidden={!camera}
        className="qr-video"
      />
      {status && (
        <p role="status" className="muted">
          {status}
        </p>
      )}
    </div>
  );
}
