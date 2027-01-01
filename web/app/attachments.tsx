"use client";
import { useEffect, useRef, useState } from "react";
import {
  Download,
  FileText,
  Image as ImageIcon,
  Mic,
  Square,
  X,
  LoaderCircle,
} from "lucide-react";
export const maxFileSize = 12 * 1024 * 1024;
export type Attachment = {
  id: string;
  name: string;
  mime: string;
  kind: "file" | "image" | "voice";
  size: number;
};
export function humanSize(n: number) {
  return n >= 1048576
    ? (n / 1048576).toFixed(1) + " MB"
    : Math.max(1, Math.ceil(n / 1024)) + " KB";
}
export function attachmentURL(chat: string, id: string) {
  return (
    "/api/v1/chats/" +
    encodeURIComponent(chat) +
    "/attachments/" +
    encodeURIComponent(id)
  );
}
export function MediaAttachment({
  chat,
  file,
  download,
}: {
  chat: string;
  file: Attachment;
  download: string;
}) {
  const url = attachmentURL(chat, file.id);
  return (
    <div className="media-attachment">
      {file.kind === "image" ? (
        <a href={url + "?download=1"} aria-label={download + " " + file.name}>
          <img src={url} alt={file.name} loading="lazy" />
        </a>
      ) : file.kind === "voice" ? (
        <audio controls preload="metadata" src={url} aria-label={file.name} />
      ) : null}
      <a
        className="file-card"
        href={url + "?download=1"}
        download={file.name}
        title={download + " " + file.name}
      >
        <span className="file-icon">
          {file.kind === "voice" ? (
            <Mic size={19} />
          ) : file.kind === "image" ? (
            <ImageIcon size={19} />
          ) : (
            <FileText size={19} />
          )}
        </span>
        <span className="file-info">
          <b dir="auto">{file.name}</b>
          <small>{humanSize(file.size)}</small>
        </span>
        <Download size={18} />
      </a>
    </div>
  );
}
export function FilePreview({
  file,
  voice,
  cancel,
  onCancel,
}: {
  file: File;
  voice: boolean;
  cancel: string;
  onCancel: () => void;
}) {
  const [url, setURL] = useState("");
  const preview =
    voice ||
    ["image/png", "image/jpeg", "image/gif", "image/webp"].includes(file.type);
  useEffect(() => {
    if (!preview) {
      setURL("");
      return;
    }
    const v = URL.createObjectURL(file);
    setURL(v);
    return () => URL.revokeObjectURL(v);
  }, [file, preview]);
  return (
    <div className="file-preview">
      {preview && !voice && url ? (
        <img src={url} alt="" />
      ) : (
        <span className="file-icon">
          {voice ? <Mic size={20} /> : <FileText size={20} />}
        </span>
      )}
      <div className="file-info">
        <b dir="auto">{file.name}</b>
        <small>{humanSize(file.size)}</small>
        {voice && url && <audio controls preload="metadata" src={url} />}
      </div>
      <button
        type="button"
        className="icon"
        aria-label={cancel}
        onClick={onCancel}
      >
        <X size={19} />
      </button>
    </div>
  );
}
export function VoiceRecorder({
  onRecording,
  onFile,
  onError,
  disabled,
  labels,
}: {
  onRecording: (b: boolean) => void;
  onFile: (f: File) => void;
  onError: (s: string) => void;
  disabled: boolean;
  labels: { voice: string; stop: string; cancel: string; recording: string };
}) {
  const rec = useRef<MediaRecorder | null>(null),
    stream = useRef<MediaStream | null>(null),
    alive = useRef(true),
    discard = useRef(false),
    chunks = useRef<Blob[]>([]),
    started = useRef(0),
    bytes = useRef(0);
  const [recording, setRecording] = useState(false),
    [busy, setBusy] = useState(false),
    [seconds, setSeconds] = useState(0);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      discard.current = true;
      if (rec.current?.state === "recording") rec.current.stop();
      stream.current?.getTracks().forEach((t) => t.stop());
    };
  }, []);
  useEffect(() => {
    if (!recording) return;
    const tick = setInterval(() => {
      const n = Math.floor((Date.now() - started.current) / 1000);
      setSeconds(n);
      if (n >= 120 && rec.current?.state === "recording") rec.current.stop();
    }, 250);
    return () => clearInterval(tick);
  }, [recording]);
  async function start() {
    if (
      !navigator.mediaDevices?.getUserMedia ||
      typeof MediaRecorder === "undefined"
    ) {
      onError("voice_unavailable");
      return;
    }
    setBusy(true);
    onRecording(true);
    discard.current = false;
    chunks.current = [];
    bytes.current = 0;
    try {
      const s = await navigator.mediaDevices.getUserMedia({ audio: true });
      if (!alive.current) {
        s.getTracks().forEach((t) => t.stop());
        return;
      }
      stream.current = s;
      const mime = [
        "audio/webm;codecs=opus",
        "audio/mp4",
        "audio/ogg;codecs=opus",
      ].find((x) => MediaRecorder.isTypeSupported(x));
      const recorder = new MediaRecorder(
        s,
        mime ? { mimeType: mime, audioBitsPerSecond: 64000 } : undefined,
      );
      rec.current = recorder;
      recorder.ondataavailable = (e) => {
        if (e.data.size) {
          bytes.current += e.data.size;
          if (bytes.current <= maxFileSize) chunks.current.push(e.data);
          else {
            discard.current = true;
            if (alive.current) onError("file_too_large");
            if (recorder.state === "recording") recorder.stop();
          }
        }
      };
      recorder.onstop = () => {
        s.getTracks().forEach((t) => t.stop());
        stream.current = null;
        rec.current = null;
        if (!alive.current) return;
        setRecording(false);
        setBusy(false);
        onRecording(false);
        if (discard.current) return;
        const type =
          recorder.mimeType || chunks.current[0]?.type || "audio/webm";
        const blob = new Blob(chunks.current, { type });
        if (!blob.size) {
          onError("voice_unavailable");
          return;
        }
        const ext = type.includes("mp4")
          ? "m4a"
          : type.includes("ogg")
            ? "ogg"
            : "webm";
        onFile(
          new File(
            [blob],
            "voice-" +
              new Date().toISOString().replaceAll(":", "-").slice(0, 19) +
              "." +
              ext,
            { type },
          ),
        );
      };
      recorder.onerror = () => {
        discard.current = true;
        if (recorder.state === "recording") recorder.stop();
        s.getTracks().forEach((t) => t.stop());
        if (alive.current) {
          setRecording(false);
          setBusy(false);
          onRecording(false);
          onError("voice_unavailable");
        }
      };
      started.current = Date.now();
      setSeconds(0);
      recorder.start(250);
      setRecording(true);
      setBusy(false);
    } catch {
      stream.current?.getTracks().forEach((t) => t.stop());
      if (alive.current) {
        setBusy(false);
        onRecording(false);
        onError("voice_unavailable");
      }
    }
  }
  if (recording)
    return (
      <div className="record-controls">
        <span className="record-dot" />
        <span aria-live="polite">
          {labels.recording} {Math.floor(seconds / 60)}:
          {String(seconds % 60).padStart(2, "0")}
        </span>
        <button
          type="button"
          className="icon"
          title={labels.stop}
          aria-label={labels.stop}
          onClick={() =>
            rec.current?.state === "recording" && rec.current.stop()
          }
        >
          <Square size={18} />
        </button>
        <button
          type="button"
          className="icon"
          title={labels.cancel}
          aria-label={labels.cancel}
          onClick={() => {
            discard.current = true;
            if (rec.current?.state === "recording") rec.current.stop();
          }}
        >
          <X size={18} />
        </button>
      </div>
    );
  return (
    <button
      type="button"
      className="icon attach-button"
      disabled={disabled || busy}
      title={labels.voice}
      aria-label={labels.voice}
      onClick={() => void start()}
    >
      {busy ? <LoaderCircle className="spin" size={20} /> : <Mic size={21} />}
    </button>
  );
}

export async function uploadFile<T>(
  chat: string,
  fields: {
    body: string;
    clientId: string;
    replyTo?: number;
    file: File;
    kind?: "file" | "voice";
  },
  progress: (n: number) => void,
  signal: AbortSignal,
): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/v1/chats/" + encodeURIComponent(chat) + "/files");
    xhr.responseType = "json";
    xhr.timeout = 150000;
    function abort() {
      xhr.abort();
    }
    const cleanup = () => signal.removeEventListener("abort", abort);
    signal.addEventListener("abort", abort, { once: true });
    if (signal.aborted) {
      cleanup();
      reject(new Error("cancelled"));
      return;
    }
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) progress(Math.round((e.loaded / e.total) * 100));
    };
    xhr.onload = () => {
      cleanup();
      if (xhr.status >= 200 && xhr.status < 300) resolve(xhr.response as T);
      else reject(new Error(xhr.response?.error || "serverDown"));
    };
    xhr.onerror = xhr.ontimeout = () => {
      cleanup();
      reject(new Error("serverDown"));
    };
    xhr.onabort = () => {
      cleanup();
      reject(new Error("cancelled"));
    };
    const form = new FormData();
    form.append("body", fields.body);
    form.append("clientId", fields.clientId);
    if (fields.replyTo) form.append("replyTo", String(fields.replyTo));
    form.append("kind", fields.kind || "file");
    form.append("file", fields.file);
    xhr.send(form);
  });
}
