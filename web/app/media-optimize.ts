"use client";
const maxSource=24*1024*1024;
const magic=(a:Uint8Array,off:number,s:string)=>off+s.length<=a.length&&Array.from(s).every((c,i)=>a[off+i]===c.charCodeAt(0));
function hasAnimatedChunks(data:Uint8Array,png:boolean){
  const v=new DataView(data.buffer,data.byteOffset,data.byteLength);
  let p=png?8:12;
  while(p+8<=data.length){
    const type=p+(png?4:0);
    const n=v.getUint32(p+(png?0:4),!png);
    if(png&&magic(data,type,"acTL")||!png&&(magic(data,type,"ANIM")||magic(data,type,"ANMF")))return true;
    const next=p+(png?12+n:8+n+(n%2));
    if(next<=p||next>data.length)return true; // malformed: preserve bytes.
    p=next;
  }
  return false;
}
export function canOptimizeMedia(file:File,voice:boolean){
  return file.size>32768&&file.size<=maxSource&&(voice||/\.(jpe?g|png|webp)$/i.test(file.name)||["image/jpeg","image/png","image/webp"].includes(file.type));
}
function wavSmall(data:Uint8Array,file:File):File|null{
  const v=new DataView(data.buffer,data.byteOffset,data.byteLength);
  if(data.length<48||!magic(data,0,"RIFF")||!magic(data,8,"WAVE")||!magic(data,12,"fmt ")||
    v.getUint32(16,true)!==16||v.getUint16(20,true)!==1||v.getUint16(22,true)!==1||
    v.getUint32(24,true)!==24000||v.getUint16(34,true)!==16||!magic(data,36,"data")||
    v.getUint32(40,true)!==data.length-44||(data.length-44)%2!==0)return null;
  const n=Math.floor((data.length-44)/4);if(n<1)return null;
  const buf=new ArrayBuffer(44+n*2);
  new Uint8Array(buf).set(data.subarray(0,44));
  const out=new DataView(buf);
  out.setUint32(4,36+n*2,true);out.setUint32(24,12000,true);out.setUint32(28,24000,true);out.setUint32(40,n*2,true);
  for(let i=0;i<n;i++)out.setInt16(44+i*2,Math.round((v.getInt16(44+i*4,true)+v.getInt16(46+i*4,true))/2),true);
  return new File([buf],file.name,{type:"audio/wav",lastModified:file.lastModified});
}
export async function optimizeMedia(file:File,voice:boolean,low:boolean):Promise<File|null>{
  if(!canOptimizeMedia(file,voice))return null;
  try{
    const data=new Uint8Array(await file.arrayBuffer());if(voice)return wavSmall(data,file);
    const jpeg=data[0]===0xff&&data[1]===0xd8&&data[2]===0xff;
    const png=magic(data,0,"\x89PNG\r\n\x1a\n");
    const webp=magic(data,0,"RIFF")&&magic(data,8,"WEBP");
    if(!jpeg&&!png&&!webp||((png||webp)&&hasAnimatedChunks(data,png)))return null;
    const type=jpeg?"image/jpeg":png?"image/png":"image/webp";
    const source=new Blob([data],{type});
    let bitmap:ImageBitmap|undefined,image:HTMLImageElement|undefined,url="";
    try {
      if(typeof createImageBitmap==="function"){try{bitmap=await createImageBitmap(source);}catch{}}
      if(!bitmap){
        url=URL.createObjectURL(source);
        image=new Image();image.src=url;await image.decode();
      }
      const w=bitmap?.width||image?.naturalWidth||0,h=bitmap?.height||image?.naturalHeight||0;
      if(w<1||h<1||w*h>50_000_000)return null;
      const factor=Math.min(1,(low?1280:1920)/Math.max(w,h));
      const canvas=document.createElement("canvas");
      canvas.width=Math.max(1,Math.round(w*factor));canvas.height=Math.max(1,Math.round(h*factor));
      const ctx=canvas.getContext("2d");if(!ctx)return null;
      ctx.drawImage((bitmap||image)!,0,0,canvas.width,canvas.height);
      const target=jpeg?"image/jpeg":"image/webp";
      const blob=await new Promise<Blob|null>(resolve=>canvas.toBlob(resolve,target,low?0.68:0.8));
      canvas.width=canvas.height=1;
      if(!blob||blob.size>=file.size*0.95||!["image/jpeg","image/png","image/webp"].includes(blob.type))return null;
      const ext=blob.type==="image/jpeg"?"jpg":blob.type==="image/webp"?"webp":"png";
      const name=file.name.replace(/\.[^.]*$/,"")+"."+ext;
      return new File([blob],name,{type:blob.type,lastModified:file.lastModified});
    }finally{bitmap?.close();if(url)URL.revokeObjectURL(url);}
  }catch{return null;}
}
