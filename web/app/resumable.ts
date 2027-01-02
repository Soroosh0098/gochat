"use client";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex } from "@noble/hashes/utils.js";
const CHUNK = 512 * 1024;
type UploadProgress = { received: number; complete?: boolean };
async function request<T>(url: string, body: Blob | string | undefined, signal: AbortSignal): Promise<T> {
  const local = new AbortController();
  const abort = () => local.abort();
  if (signal.aborted) throw new Error("cancelled");
  signal.addEventListener("abort", abort, { once: true });
  const timer = setTimeout(abort, 60_000);
  try {
    const res = await fetch(url, {
      method: "POST", cache: "no-store", credentials: "same-origin", signal: local.signal,
      headers: { "Content-Type": typeof body === "string" ? "application/json" : "application/octet-stream" },
      body,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || (res.status >= 500 ? "serverDown" : "error"));
    return data as T;
  } catch (e) {
    if (signal.aborted) throw new Error("cancelled");
    if (e instanceof TypeError || local.signal.aborted) throw new Error("serverDown");
    throw e;
  } finally { clearTimeout(timer); signal.removeEventListener("abort", abort); }
}
function endpoint(chat: string, clientId: string) {
  return "/api/v1/chats/" + encodeURIComponent(chat) + "/uploads/" + encodeURIComponent(clientId) + "/";
}
export function multipartPayload(fields: {clientId: string;body: string;replyTo?: number;kind?: "file"|"voice";file: File;forwarded?:boolean}) {
  // Stable bytes across reload and finally retries; random client identifier is the boundary.
  const boundary = "gochat-" + fields.clientId;
  const line = (key: string, value: string) =>
    "--" + boundary + "\r\nContent-Disposition: form-data; name=\"" + key + "\"\r\n\r\n" + value + "\r\n";
  const name = fields.file.name.replace(/[\r\n"\\]/g, "_") || "file";
  return new Blob([
    line("body",fields.body), line("clientId",fields.clientId), line("kind",fields.kind || "file"),
    ...(fields.replyTo ? [line("replyTo",String(fields.replyTo))] : []),
 ...(fields.forwarded ? [line("forwarded","true")] : []),
    "--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + name + "\"\r\nContent-Type: application/octet-stream\r\n\r\n",
    fields.file, "\r\n--" + boundary + "--\r\n",
  ]);
}
export async function uploadResumable<T>(chat: string, clientId: string, kind: "files"|"encrypted", payload: Blob, progress: (n:number)=>void, signal: AbortSignal): Promise<T> {
  const base = endpoint(chat,clientId);
  const digest = bytesToHex(sha256(new Uint8Array(await payload.arrayBuffer())));
  let {received,complete} = await request<UploadProgress>(base+"start",JSON.stringify({kind,total:payload.size,digest}),signal);
  if (!Number.isSafeInteger(received)||received<0||received>payload.size) throw new Error("error");
  progress(Math.floor(received/payload.size*100));
  if (!complete) {
    while (received < payload.size) {
      const end=Math.min(payload.size,received+CHUNK);
      const next = await request<UploadProgress>(base+"part?offset="+received,payload.slice(received,end),signal);
      if (!Number.isSafeInteger(next.received)||next.received<end||next.received>payload.size) throw new Error("error");
      received=next.received; progress(Math.floor(received/payload.size*100));
    }
  }
  return request<T>(base+"finish",undefined,signal);
}
export function cancelResumable(chat: string, clientId: string) {
  return request(endpoint(chat,clientId)+"cancel",undefined,new AbortController().signal);
}
