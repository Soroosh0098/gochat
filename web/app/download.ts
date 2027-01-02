"use client";

// Partial authenticated data lives only in this object (tab memory). A chat
// switch/unmount or logout drops it; no IndexedDB/service worker persistence.
export class ResumableDownload {
  private chunks: Uint8Array<ArrayBuffer>[] = [];
  private received = 0;
  private etag = "";
  private running = false;
  constructor(private url: string, private size: number) {
    if (!Number.isSafeInteger(size) || size < 1 || size > 16 * 1024 * 1024)
      throw Error("invalid_download");
    if (!url.startsWith("/api/v1/chats/")) throw Error("invalid_download");
  }
  get offset() { return this.received; }
  private reset() { this.chunks = []; this.received = 0; this.etag = ""; }
  release() { this.reset(); }
  async run(signal?: AbortSignal, progress?: (n: number, total: number) => void): Promise<Blob> {
    if (this.running) throw Error("download_busy");
    this.running = true;
    try {
      if (signal?.aborted) throw new DOMException("Aborted","AbortError");
      if (this.received > 0 && !this.etag) this.reset();
      if (this.received === this.size) return new Blob(this.chunks);
      for(let segments=0;this.received<this.size;segments++){
        if(segments>=128)throw Error("download_interrupted");
        if(signal?.aborted)throw new DOMException("Aborted","AbortError");
        const offset = this.received;
        const headers = new Headers({ Range: "bytes="+offset+"-" });
        if(offset>0 && this.etag) headers.set("If-Range",this.etag);
        const response=await fetch(this.url,{credentials:"same-origin",cache:"no-store",headers,signal});
        if(!response.ok){
          if([401,403,404,410].includes(response.status)) this.reset();
          throw Error(response.status===401?"unauthorized":response.status===404||response.status===403?"not_found":"download_interrupted");
        }
        const tag=response.headers.get("etag")||"";
        let end=this.size-1;
        if(response.status===206){
          const range=/^bytes (\d+)-(\d+)\/(\d+)$/.exec(response.headers.get("content-range")||"");
          if(!range||Number(range[1])!==offset||Number(range[2])<offset||Number(range[2])>=this.size||Number(range[3])!==this.size||
             (offset>0&&this.etag!==tag)){
            this.reset();
            await response.body?.cancel().catch(()=>{});
            throw Error("download_changed");
          }
          end=Number(range[2]);
        } else if (response.status===200) {
          // If-Range mismatch or an older server: never append a full response.
          if(offset>0) this.reset();
        } else throw Error("download_interrupted");
        this.etag=tag;
        const length=response.headers.get("content-length");
        if(length!==null&&(!response.headers.get("content-encoding")||response.headers.get("content-encoding")==="identity")&&Number(length)!==end+1-this.received){
          this.reset();
          await response.body?.cancel().catch(()=>{});
          throw Error("download_changed");
        }
        progress?.(this.received,this.size);
        const reader=response.body?.getReader();
        const push=(chunk:Uint8Array)=>{
          if(this.received+chunk.byteLength>end+1){
            this.reset();
            throw Error("download_changed");
          }
          // Copy only the delivered bytes, not a possibly reused stream buffer.
          this.chunks.push(new Uint8Array(chunk));
          this.received+=chunk.byteLength;
          progress?.(this.received,this.size);
        };
        if(reader){
          try {
            for(;;){ const next=await reader.read();if(next.done)break;if(next.value?.length)push(next.value); }
          } catch(e){await reader.cancel().catch(()=>{});throw e;} finally {reader.releaseLock();}
        } else push(new Uint8Array(await response.arrayBuffer()));
        if(this.received!==end+1)throw Error("download_interrupted");
        if(this.received<this.size&&!this.etag){this.reset();throw Error("download_interrupted");}
      }
      return new Blob(this.chunks);
    } finally { this.running=false; }
  }
}

function pause(ms:number,signal?:AbortSignal):Promise<void>{
  return new Promise<void>((resolve,reject)=>{
    if(signal?.aborted){reject(new DOMException("Aborted","AbortError"));return;}
    const abort=()=>{clearTimeout(timer);reject(new DOMException("Aborted","AbortError"));};
    const timer=setTimeout(()=>{signal?.removeEventListener("abort",abort);resolve();},ms);
    signal?.addEventListener("abort",abort,{once:true});
  });
}

// Ciphertext reads may briefly contend for the server's bounded crypto slots
// across devices. Retry GET only (never a write or failed authentication),
// with a finite backoff; cancellation on room/account/trust change still wins.
export async function fetchEncryptedJSON<T>(url:string,signal?:AbortSignal):Promise<T>{
  for(let attempt=0;;attempt++){
    const response=await fetch(url,{credentials:"same-origin",cache:"no-store",signal});
    const data=await response.json().catch(()=>({error:"error"}));
    if(response.ok)return data as T;
    if(response.status!==429||attempt>=3||signal?.aborted)throw Error(data.error||"error");
    const header=response.headers.get("Retry-After");
    const seconds=header===null?0:Number(header);
    const minimum=Number.isFinite(seconds)?Math.max(0,seconds*1000):Math.max(0,Date.parse(header||"")-Date.now());
    if(Number.isFinite(minimum)&&minimum>8000)throw Error(data.error||"try_again");
    await pause(Math.max(500*2**attempt,Number.isFinite(minimum)?minimum:0)+Math.floor(Math.random()*250),signal);
  }
}

// Ciphertext downloads retry interrupted ranges in memory, then the existing
// JOSE verification/decryption checks the complete envelope before exposing it.
export async function fetchResumableBytes(url:string,size:number,signal?:AbortSignal,progress?:(n:number,total:number)=>void,existing?:ResumableDownload){
  const transfer=existing||new ResumableDownload(url,size);
  try{
    for(let i=0;;i++){
      try { const bytes=await (await transfer.run(signal,progress)).arrayBuffer();transfer.release();return bytes; }
      catch(e){
        if(signal?.aborted||i>=3||["not_found","unauthorized","invalid_download"].includes((e as Error).message))throw e;
        await pause(500*2**i,signal);
      }
    }
  }finally{if(!existing)transfer.release();}
}
export function saveDownload(blob:Blob,name:string){
  const url=URL.createObjectURL(blob);
  const a=document.createElement("a");
  a.href=url;a.download=name;a.style.display="none";
  document.body.append(a);a.click();a.remove();
  // Safari starts the browser download asynchronously.
  setTimeout(()=>URL.revokeObjectURL(url),30_000);
}
