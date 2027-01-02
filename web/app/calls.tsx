"use client";
import "./calls.css";
import { useEffect, useRef, useState } from "react";
import {
  PhoneCall,
  PhoneOff,
  Phone,
  Video,
  VideoOff,
  Mic,
  MicOff,
  MonitorUp,
  MonitorOff,
  Minimize2,
  Maximize2,
  LoaderCircle,
  ShieldCheck,
  X,
  Volume2,
} from "lucide-react";

type Lang = "en" | "fa";
type Mode = "audio" | "video";
type PeerView = {
  id: string;
  name: string;
  status: "invited" | "joined" | "left" | "declined" | "missed" | "busy";
};
export type CallRoom = {
  id: string;
  chat: string;
  kind: string;
  title: string;
  mode: Mode;
  caller: string;
  created: number;
  ringUntil: number;
  peers: PeerView[];
  mine: string;
  joinedHere: boolean;
};
type Signal = {
  type: "offer" | "answer" | "candidate";
  sdp?: string;
  candidate?: string;
  sdpMid?: string | null;
  sdpMLineIndex?: number | null;
  usernameFragment?: string;
};
type Event = { seq: number; call: string; from: string; signal: Signal };
type Poll = { rooms: CallRoom[]; events: Event[]; iceServers: RTCIceServer[] };
type Remote = {
  id: string;
  stream: MediaStream;
  state: RTCPeerConnectionState;
};
type Peer = {
  pc: RTCPeerConnection;
  audio: RTCRtpSender;
  video: RTCRtpSender;
  stream: MediaStream;
  pending: RTCIceCandidateInit[];
  sending: Promise<void>;
  closed: boolean;
  timeout?: ReturnType<typeof setTimeout>;
  timedOut?: boolean;
};
const tx = (lang: Lang, en: string, fa: string) => (lang === "fa" ? fa : en);
const labels = {
  call_group_limit: [
    "Calls support 2–4 people in a conversation.",
    "تماس برای گفت‌وگوهای دو تا چهار نفره فعال است.",
  ],
  call_busy: [
    "Someone is already in a call, or this account is busy.",
    "یکی از کاربران در تماس دیگری است یا این حساب مشغول است.",
  ],
  call_exists: [
    "A call is already open for this conversation.",
    "در این گفت‌وگو تماس دیگری در جریان است.",
  ],
  call_capacity: [
    "The server has reached the simultaneous call limit.",
    "ظرفیت تماس هم‌زمان سرور پر است.",
  ],
  call_secure_context_required: [
    "Calls need HTTPS or localhost.",
    "تماس به HTTPS یا localhost نیاز دارد.",
  ],
  call_peer_unavailable: [
    "That participant is no longer available.",
    "این شرکت‌کننده دیگر در دسترس نیست.",
  ],
  call_device_mismatch: [
    "This call belongs to another device.",
    "این تماس در دستگاه دیگری فعال است.",
  ],
  call_not_invited: [
    "This invitation is no longer available.",
    "این دعوت دیگر معتبر نیست.",
  ],
  call_signal_overflow: [
    "Call signaling could not keep up. Try a new call.",
    "ارسال اطلاعات اتصال به مشکل خورد. تماس جدیدی برقرار کنید.",
  ],
  media_unavailable: [
    "Microphone permission or a supported device is needed.",
    "مجوز میکروفون یا دستگاه سازگار لازم است.",
  ],
  camera_unavailable: [
    "Camera unavailable. Continuing with audio only.",
    "دوربین در دسترس نیست. تماس صوتی ادامه دارد.",
  ],
  screen_unavailable: [
    "Screen sharing was unavailable or cancelled.",
    "اشتراک صفحه ممکن نبود یا لغو شد.",
  ],
  rtc_unavailable: [
    "This browser does not support WebRTC calls.",
    "مرورگر از تماس WebRTC پشتیبانی نمی‌کند.",
  ],
  call_connection_failed: [
    "A media connection failed. Check your network or TURN relay and try a new call.",
    "اتصال رسانه برقرار نشد. شبکه یا رلهٔ TURN را بررسی و تماس جدیدی برقرار کنید.",
  ],
  chat_unavailable:["Direct contact is unavailable.","ارتباط مستقیم در دسترس نیست."],
  call_ended: ["Call ended.", "تماس پایان یافت."],
  call_disconnected: [
    "Call ended because signaling was lost.",
    "تماس به دلیل قطع اتصال کنترلی پایان یافت.",
  ],
  not_found: [
    "The call is no longer available.",
    "این تماس دیگر در دسترس نیست.",
  ],
  try_again: ["Please wait and try again.", "کمی صبر کنید و دوباره تلاش کنید."],
} as const;
function callError(lang: Lang, key: string) {
  const pair = labels[key as keyof typeof labels];
  return pair
    ? pair[lang === "fa" ? 1 : 0]
    : tx(
        lang,
        "Could not complete the call action.",
        "انجام این عملیات تماس ممکن نبود.",
      );
}
async function callPost<T>(
  route: string,
  body: object,
  signal?: AbortSignal,
  keepalive = false,
): Promise<T> {
  const res = await fetch("/api/v1/" + route, {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    signal,
    keepalive,
  });
  const data = await res.json().catch(() => ({ error: "error" }));
  if (!res.ok) throw new Error(data.error || "error");
  return data as T;
}
function stopStream(s: MediaStream | null) {
  s?.getTracks().forEach((t) => t.stop());
}
function getVideoConstraints(lowBandwidth: boolean): MediaTrackConstraints {
  return lowBandwidth
    ? {
        width: { ideal: 320 },
        height: { ideal: 240 },
        frameRate: { ideal: 12, max: 18 },
        facingMode: "user",
      }
    : {
        width: { ideal: 640 },
        height: { ideal: 480 },
        frameRate: { ideal: 20, max: 24 },
        facingMode: "user",
      };
}
async function capture(
  mode: Mode,
  lowBandwidth: boolean,
): Promise<{ stream: MediaStream; fallback: boolean }> {
  if (
    !window.isSecureContext ||
    !navigator.mediaDevices?.getUserMedia ||
    !window.RTCPeerConnection
  )
    throw new Error("rtc_unavailable");
  if (mode === "video") {
    try {
      return {
        stream: await navigator.mediaDevices.getUserMedia({
          audio: true,
          video: getVideoConstraints(lowBandwidth),
        }),
        fallback: false,
      };
    } catch {
      try {
        return {
          stream: await navigator.mediaDevices.getUserMedia({
            audio: true,
            video: false,
          }),
          fallback: true,
        };
      } catch {
        throw new Error("media_unavailable");
      }
    }
  }
  try {
    return {
      stream: await navigator.mediaDevices.getUserMedia({
        audio: true,
        video: false,
      }),
      fallback: false,
    };
  } catch {
    throw new Error("media_unavailable");
  }
}

// One runtime per explicitly joined browser. Deterministic peer initiator order
// avoids glare; both peers create 2 transceivers up front, so changing camera
// or screen tracks uses replaceTrack without transmitting a plaintext message.
class Runtime {
  id = "";
  user: string;
  client: string;
  peers = new Map<string, Peer>();
  preview = new MediaStream();
  mic: MediaStreamTrack | null = null;
  camera: MediaStreamTrack | null = null;
  screen: MediaStreamTrack | null = null;
  onMedia: () => void;
  issue: (s: string) => void;
  constructor(
    user: string,
    client: string,
    onMedia: () => void,
    issue: (s: string) => void,
  ) {
    this.user = user;
    this.client = client;
    this.onMedia = onMedia;
    this.issue = issue;
  }
  enter(id: string, s: MediaStream) {
    this.id = id;
    this.mic = s.getAudioTracks()[0] || null;
    this.camera = s.getVideoTracks()[0] || null;
    for (const t of s.getTracks())
      t.addEventListener("ended", () => this.onMedia());
    this.onMedia();
  }
  local() {
    const tracks = [this.mic, this.screen || this.camera].filter(
      (t): t is MediaStreamTrack => !!t && t.readyState === "live",
    );
    for (const t of this.preview.getTracks())
      if (!tracks.includes(t)) this.preview.removeTrack(t);
    for (const t of tracks)
      if (!this.preview.getTracks().includes(t)) this.preview.addTrack(t);
    return this.preview;
  }
  remotes(): Remote[] {
    return Array.from(this.peers, ([id, p]) => ({
      id,
      stream: p.stream,
      state:
        p.timedOut && p.pc.connectionState !== "connected"
          ? "failed"
          : p.pc.connectionState,
    }));
  }
  send(peerId: string, signal: Signal) {
    const p = this.peers.get(peerId),
      call = this.id;
    if (!p || p.closed || !call) return Promise.resolve();
    const task = p.sending
      .catch(() => {})
      .then(async () => {
        if (p.closed || this.id !== call) return;
        await callPost("calls/" + encodeURIComponent(call) + "/signal", {
          client: this.client,
          to: peerId,
          signal,
        });
      });
    p.sending = task.catch((e) => {
      if (
        !p.closed &&
        this.id === call &&
        e.message !== "call_peer_unavailable" &&
        e.message !== "not_found"
      )
        this.issue("call_connection_failed");
    });
    return task;
  }
  async reconcile(room: CallRoom, iceServers: RTCIceServer[]) {
    if (room.id !== this.id || !room.joinedHere) return;
    const ids = new Set(
      room.peers
        .filter((p) => p.status === "joined" && p.id !== this.user)
        .map((p) => p.id),
    );
    for (const [id, p] of this.peers) {
      if (!ids.has(id)) {
        this.closePeer(id, p);
      }
    }
    for (const id of ids) {
      if (!this.peers.has(id)) {
        await this.makePeer(id, iceServers);
      }
    }
  }
  closePeer(id: string, p: Peer) {
    p.closed = true;
    if (p.timeout) clearTimeout(p.timeout);
    p.pc.onicecandidate = null;
    p.pc.ontrack = null;
    p.pc.onconnectionstatechange = null;
    try {
      p.pc.close();
    } catch {}
    this.peers.delete(id);
    this.onMedia();
  }
  async makePeer(id: string, iceServers: RTCIceServer[]) {
    const call = this.id;
    if (!call || this.peers.has(id)) return;
    const pc = new RTCPeerConnection({ iceServers });
    const p: Peer = {
      pc,
      audio: pc.addTransceiver("audio", { direction: "sendrecv" }).sender,
      video: pc.addTransceiver("video", { direction: "sendrecv" }).sender,
      stream: new MediaStream(),
      pending: [],
      sending: Promise.resolve(),
      closed: false,
    };
    this.peers.set(id, p);
    const scheduleTimeout = () => {
      if (p.timeout) clearTimeout(p.timeout);
      p.timeout = setTimeout(() => {
        if (
          !p.closed &&
          this.id === call &&
          pc.connectionState !== "connected"
        ) {
          p.timedOut = true;
          this.onMedia();
          this.issue("call_connection_failed");
        }
      }, 18000);
    };
    scheduleTimeout();
    pc.onconnectionstatechange = () => {
      if (p.closed) return;
      if (pc.connectionState === "connected") {
        if (p.timeout) clearTimeout(p.timeout);
        p.timedOut = false;
      } else if (pc.connectionState === "disconnected") scheduleTimeout();
      else if (pc.connectionState === "failed") {
        if (p.timeout) clearTimeout(p.timeout);
        p.timedOut = true;
        this.issue("call_connection_failed");
      }
      this.onMedia();
    };
    pc.ontrack = ({ track }) => {
      if (p.closed) return;
      if (!p.stream.getTracks().some((t) => t.id === track.id))
        p.stream.addTrack(track);
      track.onmute = track.onunmute = track.onended = () => this.onMedia();
      this.onMedia();
    };
    pc.onicecandidate = ({ candidate: c }) => {
      if (!c || p.closed || this.id !== call) return;
      void this.send(id, {
        type: "candidate",
        candidate: c.candidate,
        sdpMid: c.sdpMid,
        sdpMLineIndex: c.sdpMLineIndex,
        usernameFragment: c.usernameFragment ?? undefined,
      }).catch(() => {});
    };
    await p.audio.replaceTrack(
      this.mic?.readyState === "live" ? this.mic : null,
    );
    await p.video.replaceTrack(
      (this.screen || this.camera)?.readyState === "live"
        ? this.screen || this.camera
        : null,
    );
    if (p.closed || this.id !== call) return;
    this.onMedia();
    // Exactly one initiator per pair. All participants independently compute it.
    if (this.user < id) {
      const offer = await pc.createOffer();
      if (p.closed || this.id !== call) return;
      await pc.setLocalDescription(offer);
      if (p.closed || this.id !== call) return;
      if (offer.sdp) await this.send(id, { type: "offer", sdp: offer.sdp });
    }
  }
  async event(event: Event) {
    if (event.call !== this.id) return;
    const p = this.peers.get(event.from);
    if (!p || p.closed) return;
    const call = this.id,
      v = event.signal,
      pc = p.pc;
    if (v.type === "candidate") {
      if (!v.candidate) return;
      const candidate: RTCIceCandidateInit = {
        candidate: v.candidate,
        sdpMid: v.sdpMid,
        sdpMLineIndex: v.sdpMLineIndex,
        usernameFragment: v.usernameFragment,
      };
      if (pc.remoteDescription) {
        await pc.addIceCandidate(candidate);
      } else if (p.pending.length < 64) p.pending.push(candidate);
      else this.issue("call_connection_failed");
      return;
    }
    if (!v.sdp) return;
    // A forged glare/duplicate description from another participant cannot
    // replace a previously established peer description.
    if (
      v.type === "offer" &&
      !(
        this.user > event.from &&
        pc.signalingState === "stable" &&
        !pc.remoteDescription
      )
    )
      return;
    if (
      v.type === "answer" &&
      !(this.user < event.from && pc.signalingState === "have-local-offer")
    )
      return;
    await pc.setRemoteDescription({ type: v.type, sdp: v.sdp });
    for (const c of p.pending.splice(0)) {
      if (p.closed || this.id !== call) return;
      await pc.addIceCandidate(c);
    }
    if (v.type === "offer" && !p.closed && this.id === call) {
      const answer = await pc.createAnswer();
      await pc.setLocalDescription(answer);
      if (answer.sdp)
        await this.send(event.from, { type: "answer", sdp: answer.sdp });
    }
    this.onMedia();
  }
  async toggleMic() {
    if (this.mic?.readyState === "live") {
      this.mic.enabled = !this.mic.enabled;
      this.onMedia();
      return;
    }
    const call = this.id;
    if (!call) return;
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        audio: true,
        video: false,
      });
    } catch {
      throw new Error("media_unavailable");
    }
    if (this.id !== call) {
      stopStream(stream);
      return;
    }
    this.mic = stream.getAudioTracks()[0] || null;
    if (!this.mic) {
      stopStream(stream);
      throw new Error("media_unavailable");
    }
    this.mic.onended = () => this.onMedia();
    for (const p of this.peers.values())
      if (!p.closed && this.id === call) await p.audio.replaceTrack(this.mic);
    this.onMedia();
  }
  async replaceVideo(track: MediaStreamTrack | null) {
    const call = this.id;
    for (const p of this.peers.values()) {
      if (!p.closed && this.id === call) await p.video.replaceTrack(track);
    }
    this.onMedia();
  }
  async toggleCamera(lowBandwidth: boolean) {
    const call = this.id;
    if (!call || this.screen) return;
    if (this.camera?.readyState === "live") {
      this.camera.stop();
      this.camera = null;
      await this.replaceVideo(null);
      return;
    }
    this.camera = null;
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        audio: false,
        video: getVideoConstraints(lowBandwidth),
      });
    } catch {
      throw new Error("camera_unavailable");
    }
    if (this.id !== call) {
      stopStream(stream);
      return;
    }
    this.camera = stream.getVideoTracks()[0] || null;
    if (!this.camera) {
      stopStream(stream);
      throw new Error("camera_unavailable");
    }
    const track = this.camera;
    track.onended = () => {
      if (this.camera === track) {
        this.camera = null;
        void this.replaceVideo(null).catch(() =>
          this.issue("call_connection_failed"),
        );
      }
    };
    await this.replaceVideo(track);
  }
  async toggleScreen() {
    const call = this.id;
    if (!call) return;
    if (this.screen) {
      this.screen.stop();
      this.screen = null;
      await this.replaceVideo(null);
      return;
    }
    if (!navigator.mediaDevices.getDisplayMedia)
      throw new Error("screen_unavailable");
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getDisplayMedia({
        video: true,
        audio: false,
      });
    } catch {
      throw new Error("screen_unavailable");
    }
    if (this.id !== call) {
      stopStream(stream);
      return;
    }
    this.screen = stream.getVideoTracks()[0] || null;
    if (!this.screen) {
      stopStream(stream);
      throw new Error("screen_unavailable");
    }
    // Never leave the camera capturing invisibly while sharing the screen.
    if (this.camera) {
      this.camera.stop();
      this.camera = null;
    }
    const track = this.screen;
    track.onended = () => {
      if (this.screen === track) {
        this.screen = null;
        void this.replaceVideo(null).catch(() =>
          this.issue("call_connection_failed"),
        );
      }
    };
    await this.replaceVideo(track);
  }
  stop() {
    this.id = "";
    for (const [id, p] of this.peers) {
      p.closed = true;
      if (p.timeout) clearTimeout(p.timeout);
      p.pc.onicecandidate = null;
      p.pc.ontrack = null;
      p.pc.onconnectionstatechange = null;
      try {
        p.pc.close();
      } catch {}
      this.peers.delete(id);
    }
    for (const track of [this.mic, this.camera, this.screen]) track?.stop();
    this.mic = this.camera = this.screen = null;
    for (const t of this.preview.getTracks()) this.preview.removeTrack(t);
    this.onMedia();
  }
}

export function useCalls(
  userId: string,
  enabled: boolean,
  lang: Lang,
  lowBandwidth = false,
) {
  const [rooms, setRooms] = useState<CallRoom[]>([]),
    [room, setRoom] = useState<CallRoom | null>(null);
  const [busy, setBusy] = useState(false),
    [issue, setIssue] = useState(""),
    [expanded, setExpanded] = useState(true);
  const [media, setMedia] = useState<{
    local: MediaStream | null;
    remote: Remote[];
    mic: boolean;
    camera: boolean;
    screen: boolean;
  }>({ local: null, remote: [], mic: false, camera: false, screen: false });
  const runtime = useRef<Runtime | null>(null),
    cursor = useRef(0),
    working = useRef(false),
    generation = useRef(0),
    lastCall = useRef(0);
  const report = (code: string) => setIssue(code);
  const finish = (reason: string) => {
    const rt = runtime.current,
      call = rt?.id;
    if (call) {
      void callPost(
        "calls/" + encodeURIComponent(call) + "/action",
        { client: rt!.client, action: "leave" },
        undefined,
        true,
      ).catch(() => {});
    }
    rt?.stop();
    cursor.current = 0;
    setRoom(null);
    setBusy(false);
    working.current = false;
    report(reason);
  };
  useEffect(() => {
    generation.current++;
    const epoch = generation.current;
    setRooms([]);
    setRoom(null);
    setIssue("");
    setBusy(false);
    working.current = false;
    cursor.current = 0;
    lastCall.current = 0;
    setMedia({
      local: null,
      remote: [],
      mic: false,
      camera: false,
      screen: false,
    });
    if (
      !enabled ||
      !userId ||
      typeof window === "undefined" ||
      !window.isSecureContext ||
      !window.RTCPeerConnection ||
      !window.crypto?.randomUUID
    )
      return;
    let stopped = false,
      timer: ReturnType<typeof setTimeout> | undefined,
      controller: AbortController | undefined;
    const client = crypto.randomUUID();
    let rt: Runtime;
    rt = new Runtime(
      userId,
      client,
      () => {
        if (stopped || generation.current !== epoch) return;
        setMedia({
          local: rt.id ? rt.local() : null,
          remote: rt.remotes(),
          mic: !!rt.mic?.enabled && rt.mic.readyState === "live",
          camera: rt.camera?.readyState === "live",
          screen: rt.screen?.readyState === "live",
        });
      },
      (code) => {
        if (!stopped && generation.current === epoch) report(code);
      },
    );
    runtime.current = rt;
    let lastOK = Date.now();
    const tick = async () => {
      if (stopped) return;
      let timeout: ReturnType<typeof setTimeout> | undefined;
      const expected = rt.id;
      try {
        controller = new AbortController();
        timeout = setTimeout(() => controller?.abort(), 6000);
        const data = await callPost<Poll>(
          "calls/poll",
          { client, after: cursor.current },
          controller.signal,
        );
        clearTimeout(timeout);
        if (stopped || generation.current !== epoch) return;
        lastOK = Date.now();
        setRooms(data.rooms);
        const active = data.rooms.find((x) => x.id === rt.id && x.joinedHere);
        if (
          !active &&
          expected &&
          expected === rt.id &&
          Date.now() - lastCall.current > 1200
        ) {
          rt.stop();
          setRoom(null);
          cursor.current = 0;
          report("call_ended");
        } else if (active && rt.id === active.id) {
          setRoom(active);
          try {
            await rt.reconcile(active, data.iceServers || []);
          } catch {
            report("call_connection_failed");
          }
          for (const event of data.events || []) {
            if (stopped || rt.id !== active.id) break;
            if (event.seq > cursor.current && event.call === active.id) {
              try {
                await rt.event(event);
              } catch {
                report("call_connection_failed");
              }
              cursor.current = event.seq;
            }
          }
        }
      } catch (e) {
        if (!stopped && rt.id && Date.now() - lastOK > 12000) {
          const id = rt.id;
          rt.stop();
          setRoom(null);
          cursor.current = 0;
          report("call_disconnected");
          void callPost(
            "calls/" + encodeURIComponent(id) + "/action",
            { client, action: "leave" },
            undefined,
            true,
          ).catch(() => {});
        }
      } finally {
        if (timeout) clearTimeout(timeout);
        if (!stopped) timer = setTimeout(tick, rt.id ? 700 : 4000);
      }
    };
    void tick();
    const pagehide = () => {
      if (rt.id) {
        void callPost(
          "calls/" + encodeURIComponent(rt.id) + "/action",
          { client, action: "leave" },
          undefined,
          true,
        ).catch(() => {});
      }
      rt.stop();
      if (!stopped) {
        setRoom(null);
        cursor.current = 0;
      }
    };
    window.addEventListener("pagehide", pagehide);
    return () => {
      stopped = true;
      generation.current++;
      window.removeEventListener("pagehide", pagehide);
      if (timer) clearTimeout(timer);
      controller?.abort();
      pagehide();
      if (runtime.current === rt) runtime.current = null;
    };
    // Language and bandwidth changes do not replace the browser identity.
  }, [userId, enabled]);
  async function connect(chat: string, mode: Mode, invite?: CallRoom) {
    const rt = runtime.current,
      epoch = generation.current;
    if (!rt || working.current || rt.id) {
      report(!rt ? "rtc_unavailable" : "call_busy");
      return;
    }
    working.current = true;
    setBusy(true);
    setIssue("");
    let stream: MediaStream | null = null,
      createdID = "";
    try {
      const media = await capture(mode, lowBandwidth);
      stream = media.stream;
      if (generation.current !== epoch || runtime.current !== rt) return;
      const out = invite
        ? await callPost<CallRoom>(
            "calls/" + encodeURIComponent(invite.id) + "/action",
            { client: rt.client, action: "accept" },
          )
        : await callPost<CallRoom>(
            "chats/" + encodeURIComponent(chat) + "/call",
            { client: rt.client, mode: media.fallback ? "audio" : mode },
          );
      createdID = out.id;
      if (generation.current !== epoch || runtime.current !== rt) return;
      cursor.current = 0;
      lastCall.current = Date.now();
      rt.enter(out.id, stream);
      stream = null;
      createdID = "";
      setRoom(out);
      setExpanded(true);
      if (media.fallback) report("camera_unavailable");
    } catch (e) {
      if (generation.current === epoch) report((e as Error).message);
    } finally {
      stopStream(stream);
      if (createdID)
        void callPost(
          "calls/" + encodeURIComponent(createdID) + "/action",
          { client: rt.client, action: "leave" },
          undefined,
          true,
        ).catch(() => {});
      if (generation.current === epoch) {
        working.current = false;
        setBusy(false);
      }
    }
  }
  async function decline(invite: CallRoom) {
    const rt = runtime.current;
    if (!rt || working.current) return;
    working.current = true;
    setBusy(true);
    setIssue("");
    try {
      await callPost("calls/" + encodeURIComponent(invite.id) + "/action", {
        client: rt.client,
        action: "decline",
      });
      setRooms((all) => all.filter((x) => x.id !== invite.id));
    } catch (e) {
      report((e as Error).message);
    } finally {
      working.current = false;
      setBusy(false);
    }
  }
  async function changeVideo(screen: boolean, mic = false) {
    const rt = runtime.current;
    if (!rt?.id || working.current) return;
    working.current = true;
    setBusy(true);
    setIssue("");
    try {
      await (mic
        ? rt.toggleMic()
        : screen
          ? rt.toggleScreen()
          : rt.toggleCamera(lowBandwidth));
    } catch (e) {
      report((e as Error).message);
    } finally {
      working.current = false;
      setBusy(false);
    }
  }
  const incoming = room
    ? null
    : rooms.find((r) => r.mine === "invited") || null;
  return {
    room,
    incoming,
    busy,
    expanded,
    media,
    issue,
    userId,
    enabled:
      enabled && typeof window !== "undefined" && !!window.RTCPeerConnection,
    canScreen:
      typeof navigator !== "undefined" &&
      !!navigator.mediaDevices?.getDisplayMedia,
    start: (chat: string, mode: Mode) => connect(chat, mode),
    accept: (invite: CallRoom, mode: Mode) =>
      connect(invite.chat, mode, invite),
    decline,
    leave: () => finish("call_ended"),
    clearIssue: () => setIssue(""),
    toggleExpand: () => setExpanded((x) => !x),
    toggleMic: () => changeVideo(false, true),
    toggleCamera: () => changeVideo(false),
    toggleScreen: () => changeVideo(true),
  };
}
export type CallController = ReturnType<typeof useCalls>;

export function CallButton({
  calls,
  chat,
  lang,
}: {
  calls: CallController;
  chat: string;
  lang: Lang;
}) {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    setOpen(false);
  }, [chat, calls.room?.id, calls.busy]);
  const ongoing = !!calls.room;
  return (
    <div className="call-menu-wrap">
      <button
        className="icon call-header-button"
        type="button"
        aria-label={tx(lang, "Voice or video call", "تماس صوتی یا تصویری")}
        title={
          !calls.enabled
            ? tx(
                lang,
                "Calls need HTTPS and WebRTC",
                "تماس به HTTPS و WebRTC نیاز دارد",
              )
            : tx(lang, "Voice or video call", "تماس صوتی یا تصویری")
        }
        disabled={!calls.enabled || calls.busy || ongoing}
        onClick={() => setOpen((v) => !v)}
      >
        <Phone size={20} />
      </button>
      {open && (
        <div
          className="call-menu"
          role="dialog"
          aria-label={tx(lang, "Start a call", "شروع تماس")}
        >
          <strong>{tx(lang, "Start a call", "شروع تماس")}</strong>
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              void calls.start(chat, "audio");
            }}
          >
            <PhoneCall size={17} />
            {tx(lang, "Voice call", "تماس صوتی")}
          </button>
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              void calls.start(chat, "video");
            }}
          >
            <Video size={17} />
            {tx(lang, "Video call", "تماس تصویری")}
          </button>
          <button type="button" onClick={() => setOpen(false)}>
            <X size={16} />
            {tx(lang, "Cancel", "انصراف")}
          </button>
        </div>
      )}
    </div>
  );
}

function CallTile({
  name,
  stream,
  local,
  state,
  lang,
}: {
  name: string;
  stream?: MediaStream | null;
  local?: boolean;
  state?: string;
  lang: Lang;
}) {
  const ref = useRef<HTMLVideoElement>(null),
    [blocked, setBlocked] = useState(false);
  const tracks = stream?.getTracks().length || 0;
  const visible = !!stream
    ?.getVideoTracks()
    .some((t) => t.enabled && !t.muted && t.readyState === "live");
  useEffect(() => {
    const video = ref.current;
    if (!video) return;
    if (video.srcObject !== (stream || null)) video.srcObject = stream || null;
    if (stream)
      void video
        .play()
        .then(() => setBlocked(false))
        .catch(() => setBlocked(!local));
    return () => {
      if (video.srcObject === stream) video.srcObject = null;
    };
  }, [stream, local, tracks]);
  const initial = Array.from(name.trim())[0]?.toLocaleUpperCase() || "?";
  const status = local
    ? tx(lang, "You", "شما")
    : state === "connected"
      ? tx(lang, "Connected", "متصل")
      : state === "failed"
        ? tx(lang, "Connection failed", "اتصال ناموفق")
        : tx(lang, "Connecting…", "در حال اتصال…");
  return (
    <div
      className={`call-tile ${visible ? "has-video" : ""} ${state === "connected" ? "connected" : ""}`}
    >
      <video ref={ref} autoPlay playsInline muted={!!local} aria-label={name} />
      {!visible && (
        <div className="call-tile-avatar">
          <span>{initial}</span>
        </div>
      )}
      <div className="call-tile-label">
        <b dir="auto">{name}</b>
        <small>{status}</small>
      </div>
      {blocked && (
        <button
          type="button"
          className="call-play-audio"
          onClick={() =>
            void ref.current
              ?.play()
              .then(() => setBlocked(false))
              .catch(() => {})
          }
        >
          <Volume2 size={16} />
          {tx(lang, "Play audio", "پخش صدا")}
        </button>
      )}
    </div>
  );
}
export function CallPanel({
  calls,
  lang,
}: {
  calls: CallController;
  lang: Lang;
}) {
  const room = calls.room,
    incoming = calls.incoming;
  if (!room && !incoming && !calls.issue) return null;
  if (!room && !incoming)
    return (
      <div className="call-toast" role="status">
        <PhoneOff size={17} />
        <span>{callError(lang, calls.issue)}</span>
        <button
          type="button"
          aria-label={tx(lang, "Dismiss", "بستن")}
          onClick={calls.clearIssue}
        >
          <X size={17} />
        </button>
      </div>
    );
  if (incoming && !room) {
    const caller =
      incoming.peers.find((p) => p.id === incoming.caller)?.name ||
      incoming.title;
    return (
      <section
        className="call-incoming"
        role="dialog"
        aria-label={tx(lang, "Incoming call", "تماس ورودی")}
      >
        <div className="call-ring">
          <PhoneCall size={29} />
        </div>
        <strong dir="auto">{caller}</strong>
        <p>
          {incoming.mode === "video"
            ? tx(lang, "Incoming video call", "تماس تصویری ورودی")
            : tx(lang, "Incoming voice call", "تماس صوتی ورودی")}
          {incoming.kind === "group" ? ` · ${incoming.title}` : ""}
        </p>
        <div className="call-incoming-actions">
          <button
            type="button"
            disabled={calls.busy}
            className="call-accept"
            onClick={() => void calls.accept(incoming, "audio")}
          >
            <Phone size={18} />
            {tx(lang, "Accept audio", "پاسخ صوتی")}
          </button>
          {incoming.mode === "video" && (
            <button
              type="button"
              disabled={calls.busy}
              className="call-accept"
              onClick={() => void calls.accept(incoming, "video")}
            >
              <Video size={18} />
              {tx(lang, "Accept video", "پاسخ تصویری")}
            </button>
          )}
          <button
            type="button"
            disabled={calls.busy}
            className="call-end"
            onClick={() => void calls.decline(incoming)}
          >
            <PhoneOff size={18} />
            {tx(lang, "Decline", "رد تماس")}
          </button>
        </div>
        {calls.busy && (
          <small className="call-working">
            <LoaderCircle size={16} />
            {tx(
              lang,
              "Waiting for device permission…",
              "در انتظار مجوز دستگاه…",
            )}
          </small>
        )}
        {calls.issue && (
          <small className="call-alert">{callError(lang, calls.issue)}</small>
        )}
      </section>
    );
  }
  if (!room) return null;
  if (!calls.expanded)
    return (
      <div className="call-pill">
        <span className="call-pulse" />
        <b dir="auto">{room.title}</b>
        <button
          type="button"
          aria-label={tx(lang, "Expand call", "نمایش تماس")}
          onClick={calls.toggleExpand}
        >
          <Maximize2 size={17} />
        </button>
        <button
          type="button"
          className="call-end"
          aria-label={tx(lang, "End call", "پایان تماس")}
          onClick={calls.leave}
        >
          <PhoneOff size={18} />
        </button>
      </div>
    );
  const joined = room.peers.filter((p) => p.status === "joined");
  const remotePeers = joined.filter((p) => p.id !== calls.userId);
  const pending = room.peers.filter((p) => p.status === "invited");
  return (
    <section
      className="call-panel"
      role="dialog"
      aria-modal="false"
      aria-label={tx(lang, "Active call", "تماس فعال")}
    >
      <header className="call-panel-head">
        <div className="call-panel-title">
          <span className="call-pulse" />
          <div>
            <b dir="auto">{room.title}</b>
            <small>
              {remotePeers.length
                ? tx(
                    lang,
                    `${joined.length} participants`,
                    `${joined.length} شرکت‌کننده`,
                  )
                : tx(lang, "Calling…", "در حال تماس…")}
            </small>
          </div>
        </div>
        <button
          type="button"
          aria-label={tx(lang, "Minimize call", "کوچک کردن تماس")}
          onClick={calls.toggleExpand}
        >
          <Minimize2 size={20} />
        </button>
      </header>
      <div className={`call-tiles count-${joined.length}`}>
        <CallTile
          name={
            joined.find((p) => p.id === calls.userId)?.name ||
            tx(lang, "You", "شما")
          }
          stream={calls.media.local}
          local
          lang={lang}
        />
        {remotePeers.map((p) => {
          const m = calls.media.remote.find((r) => r.id === p.id);
          return (
            <CallTile
              key={p.id}
              name={p.name}
              stream={m?.stream}
              state={m?.state}
              lang={lang}
            />
          );
        })}
        {!remotePeers.length && (
          <div className="call-waiting">
            <PhoneCall size={34} />
            <b>{tx(lang, "Waiting for an answer", "در انتظار پاسخ")}</b>
            <small>{pending.map((p) => p.name).join(" · ")}</small>
          </div>
        )}
      </div>
      {pending.length > 0 && remotePeers.length > 0 && (
        <div className="call-pending">
          {tx(lang, "Ringing", "در انتظار")}:{" "}
          {pending.map((p) => p.name).join(" · ")}
        </div>
      )}
      {calls.issue && (
        <div className="call-alert" role="status">
          {callError(lang, calls.issue)}
          <button
            type="button"
            aria-label={tx(lang, "Dismiss", "بستن")}
            onClick={calls.clearIssue}
          >
            <X size={15} />
          </button>
        </div>
      )}
      <div className="call-controls">
        <button
          type="button"
          aria-label={
            calls.media.mic
              ? tx(lang, "Mute microphone", "قطع میکروفون")
              : tx(lang, "Unmute microphone", "وصل میکروفون")
          }
          onClick={() => void calls.toggleMic()}
          disabled={calls.busy}
          className={!calls.media.mic ? "off" : ""}
        >
          {calls.media.mic ? <Mic size={22} /> : <MicOff size={22} />}
          <span>{tx(lang, "Microphone", "میکروفون")}</span>
        </button>
        <button
          type="button"
          disabled={calls.busy || calls.media.screen}
          aria-label={
            calls.media.camera
              ? tx(lang, "Stop camera", "قطع دوربین")
              : tx(lang, "Start camera", "وصل دوربین")
          }
          onClick={() => void calls.toggleCamera()}
          className={!calls.media.camera ? "off" : ""}
        >
          {calls.media.camera ? <Video size={22} /> : <VideoOff size={22} />}
          <span>{tx(lang, "Camera", "دوربین")}</span>
        </button>
        {calls.canScreen && (
          <button
            type="button"
            disabled={calls.busy}
            aria-label={
              calls.media.screen
                ? tx(lang, "Stop sharing screen", "توقف اشتراک صفحه")
                : tx(lang, "Share screen", "اشتراک صفحه")
            }
            onClick={() => void calls.toggleScreen()}
            className={calls.media.screen ? "sharing" : ""}
          >
            {calls.media.screen ? (
              <MonitorOff size={22} />
            ) : (
              <MonitorUp size={22} />
            )}
            <span>{tx(lang, "Screen", "صفحه")}</span>
          </button>
        )}
        <button
          type="button"
          aria-label={tx(lang, "End call", "پایان تماس")}
          className="call-end"
          onClick={calls.leave}
        >
          <PhoneOff size={22} />
          <span>{tx(lang, "End", "پایان")}</span>
        </button>
      </div>
      <p className="call-security">
        <ShieldCheck size={15} />
        {tx(
          lang,
          "WebRTC encrypts media in transit. Signaling metadata is not end-to-end encrypted; calls are separate from device-verified chat messages. GoChat does not record calls.",
          "رسانهٔ WebRTC در مسیر رمزگذاری می‌شود. اطلاعات اتصال رمزنگاری سرتاسری ندارد؛ تماس از پیام‌های دارای تأیید دستگاه جداست. گوچت تماس را ضبط نمی‌کند.",
        )}
      </p>
    </section>
  );
}
