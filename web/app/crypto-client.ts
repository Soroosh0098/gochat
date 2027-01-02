"use client";
import { uploadResumable } from "./resumable";
import { type RecoveryEnvelope, recoveryPrivateJWK, sealRecovery, importRecoveryPairs, openRecovery, strongRecoveryPassphrase } from "./key-recovery";
import { fetchEncryptedJSON, fetchResumableBytes, type ResumableDownload } from "./download";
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
  ownerId: string;
  label: string;
  encryption: PublicJWK;
  signing: PublicJWK;
  encryptionPrivate: CryptoKey;
  signingPrivate: CryptoKey;
  fingerprint: string;
  recovery?: RecoveryEnvelope;
};
export type Directory = {
  members: { id: string; username: string; name: string }[];
  devices: Device[];
  firstContact: boolean;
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
export type DevicePin = { fingerprint: string; peerUserId?: string; mode?: "first-contact" | "verified" | "blocked" };
export type Pins = Record<string, DevicePin>;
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
  const local=await request<LocalDevice | undefined>("identity","readonly",s=>s.get(id));
  if(!local)return null;
  // Old IndexedDB records were scoped by the account's primary key but did
  // not carry an owner field. Bind in memory without changing private keys.
  if((local.ownerId && local.ownerId!==id)||!local.encryptionPrivate||!local.signingPrivate||
    local.encryptionPrivate.extractable||local.signingPrivate.extractable)throw new Error("crypto_storage_unavailable");
  return {...local,ownerId:id};
}
export function removeDevice(id: string) {
  return request("identity", "readwrite", (s) => s.delete(id));
}
export async function readPins(id: string): Promise<Pins> {
  const rows = await request<
    { userId: string; deviceId: string; fingerprint: string; peerUserId?:string; mode?:DevicePin["mode"] }[]
  >("pins", "readonly", (s) =>
    s.getAll(IDBKeyRange.bound([id, ""], [id, "\uffff"])),
  );
  // Legacy pins did not independently bind the peer's account ID. They are
  // retained but intentionally require comparing the fingerprint once more.
  return Object.fromEntries(rows.map((r) => [r.deviceId, {fingerprint:r.fingerprint,peerUserId:r.peerUserId,mode:r.mode}]));
}
export function pinDevice(id: string, device: Device) {
  if(!validAccountId(device.userId)||!validDeviceId(device.id)||!/^[a-f0-9]{64}$/.test(normalizeFingerprint(device.fingerprint)))throw new Error("invalid_device");
  return request("pins", "readwrite", (s) =>
    s.put({ userId: id, deviceId: device.id, fingerprint: device.fingerprint, peerUserId:device.userId, mode:"verified" }),
  );
}
export function unpinDevice(id: string, device: Device) {
  // Retain a blocking tombstone. Forgetting a key must never be treated as
  // a never-before-seen peer and silently auto-trust it again.
  return request("pins", "readwrite", (s) =>
    s.put({userId:id,deviceId:device.id,fingerprint:device.fingerprint,peerUserId:device.userId,mode:"blocked"}));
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
function validAccountId(id:unknown):id is string {
  return typeof id==="string"&&/^[A-Za-z0-9_-]{1,128}$/.test(id);
}
function validDeviceId(id:unknown):id is string {
  return typeof id==="string"&&/^[A-Za-z0-9_-]{16,80}$/.test(id);
}
export async function generateLocalDevice(label:string, account:string, recoveryPassphrase?:string): Promise<LocalDevice> {
  if(!validAccountId(account))throw new Error("invalid_device");
  // Existing/default keys stay non-extractable. Only explicit backup opt-in
  // permits transient export in memory, before sealing and reimporting as
  // non-extractable keys. Never serialize LocalDevice to the server.
  const backup=recoveryPassphrase!==undefined;
  if(backup&&!strongRecoveryPassphrase(recoveryPassphrase))throw new Error("recovery_passphrase");
  const enc = await generateKeyPair("ECDH-ES+A256KW", { crv: "P-256", extractable:backup });
  const sig = await generateKeyPair("ES256", { crv: "P-256", extractable:backup });
  const encryption=publicKey(await exportJWK(enc.publicKey)), signing=publicKey(await exportJWK(sig.publicKey));
  const id=crypto.randomUUID();
  let encryptionPrivate=enc.privateKey, signingPrivate=sig.privateKey;
  let recovery:RecoveryEnvelope|undefined;
  if(backup){
    const ek=recoveryPrivateJWK(await exportJWK(enc.privateKey));
    const sk=recoveryPrivateJWK(await exportJWK(sig.privateKey));
    recovery=await sealRecovery({origin:location.origin,accountId:account},id,label,ek,sk,recoveryPassphrase);
    const nonExtractable=await importRecoveryPairs(ek,sk);
    encryptionPrivate=nonExtractable.encryptionPrivate;
    signingPrivate=nonExtractable.signingPrivate;
  }
  if(encryptionPrivate.extractable||signingPrivate.extractable)throw new Error("crypto_unavailable");
  return {
    id,ownerId:account,label,encryption,signing,encryptionPrivate,signingPrivate,
    fingerprint:await fingerprint(encryption,signing),
    ...(recovery?{recovery}:{}),
  };
}
export async function storeReplacementDevice(account:string, local:LocalDevice,expectedId:string){
  if(local.ownerId!==account)throw new Error("invalid_device");
  // Compare-and-swap prevents a replacement from overwriting an identity
  // that another tab created/restored while reauthentication was pending.
  const db=await dbOpen();
  try{
    await new Promise<void>((resolve,reject)=>{
      const tx=db.transaction("identity","readwrite"),s=tx.objectStore("identity"),get=s.get(account);
      get.onsuccess=()=>{
        if(get.result?.id!==expectedId){tx.abort();return;}
        s.put(local,account);
      };
      tx.oncomplete=()=>resolve();
      tx.onabort=tx.onerror=()=>reject(new Error("crypto_storage_unavailable"));
    });
  }finally{db.close();}
}
export async function createLocalDevice(account:string,label:string,recoveryPassphrase?:string):Promise<LocalDevice>{
  const existing=await readDevice(account);
  if(existing)return existing;
  const local=await generateLocalDevice(label,account,recoveryPassphrase);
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
export async function registerLocal(d: LocalDevice,password:string,firstOnly=false) {
  // Only public material is serialized. Never spread the local device into an API request.
  return api("crypto/devices", {
    id: d.id,
    accountId: d.ownerId,
    label: d.label,
    password,
    ...(firstOnly?{firstOnly:true}:{}),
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
// Reuse the proof from this password sign-in, including on a new browser.
// Never save the password, replace an existing/revoked local identity, or
// register from a session cookie alone. The server enforces device limits.
export async function provisionLoginDevice(account:string,password:string,current:()=>boolean) {
  if(!window.isSecureContext||!crypto.subtle||!password||!current())return;
  const [existing,registered]=await Promise.all([readDevice(account),ownDevices()]);
  if(!current())return;
  if(existing){
    const enrolled=registered.find(d=>d.id===existing.id);
    // An active matching key needs no write. A revoked/conflicting identity
    // needs deliberate recovery or replacement, not silent re-enrollment.
    if(enrolled)return;
  }
  const local=existing||await createLocalDevice(account,"Browser");
  if(!current())return;
  await registerLocal(local,password);
}
export async function restoreLocalDevice(account:string,file:File,password:string):Promise<LocalDevice>{
  const existing=await readDevice(account);
  if(existing)throw new Error("recovery_device_present");
  const keys=await openRecovery(file,password,{origin:location.origin,accountId:account});
  const registered=(await ownDevices()).find(d=>d.id===keys.deviceId&&d.userId===account&&d.active&&!d.revokedAt);
  const localFingerprint=await fingerprint(keys.encryption,keys.signing);
  // A restore is never a new enrollment. The device must be the same active,
  // immutable public-key identity already registered to the logged-in owner.
  if(!registered||normalizeFingerprint(registered.fingerprint)!==normalizeFingerprint(localFingerprint))
    throw new Error("recovery_device_mismatch");
  const local:LocalDevice={id:keys.deviceId,ownerId:account,label:registered.label,encryption:keys.encryption,signing:keys.signing,
    encryptionPrivate:keys.encryptionPrivate,signingPrivate:keys.signingPrivate,fingerprint:localFingerprint,recovery:keys.envelope};
  try {await request("identity","readwrite",s=>s.add(local,account));}
  catch {throw new Error("recovery_device_present");}
  return local;
}
export async function chatDirectory(chat: string): Promise<Directory> {
  const d = await api<{
    members: Directory["members"];
    devices: Omit<Device, "fingerprint">[];
    firstContact?: boolean;
  }>("chats/" + encodeURIComponent(chat) + "/devices");
  return { members: d.members, devices: await addFingerprints(d.devices),firstContact:d.firstContact===true };
}
export function revokeDevice(id: string,password:string) {
  return api("crypto/devices/" + encodeURIComponent(id) + "/revoke", {
    confirm: true,password,
  });
}
export function renameDevice(id:string,label:string){return api("crypto/devices/"+encodeURIComponent(id)+"/rename",{label});}
export function isTrusted(d: Device, local: LocalDevice | null, pins: Pins, allowFirstContact=false) {
  if(!validAccountId(d.userId)||!validDeviceId(d.id))return false;
  const own=local?.id===d.id&&local.ownerId===d.userId;
  const pin=pins[d.id];
  const match=own?local.fingerprint:pin?.peerUserId===d.userId&&
    pin.mode!=="blocked"&&(pin.mode!=="first-contact"||allowFirstContact)?pin.fingerprint:undefined;
  return typeof match==="string"&&normalizeFingerprint(match)===normalizeFingerprint(d.fingerprint);
}
export function independentlyVerified(d:Device,local:LocalDevice|null,pins:Pins){
  return isTrusted(d,local,pins,false);
}
// Default automatic trust is provisional, not independently verified.
// Pin new active device IDs, including one's own additional browsers, in
// a transaction. No existing pin (including blocked/unbound legacy pins)
// may be overwritten automatically, even when other devices are enrolled.
// Strict rooms never use provisional pins. A substituted directory can
// introduce an unseen key; users wanting stronger authenticity use strict
// verification. This is not a key-transparency protocol.
export async function trustFirstContacts(account:string,local:LocalDevice|null,d:Directory):Promise<Pins>{
  if(!d.firstContact||!local||local.ownerId!==account)return readPins(account);
  const members=new Set(d.members.map(m=>m.id));
  const allIds=new Set(d.devices.map(k=>k.id));
  const activeFingerprints=d.devices.filter(k=>k.active).map(k=>normalizeFingerprint(k.fingerprint));
  const self=d.devices.find(k=>k.active&&k.id===local.id&&k.userId===account&&isTrusted(k,local,{}));
  if(!self||members.size!==d.members.length||allIds.size!==d.devices.length||
    new Set(activeFingerprints).size!==activeFingerprints.length||!members.has(account)||d.members.length<2||d.members.some(m=>!validAccountId(m.id))||
    d.devices.some(k=>!validDeviceId(k.id)||!validAccountId(k.userId)||!(/^[a-f0-9]{64}$/.test(normalizeFingerprint(k.fingerprint)))||
      (k.active&&(!members.has(k.userId)||k.revokedAt!==0))))return readPins(account);
  const candidates=d.devices.filter(k=>k.active&&k.id!==local.id);
  const db=await dbOpen();
  try{
    await new Promise<void>((resolve,reject)=>{
      const tx=db.transaction("pins","readwrite"),s=tx.objectStore("pins");
      const get=s.getAll(IDBKeyRange.bound([account,""],[account,"\uffff"]));
      get.onsuccess=()=>{
        const rows=get.result as {deviceId:string;peerUserId?:string;fingerprint:string;mode?:DevicePin["mode"]}[];
        const known=new Set(rows.map(r=>r.deviceId));
        const byId=new Map(rows.map(r=>[r.deviceId,r]));
        // Do not expand a roster that contains a known conflicting key or
        // an explicitly forgotten device. Identity recovery remains explicit.
        if(candidates.some(k=>{
          const pin=byId.get(k.id);
          return (pin&&(pin.peerUserId!==k.userId||pin.mode==="blocked"||normalizeFingerprint(pin.fingerprint)!==normalizeFingerprint(k.fingerprint)))||
            rows.some(r=>r.deviceId!==k.id&&normalizeFingerprint(r.fingerprint)===normalizeFingerprint(k.fingerprint));
        }))return;
        for(const device of candidates){
          if(known.has(device.id))continue;
          s.add({userId:account,deviceId:device.id,peerUserId:device.userId,fingerprint:device.fingerprint,mode:"first-contact"});
        }
      };
      tx.oncomplete=()=>resolve();
      tx.onerror=tx.onabort=()=>reject(new Error("crypto_storage_unavailable"));
    });
  }finally{db.close();}
  return readPins(account);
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
  const dir = await chatDirectory(chat);
  // Re-read durable trust, including changes made in other tabs. No
  // ciphertext is sealed for a changed or blocked pinned key.
  pins = await trustFirstContacts(account,local,dir);
  const active = dir.devices.filter((d) => d.active);
  const memberIds=new Set(dir.members.map(m=>m.id));
  const deviceIds=new Set(active.map(d=>d.id));
  if (
    local.ownerId!==account ||
    memberIds.size!==dir.members.length ||
    deviceIds.size!==active.length ||
    active.length>200 ||
    dir.members.some(m=>!validAccountId(m.id)) ||
    active.some(d=>!validDeviceId(d.id)||!memberIds.has(d.userId)) ||
    dir.members.length < 2 ||
    dir.members.some((m) => !active.some((d) => d.userId === m.id)) ||
    !active.some(
      (d) =>
        d.id === local.id && d.userId === account && isTrusted(d, local, pins,dir.firstContact),
    )
  )
    throw new Error("device_roster_changed");
  if (active.some((d) => !isTrusted(d, local, pins,dir.firstContact)))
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
    // Optional signed extension in v1: legacy clients ignore this additional
    // field, upgraded receivers bind the historical envelope's exact kids
    // and local identity. Never compare to a changed current group roster.
    audience: active.map(d=>({deviceId:d.id,userId:d.userId,fingerprint:normalizeFingerprint(d.fingerprint)}))
      .sort((a,b)=>a.deviceId<b.deviceId?-1:a.deviceId>b.deviceId?1:0),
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
type Audience = {deviceId:string;userId:string;fingerprint:string};
function validAudience(value:unknown,ids:string[],local:LocalDevice,device:Device,meta:SecureMetadata):boolean{
  if(!Array.isArray(value)||value.length!==ids.length||value.length<1||value.length>200)return false;
  const audience=value as Audience[];
  if(audience.some((d,i)=>!d||typeof d!=="object"||Object.keys(d).length!==3||
    !validDeviceId(d.deviceId)||d.deviceId!==ids[i]||!validAccountId(d.userId)||
    typeof d.fingerprint!=="string"||!/^[a-f0-9]{64}$/.test(d.fingerprint)))return false;
  const self=audience.find(d=>d.deviceId===local.id),sender=audience.find(d=>d.deviceId===device.id);
  return !!self&&self.userId===local.ownerId&&self.fingerprint===normalizeFingerprint(local.fingerprint)&&
    !!sender&&sender.userId===meta.senderId&&sender.fingerprint===normalizeFingerprint(device.fingerprint);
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
  allowFirstContact=false,
): Promise<ClearMessage> {
  if (
    !isTrusted(device, local, await readPins(local.ownerId),allowFirstContact) ||
    device.id !== meta.senderDeviceId ||
    device.userId !== meta.senderId
  )
    throw new Error("unverified_sender");
  const path = "chats/" + encodeURIComponent(chat) + "/encrypted/" + meta.id;
  const envelope = meta.encryptedBytes && meta.encryptedBytes>96*1024
    ? JSON.parse(td.decode(await fetchResumableBytes("/api/v1/"+path,meta.encryptedBytes,signal,progress,transfer))) as GeneralJWE
    : await fetchEncryptedJSON<GeneralJWE>("/api/v1/"+path,signal);
  if(!Array.isArray(envelope.recipients)||envelope.recipients.length<1||envelope.recipients.length>200)
    throw new Error("crypto_invalid");
  const ids=envelope.recipients.map(r=>r?.header?.kid);
  if(ids.some(id=>!validDeviceId(id))||new Set(ids).size!==ids.length)throw new Error("crypto_invalid");
  const canonicalIds=(ids as string[]).slice().sort();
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
    (p.audience!==undefined&&!validAudience(p.audience,canonicalIds,local,device,meta)) ||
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
