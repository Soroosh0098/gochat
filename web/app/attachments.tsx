"use client";
import "./media.css";
import { ResumableDownload, saveDownload } from "./download";
import { multipartPayload, uploadResumable } from "./resumable";
import { useEffect, useId, useRef, useState } from "react";
import {
  Download,
  FileText,
  Image as ImageIcon,
  Mic,
  Square,
  X,
  LoaderCircle,
  Play,
  Music,
  Maximize2,
  RefreshCw,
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
type Lang = "en" | "fa";
type MediaKind = "image" | "audio" | "video" | "file";
const mediaLabels = {
  en: {
    open: "Open image",
    close: "Close preview",
    failed: "This media could not be played. Try again or download it.",
    imageFailed: "Image could not be loaded. Try again or download it.",
    retry: "Try again",
    video: "Video",
    audio: "Audio",
    loadMedia: "Load media",
    pauseDownload: "Pause download",
    resumeDownload: "Resume download",
    cancelDownload: "Cancel download",
    downloading: "Downloading",
    pausedDownload: "Download paused. Resume when your connection is ready.",
    failedDownload: "Download interrupted. You can resume.",
  },
  fa: {
    open: "نمایش تصویر",
    close: "بستن پیش‌نمایش",
    failed: "پخش این فایل ممکن نیست. دوباره تلاش کنید یا دانلود کنید.",
    imageFailed: "تصویر بارگیری نشد. دوباره تلاش کنید یا دانلود کنید.",
    retry: "تلاش دوباره",
    video: "ویدیو",
    audio: "صوت",
    loadMedia: "بارگیری رسانه",
    pauseDownload: "توقف موقت دانلود",
    resumeDownload: "ادامه دانلود",
    cancelDownload: "لغو دانلود",
    downloading: "در حال دانلود",
    pausedDownload: "دانلود متوقف شده است؛ بعداً ادامه دهید.",
    failedDownload: "دانلود قطع شد؛ می‌توانید آن را ادامه دهید.",
  },
};
const images = [
  "image/png",
  "image/jpeg",
  "image/gif",
  "image/webp",
  "image/avif",
];
const audios = [
  "audio/wav",
  "audio/mpeg",
  "audio/mp4",
  "audio/webm",
  "audio/ogg",
  "audio/flac",
  "audio/aac",
];
const videos = ["video/mp4", "video/webm", "video/ogg", "video/quicktime"];

function normalizeMime(type: string) {
  const t = type.toLowerCase().split(";")[0].trim();
  return (
    (
      {
        "audio/wave": "audio/wav",
        "audio/x-wav": "audio/wav",
        "audio/x-m4a": "audio/mp4",
        "audio/x-aac": "audio/aac",
        "audio/x-flac": "audio/flac",
        "audio/mp3": "audio/mpeg",
      } as Record<string, string>
    )[t] || t
  );
}

function mediaKind(type: string, name: string, voice = false): MediaKind {
  const mime = normalizeMime(type);
  if (images.includes(mime)) return "image";
  if (audios.includes(mime)) return "audio";
  if (videos.includes(mime)) return "video";
  // Older non-voice attachments were stored as generic binary data. Filename
  // only chooses the element; the server still independently sniffs the bytes.
  if (!mime || mime === "application/octet-stream") {
    const ext = name.toLowerCase().split(".").pop();
    if (
      voice ||
      ["mp3", "wav", "m4a", "aac", "flac", "oga", "opus", "ogg"].includes(
        ext || "",
      )
    )
      return "audio";
    if (["mp4", "webm", "ogv", "mov", "m4v"].includes(ext || ""))
      return "video";
    if (["jpg", "jpeg", "png", "gif", "webp", "avif"].includes(ext || ""))
      return "image";
  }
  return "file";
}

// Encrypted files must be validated on the receiving device. A MIME or filename
// can only refine a recognized binary container, not mark unknown bytes as an
// image or playable media. SVG, HTML, and unknown types always download as data.
export function safeDecryptedMime(
  data: Uint8Array,
  declared: string,
  voice: boolean,
) {
  const mime = normalizeMime(declared);
  const matches = (off: number, chars: string) =>
    off + chars.length <= data.length &&
    Array.from(chars).every((c, i) => data[off + i] === c.charCodeAt(0));
  if (matches(0, "\x89PNG\r\n\x1a\n") && !voice) return "image/png";
  if (data[0] === 0xff && data[1] === 0xd8 && data[2] === 0xff && !voice)
    return "image/jpeg";
  if ((matches(0, "GIF87a") || matches(0, "GIF89a")) && !voice)
    return "image/gif";
  if (matches(0, "RIFF") && matches(8, "WEBP") && !voice) return "image/webp";
  if (matches(0, "RIFF") && matches(8, "WAVE")) return "audio/wav";
  if (matches(0, "fLaC")) return "audio/flac";
  if (
    matches(0, "ID3") ||
    (data.length >= 4 &&
      data[0] === 0xff &&
      (data[1] & 0xe0) === 0xe0 &&
      (data[1] & 6) !== 0 &&
      (data[2] & 0xf0) !== 0xf0 &&
      (data[2] & 0xc) !== 0xc)
  )
    return "audio/mpeg";
  if (
    data.length >= 7 &&
    data[0] === 0xff &&
    (data[1] & 0xf6) === 0xf0 &&
    (data[2] & 0x3c) !== 0x3c
  )
    return "audio/aac";
  if (matches(0, "OggS"))
    return voice || mime !== "video/ogg" ? "audio/ogg" : "video/ogg";
  if (matches(0, "\x1a\x45\xdf\xa3"))
    return voice || mime === "audio/webm" ? "audio/webm" : "video/webm";
  if (data.length >= 16 && matches(4, "ftyp")) {
    if (
      !voice &&
      mime === "image/avif" &&
      (matches(8, "avif") || matches(8, "avis"))
    )
      return "image/avif";
    if (voice || mime === "audio/mp4" || matches(8, "M4A ")) return "audio/mp4";
    return mime === "video/quicktime" || matches(8, "qt  ")
      ? "video/quicktime"
      : "video/mp4";
  }
  return "application/octet-stream";
}

export function MediaViewer({
  url,
  downloadURL,
  name,
  kind,
  mime: type,
  size,
  voice = false,
  download,
  lang = "en",
  legacy = true,
  lowBandwidth = false,
  resumable = false,
}: {
  url: string;
  downloadURL: string;
  name: string;
  kind?: MediaKind;
  mime: string;
  size: number;
  voice?: boolean;
  download: string;
  lang?: Lang;
  legacy?: boolean;
  lowBandwidth?: boolean;
  resumable?: boolean;
}) {
  const t = mediaLabels[lang],
    id = useId();
  const mode = kind || mediaKind(type, legacy ? name : "", voice);
  const [failed, setFailed] = useState(false),
    [retry, setRetry] = useState(0),
    [open, setOpen] = useState(false),
    [requested,setRequested]=useState(false),
    [downloadState,setDownloadState]=useState<"idle"|"running"|"paused"|"failed">("idle"),
    [received,setReceived]=useState(0);
  const transfer=useRef<ResumableDownload|null>(null),
    downloadAbort=useRef<AbortController|null>(null),
    transferGeneration=useRef(0);
  const showMedia=!lowBandwidth||requested;
  useEffect(()=>{
    transferGeneration.current++;
    downloadAbort.current?.abort();transfer.current?.release();transfer.current=null;
    setRequested(false);setReceived(0);setDownloadState("idle");
    return()=>{transferGeneration.current++;downloadAbort.current?.abort();transfer.current?.release();transfer.current=null;};
  },[downloadURL]);
  async function beginDownload(){
    if(!resumable||downloadAbort.current)return;
    const generation=transferGeneration.current;
    const source=transfer.current||(transfer.current=new ResumableDownload(downloadURL,size));
    const controller=new AbortController();downloadAbort.current=controller;setDownloadState("running");
    try{
      const data=await source.run(controller.signal,(n)=>{if(generation===transferGeneration.current)setReceived(n)});
      if(generation!==transferGeneration.current||controller.signal.aborted)return;
      saveDownload(data,name); source.release();transfer.current=null;setReceived(0);setDownloadState("idle");
    }catch{
      if(generation===transferGeneration.current){setReceived(source.offset);setDownloadState(controller.signal.aborted?"paused":"failed");}
    }finally{if(downloadAbort.current===controller)downloadAbort.current=null;}
  }
  function cancelDownload(){
    transferGeneration.current++;downloadAbort.current?.abort();downloadAbort.current=null;
    transfer.current?.release();transfer.current=null;setReceived(0);setDownloadState("idle");
  }
  const intercept=(e:React.MouseEvent<HTMLAnchorElement>)=>{
    if(!resumable||e.ctrlKey||e.metaKey||e.shiftKey||e.altKey)return;
    e.preventDefault();void beginDownload();
  };
  const dialog = useRef<HTMLDialogElement>(null),
    trigger = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    setFailed(false);
    setRetry(0);
    setOpen(false);
  }, [url]);
  useEffect(() => {
    if (!open || !dialog.current) return;
    const d = dialog.current;
    if (typeof d.showModal === "function") {
      if (!d.open) d.showModal();
    } else d.setAttribute("open", "");
    return () => {
      if (d.open && typeof d.close === "function") d.close();
    };
  }, [open]);
  function close() {
    setOpen(false);
    requestAnimationFrame(() => trigger.current?.focus());
  }
  return (
    <div className="media-attachment">
      {!showMedia && mode!=="file" && <button type="button" className="secondary media-load" onClick={()=>setRequested(true)}>{t.loadMedia} · {humanSize(size)}</button>}
      {showMedia && mode === "image" && !failed && (
        <button
          className="media-image-trigger"
          ref={trigger}
          aria-label={t.open + " " + name}
          title={t.open}
          type="button"
          onClick={() => setOpen(true)}
        >
          <img
            key={retry}
            src={url}
            alt={name}
            loading="lazy"
            decoding="async"
            onError={() => setFailed(true)}
          />
          <span className="media-zoom" aria-hidden="true">
            <Maximize2 size={16} />
          </span>
        </button>
      )}
      {showMedia && mode === "audio" && !failed && (
        <audio
          key={retry}
          controls
          preload="none"
          src={url}
          aria-label={name}
          onError={() => setFailed(true)}
        />
      )}
      {showMedia && mode === "video" && !failed && (
        <video
          key={retry}
          controls
          playsInline
          preload="none"
          src={url}
          aria-label={name}
          onError={() => setFailed(true)}
        />
      )}
      {showMedia && failed && (
        <div className="media-error" role="status">
          <span>{mode === "image" ? t.imageFailed : t.failed}</span>
          <button
            type="button"
            className="secondary"
            onClick={() => {
              setFailed(false);
              setRetry((n) => n + 1);
            }}
          >
            <RefreshCw size={15} />
            {t.retry}
          </button>
        </div>
      )}
      {open && mode === "image" && (
        <dialog
          ref={dialog}
          className="media-lightbox"
          aria-labelledby={id}
          onCancel={(e) => {
            e.preventDefault();
            close();
          }}
          onClick={(e) => {
            if (e.target === e.currentTarget) close();
          }}
          onKeyDown={(e) => {
            if (e.key === "Escape") close();
          }}
        >
          <div className="media-lightbox-frame">
            <header>
              <b id={id} dir="auto">
                {name}
              </b>
              <a
                className="icon"
                href={downloadURL}
                download={name}
                onClick={intercept}
                aria-label={download + " " + name}
                title={download}
              >
                <Download size={20} />
              </a>
              <button
                type="button"
                className="icon"
                onClick={close}
                aria-label={t.close}
                title={t.close}
                autoFocus
              >
                <X size={23} />
              </button>
            </header>
            <img src={url} alt={name} />
          </div>
        </dialog>
      )}
      <a
        className="file-card"
        href={downloadURL}
        download={name}
        onClick={intercept}
        title={download + " " + name}
      >
        <span className="file-icon">
          {voice ? (
            <Mic size={19} />
          ) : mode === "image" ? (
            <ImageIcon size={19} />
          ) : mode === "audio" ? (
            <Music size={19} />
          ) : mode === "video" ? (
            <Play size={19} />
          ) : (
            <FileText size={19} />
          )}
        </span>
        <span className="file-info">
          <b dir="auto">{name}</b>
          <small>{humanSize(size)}</small>
        </span>
        <Download size={18} />
      </a>
      {downloadState!=="idle"&&<div className="media-transfer" role="status">
        <span>{downloadState==="running"?t.downloading:downloadState==="paused"?t.pausedDownload:t.failedDownload} · {Math.round(received*100/size)}%</span>
        <progress value={received} max={size}/>
        <div className="row">
          {downloadState==="running"?<button type="button" className="secondary" onClick={()=>downloadAbort.current?.abort()}>{t.pauseDownload}</button>:<button type="button" className="secondary" onClick={()=>void beginDownload()}>{t.resumeDownload}</button>}
          <button type="button" className="secondary" onClick={cancelDownload}>{t.cancelDownload}</button>
        </div>
      </div>}
    </div>
  );
}

export function MediaAttachment({
  chat,
  file,
  download,
  lang = "en",
  lowBandwidth = false,
}: {
  chat: string;
  file: Attachment;
  download: string;
  lang?: Lang;
  lowBandwidth?:boolean;
}) {
  const url = attachmentURL(chat, file.id);
  return (
    <MediaViewer
      url={url}
      downloadURL={url + "?download=1"}
      name={file.name}
      mime={file.mime}
      voice={file.kind === "voice"}
      size={file.size}
      download={download}
      lang={lang}
      lowBandwidth={lowBandwidth}
      resumable
    />
  );
}

export function FilePreview({
  file,
  voice,
  cancel,
  onCancel,
  lang = "en",
}: {
  file: File;
  voice: boolean;
  cancel: string;
  onCancel: () => void;
  lang?: Lang;
}) {
  const [url, setURL] = useState(""),
    [failed, setFailed] = useState(false),
    [mode, setMode] = useState<MediaKind>("file");
  useEffect(() => {
    let alive = true;
    let v = "";
    setFailed(false);
    setURL("");
    setMode("file");
    void file
      .slice(0, 512)
      .arrayBuffer()
      .then((head) => {
        if (!alive) return;
        const mime = safeDecryptedMime(new Uint8Array(head), file.type, voice);
        const detected = mime.startsWith("image/")
          ? "image"
          : mime.startsWith("audio/")
            ? "audio"
            : mime.startsWith("video/")
              ? "video"
              : "file";
        setMode(detected);
        if (detected !== "file") {
          v = URL.createObjectURL(new Blob([file], { type: mime }));
          setURL(v);
        }
      })
      .catch(() => {
        if (alive && voice) setFailed(true);
      });
    return () => {
      alive = false;
      if (v) URL.revokeObjectURL(v);
    };
  }, [file, voice]);
  return (
    <div className="file-preview">
      {mode === "image" && url && !failed ? (
        <img src={url} alt="" onError={() => setFailed(true)} />
      ) : (
        <span className="file-icon">
          {voice ? (
            <Mic size={20} />
          ) : mode === "audio" ? (
            <Music size={20} />
          ) : mode === "video" ? (
            <Play size={20} />
          ) : (
            <FileText size={20} />
          )}
        </span>
      )}
      <div className="file-info">
        <b dir="auto">{file.name}</b>
        <small>{humanSize(file.size)}</small>
        {mode === "audio" && url && !failed && (
          <audio
            controls
            preload="metadata"
            src={url}
            aria-label={file.name}
            onError={() => setFailed(true)}
          />
        )}
        {mode === "video" && url && !failed && (
          <video
            controls
            playsInline
            preload="metadata"
            src={url}
            aria-label={file.name}
            onError={() => setFailed(true)}
          />
        )}
        {failed && <small role="status">{mediaLabels[lang].failed}</small>}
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

const voiceRate = 24000;
const voiceMaxSeconds = 120;
// PCM WAV is natively playable on Safari/iOS, Android Chrome and desktop
// browsers. 120 s @ 24 kHz * 16-bit mono is 5,760,044 bytes (<6 MiB).
// Resample from the hardware clock using a weighted box-filter, retaining
// fractional sample state across worklet messages.
class VoicePCM {
  private output = new Int16Array(voiceRate * voiceMaxSeconds);
  private position = 0;
  private sum = 0;
  private remaining: number;
  private ratio: number;
  constructor(sourceRate: number) {
    this.ratio = sourceRate / voiceRate;
    this.remaining = this.ratio;
  }
  push(samples: Float32Array) {
    for (
      let i = 0;
      i < samples.length && this.position < this.output.length;
      i++
    ) {
      let left = 1;
      while (left > 1e-8 && this.position < this.output.length) {
        const used = Math.min(left, this.remaining);
        this.sum += samples[i] * used;
        this.remaining -= used;
        left -= used;
        if (this.remaining < 1e-8) {
          const n = Math.max(-1, Math.min(1, this.sum / this.ratio));
          this.output[this.position++] = Math.round(
            n < 0 ? n * 32768 : n * 32767,
          );
          this.sum = 0;
          this.remaining = this.ratio;
        }
      }
    }
    return this.position === this.output.length;
  }
  file() {
    if (!this.position) throw Error("voice_unavailable");
    const buffer = new ArrayBuffer(44 + this.position * 2),
      view = new DataView(buffer);
    const text = (off: number, str: string) =>
      Array.from(str).forEach((ch, i) =>
        view.setUint8(off + i, ch.charCodeAt(0)),
      );
    const u32 = (off: number, n: number) => view.setUint32(off, n, true),
      u16 = (off: number, n: number) => view.setUint16(off, n, true);
    text(0, "RIFF");
    u32(4, 36 + this.position * 2);
    text(8, "WAVE");
    text(12, "fmt ");
    u32(16, 16);
    u16(20, 1);
    u16(22, 1);
    u32(24, voiceRate);
    u32(28, voiceRate * 2);
    u16(32, 2);
    u16(34, 16);
    text(36, "data");
    u32(40, this.position * 2);
    for (let i = 0; i < this.position; i++)
      view.setInt16(44 + i * 2, this.output[i], true);
    return new File(
      [buffer],
      "voice-" +
        new Date().toISOString().replaceAll(":", "-").slice(0, 19) +
        ".wav",
      { type: "audio/wav" },
    );
  }
}
type Capture = {
  context: AudioContext;
  stream?: MediaStream;
  source?: MediaStreamAudioSourceNode;
  node?: AudioWorkletNode | ScriptProcessorNode;
  gain?: GainNode;
  pcm: VoicePCM;
  stopping: boolean;
  stopped: boolean;
  flushTimer?: ReturnType<typeof setTimeout>;
};
function cleanupCapture(c: Capture) {
  if (c.stopped) return;
  c.stopped = true;
  clearTimeout(c.flushTimer);
  if (isWorklet(c.node)) {
    c.node.port.onmessage = null;
    c.node.port.close();
  } else if (c.node) c.node.onaudioprocess = null;
  for (const node of [c.source, c.node, c.gain]) {
    try {
      node?.disconnect();
    } catch {
      /* capture was already disconnected */
    }
  }
  c.stream?.getTracks().forEach((t) => t.stop());
  void c.context.close().catch(() => {});
}
function isWorklet(node: Capture["node"]): node is AudioWorkletNode {
  return (
    typeof AudioWorkletNode !== "undefined" && node instanceof AudioWorkletNode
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
  const capture = useRef<Capture | null>(null),
    alive = useRef(true),
    started = useRef(0);
  const [recording, setRecording] = useState(false),
    [busy, setBusy] = useState(false),
    [seconds, setSeconds] = useState(0);
  const callbacks = useRef({ onRecording, onFile, onError });
  callbacks.current = { onRecording, onFile, onError };
  function reset() {
    if (alive.current) {
      setRecording(false);
      setBusy(false);
      callbacks.current.onRecording(false);
    }
  }
  function finish(c: Capture, discard: boolean, error?: string) {
    if (capture.current !== c || c.stopped) return;
    capture.current = null;
    cleanupCapture(c);
    reset();
    if (!alive.current || discard) {
      if (error && alive.current) callbacks.current.onError(error);
      return;
    }
    try {
      callbacks.current.onFile(c.pcm.file());
    } catch {
      callbacks.current.onError("voice_unavailable");
    }
  }
  function stop(discard = false) {
    const c = capture.current;
    if (!c || c.stopped || c.stopping) return;
    c.stopping = true;
    if (discard) {
      finish(c, true);
      return;
    }
    if (isWorklet(c.node)) {
      // Flush sub-frame samples before disconnecting. A bounded fallback handles
      // mobile browsers suspending audio in the background.
      c.flushTimer = setTimeout(() => finish(c, false), 750);
      c.node.port.postMessage("flush");
    } else finish(c, false);
  }
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      const c = capture.current;
      capture.current = null;
      if (c) cleanupCapture(c);
    };
  }, []);
  useEffect(() => {
    if (!recording) return;
    const tick = setInterval(() => {
      const n = Math.floor((Date.now() - started.current) / 1000);
      setSeconds(Math.min(voiceMaxSeconds, n));
      if (n >= voiceMaxSeconds) stop();
    }, 250);
    return () => clearInterval(tick);
  }, [recording]);
  async function start() {
    if (!navigator.mediaDevices?.getUserMedia || capture.current) {
      callbacks.current.onError("voice_unavailable");
      return;
    }
    const AC =
      window.AudioContext ||
      (window as typeof window & { webkitAudioContext?: typeof AudioContext })
        .webkitAudioContext;
    if (!AC) {
      callbacks.current.onError("voice_unavailable");
      return;
    }
    setBusy(true);
    callbacks.current.onRecording(true);
    let c: Capture | null = null;
    try {
      // Resume within the tap gesture (important on iOS) before the async
      // microphone prompt. A second resume follows if granting permission paused it.
      const context = new AC();
      c = {
        context,
        pcm: new VoicePCM(context.sampleRate),
        stopped: false,
        stopping: false,
      };
      capture.current = c;
      const resumed = context.resume().catch(() => {});
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: {
          channelCount: 1,
          echoCancellation: true,
          noiseSuppression: true,
        },
      });
      if (!alive.current || capture.current !== c) {
        stream.getTracks().forEach((t) => t.stop());
        return;
      }
      c.stream = stream;
      await resumed;
      if (context.state === "suspended") await context.resume();
      if (!alive.current || capture.current !== c) return;
      const current = c;
      c.source = context.createMediaStreamSource(stream);
      c.gain = context.createGain();
      c.gain.gain.value = 0;
      if (context.audioWorklet && typeof AudioWorkletNode !== "undefined") {
        try {
          await context.audioWorklet.addModule("/voice-worklet.js");
          if (!alive.current || capture.current !== c) return;
          const node = new AudioWorkletNode(context, "gochat-voice-capture", {
            numberOfInputs: 1,
            numberOfOutputs: 1,
            outputChannelCount: [1],
          });
          node.port.onmessage = (
            event: MessageEvent<Float32Array | string>,
          ) => {
            if (capture.current !== current || current.stopped) return;
            if (event.data === "flushed") {
              finish(current, false);
              return;
            }
            if (
              event.data instanceof Float32Array &&
              current.pcm.push(event.data) &&
              !current.stopping
            )
              stop();
          };
          c.node = node;
        } catch {
          /* Older WebKit or strict worklet support: use PCM fallback. */
        }
      }
      if (!c.node) {
        const node = context.createScriptProcessor(4096, 1, 1);
        node.onaudioprocess = (e) => {
          if (
            capture.current === current &&
            !current.stopping &&
            current.pcm.push(e.inputBuffer.getChannelData(0))
          )
            stop();
        };
        c.node = node;
      }
      c.source.connect(c.node);
      c.node.connect(c.gain);
      c.gain.connect(context.destination);
      // A screen lock or revoked microphone cannot keep a stale recording alive.
      for (const track of stream.getTracks())
        track.addEventListener(
          "ended",
          () => {
            if (capture.current === current && !current.stopping)
              finish(current, true, "voice_unavailable");
          },
          { once: true },
        );
      started.current = Date.now();
      setSeconds(0);
      setRecording(true);
      setBusy(false);
    } catch {
      if (c && capture.current === c) finish(c, true, "voice_unavailable");
      else if (!c && alive.current) {
        reset();
        callbacks.current.onError("voice_unavailable");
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
          onClick={() => stop()}
        >
          <Square size={18} />
        </button>
        <button
          type="button"
          className="icon"
          title={labels.cancel}
          aria-label={labels.cancel}
          onClick={() => stop(true)}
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
    forwarded?:boolean;
  },
  progress: (n: number) => void,
  signal: AbortSignal,
): Promise<T> {
  if (fields.file.size > 512 * 1024) return uploadResumable<T>(chat, fields.clientId, "files", multipartPayload(fields), progress, signal);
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
    if(fields.forwarded) form.append("forwarded","true");
    form.append("file", fields.file);
    xhr.send(form);
  });
}
