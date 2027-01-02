"use client";
import "./round-games.css";
import {useEffect,useRef,useState} from "react";
import { Check, CheckCircle2, Clock3, Flag, HelpCircle, Send, Sparkles, Trophy, XCircle, LockKeyhole, ArrowRight, BookOpen, PencilLine } from "lucide-react";

type Lang="en"|"fa";
type Action={kind:string;from?:number;to?:number;card?:string;suit?:string};
type Props={view:any;seat:number;lang:Lang;busy:boolean;move:(a:Action)=>void;spectator?:boolean;names?:string[]};
type Text={en:string;fa:string};
type Common={phase:string;round:number;maxRounds:number;deadline:number;serverNow?:number;submitted:boolean[];scores:number[];ready:boolean[];legal?:Action[]};
type Scatter=Common&{letter:string;categories:string[];reviews:boolean[];own?:string[];answers?:string[][];roundScores?:number[][];rejections?:boolean[][];reviewVotes?:number[][]};
type Quiz=Common&{category:string;question:Text;options:Text[];ownChoice?:number;chosen?:number[];correct?:number;explanation?:Text;roundScores?:number[]};

const labels={
 en:{
  round:"Round",of:"of",score:"Score",player:"Player",you:"You",ready:"Ready",waiting:"Waiting",submitted:"Submitted",finished:"Final scores",spectating:"Watching live",
  submit:"Lock answers",answer:"Lock choice",next:"Ready for next round",advance:"Start next round",reveal:"Reveal answers",finalize:"Calculate points",
  expired:"Time's up",waitingServer:"Waiting for the server…",waitingPlayers:"Waiting for the other players",locked:"Your answers are locked. Other players cannot see them yet.",
  name:"First name",surname:"Surname",city:"City",country:"Country",food:"Food",animal:"Animal",object:"Object",
  writing:"Write in Persian",writeHint:"One word per category, starting with the letter shown. Blank answers are allowed.",
  typingHint:"Use Persian letters only; incorrect starting letters earn zero.",
  reviewTitle:"Review the round",reviewHint:"Flag words that do not fit their category. All answers are now public.",
  reviewRule:"A strict majority of other players rejects a disputed answer. In a two-player game, a single dispute cannot erase a word.",
  review:"Send review",reviewDone:"Your review is locked.",unique:"Unique: 10",duplicate:"Duplicate: 5",invalid:"Invalid: 0",
  blank:"No answer",rejected:"Rejected",wrongLetter:"Wrong starting letter",dispute:"Dispute answer",disputed:"Disputed",pendingReview:"Reviewing",
  scoreTitle:"Round points",scoreHint:"Only distinct valid answers earn 10 points. Identical accepted answers earn 5 each.",
  answerTitle:"Choose one option",answerHint:"Choose carefully, then lock it. Each correct answer earns 10 points.",
  selected:"Selected",correct:"Correct answer",wrong:"Incorrect",skipped:"Skipped",explanation:"Why?",
  science:"Science",math:"Mathematics",geography:"Geography",iran:"Iran",general:"General knowledge",
  choices:"Answer choices",answers:"Answers",unknown:"—",allReady:"Waiting for everyone to be ready"
 },
 fa:{
  round:"دور",of:"از",score:"امتیاز",player:"بازیکن",you:"شما",ready:"آماده",waiting:"منتظر",submitted:"ثبت شد",finished:"امتیاز نهایی",spectating:"تماشای زنده",
  submit:"ثبت نهایی پاسخ‌ها",answer:"ثبت انتخاب",next:"آماده برای دور بعد",advance:"شروع دور بعد",reveal:"نمایش پاسخ‌ها",finalize:"محاسبه امتیازها",
  expired:"زمان تمام شد",waitingServer:"در انتظار سرور…",waitingPlayers:"در انتظار سایر بازیکنان",locked:"پاسخ‌های شما ثبت شدند و هنوز برای دیگران قابل مشاهده نیستند.",
  name:"اسم",surname:"فامیل",city:"شهر",country:"کشور",food:"غذا",animal:"حیوان",object:"اشیا",
  writing:"اسم فامیل",writeHint:"برای هر دسته یک پاسخ فارسی با حرف مشخص‌شده بنویسید. پاسخ خالی مجاز است.",
  typingHint:"فقط حروف فارسی؛ پاسخ با حرف نامربوط امتیاز نمی‌گیرد.",
  reviewTitle:"بررسی پاسخ‌ها",reviewHint:"پاسخ‌های نامربوط به دسته را علامت بزنید. اکنون همه پاسخ‌ها قابل مشاهده‌اند.",
  reviewRule:"اکثریتِ بازیکنان دیگر می‌تواند پاسخ نامربوط را رد کند. در بازی دونفره، اعتراض یک نفر پاسخ را حذف نمی‌کند.",
  review:"ثبت نظر",reviewDone:"نظر شما ثبت شد.",unique:"یکتا: ۱۰",duplicate:"تکراری: ۵",invalid:"نامعتبر: ۰",
  blank:"بدون پاسخ",rejected:"رد شده",wrongLetter:"حرف شروع اشتباه",dispute:"اعتراض به پاسخ",disputed:"اعتراض‌شده",pendingReview:"در حال بررسی",
  scoreTitle:"امتیازهای دور",scoreHint:"پاسخ درست و یکتا ۱۰ امتیاز دارد و پاسخ‌های یکسان پذیرفته‌شده هر کدام ۵ امتیاز.",
  answerTitle:"یک گزینه انتخاب کنید",answerHint:"با دقت گزینه را انتخاب و ثبت کنید. هر پاسخ درست ۱۰ امتیاز دارد.",
  selected:"انتخاب‌شده",correct:"پاسخ درست",wrong:"نادرست",skipped:"بدون پاسخ",explanation:"چرا؟",
  science:"علوم",math:"ریاضی",geography:"جغرافیا",iran:"ایران",general:"دانستنی‌ها",
  choices:"گزینه‌ها",answers:"پاسخ‌ها",unknown:"—",allReady:"منتظر آماده‌شدن همه بازیکنان"
 }
} as const;
type Key=keyof typeof labels.en;
const tx=(lang:Lang,key:Key)=>labels[lang][key];
const digits=(n:number,lang:Lang)=>n.toLocaleString(lang==="fa"?"fa-IR":"en-US",{useGrouping:false});
const player=(i:number,props:Props)=>props.names?.[i]||`${tx(props.lang,"player")} ${digits(i+1,props.lang)}`;
const colors=["#6084f2","#20b38c","#df854b","#c471d9","#e26787","#54a9c5","#a5aa48","#aa89ee"];
const legal=(v:Common,k:string)=>Boolean(v.legal?.some(a=>a.kind===k));
function useRemaining(v:Common){
 const [left,setLeft]=useState(0);
 const start=useRef({key:"",clock:0,left:0});
 useEffect(()=>{
  if(!v.deadline){setLeft(0);return;}
  const key=`${v.round}:${v.phase}:${v.deadline}:${v.serverNow||0}`;
  if(start.current.key!==key)start.current={key,clock:performance.now(),left:Math.max(0,v.deadline-(v.serverNow||Date.now()))};
  const tick=()=>setLeft(Math.max(0,start.current.left-(performance.now()-start.current.clock)));
  tick();const id=setInterval(tick,200);return()=>clearInterval(id);
 },[v.round,v.phase,v.deadline,v.serverNow]);
 return left;
}
function RoundFrame({v,p,left,duration,title,subtitle,children}:{v:Common;p:Props;left:number;duration:number;title:string;subtitle?:string;children:React.ReactNode}){
 const {lang,spectator}=p;
 const highest=Math.max(0,...v.scores);
 const seconds=Math.ceil(left/1000);
 return <section className="round-game" dir={lang==="fa"?"rtl":"ltr"}>
  <header className="rg-header">
   <div><small className="rg-kicker"><Sparkles size={14}/>{tx(lang,"round")} {digits(v.round,lang)} {tx(lang,"of")} {digits(v.maxRounds,lang)}{spectator&&<> · {tx(lang,"spectating")}</>}</small><h2>{title}</h2>{subtitle&&<p>{subtitle}</p>}</div>
   {v.phase!=="finished"&&<div className={"rg-timer "+(seconds<=10?"rg-timer-alert":"")} role="timer" aria-label={`${seconds}s`}><Clock3 size={18}/><strong dir="ltr">{String(Math.floor(seconds/60)).padStart(2,"0")}:{String(seconds%60).padStart(2,"0")}</strong><progress className="rg-timer-progress" value={Math.min(duration,left/1000)} max={duration}/></div>}
  </header>
  <div className="rg-round-track" role="progressbar" aria-label={tx(lang,"round")} aria-valuenow={v.round} aria-valuemax={v.maxRounds} aria-valuemin={0}>
   {Array.from({length:v.maxRounds},(_,i)=><i key={i} className={i+1<v.round?"past":i+1===v.round?"current":""}/>)}
  </div>
  {children}
  <details className="rg-scores-panel" open={v.phase==="finished"?true:undefined}>
  <summary>{tx(lang,"score")}{p.seat>=0&&<b>{tx(lang,"you")}: {digits(v.scores[p.seat]||0,lang)}</b>}</summary>
  <div className="rg-scoreboard" aria-label={tx(lang,"score")}>{v.scores.map((score,i)=>{
   const lead=v.phase==="finished"&&score===highest;
   const pending=v.phase==="write"||v.phase==="answer"?v.submitted?.[i]:v.phase==="score"||v.phase==="reveal"?v.ready?.[i]:false;
   return <div key={i} className={"rg-player "+(lead?"rg-lead":"")+(i===p.seat?" rg-self":"")} style={{"--seat":colors[i%colors.length]} as React.CSSProperties}><span className="rg-avatar"><span>{digits(i+1,lang)}</span>{pending&&<Check size={12}/>}</span><span className="rg-player-name" dir="auto">{player(i,p)}{i===p.seat&&<small> · {tx(lang,"you")}</small>}</span><strong>{digits(score,lang)}{lead&&<Trophy size={13}/>}</strong></div>;
  })}</div></details>
 </section>;
}
function StageActions({v,p,left,timeout,primary,children}:{v:Common;p:Props;left:number;timeout?:string;primary?:React.ReactNode;children?:React.ReactNode}){
 if(p.spectator)return null;
 const lang=p.lang;const timed=timeout&&legal(v,timeout);
 return <div className="rg-actions" aria-live="polite">
  {timed?<button className="rg-primary" disabled={p.busy} onClick={()=>p.move({kind:timeout})}><ArrowRight size={18}/>{tx(lang,timeout as Key)}</button>:left<=0&&v.phase!=="finished"?<p className="rg-note">{tx(lang,"expired")} · {tx(lang,"waitingServer")}</p>:primary}
  {children}
 </div>;
}
function NextRound({v,p,left}:{v:Common;p:Props;left:number}){
 return <StageActions v={v} p={p} left={left} timeout="advance" primary={legal(v,"next")?<button className="rg-primary" disabled={p.busy} onClick={()=>p.move({kind:"next"})}>{tx(p.lang,"next")}<ArrowRight size={18}/></button>:<p className="rg-note"><CheckCircle2 size={17}/>{tx(p.lang,"allReady")}</p>}/>;
}

function norm(raw:string){
 return raw.replace(/[يى]/g,"ی").replace(/ك/g,"ک").replace(/[أإٱآ]/g,"ا").replace(/ؤ/g,"و").replace(/ئ/g,"ی").replace(/[ةۀە]/g,"ه").replace(/[ـً-ٰٟ‌‍\s]/g,"");
}
function inputOk(s:string){return /^[اآبپتثجچحخدذرزژسشصضطظعغفقکگلمنوهی]*$/.test(norm(s))&&!/[\n\r\t]/.test(s)&&Array.from(s).length<=45;}
function wordValid(s:string,letter:string){const key=norm(s);return key.length>=2&&key.startsWith(letter)&&inputOk(s);}
function categoryLabel(lang:Lang,key:string){return key in labels[lang]?tx(lang,key as Key):key;}

export function ScattergoriesBoard(props:Props){
 const p=props,v=p.view as Scatter,lang=p.lang,left=useRemaining(v);
 const [draft,setDraft]=useState<string[]>([]),[disputes,setDisputes]=useState<Set<number>>(()=>new Set());
 useEffect(()=>{setDraft(v.categories.map(()=>""));setDisputes(new Set());},[v.round]); // Preserve local typing across live updates.
 const answers=v.own||v.categories.map((_,i)=>draft[i]||"");
 const filled=answers.filter(a=>a.trim()).length,valid=answers.every(inputOk);
 const ownSubmitted=v.submitted[p.seat],reviewing=v.phase==="review",scoring=v.phase==="score"||v.phase==="finished";
 const writeAllowed=!p.spectator&&!ownSubmitted&&legal(v,"submit")&&left>0;
 const reviewAllowed=!p.spectator&&legal(v,"review")&&left>0;
 const subtitle=v.phase==="write"?tx(lang,"writeHint"):reviewing?tx(lang,"reviewHint"):tx(lang,"scoreHint");
 const header=v.phase==="write"?tx(lang,"writing"):reviewing?tx(lang,"reviewTitle"):v.phase==="finished"?tx(lang,"finished"):tx(lang,"scoreTitle");
 return <RoundFrame v={v} p={p} left={left} duration={v.phase==="write"?90:reviewing?45:20} title={header} subtitle={subtitle}>
  <div className="rg-letter-banner">
   <span className="rg-letter" lang="fa" dir="rtl">{v.letter}</span>
   <div><strong>{tx(lang,"unique")}</strong><small>{tx(lang,"duplicate")} · {tx(lang,"invalid")}</small>{v.phase==="write"&&!p.spectator&&<progress value={filled} max={v.categories.length} aria-label={tx(lang,"answers")}/>}</div>
  </div>
  {v.phase==="write"&&(!p.spectator?<><div className="rg-word-grid">{v.categories.map((cat,i)=>{
   const answer=answers[i],bad=answer&&!inputOk(answer),prefix=answer&&!bad&&!wordValid(answer,v.letter);
   return <label key={cat} className={"rg-word "+(bad||prefix?"rg-word-warning":"")}><span><PencilLine size={15}/>{categoryLabel(lang,cat)}{answer&&!bad&&!prefix&&<Check size={15}/>}</span><input lang="fa" dir="rtl" aria-label={categoryLabel(lang,cat)} value={answer} maxLength={45} disabled={!writeAllowed||p.busy} autoComplete="off" spellCheck={false} onChange={e=>setDraft(old=>v.categories.map((_,j)=>j===i?e.target.value:old[j]||""))}/>{prefix&&<small>{tx(lang,"wrongLetter")}</small>}</label>;
  })}</div>
  <StageActions v={v} p={p} left={left} timeout="reveal" primary={ownSubmitted?<p className="rg-note"><LockKeyhole size={17}/>{tx(lang,"locked")}</p>:<button className="rg-primary" disabled={!writeAllowed||!valid||p.busy} onClick={()=>p.move({kind:"submit",card:JSON.stringify(answers)})}><Send size={17}/>{tx(lang,"submit")}<span className="rg-badge">{digits(filled,lang)}/{digits(v.categories.length,lang)}</span></button>}>
   {!valid&&<p className="rg-note rg-error">{tx(lang,"typingHint")}</p>}
  </StageActions></>:<p className="rg-note"><LockKeyhole size={17}/>{tx(lang,"waitingPlayers")}</p>)}
  {(reviewing||scoring)&&v.answers&&<>
   {reviewing&&<p className="rg-notice"><Flag size={17}/>{tx(lang,"reviewRule")}</p>}
   <div className="rg-answer-grid">{v.answers.map((row,i)=><article key={i} className="rg-answer-card" style={{"--seat":colors[i%colors.length]} as React.CSSProperties}>
    <h3><span dir="auto">{player(i,p)}{i===p.seat&&<small> · {tx(lang,"you")}</small>}</span>{scoring?<strong>{digits((v.roundScores?.[i]||[]).reduce((a,b)=>a+b,0),lang)}</strong>:v.reviews[i]?<span className="rg-status"><Check size={15}/>{tx(lang,"submitted")}</span>:<small>{tx(lang,"pendingReview")}</small>}</h3>
    <ul>{v.categories.map((cat,j)=>{
     const answer=row[j],idx=i*v.categories.length+j,eligible=wordValid(answer,v.letter),marked=disputes.has(idx),rejected=v.rejections?.[i]?.[j],pts=v.roundScores?.[i]?.[j]||0;
     return <li key={cat} className={(marked?"rg-disputed ":"")+(!eligible||rejected?"rg-invalid":"")}>
      <span className="rg-category">{categoryLabel(lang,cat)}</span><b lang="fa" dir="auto">{answer||tx(lang,"blank")}</b>
      {scoring?<span className={"rg-points "+(pts===10?"rg-ten":pts===5?"rg-five":"")} title={rejected?tx(lang,"rejected"):(v.reviewVotes?.[i]?.[j]||0)>0?tx(lang,"disputed"):undefined}>{!!v.reviewVotes?.[i]?.[j]&&<><Flag size={13}/><small>{digits(v.reviewVotes[i][j],lang)}</small></>}+{digits(pts,lang)}</span>:reviewAllowed&&i!==p.seat&&eligible?<button className="rg-flag" disabled={p.busy} aria-pressed={marked} aria-label={`${tx(lang,"dispute")}: ${player(i,p)} ${categoryLabel(lang,cat)}`} onClick={()=>setDisputes(old=>{const next=new Set(old);marked?next.delete(idx):next.add(idx);return next;})}><Flag size={15}/><span>{marked?tx(lang,"disputed"):tx(lang,"dispute")}</span></button>:!eligible&&answer?<XCircle size={16}/>:null}
     </li>;
    })}</ul>
   </article>)}</div>
   {reviewing&&<StageActions v={v} p={p} left={left} timeout="finalize" primary={v.reviews[p.seat]?<p className="rg-note"><CheckCircle2 size={17}/>{tx(lang,"reviewDone")}</p>:<button className="rg-primary" disabled={!reviewAllowed||p.busy} onClick={()=>p.move({kind:"review",card:JSON.stringify([...disputes].sort((a,b)=>a-b))})}><Flag size={17}/>{tx(lang,"review")}<span className="rg-badge">{digits(disputes.size,lang)}</span></button>}/>}
   {v.phase==="score"&&<NextRound v={v} p={p} left={left}/>}
  </>}
 </RoundFrame>;
}

export function QuizBoard(props:Props){
 const p=props,v=p.view as Quiz,lang=p.lang,left=useRemaining(v);
 const [picked,setPicked]=useState<number|null>(null);
 useEffect(()=>setPicked(null),[v.round]);
 const reveal=v.phase!=="answer",chosen=v.ownChoice??picked;
 const canSelect=!p.spectator&&!v.submitted[p.seat]&&!reveal&&left>0&&legal(v,"answer");
 return <RoundFrame v={v} p={p} left={left} duration={reveal?20:30} title={v.phase==="finished"?tx(lang,"finished"):reveal?tx(lang,"correct"):tx(lang,"answerTitle")} subtitle={reveal?undefined:tx(lang,"answerHint")}>
  <div className="rg-question"><span><BookOpen size={16}/>{categoryLabel(lang,v.category)}</span><p dir="auto">{v.question[lang]}</p></div>
  <fieldset className="rg-options" aria-label={tx(lang,"choices")}>
   {v.options.map((option,i)=>{
     const correct=reveal&&v.correct===i,wrong=reveal&&v.chosen?.[p.seat]===i&&!correct;
     return <label key={i} className={`rg-option ${chosen===i?"rg-option-picked":""} ${correct?"rg-correct":wrong?"rg-wrong":""}`}>
      <input type="radio" name="quiz-choice" checked={chosen===i} disabled={!canSelect||p.busy} onChange={()=>setPicked(i)}/>
      <span className="rg-option-letter">{lang==="fa"?["الف","ب","ج","د"][i]:["A","B","C","D"][i]}</span><b dir="auto">{option[lang]}</b>
      {correct?<CheckCircle2 size={22}/>:wrong?<XCircle size={22}/>:chosen===i?<Check size={19}/>:<HelpCircle size={17}/>}
     </label>
   })}
  </fieldset>
  {!reveal&&!p.spectator&&<StageActions v={v} p={p} left={left} timeout="reveal" primary={v.submitted[p.seat]?<p className="rg-note"><LockKeyhole size={17}/>{tx(lang,"locked")}</p>:<button className="rg-primary" disabled={!canSelect||picked===null||p.busy} onClick={()=>{if(picked!==null)p.move({kind:"answer",to:picked});}}><Check size={18}/>{tx(lang,"answer")}</button>}/>}
  {reveal&&<>
   {v.explanation&&<div className="rg-explanation"><Sparkles size={22}/><div><b>{tx(lang,"explanation")}</b><p dir="auto">{v.explanation[lang]}</p></div></div>}
   <div className="rg-quiz-results">{v.chosen?.map((choice,i)=><div key={i} className={"rg-quiz-result "+(choice===v.correct?"rg-correct":"")}><span className="rg-result-mark">{choice===v.correct?<CheckCircle2 size={20}/>:<XCircle size={20}/>}</span><b dir="auto">{player(i,p)}</b><span dir="auto">{choice>=0?v.options[choice][lang]:tx(lang,"skipped")}</span><strong>+{digits(v.roundScores?.[i]||0,lang)}</strong></div>)}</div>
   {v.phase==="reveal"&&<NextRound v={v} p={p} left={left}/>}
  </>}
 </RoundFrame>;
}
