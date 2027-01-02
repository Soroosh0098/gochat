"use client";
import { uploadResumable } from "./resumable";
import { fetchResumableBytes, type ResumableDownload } from "./download";
import {
  CompactSign,
  compactVerify,
  GeneralEncrypt,
  generalDecrypt,
  generateKeyPair,
  exportJWK,
  importJWK,
  calculateJwkThumbprint,
  type GeneralJWE,
  type JWK,
} from "jose";
export const maxSecureFile = 6 * 1024 * 1024;
type PublicJWK = { kty: "EC"; crv: "P-256"; x: string; y: string };
export type Device = {
  id: string;
  userId: string;
  username: string;
  name: string;
  label: string;
  encryption: PublicJWK;
  signing: PublicJWK;
  createdAt: number;
  revokedAt: number;
  active: boolean;
  fingerprint: string;
};
export type LocalDevice = {
  id: string;
  label: string;
  encryption: PublicJWK;
  signing: PublicJWK;
  encryptionPrivate: CryptoKey;
  signingPrivate: CryptoKey;
  fingerprint: string;
};
export type Directory = {
  members: { id: string; username: string; name: string }[];
  devices: Device[];
};
export type EncryptedInput = { senderDeviceId: string; envelope: GeneralJWE };
export type SecureMetadata = {
  id: number;
  senderId: string;
  senderDeviceId?: string;
  clientId: string;
  replyTo?: number;
  encryptedBytes?: number;
};
export type ClearMessage = {
  body: string;
  forwarded?:boolean;
  file?: {
    name: string;
    mime: string;
    kind: "file" | "voice";
    size: number;
    data: Uint8Array;
  };
};
type Pins = Record<string, string>;
const DB = "gochat-device-crypto-v1";
const te = new TextEncoder(),
  td = new TextDecoder("utf-8", { fatal: true });
function dbOpen(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open(DB, 1);
    r.onupgradeneeded = () => {
      r.result.createObjectStore("identity");
      r.result.createObjectStore("pins", { keyPath: ["userId", "deviceId"] });
    };
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error);
    r.onblocked = () => reject(new Error("crypto_storage_unavailable"));
  });
}
async function request<T>(
  store: string,
  mode: IDBTransactionMode,
  work: (s: IDBObjectStore) => IDBRequest<T>,
): Promise<T> {
  const db = await dbOpen();
  try {
    return await new Promise<T>((resolve, reject) => {
      const tx = db.transaction(store, mode);
      const r = work(tx.objectStore(store));
      let result: T;
      r.onsuccess = () => {
        result = r.result;
      };
      r.onerror = () => reject(r.error);
      tx.oncomplete = () => resolve(result);
      tx.onerror = () => reject(tx.error);
      tx.onabort = () => reject(tx.error);
    });
  } finally {
    db.close();
  }
}
export async function readDevice(id: string): Promise<LocalDevice | null> {
  return (
    (await request<LocalDevice | undefined>("identity", "readonly", (s) =>
      s.get(id),
    )) || null
  );
}
export function removeDevice(id: string) {
  return request("identity", "readwrite", (s) => s.delete(id));
}
export async function readPins(id: string): Promise<Pins> {
  const rows = await request<
    { userId: string; deviceId: string; fingerprint: string }[]
  >("pins", "readonly", (s) =>
    s.getAll(IDBKeyRange.bound([id, ""], [id, "\uffff"])),
  );
  return Object.fromEntries(rows.map((r) => [r.deviceId, r.fingerprint]));
}
export function pinDevice(id: string, device: Device) {
  return request("pins", "readwrite", (s) =>
    s.put({ userId: id, deviceId: device.id, fingerprint: device.fingerprint }),
  );
}
export function unpinDevice(id: string, deviceId: string) {
  return request("pins", "readwrite", (s) => s.delete([id, deviceId]));
}
function publicKey(jwk: JWK): PublicJWK {
  if (jwk.kty !== "EC" || jwk.crv !== "P-256" || !jwk.x || !jwk.y || jwk.d)
    throw new Error("invalid_device");
  return { kty: "EC", crv: "P-256", x: jwk.x, y: jwk.y };
}
export async function fingerprint(encryption: PublicJWK, signing: PublicJWK) {
  const a = await calculateJwkThumbprint(encryption),
    b = await calculateJwkThumbprint(signing);
  const hash = await crypto.subtle.digest(
    "SHA-256",
    te.encode("GoChat device v1\n" + a + "\n" + b),
  );
  return Array.from(new Uint8Array(hash), (n) =>
    n.toString(16).padStart(2, "0"),
  )
    .join("")
    .match(/.{1,8}/g)!
    .join(" ");
}
export function normalizeFingerprint(s: string) {
  return s.replace(/\s/g, "").toLowerCase();
}
export async function generateLocalDevice(label:string): Promise<LocalDevice> {
  // JOSE uses the Web Crypto API. Private CryptoKeys are non-extractable.
  const enc = await generateKeyPair("ECDH-ES+A256KW", { crv: "P-256" });
  const sig = await generateKeyPair("ES256", { crv: "P-256" });
  if (enc.privateKey.extractable || sig.privateKey.extractable)
    throw new Error("crypto_unavailable");
  const encryption = publicKey(await exportJWK(enc.publicKey)),
    signing = publicKey(await exportJWK(sig.publicKey));
  const local: LocalDevice = {
    id: crypto.randomUUID(),
    label,
    encryption,
    signing,
    encryptionPrivate: enc.privateKey,
    signingPrivate: sig.privateKey,
    fingerprint: await fingerprint(encryption, signing),
  };
  return local;
}
export async function storeReplacementDevice(account:string, local:LocalDevice){
  await request("identity","readwrite",s=>s.put(local,account));
}
export async function createLocalDevice(account:string,label:string):Promise<LocalDevice>{
  const existing=await readDevice(account);
  if(existing)return existing;
  const local=await generateLocalDevice(label);
  try {
    await request("identity", "readwrite", (s) => s.add(local, account));
    return local;
  } catch {
    const other = await readDevice(account);
    if (other) return other;
    throw new Error("crypto_storage_unavailable");
  }
}
async function api<T>(path: string, body?: object, signal?: AbortSignal): Promise<T> {
  const res = await fetch("/api/v1/" + path, {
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
export async function registerLocal(d: LocalDevice,password:string) {
  // Only public material is serialized. Never spread the local device into an API request.
  return api("crypto/devices", {
    id: d.id,
    label: d.label,
    password,
    encryption: d.encryption,
    signing: d.signing,
  });
}
async function addFingerprints(
  devices: Omit<Device, "fingerprint">[],
): Promise<Device[]> {
  return Promise.all(
    devices.map(async (d) => ({
      ...d,
      fingerprint: await fingerprint(
        publicKey(d.encryption),
        publicKey(d.signing),
      ),
    })),
  );
}
export async function ownDevices() {
  return addFingerprints(
    await api<Omit<Device, "fingerprint">[]>("crypto/devices"),
  );
}
export async function chatDirectory(chat: string): Promise<Directory> {
  const d = await api<{
    members: Directory["members"];
    devices: Omit<Device, "fingerprint">[];
  }>("chats/" + encodeURIComponent(chat) + "/devices");
  return { members: d.members, devices: await addFingerprints(d.devices) };
}
export function revokeDevice(id: string,password:string) {
  return api("crypto/devices/" + encodeURIComponent(id) + "/revoke", {
    confirm: true,password,
  });
}
export function renameDevice(id:string,label:string){return api("crypto/devices/"+encodeURIComponent(id)+"/rename",{label});}
export function isTrusted(d: Device, local: LocalDevice | null, pins: Pins) {
  const match = local?.id === d.id ? local.fingerprint : pins[d.id];
  return (
    !!match &&
    normalizeFingerprint(match) === normalizeFingerprint(d.fingerprint)
  );
}
function asBase64(data: Uint8Array) {
  let binary = "";
  for (let i = 0; i < data.length; i += 8192)
    binary += String.fromCharCode(...data.subarray(i, i + 8192));
  return btoa(binary);
}
function decodeBase64(s: string) {
  const binary = atob(s),
    arr = new Uint8Array(binary.length);
  for (let i = 0; i < arr.length; i++) arr[i] = binary.charCodeAt(i);
  return arr;
}
export async function encryptMessage(
  local: LocalDevice,
  account: string,
  chat: string,
  clientId: string,
  body: string,
  replyTo: number | undefined,
  pins: Pins,
  file?: File,
  kind?: "file" | "voice",
  forwarded=false,
): Promise<EncryptedInput> {
  // Always fetch the current member/device roster. The server independently checks
  // the exact recipient set in its message transaction; an old roster cannot send.
  const dir = await chatDirectory(chat),
    active = dir.devices.filter((d) => d.active);
  if (
    dir.members.length < 2 ||
    dir.members.some((m) => !active.some((d) => d.userId === m.id)) ||
    !active.some(
      (d) =>
        d.id === local.id && d.userId === account && isTrusted(d, local, pins),
    )
  )
    throw new Error("device_roster_changed");
  if (active.some((d) => !isTrusted(d, local, pins)))
    throw new Error("unverified_devices");
  if (file && (!file.size || file.size > maxSecureFile))
    throw new Error("secure_file_too_large");
  const payload = {
    v: 1,
    chat,
    senderId: account,
    senderDeviceId: local.id,
    clientId,
    replyTo: replyTo || 0,
    body,
    ...(forwarded?{forwarded:true}:{}),
    ...(file
      ? {
          file: {
            name: file.name,
            mime: file.type || "application/octet-stream",
            kind: kind || "file",
            size: file.size,
            data: asBase64(new Uint8Array(await file.arrayBuffer())),
          },
        }
      : {}),
  };
  // Standard sign-then-encrypt. The protected signature binds the full message and
  // its conversation/sender/device/client/reply context. JWE encrypts once with
  // AES-GCM; its ECDH-ES+A256KW recipient entries wrap the CEK for each device.
  const signed = await new CompactSign(te.encode(JSON.stringify(payload)))
    .setProtectedHeader({ alg: "ES256", typ: "gochat+jws" })
    .sign(local.signingPrivate);
  const jwe = new GeneralEncrypt(te.encode(signed)).setProtectedHeader({
    enc: "A256GCM",
    typ: "gochat+jwe",
  });
  for (const device of active) {
    const key = await importJWK(device.encryption, "ECDH-ES+A256KW");
    jwe
      .addRecipient(key)
      .setUnprotectedHeader({ alg: "ECDH-ES+A256KW", kid: device.id });
  }
  return { senderDeviceId: local.id, envelope: await jwe.encrypt() };
}
export async function decryptMessage(
  local: LocalDevice,
  chat: string,
  meta: SecureMetadata,
  device: Device,
  pins: Pins,
  signal?: AbortSignal,
  transfer?:ResumableDownload,
  progress?:(n:number,total:number)=>void,
): Promise<ClearMessage> {
  if (
    !isTrusted(device, local, pins) ||
    device.id !== meta.senderDeviceId ||
    device.userId !== meta.senderId
  )
    throw new Error("unverified_sender");
  const path = "chats/" + encodeURIComponent(chat) + "/encrypted/" + meta.id;
  const envelope = meta.encryptedBytes && meta.encryptedBytes>96*1024
    ? JSON.parse(td.decode(await fetchResumableBytes("/api/v1/"+path,meta.encryptedBytes,signal,progress,transfer))) as GeneralJWE
    : await api<GeneralJWE>(path,undefined,signal);
  const recipient = envelope.recipients.find((r) => r.header?.kid === local.id);
  if (!recipient) throw new Error("not_for_device");
  const opened = await generalDecrypt(
    { ...envelope, recipients: [recipient] },
    local.encryptionPrivate,
    {
      keyManagementAlgorithms: ["ECDH-ES+A256KW"],
      contentEncryptionAlgorithms: ["A256GCM"],
    },
  );
  if (opened.protectedHeader?.typ !== "gochat+jwe")
    throw new Error("crypto_invalid");
  const signKey = await importJWK(device.signing, "ES256");
  const verified = await compactVerify(td.decode(opened.plaintext), signKey, {
    algorithms: ["ES256"],
  });
  if (verified.protectedHeader.typ !== "gochat+jws")
    throw new Error("crypto_invalid");
  const p = JSON.parse(td.decode(verified.payload));
  if (
    p.v !== 1 ||
    p.chat !== chat ||
    p.senderId !== meta.senderId ||
    p.senderDeviceId !== device.id ||
    p.clientId !== meta.clientId ||
    p.replyTo !== (meta.replyTo || 0) ||
    typeof p.body !== "string" ||
    (p.forwarded!==undefined&&typeof p.forwarded!=="boolean") ||
    Array.from(p.body).length > 8000
  )
    throw new Error("crypto_invalid");
  const result: ClearMessage = { body: p.body,forwarded:p.forwarded===true };
  if (p.file) {
    const f = p.file;
    if (
      typeof f.name !== "string" ||
      typeof f.mime !== "string" ||
      !["file", "voice"].includes(f.kind) ||
      !Number.isInteger(f.size) ||
      f.size < 1 ||
      f.size > maxSecureFile ||
      typeof f.data !== "string" ||
      f.data.length > Math.ceil(maxSecureFile / 3) * 4 + 4
    )
      throw new Error("crypto_invalid");
    const data = decodeBase64(f.data);
    if (data.length !== f.size) throw new Error("crypto_invalid");
    result.file = {
      name: f.name,
      mime: f.mime,
      kind: f.kind,
      size: f.size,
      data,
    };
  }
  if (!result.body.trim() && !result.file) throw new Error("crypto_invalid");
  return result;
}
export async function uploadEncrypted<T>(
  chat: string,
  fields: {
    clientId: string;
    replyTo?: number;
    senderDeviceId: string;
    envelope: GeneralJWE;
  },
  progress: (n: number) => void,
  signal: AbortSignal,
): Promise<T> {
  const payload = JSON.stringify(fields);
  const blob = new Blob([payload]);
  if (blob.size > 512 * 1024) return uploadResumable<T>(chat, fields.clientId, "encrypted", blob, progress, signal);
  return new Promise<T>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(
      "POST",
      "/api/v1/chats/" + encodeURIComponent(chat) + "/encrypted",
    );
    xhr.responseType = "json";
    xhr.timeout = 150000;
    xhr.setRequestHeader("Content-Type", "application/json");
    const abort = () => xhr.abort(),
      cleanup = () => signal.removeEventListener("abort", abort);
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
    xhr.send(payload);
  });
}
