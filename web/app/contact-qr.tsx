"use client";
import { useEffect, useRef, useState } from "react";
import { QrCode, LoaderCircle } from "lucide-react";
import "./settings-workspace.css";

export function parseContactQR(raw: string, origin: string): string | null {
  if (raw.length > 1024) return null;
  try {
    const data: unknown = JSON.parse(raw);
    if (
      !Array.isArray(data) ||
      data.length !== 3 ||
      data[0] !== "gochat-contact-v1" ||
      data[1] !== origin ||
      typeof data[2] !== "string" ||
      !/^[A-Za-z0-9_-]{24}$/.test(data[2])
    )
      return null;
    return data[2];
  } catch {
    // Older shared plain-ID QR codes remain useful without auto-creating chats.
    return /^[A-Za-z0-9_-]{24}$/.test(raw) ? raw : null;
  }
}

/** Decode locally from an image; a mobile file picker may use the camera.
 * No contact lookup occurs until a valid same-origin ID fills the search field.
 */
export default function ContactQRInput({
  lang,
  onContact,
  own,
}: {
  lang: "en" | "fa";
  onContact: (id: string) => void;
  own: string;
}) {
  const title =
    lang === "fa" ? "خواندن QR تماس از عکس" : "Read contact QR from photo";
  const [busy, setBusy] = useState(false),
    [status, setStatus] = useState("");
  const input = useRef<HTMLInputElement>(null),
    alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  async function decode(file: File) {
    setBusy(true);
    setStatus("");
    let url = "";
    try {
      if (file.size > 10 * 1024 * 1024 || !file.type.startsWith("image/"))
        throw Error();
      const { default: jsQR } = await import("jsqr");
      if (!alive.current) return;
      url = URL.createObjectURL(file);
      const img = new Image();
      img.src = url;
      await img.decode();
      if (!alive.current) return;
      const scale = Math.min(
        1,
        1400 / Math.max(img.naturalWidth, img.naturalHeight),
      );
      const canvas = document.createElement("canvas");
      canvas.width = Math.max(1, Math.round(img.naturalWidth * scale));
      canvas.height = Math.max(1, Math.round(img.naturalHeight * scale));
      const ctx = canvas.getContext("2d", { willReadFrequently: true });
      if (!ctx) throw Error();
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
      const d = ctx.getImageData(0, 0, canvas.width, canvas.height);
      const result = jsQR(d.data, d.width, d.height);
      const id = result && parseContactQR(result.data, window.location.origin);
      if (!id || id === own) {
        setStatus(
          lang === "fa"
            ? "این کد، شناسهٔ تماس معتبر شخص دیگری در همین سرور نیست."
            : "This is not another person's contact QR for this server.",
        );
        return;
      }
      onContact(id);
      setStatus(
        lang === "fa"
          ? "شناسه خوانده شد؛ مخاطب را از نتیجه انتخاب کنید."
          : "ID read. Select the matching contact to continue.",
      );
    } catch {
      if (alive.current)
        setStatus(
          lang === "fa"
            ? "کد QR خوانده نشد؛ تصویر واضح‌تری انتخاب کنید."
            : "QR could not be read. Choose a clear image.",
        );
    } finally {
      if (url) URL.revokeObjectURL(url);
      if (alive.current) setBusy(false);
    }
  }
  return (
    <div className="contact-import">
      <input
        ref={input}
        type="file"
        accept="image/*"
        className="hidden-input"
        tabIndex={-1}
        aria-label={title}
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (f && !busy) void decode(f);
        }}
      />
      <button
        type="button"
        className="contact-share-button"
        disabled={busy}
        onClick={() => input.current?.click()}
      >
        {busy ? (
          <LoaderCircle className="spin" size={16} />
        ) : (
          <QrCode size={16} />
        )}{" "}
        {title}
      </button>
      {status && <small role="status">{status}</small>}
    </div>
  );
}
