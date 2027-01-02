import type { EncryptedInput } from "./crypto-client";
export type Pending = {
  chat: string;
  clientId: string;
  body: string;
  replyTo?: number;
  file?: File;
  kind?: "file" | "voice";
  encrypted?: EncryptedInput;
  forwarded?: boolean;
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

// Read-modify-write inside a single database transaction. Independent tabs can
// add or acknowledge messages without overwriting each other's pending queue.
function changeLocal(id: string, change: (previous: LocalState) => LocalState): Promise<void> {
  return run(async () => {
    const db=await open();
    try {
      await new Promise<void>((resolve,reject)=>{
        const tx=db.transaction(STORE,"readwrite"), store=tx.objectStore(STORE), get=store.get(id);
        get.onsuccess=()=>{store.put(change(get.result || {drafts:{},pending:[]}),id);};
        get.onerror=()=>reject(get.error);
        tx.oncomplete=()=>resolve();tx.onerror=()=>reject(tx.error);tx.onabort=()=>reject(tx.error);
      });
    } finally {db.close();}
  });
}
export function saveDrafts(id:string, drafts:Record<string,string>) {
  return changeLocal(id,previous=>({...previous,drafts}));
}
export function queueMessage(id:string, item:Pending, drafts:Record<string,string>) {
  return changeLocal(id,previous=>({drafts,pending:previous.pending.some(p=>p.clientId===item.clientId)?previous.pending:[...previous.pending,item]}));
}
export function acknowledgeMessage(id:string,clientId:string) {
  return changeLocal(id,previous=>({...previous,pending:previous.pending.filter(p=>p.clientId!==clientId)}));
}
export function clearPendingChat(id:string,chat:string) {
  return changeLocal(id,previous=>({...previous,pending:previous.pending.filter(p=>p.chat!==chat)}));
}

// Replace a pre-upgrade clear-text outbox item atomically with sealed content.
// A concurrent tab may already have sealed it or acknowledged/discarded it:
// reuse the stored ciphertext and never recreate a missing item.
export async function upgradePendingEncryption(id:string,item:Pending):Promise<Pending|null>{
  if(!item.encrypted||item.body||item.file)throw new Error("encryption_required");
  let result:Pending|null=null;
  await changeLocal(id,previous=>{
    const current=previous.pending.find(p=>p.clientId===item.clientId&&p.chat===item.chat);
    if(!current)return previous;
    result=current.encrypted?current:item;
    return {...previous,pending:previous.pending.map(p=>p.clientId===item.clientId&&p.chat===item.chat?result!:p)};
  });
  return result;
}
