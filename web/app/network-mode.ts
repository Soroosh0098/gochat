"use client";
import {useEffect,useState} from "react";
export type BandwidthMode="auto"|"on"|"off";
type Hints=EventTarget&{saveData?:boolean;effectiveType?:string;rtt?:number;downlink?:number};
const key="gochat-bandwidth-v1";
export function useBandwidth(){
  const [mode,setMode]=useState<BandwidthMode>("auto");
  const [ready,setReady]=useState(false);
  const [hint,setHint]=useState(false);
  const [online,setOnline]=useState(true);
  useEffect(()=>{
    try{const saved=localStorage.getItem(key);if(saved==="auto"||saved==="on"||saved==="off")setMode(saved);}catch{}
    const conn=(navigator as Navigator&{connection?:Hints}).connection;
    const update=()=>{
      setOnline(navigator.onLine);
      setHint(Boolean(conn?.saveData||["slow-2g","2g","3g"].includes(conn?.effectiveType||"")||
        (typeof conn?.downlink==="number"&&conn.downlink>0&&conn.downlink<0.7)));
    };
    setReady(true);update();
    conn?.addEventListener("change",update);
    window.addEventListener("online",update);window.addEventListener("offline",update);
    return()=>{conn?.removeEventListener("change",update);window.removeEventListener("online",update);window.removeEventListener("offline",update);};
  },[]);
  useEffect(()=>{if(ready)try{localStorage.setItem(key,mode);}catch{}},[mode,ready]);
  return {mode,setMode,online,hint,ready};
}
