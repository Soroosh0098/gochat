"use client";
import { ArrowUpRight, Check, Clock3, Users } from "lucide-react";
import "./game-invite.css";
import {GameArtIcon} from "./game-art";

export type GameInvitation = {
  roomId?: string;
  watchable?:boolean;
  kind: string;
  status: "invited" | "active" | "finished" | "cancelled";
  total: number;
  accepted: number;
  invited: boolean;
  myAccepted: boolean;
  players?: { name: string; accepted: boolean }[];
};

const names: Record<string, [string,string]> = {
  "tic-tac-toe": ["Tic-tac-toe","دوز"],
  "connect-four": ["Connect Four","چهار در یک ردیف"],
  backgammon: ["Backgammon","تخته‌نرد"],
  hokm: ["Hokm","حکم"],
  snakes: ["Snakes & ladders","مار و پله"],
  haft: ["Haft Khabis","هفت خبیث"],
  poker: ["Texas Hold'em","پوکر تگزاس هولدم"],
  "chess": ["Chess", "شطرنج"],
  "checkers": ["Checkers", "چکرز"],
  "battleship": ["Battleship", "نبرد دریایی"],
  "dots": ["Dots & Boxes", "نقطه و مربع"],
  "ludo": ["Ludo", "منچ"],
  "dominoes": ["Dominoes", "دومینو"],
  "mafia": ["Mafia", "مافیا"],
  "pictionary": ["Pictionary", "نقاشی و حدس"],
  "quiz": ["Quiz", "مسابقه دانستنی‌ها"],
  "scattergories": ["Scattergories", "اسم فامیل"],
  "texas-holdem": ["Texas Hold'em","پوکر تگزاس هولدم"],
};
const states = {
  invited: ["Waiting for players","در انتظار بازیکنان"],
  active: ["In progress","در حال بازی"],
  finished: ["Finished","پایان‌یافته"],
  cancelled: ["Cancelled","لغوشده"],
};
export function GameInviteCard({
  invitation: v, sender, lang, onOpen,
}: {
  invitation: GameInvitation;
  sender: string;
  lang: "fa" | "en";
  onOpen: (room: string)=>void;
}) {
  const fa=lang==="fa", ix=fa?1:0;
  const title=names[v.kind]?.[ix]||v.kind;
  const action=v.status==="invited"&&!v.myAccepted
    ? (fa?"مشاهده و پذیرش دعوت":"Review invitation")
    : (fa?"باز کردن بازی":"Open game");
  return <article className="game-invite-card" aria-label={fa?"دعوت بازی":"Game invitation"}>
    <header>
      <span className="game-invite-icon"><GameArtIcon kind={v.kind==="texas-holdem"?"poker":v.kind}/></span>
      <div>
        <small>{fa?"دعوت به بازی":"Game invitation"} · <span dir="auto">{sender}</span></small>
        <strong dir="auto">{title}</strong>
      </div>
    </header>
    <div className="game-invite-progress">
      <span className={"game-invite-state " + v.status}>{states[v.status]?.[ix]||v.status}</span>
      <span><Users size={15}/><b dir="ltr">{v.accepted}/{v.total}</b> {fa?"پذیرفته‌اند":"accepted"}</span>
    </div>
    {v.players && v.players.length>0 && <ul className="game-invite-players" aria-label={fa?"بازیکنان":"Players"}>
      {v.players.map((p,i)=><li key={i}>
        {p.accepted?<Check size={15} className="accepted"/>:<Clock3 size={15}/>}
        <span dir="auto">{p.name}</span>
        <small>{p.accepted?(fa?"پذیرفته":"Accepted"):(fa?"در انتظار":"Pending")}</small>
      </li>)}
    </ul>}
    {(v.invited||v.watchable) && v.roomId
      ? <button type="button" className="secondary game-invite-open" onClick={()=>onOpen(v.roomId!)}><ArrowUpRight size={17}/>{v.watchable&&!v.invited?(fa?"تماشای بازی":"Watch game"):action}</button>
      : <small className="muted">{fa?"این دعوت برای بازیکنان انتخاب‌شده است.":"This invitation is for selected players."}</small>}
    <small className="game-invite-disclosure">{fa?"اطلاعات دعوت بازی توسط سرور مدیریت می‌شود و رمزنگاری سرتاسری ندارد.":"Game invitation metadata is server-managed, not end-to-end encrypted."}</small>
  </article>
}
