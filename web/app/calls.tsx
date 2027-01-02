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
  type: "offer" | "answer" | "candidate" | "restart";
  generation?: number;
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
  route?: "direct" | "relay";
};
type Peer = {
  pc: RTCPeerConnection;
  audio: RTCRtpSender;
  video: RTCRtpSender;
  stream: MediaStream;
  pending: { generation: number; candidate: RTCIceCandidateInit }[];
  localPending: Signal[];
  generation: number;
  remoteGeneration: number;
  localReady: boolean;
  negotiation: Promise<void>;
  sending: Promise<void>;
  reconnecting: boolean;
  requests: number;
  restartRequests: number;
  hasRelay: boolean;
  route?: "direct" | "relay";
  closed: boolean;
  timeout?: ReturnType<typeof setTimeout>;
  timedOut?: boolean;
};
const MAX_ICE_RESTARTS = 2;
const ICE_TIMEOUT = 15000;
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
    "Could not access the microphone. Check your browser and system sound settings.",
    "دسترسی به میکروفون ممکن نبود. تنظیمات صدا در مرورگر و سیستم را بررسی کنید.",
  ],
  microphone_denied: [
    "Microphone access is blocked. Allow microphone access for this site in your browser's site settings (and system privacy settings), then try again.",
    "دسترسی میکروفون مسدود است. در تنظیمات مجوزهای این سایت در مرورگر و تنظیمات حریم خصوصی سیستم، دسترسی میکروفون را فعال کنید و دوباره تلاش کنید.",
  ],
  microphone_missing: [
    "No microphone was found. Connect a microphone, or check your system audio input, and try again.",
    "میکروفونی پیدا نشد. میکروفون را وصل کنید یا ورودی صدای سیستم را بررسی کنید و دوباره تلاش کنید.",
  ],
  microphone_busy: [
    "Your microphone could not be opened. Check whether another app is using it and try again.",
    "باز کردن میکروفون ممکن نبود. بررسی کنید برنامهٔ دیگری از آن استفاده نکند و دوباره تلاش کنید.",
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
    "Media could not connect. Check your network or configured TURN relay and try a new call.",
    "اتصال رسانه برقرار نشد. شبکه یا رلهٔ TURN را بررسی و تماس جدیدی برقرار کنید.",
  ],
  call_relay_required: [
    "The invitation was accepted, but media could not connect. Ask your server administrator to configure a TURN relay for calls across networks.",
    "تماس پذیرفته شد، اما اتصال رسانه برقرار نشد. از مدیر سرور بخواهید رلهٔ TURN را برای تماس بین شبکه‌ها تنظیم کند.",
  ],
  call_reconnecting: [
    "Trying to reconnect media automatically…",
    "در حال تلاش خودکار برای اتصال دوبارهٔ رسانه…",
  ],
  call_signal_reconnecting: [
    "Connection to the server interrupted. Reconnecting…",
    "ارتباط با سرور قطع شده است. در حال اتصال دوباره…",
  ],
  chat_unavailable: [
    "Direct contact is unavailable.",
    "ارتباط مستقیم در دسترس نیست.",
  ],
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
  const controller = signal ? null : new AbortController();
  const timer = controller
    ? setTimeout(() => controller.abort(), 8000)
    : undefined;
  try {
    const res = await fetch("/api/v1/" + route, {
      method: "POST",
      credentials: "same-origin",
      cache: "no-store",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
      signal: signal || controller?.signal,
      keepalive,
    });
    const data = await res.json().catch(() => ({ error: "error" }));
    if (!res.ok) throw new Error(data.error || "error");
    return data as T;
  } finally {
    if (timer) clearTimeout(timer);
  }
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
function microphoneError(e: unknown) {
  const name = (e as { name?: string })?.name;
  if (
    name === "NotAllowedError" ||
    name === "SecurityError" ||
    name === "PermissionDeniedError"
  )
    return "microphone_denied";
  if (
    name === "NotFoundError" ||
    name === "DevicesNotFoundError" ||
    name === "OverconstrainedError"
  )
    return "microphone_missing";
  if (
    name === "NotReadableError" ||
    name === "TrackStartError" ||
    name === "AbortError"
  )
    return "microphone_busy";
  return "media_unavailable";
}
async function captureMicrophone(): Promise<MediaStream> {
  if (!window.isSecureContext) throw new Error("call_secure_context_required");
  if (!navigator.mediaDevices?.getUserMedia || !window.RTCPeerConnection)
    throw new Error("rtc_unavailable");
  let stream: MediaStream;
  try {
    // This is invoked synchronously from Start/Accept, never from an effect,
    // a poll or an invitation. Ask for the essential microphone first.
    stream = await navigator.mediaDevices.getUserMedia({
      audio: true,
      video: false,
    });
  } catch (e) {
    throw new Error(microphoneError(e));
  }
  if (!stream.getAudioTracks().some((track) => track.readyState === "live")) {
    stopStream(stream);
    throw new Error("microphone_missing");
  }
  return stream;
}
async function capture(
  mode: Mode,
  lowBandwidth: boolean,
  signal: AbortSignal,
): Promise<{ stream: MediaStream; fallback: boolean }> {
  const stream = await captureMicrophone();
  const stop = () => stopStream(stream);
  if (signal.aborted) {
    stop();
    throw new Error("call_ended");
  }
  signal.addEventListener("abort", stop, { once: true });
  try {
    if (mode === "video") {
      try {
        const video = await navigator.mediaDevices.getUserMedia({
          audio: false,
          video: getVideoConstraints(lowBandwidth),
        });
        if (signal.aborted) {
          stopStream(video);
          throw new Error("call_ended");
        }
        const track = video
          .getVideoTracks()
          .find((t) => t.readyState === "live");
        if (track) {
          stream.addTrack(track);
          return { stream, fallback: false };
        }
        stopStream(video);
      } catch {
        if (signal.aborted) throw new Error("call_ended");
      }
      // Camera denial must not discard an already granted microphone.
      return { stream, fallback: true };
    }
    return { stream, fallback: false };
  } finally {
    signal.removeEventListener("abort", stop);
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
      route: p.route,
      state:
        p.timedOut && p.pc.connectionState !== "connected"
          ? "failed"
          : p.reconnecting && p.pc.connectionState !== "connected"
            ? "disconnected"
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
        this.issue("call_signal_reconnecting");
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
    await Promise.all(
      [...ids]
        .filter((id) => !this.peers.has(id))
        .map((id) => this.makePeer(id, iceServers)),
    );
  }
  closePeer(id: string, p: Peer) {
    p.closed = true;
    if (p.timeout) clearTimeout(p.timeout);
    p.pc.onicecandidate = null;
    p.pc.ontrack = null;
    p.pc.onconnectionstatechange = null;
    p.pc.oniceconnectionstatechange = null;
    try {
      p.pc.close();
    } catch {}
    this.peers.delete(id);
    this.onMedia();
  }
  // Serialize descriptions and ICE restarts with each other. Candidate POSTs
  // are sent only after the corresponding SDP, preventing a slow candidate
  // upload from holding the initial offer/answer behind it.
  serialize(p: Peer, fn: () => Promise<void>) {
    const task = p.negotiation
      .catch(() => {})
      .then(async () => {
        if (!p.closed) await fn();
      });
    p.negotiation = task.catch(() => {});
    return task;
  }
  async localDescription(
    id: string,
    p: Peer,
    description: RTCSessionDescriptionInit,
  ) {
    p.localReady = false;
    p.localPending = [];
    await p.pc.setLocalDescription(description);
    if (p.closed) return;
    const local = p.pc.localDescription;
    if (!local?.sdp || (local.type !== "offer" && local.type !== "answer"))
      throw new Error("call_connection_failed");
    await this.send(id, {
      type: local.type,
      sdp: local.sdp,
      generation: p.generation,
    });
    if (p.closed) return;
    p.localReady = true;
    for (const candidate of p.localPending.splice(0))
      void this.send(id, candidate).catch(() => {});
  }
  scheduleRecovery(id: string, p: Peer, ms = ICE_TIMEOUT, replace = false) {
    if (p.closed || p.timedOut) return;
    if (p.timeout) {
      if (!replace) return;
      clearTimeout(p.timeout);
    }
    const call = this.id;
    p.timeout = setTimeout(() => {
      p.timeout = undefined;
      if (
        p.closed ||
        this.id !== call ||
        (p.pc.connectionState === "connected" && !p.reconnecting)
      )
        return;
      void this.serialize(p, async () => {
        if (
          p.closed ||
          this.id !== call ||
          (p.pc.connectionState === "connected" && !p.reconnecting)
        )
          return;
        if (this.user < id) {
          await this.restart(id, p);
        } else if (p.requests < MAX_ICE_RESTARTS) {
          p.requests++;
          p.reconnecting = true;
          this.onMedia();
          this.issue("call_reconnecting");
          await this.send(id, { type: "restart", generation: p.generation });
        } else {
          this.failPeer(p);
        }
      })
        .catch(() => {})
        .finally(() => {
          if (!p.closed && !p.timedOut && p.pc.connectionState !== "connected")
            this.scheduleRecovery(id, p);
        });
    }, ms);
  }
  failPeer(p: Peer) {
    if (p.timeout) clearTimeout(p.timeout);
    p.timeout = undefined;
    p.timedOut = true;
    p.reconnecting = false;
    this.onMedia();
    this.issue(p.hasRelay ? "call_connection_failed" : "call_relay_required");
  }
  async restart(id: string, p: Peer) {
    if (p.closed) return;
    if (p.generation >= MAX_ICE_RESTARTS) {
      this.failPeer(p);
      return;
    }
    p.reconnecting = true;
    p.localReady = false;
    p.localPending = [];
    p.generation++;
    p.pending = p.pending.filter((c) => c.generation >= p.generation);
    this.onMedia();
    this.issue("call_reconnecting");
    // A previous offer may have lost its answer. Roll back only our own
    // pending offer, then create a fresh ICE generation. No glare is possible
    // because this user is the sole offerer for this pair.
    if (p.pc.signalingState === "have-local-offer") {
      await p.pc.setLocalDescription({ type: "rollback" });
    }
    if (p.pc.signalingState !== "stable")
      throw new Error("call_connection_failed");
    const offer = await p.pc.createOffer({ iceRestart: true });
    if (!p.closed) await this.localDescription(id, p, offer);
    this.scheduleRecovery(id, p, ICE_TIMEOUT, true);
  }
  // Read only the route type, never candidate IPs, credentials or SDP.
  // Some browsers omit selected pair statistics; leave the label generic.
  async updateRoute(p: Peer) {
    if (p.closed || p.pc.connectionState !== "connected") return;
    try {
      const stats = await p.pc.getStats();
      const rows = [...stats.values()];
      const transport = rows.find((r) => r.type === "transport" && r.selectedCandidatePairId);
      const pair = transport ? stats.get(transport.selectedCandidatePairId) :
        rows.find((r) => r.type === "candidate-pair" && r.state === "succeeded" && (r.nominated || r.selected));
      const local = pair && stats.get(pair.localCandidateId);
      const remote = pair && stats.get(pair.remoteCandidateId);
      if (p.closed || p.pc.connectionState !== "connected" || !local?.candidateType || !remote?.candidateType) return;
      const route = local.candidateType === "relay" || remote.candidateType === "relay" ? "relay" : "direct";
      if (p.route !== route) { p.route = route; this.onMedia(); }
    } catch { /* Optional, local-only diagnostic. */ }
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
      localPending: [],
      generation: 0,
      remoteGeneration: -1,
      localReady: false,
      negotiation: Promise.resolve(),
      sending: Promise.resolve(),
      reconnecting: false,
      requests: 0,
      restartRequests: 0,
      hasRelay: iceServers.some((s) =>
        (Array.isArray(s.urls) ? s.urls : [s.urls]).some((u) =>
          /^turns?:/i.test(u),
        ),
      ),
      closed: false,
    };
    this.peers.set(id, p);
    this.scheduleRecovery(id, p);
    pc.onconnectionstatechange = () => {
      if (p.closed) return;
      if (pc.connectionState !== "connected") p.route = undefined;
      if (pc.connectionState === "connected") {
        if (p.timeout) clearTimeout(p.timeout);
        p.timeout = undefined;
        p.timedOut = false;
        p.reconnecting = false;
        void this.updateRoute(p);
        if (
          [...this.peers.values()].every(
            (peer) => peer.pc.connectionState === "connected",
          )
        )
          this.issue("call_media_restored");
      } else if (pc.connectionState === "disconnected") {
        p.reconnecting = true;
        this.scheduleRecovery(id, p, 4000, true);
      } else if (pc.connectionState === "failed") {
        this.scheduleRecovery(id, p, 1500, true);
      }
      this.onMedia();
    };
    pc.oniceconnectionstatechange = () => {
      if (p.closed) return;
      if (
        (pc.iceConnectionState === "connected" ||
          pc.iceConnectionState === "completed") &&
        pc.connectionState === "connected"
      ) {
        // Some implementations hold aggregate connectionState at connected
        // while ICE switches pairs. The new ICE transition confirms recovery.
        if (p.timeout) clearTimeout(p.timeout);
        p.timeout = undefined;
        p.timedOut = false;
        p.reconnecting = false;
        void this.updateRoute(p);
        if (
          [...this.peers.values()].every(
            (peer) => peer.pc.connectionState === "connected",
          )
        )
          this.issue("call_media_restored");
      } else if (pc.iceConnectionState === "failed") {
        this.scheduleRecovery(id, p, 1500, true);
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
      // An old candidate may arrive during a restart. Its username fragment
      // identifies which SDP it belongs to; never assign it to the new offer.
      if (
        c.usernameFragment &&
        !p.pc.localDescription?.sdp.includes(
          "a=ice-ufrag:" + c.usernameFragment,
        )
      )
        return;
      const signal: Signal = {
        type: "candidate",
        generation: p.generation,
        candidate: c.candidate,
        sdpMid: c.sdpMid,
        sdpMLineIndex: c.sdpMLineIndex,
        usernameFragment: c.usernameFragment ?? undefined,
      };
      if (p.localReady) void this.send(id, signal).catch(() => {});
      else if (p.localPending.length < 64) p.localPending.push(signal);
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
    if (this.user < id) {
      await this.serialize(p, async () => {
        const offer = await pc.createOffer();
        if (!p.closed && this.id === call)
          await this.localDescription(id, p, offer);
      });
    }
  }
  async event(event: Event) {
    if (event.call !== this.id) return;
    const p = this.peers.get(event.from);
    if (!p || p.closed) return;
    const call = this.id,
      v = event.signal,
      pc = p.pc;
    const generation = v.generation ?? 0;
    if (
      !Number.isInteger(generation) ||
      generation < 0 ||
      generation > MAX_ICE_RESTARTS
    )
      return;
    await this.serialize(p, async () => {
      if (p.closed || this.id !== call) return;
      if (v.type === "restart") {
        // Only the designated responder can request a restart, with a matching
        // generation, and requests cannot expand the bounded retry budget.
        if (
          this.user < event.from &&
          generation === p.generation &&
          p.restartRequests < MAX_ICE_RESTARTS
        ) {
          p.restartRequests++;
          await this.restart(event.from, p);
        }
        return;
      }
      if (generation < p.generation) return;
      if (v.type === "candidate") {
        if (!v.candidate) return;
        const candidate: RTCIceCandidateInit = {
          candidate: v.candidate,
          sdpMid: v.sdpMid,
          sdpMLineIndex: v.sdpMLineIndex,
          usernameFragment: v.usernameFragment,
        };
        if (pc.remoteDescription && p.remoteGeneration === generation) {
          // A single invalid/stale candidate must not abort the negotiation.
          await pc.addIceCandidate(candidate).catch(() => {});
        } else if (p.pending.length < 64)
          p.pending.push({ generation, candidate });
        return;
      }
      if (!v.sdp) return;
      if (v.type === "offer") {
        if (!(
          this.user > event.from &&
          ((!pc.remoteDescription &&
            generation === 0 &&
            p.remoteGeneration === -1) ||
            generation > p.generation)
        ))
          return;
        // A later bounded generation can recover even if the previous offer
        // was lost, or if our answer failed before it could be sent.
        if (
          pc.signalingState === "have-remote-offer" &&
          generation > p.generation
        )
          await pc.setRemoteDescription({ type: "rollback" });
        if (pc.signalingState !== "stable") return;
        if (generation > p.generation) {
          p.generation = generation;
          p.reconnecting = true;
          p.timedOut = false;
          p.localReady = false;
          p.localPending = [];
          this.scheduleRecovery(event.from, p, ICE_TIMEOUT, true);
        }
      } else if (!(
        this.user < event.from &&
        pc.signalingState === "have-local-offer" &&
        generation === p.generation
      ))
        return;
      await pc.setRemoteDescription({ type: v.type, sdp: v.sdp });
      p.remoteGeneration = generation;
      const ready = p.pending.filter((c) => c.generation === generation);
      p.pending = p.pending.filter((c) => c.generation > generation);
      for (const c of ready) {
        if (p.closed || this.id !== call) return;
        await pc.addIceCandidate(c.candidate).catch(() => {});
      }
      if (v.type === "offer" && !p.closed && this.id === call) {
        const answer = await pc.createAnswer();
        await this.localDescription(event.from, p, answer);
      }
      this.onMedia();
    });
  }
  async toggleMic() {
    if (this.mic?.readyState === "live") {
      this.mic.enabled = !this.mic.enabled;
      this.onMedia();
      return;
    }
    const call = this.id;
    if (!call) return;
    const stream = await captureMicrophone();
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
      p.pc.oniceconnectionstatechange = null;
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
    [stage, setStage] = useState<"permission" | "signaling" | null>(null),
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
    captureAttempt = useRef<AbortController | null>(null),
    generation = useRef(0),
    lastCall = useRef(0);
  const report = (code: string) => {
    if (code === "call_media_restored") {
      setIssue((old) =>
        [
          "call_reconnecting",
          "call_relay_required",
          "call_connection_failed",
        ].includes(old)
          ? ""
          : old,
      );
    } else {
      setIssue(code);
    }
  };
  const finish = (reason: string) => {
    captureAttempt.current?.abort();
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
    setStage(null);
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
    setStage(null);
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
        setIssue((old) => (old === "call_signal_reconnecting" ? "" : old));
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
        if (!stopped && rt.id && Date.now() - lastOK > 25000) {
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
        } else if (!stopped && rt.id && Date.now() - lastOK > 6000) {
          report("call_signal_reconnecting");
        }
      } finally {
        if (timeout) clearTimeout(timeout);
        if (!stopped) timer = setTimeout(tick, rt.id ? 700 : 4000);
      }
    };
    void tick();
    const pagehide = () => {
      captureAttempt.current?.abort();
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
      report(
        !rt
          ? !window.isSecureContext
            ? "call_secure_context_required"
            : "rtc_unavailable"
          : "call_busy",
      );
      return;
    }
    working.current = true;
    setBusy(true);
    setStage("permission");
    setIssue("");
    const attempt = new AbortController();
    captureAttempt.current = attempt;
    let stream: MediaStream | null = null,
      createdID = "";
    const stopCapture = () => stopStream(stream);
    try {
      const media = await capture(mode, lowBandwidth, attempt.signal);
      stream = media.stream;
      if (
        attempt.signal.aborted ||
        generation.current !== epoch ||
        runtime.current !== rt
      )
        return;
      attempt.signal.addEventListener("abort", stopCapture, { once: true });
      setStage("signaling");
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
      if (
        attempt.signal.aborted ||
        generation.current !== epoch ||
        runtime.current !== rt
      )
        return;
      cursor.current = 0;
      lastCall.current = Date.now();
      rt.enter(out.id, stream);
      stream = null;
      createdID = "";
      setRoom(out);
      setExpanded(true);
      if (media.fallback) report("camera_unavailable");
    } catch (e) {
      if (!attempt.signal.aborted && generation.current === epoch)
        report((e as Error).message);
    } finally {
      attempt.signal.removeEventListener("abort", stopCapture);
      if (captureAttempt.current === attempt) captureAttempt.current = null;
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
        setStage(null);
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
    stage,
    expanded,
    media,
    issue,
    userId,
    enabled:
      enabled &&
      typeof window !== "undefined" &&
      window.isSecureContext &&
      !!window.RTCPeerConnection &&
      !!navigator.mediaDevices?.getUserMedia,
    canScreen:
      typeof navigator !== "undefined" &&
      !!navigator.mediaDevices?.getDisplayMedia,
    start: (chat: string, mode: Mode) => connect(chat, mode),
    accept: (invite: CallRoom, mode: Mode) =>
      connect(invite.chat, mode, invite),
    decline,
    leave: () => finish("call_ended"),
    clearIssue: () => setIssue(""),
    showUnavailable: () =>
      report(
        window.isSecureContext
          ? "rtc_unavailable"
          : "call_secure_context_required",
      ),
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
        disabled={calls.busy || ongoing}
        onClick={() =>
          calls.enabled ? setOpen((v) => !v) : calls.showUnavailable()
        }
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
  route,
  lang,
}: {
  name: string;
  stream?: MediaStream | null;
  local?: boolean;
  state?: string;
  route?: "direct" | "relay";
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
      ? route === "relay" ? tx(lang, "Connected · relay", "متصل · رله") : route === "direct" ? tx(lang, "Connected · direct", "متصل · مستقیم") : tx(lang, "Connected", "متصل")
      : state === "failed"
        ? tx(lang, "Connection failed", "اتصال ناموفق")
        : state === "disconnected"
          ? tx(lang, "Reconnecting…", "در حال اتصال دوباره…")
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
  if (!room && !incoming && !calls.issue && !calls.stage) return null;
  if (!room && !incoming)
    return (
      <div className="call-toast" role="status">
        {calls.stage ? (
          <LoaderCircle size={17} className="call-spinner" />
        ) : (
          <PhoneOff size={17} />
        )}
        <span>
          {calls.stage === "permission"
            ? tx(
                lang,
                "Waiting for microphone or camera permission…",
                "در انتظار مجوز میکروفون یا دوربین…",
              )
            : calls.stage === "signaling"
              ? tx(
                  lang,
                  "Connecting to call service…",
                  "در حال اتصال به سرویس تماس…",
                )
              : callError(lang, calls.issue)}
        </span>
        {!calls.stage && (
          <button
            type="button"
            aria-label={tx(lang, "Dismiss", "بستن")}
            onClick={calls.clearIssue}
          >
            <X size={17} />
          </button>
        )}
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
              calls.stage === "signaling"
                ? "Connecting to call service…"
                : "Waiting for device permission…",
              calls.stage === "signaling"
                ? "در حال اتصال به سرویس تماس…"
                : "در انتظار مجوز دستگاه…",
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
              route={m?.route}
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
