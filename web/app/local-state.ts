import type { EncryptedInput } from "./crypto-client";
export type Pending = {
  chat: string;
  clientId: string;
  body: string;
  replyTo?: number;
  file?: File;
  kind?: "file" | "voice";
  encrypted?: EncryptedInput;
};
type LocalState = { drafts: Record<string, string>; pending: Pending[] };
const DB = "gochat-private-v1";
const STORE = "account";
let queue: Promise<unknown> = Promise.resolve();
function run<T>(fn: () => Promise<T>): Promise<T> {
  const task = queue.catch(() => {}).then(fn);
  queue = task.catch(() => {});
  return task;
}
function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1);
    req.onupgradeneeded = () => {
      req.result.createObjectStore(STORE);
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
    req.onblocked = () => reject(new Error("storage_unavailable"));
  });
}
export function loadLocal(id: string): Promise<LocalState> {
  return run(async () => {
    const db = await open();
    try {
      return await new Promise<LocalState>((resolve, reject) => {
        const tx = db.transaction(STORE, "readonly"),
          request = tx.objectStore(STORE).get(id);
        request.onsuccess = () =>
          resolve(request.result || { drafts: {}, pending: [] });
        request.onerror = () => reject(request.error);
      });
    } finally {
      db.close();
    }
  });
}
export function saveLocal(id: string, value: LocalState): Promise<void> {
  return run(async () => {
    const db = await open();
    try {
      await new Promise<void>((resolve, reject) => {
        const tx = db.transaction(STORE, "readwrite");
        tx.objectStore(STORE).put(value, id);
        tx.oncomplete = () => resolve();
        tx.onerror = () => reject(tx.error);
        tx.onabort = () => reject(tx.error);
      });
    } finally {
      db.close();
    }
  });
}
export function clearLocal(id: string): Promise<void> {
  return run(async () => {
    const db = await open();
    try {
      await new Promise<void>((resolve, reject) => {
        const tx = db.transaction(STORE, "readwrite");
        tx.objectStore(STORE).delete(id);
        tx.oncomplete = () => resolve();
        tx.onerror = () => reject(tx.error);
        tx.onabort = () => reject(tx.error);
      });
    } finally {
      db.close();
    }
  });
}
export function clearAllLocal(): Promise<void> {
  return run(async () => {
    const db = await open();
    try {
      await new Promise<void>((resolve, reject) => {
        const tx = db.transaction(STORE, "readwrite");
        tx.objectStore(STORE).clear();
        tx.oncomplete = () => resolve();
        tx.onerror = () => reject(tx.error);
        tx.onabort = () => reject(tx.error);
      });
    } finally {
      db.close();
    }
  });
}
