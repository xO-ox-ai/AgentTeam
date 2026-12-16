import { language, tr } from "./i18n.js";
import { deliveryFor } from "./collaboration-review.js";

const t = key => tr("ops." + key);
const number = n => n.toLocaleString(language);
const asTime = value => Date.parse(value || "") || 0;
const lanes = ["todo","doing","stuck","review","done"];
const blocks = new Set(["failed","unknown","blocked","canceled"]);
const eligible = r => r.office && !r.visiting && !r.loan;
const phaseFor = (room,i) => room.history?.[i] || (i===(room.history?.length || 0) ? room : null);
const person = (room,id) => room.role_profiles?.[id]?.name || "—";
const seconds = ms => ms<1000 ? t("relativeStart") : ms<60000 ? Math.round(ms/1000)+t("seconds") :
  ms<3600000 ? (ms/60000).toFixed(1)+t("minutesUnit") : (ms/3600000).toFixed(1)+t("hours");
const numeric = (n,covered=true) => covered?number(n):"—";

export function boardRows(rooms) {
  const board=[];
  for (const room of rooms) {
    if(!eligible(room))continue;
    const base={title:room.title,room:room.id};
    const {messages=[],cards=[],members=[]}=room.office;
    const dispatched=new Map(), calls=new Map(), transferred=new Set();
    messages.forEach((m,i)=>{
      if(m.canceled)return;
      if(m.meeting?.kind==="claim")calls.set(m.assignment?.card,{m,phase:phaseFor(room,i)});
      if(m.assignment?.source)transferred.add(m.assignment.source+"/"+m.assignment.from);
    });
    for(const card of cards){
      if(card.request){dispatched.set(card.request,card);continue;}
      const call=calls.get(card.id);
      const current=call?.m.assignment.revision===card.revision?call:null;
      const collecting=!!current && !current.m.finished_at && !["completed","failed","canceled"].includes(current.phase?.status);
      const volunteers=current?.phase?.status==="completed" ? current.phase.tasks.filter(j=>j.status==="completed"&&j.office_choice==="volunteer"&&members.includes(j.profile_id)) : [];
      const missing=card.owner && !members.includes(card.owner);
      const lane=card.archived?"done":missing||collecting&&current.phase?.status==="unknown"?"stuck":collecting?"doing":"todo";
      board.push({...base,lane,cardID:card.id,archived:card.archived,due:card.due,at:asTime(card.created),text:card.text,
        who:card.owner?person(room,card.owner):t("openSeat"),note:card.archived?t("archived"):missing?t("left"):collecting?t("collecting"):"",
        claim:!card.owner&&!collecting,collecting,volunteers,key:current?.m.request_id});
    }
    messages.forEach((m,i)=>{
      const phase=phaseFor(room,i), status=m.canceled?"canceled":phase?.status;
      const card=dispatched.get(m.request_id);
      if(m.meeting?.kind==="claim")return;
      const tasks=phase?.tasks||[], jobs=tasks.filter(j=>!j.office_from && !j.office_response);
      const delivery=deliveryFor(m,phase);
      const review=delivery?.status==="pending" && !!(m.criteria?.length || m.review);
      const blocked=blocks.has(status)||phase?.coordinator_status==="approval"||tasks.some(j=>blocks.has(j.status)||j.status==="approval");
      const couldHire=!!m.suggestions?.length && i===messages.length-1;
      const done=jobs.filter(j=>j.status==="completed").length;
      const assigned=jobs.map(j=>j.title).join(" · ") || (m.mentions||[]).map(id=>person(room,id)).join(" · ") || person(room,"coordinator");
      const transfer=!m.meeting && !m.canceled && ["completed","failed","canceled"].includes(status)
        ? jobs.filter(j=>!j.office_guest && !transferred.has(m.request_id+"/"+j.profile_id)) : [];
      const handed=jobs.length>0 && jobs.every(j=>transferred.has(m.request_id+"/"+j.profile_id));
      const lane=handed && !review || m.canceled ? "done" : !status?"todo":blocked||couldHire?"stuck":status!=="completed"?"doing":review?"review":"done";
      const note=handed ? t("transferred") : m.meeting ? t(m.meeting.kind) : couldHire ? tr("desk.hire") :
        !status?tr("office.queued"):m.review?.status==="returned"?tr("office.returned"):m.assignment?.from?t("transfer"):
        jobs.length ? done+"/"+jobs.length : "";
      board.push({...base,lane,at:asTime(m.sent_at),key:m.request_id,request:m.request_id,text:m.text,who:assigned,
        note,due:card?.due,transfer,status,review,issue:phase?.error || jobs.find(j=>j.error)?.error});
    });
  }
  return board.sort((a,b)=>(a.due||"9999").localeCompare(b.due||"9999") || b.at-a.at);
}

// Utilization means union of observed dispatch intervals on a PC, so two
// simultaneous workers cannot produce 200%. It is not processor/GPU load.
export function mergeBusy(intervals) {
  let end=0,ms=0;
  for (const [a,b] of intervals.slice().sort((x,y)=>x[0]-y[0])){
    ms+=Math.max(0,b-Math.max(end,a));end=Math.max(end,b);
  }
  return ms;
}

export function officeReport(rooms,days=7,until) {
  const all=rooms.filter(eligible);
  const now=until || Math.max(0,...all.map(r=>asTime(r.office.server_time))) || Date.now();
  const from=now-days*86400000;
  const staff=new Map(),machines=new Map();
  let delivered=0,accepted=0,returned=0,waiting=0,dispatches=0,measured=0,tokens=0,completed=0,totalMS=0,failed=0,meetings=0,rounds=0;
  for(const room of all){
    const start=Math.max(from,asTime(room.created_at));
    const employee=id=>{
      const key=room.id+"/"+id;
      if(!staff.has(key))staff.set(key,{name:person(room,id),room:room.title,done:0,back:0,turns:0,tokens:0});
      return staff.get(key);
    };
    (room.office.messages||[]).forEach((m,i)=>{
      const phase=phaseFor(room,i);
      if (!phase||m.canceled)return;
      const sent=asTime(m.sent_at),end=asTime(m.finished_at||phase.completed_at);
      for(const meter of m.meters||[]){
        const a=asTime(meter.start),b=asTime(meter.end);
        if(a>now || !a || (b&&b<start))continue;
        const counted=a>=start;
        if(counted) {
          dispatches++;
          const e=employee(meter.member);
          e.turns++;
          if (meter.tokens>0){ measured++;tokens+=meter.tokens;e.tokens+=meter.tokens; }
        }
        if(meter.uncertain)continue;
        const live=!b && ["running","planning","summarizing","canceling"].includes(phase.status);
        if(!b&&!live)continue;
        const id=meter.device;
        if (!machines.has(id)) machines.set(id,[]);
        machines.get(id).push([Math.max(start,a),Math.min(now,b||now)]);
      }
      if(end<start || end>now) return;
      if (m.meeting){if(m.meeting.kind!=="claim" && phase.status==="completed") meetings++; return;}
      if(phase.status==="failed")failed++;
      const delivery=deliveryFor(m,phase);
      if(!delivery)return;
      delivered++;
      if(end>=sent && sent){totalMS+=end-sent;completed++;}
      if(delivery.status==="accepted")accepted++;
      if(delivery.status==="returned")returned++;
      if(delivery.status==="pending" && (m.review || m.criteria?.length))waiting++;
      if(m.rework_revision!=null)rounds++;
      for(const job of delivery.jobs){
        const e=employee(job.profile_id);
        e.done++;
        if (delivery.status==="returned" && room.office.messages.find(next=>next.request_id===m.review?.next_id)?.mentions?.includes(job.profile_id)) e.back++;
      }
    });
  }
  const devices=[...machines].map(([id,intervals])=>{
    const ms=mergeBusy(intervals);
    return {id,ms,percent:100*ms/(now-from)};
  }).sort((a,b)=>b.ms-a.ms);
  return {delivered,accepted,returned,waiting,failed,meetings,dispatches,measured,tokens,rounds,mean:completed?totalMS/completed:null,
    staff:[...staff.values()].sort((a,b)=>b.turns-a.turns||b.done-a.done),devices};
}

export function boardMarkup(rows,esc,statuses,selected,max,archived) {
  const groups=lanes.map(lane=>rows.map((r,i)=>({...r,i})).filter(r=>r.lane===lane && (!r.archived||archived)));
  selected ||= lanes[groups.findIndex(group=>group.length)] || "todo";
  function card(item) {
    const action=(type,text,choice="")=>`<button type="button" class="text-button" data-board-action="${type}" data-row="${item.i}" data-choice="${esc(choice)}">${esc(text)}</button>`;
    const ready=item.cardID&&!item.archived&&!item.collecting;
    const due=item.due?`<time class="${item.lane!=="done"&&Date.now()>new Date(item.due+"T23:59:59").getTime()?"late":""}">${esc(item.due)}</time>`:"";
    const state=[item.note,statuses.get(item.status)].filter(Boolean).join(" · ");
    return `<article class="board-card">
      <header><strong>${esc(item.title)}</strong>${due}</header>
      <p>${esc(item.text.slice(0,350))}</p>
      <div>${esc(item.who)}</div>
      ${state?`<small>${esc(state)}</small>`:""}
      ${item.issue?`<small class="late">${esc(item.issue.slice(0,130))}</small>`:""}
      <footer>
        ${item.cardID&&!item.collecting?action("editTask",item.archived?t("restore"):t("editTask")):""}
        ${ready?action("assign",t("assign")):""}
        ${ready&&item.claim?action("claim",t("claim")):""}
        ${ready?item.volunteers.map(v=>action("assign","✓ "+v.title,v.profile_id)).join(""):""}
        ${item.key?action(item.review?"review":"jump",item.review?tr("office.quickCriteria"):tr("desk.open")):""}
        ${(item.transfer||[]).map(job=>action("transfer",(item.transfer.length>1?job.title+" · ":"")+t("transfer"),job.profile_id)).join("")}
      </footer></article>`;
  }
  return `<div class="board-tools"><button type="button" class="primary" data-new-task>＋ ${t("newTask")}</button>
    <button type="button" class="text-button" data-archives aria-pressed="${archived}">${archived?"✓ ":""}${t("archived")}</button>
    <button type="button" class="text-button" data-open-library>▥ ${t("libraryShort")}</button></div>
    <div class="board-switch">${lanes.map((lane,i)=>`<button type="button" data-lane="${lane}" aria-pressed="${selected===lane}">${t(lane)}<b>${groups[i].length}</b></button>`).join("")}</div>
    <div class="board-columns">${groups.map((group,i)=>`<section data-stage="${lanes[i]}" class="${lanes[i]===selected?"selected":""}">
    <h3>${t(lanes[i])} <span>${group.length}</span></h3>
    ${group.slice(0,max).map(card).join("") || `<p class="board-clear">${t("noCards")}</p>`}
    ${group.length>max?`<button type="button" class="secondary" data-more-items>${tr("desk.more")} (${group.length-max})</button>`:""}
    </section>`).join("")}</div>`;
}

export function reportMarkup(rooms,days,deviceFor,esc) {
  const x=officeReport(rooms,days);
  const q=x.accepted+x.returned;
  const stats=[
    ["deliveries",number(x.delivered)],["avg",x.mean==null?"—":seconds(x.mean)],
    ["passed",q?Math.round(100*x.accepted/q)+"%":"—"],["returned",number(x.returned)],
    ["tokens",numeric(x.tokens,x.measured)],["calls",number(x.dispatches)]
  ];
  return `<div class="ops-period">${[1,7,30].map(n=>`<button type="button" class="text-button" data-days="${n}" aria-pressed="${n===days}">${t("period"+n)}</button>`).join("")}</div>
    <div class="stats-grid">${stats.map(([label,n])=>`<div><span>${t(label)}</span><b>${n}</b></div>`).join("")}</div>
    <div class="stats-meta">${[["accepted",x.accepted],["pendingReview",x.waiting],["failed",x.failed],["meetings",x.meetings],["reworks",x.rounds]].map(([k,n])=>t(k)+" "+n).join(" · ")}</div>
    <p class="ops-hint">${t("coverage")} ${x.measured}/${x.dispatches} · ${t("definitions")}</p>
    <section class="stats-block"><h3>${t("staff")}</h3>
    ${x.staff.length?`<div class="ops-staff"><b>${t("person")}</b><span>${t("calls")}</span><span>${t("deliveries")}</span><span>${t("returned")}</span><span>Tokens</span></div>
      ${x.staff.map(a=>`<div class="ops-staff"><div><strong>${esc(a.name)}</strong><small>${esc(a.room)}</small></div><span>${a.turns}</span><span>${a.done}</span><span>${a.back}</span><span>${numeric(a.tokens,a.tokens>0)}</span></div>`).join("")}`:`<p class="ops-hint">${t("noData")}</p>`}
    </section>
    <section class="stats-block"><h3>${t("machines")}</h3>
      ${x.devices.map(d=>`<div class="ops-machine"><div><strong>${esc(deviceFor(d.id)?.name||d.id)}</strong><span>${seconds(d.ms)} · ${d.percent>0&&d.percent<.01?"&lt;0.01":d.percent.toFixed(2)}%</span></div>
      <progress value="${d.percent}" max="100"></progress></div>`).join("")}
      <p class="ops-hint">${x.devices.length?t("utilization"):t("noData")}</p>
    </section>`;
}
