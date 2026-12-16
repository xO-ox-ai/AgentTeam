import { tr, language } from "./i18n.js";
import { requestID } from "./browser.js";
import { roomScope, seatScope, inScope, sameScope } from "./collaboration-scope.js";

const t = key => tr("ops." + key);
const date = new Intl.DateTimeFormat(language,{dateStyle:"medium"});
const stamp = value => date.format(new Date(value));
const internal = (room,scope) => room.office.members.filter(id=>id!=="coordinator" && !room.office.guests?.[id] && inScope(room,id,scope));
const titleFor = (room,id) => room.role_profiles[id]?.name || "—";
const nameFor = (room,id,esc) => esc(titleFor(room,id));
const byID = (room,id) => room.office.cards?.find(c=>c.id===id);
const wrapped = (kind,text) => `<span class="ops-chip" data-kind="${kind}">${text}</span>`;

export function tallyMeeting(m,phase) {
  if (m.meeting?.kind !== "vote") return null;
  const participants = new Set(m.meeting.participants);
  const results = {yes:0,no:0,abstain:0};
  for (const task of phase.tasks || []) {
    if (task.office_response && task.status === "completed" && Object.hasOwn(results,task.office_choice) && participants.delete(task.profile_id)) results[task.office_choice]++;
  }
  return {...results,unrecorded:participants.size};
}

const ballotLabels = tally => Object.entries(tally).map(([key,n])=>[key,t(key)+" "+n]);
function voteBadges(m,phase) {
  const tally=tallyMeeting(m,phase);
  if (!tally || !phase.tasks?.some(j=>j.office_response && j.status==="completed")) return "";
  return `<div class="ops-tally" aria-label="${t("votes")}">${ballotLabels(tally).map(([k,label])=>wrapped(k,label)).join("")}</div>`;
}

export function minutesMarkup(m,phase) {
  return `<b class="ops-minutes">${t("minutes")}</b>${voteBadges(m,phase)}`;
}

export function meetingNotes(room,m,phase) {
  if (!m.meeting) return phase.summary;
  const people=m.meeting.participants.map(id=>phase.tasks?.find(j=>j.profile_id===id)?.title||titleFor(room,id));
  const tally=tallyMeeting(m,phase);
  const start=new Intl.DateTimeFormat(language,{dateStyle:"medium",timeStyle:"short"}).format(new Date(m.sent_at));
  return [
    "# "+t("minutes")+" · "+room.title,
    t("agenda")+" · "+m.text,
    t("minuteTime")+" · "+start,
    t("present")+" · "+people.join(" / "),
    tally && t("votes")+" · "+ballotLabels(tally).map(([,label])=>label).join(" / "),
    phase.summary,
  ].filter(Boolean).join("\n\n");
}

export function meetingMarkup(room,m,phase,esc) {
  if (!m.meeting) return "";
  const {kind,participants} = m.meeting, jobs = phase?.tasks || [];
  const votes = phase && !phase.summary ? voteBadges(m,phase) : "";
  const names = participants.map(id=>jobs.find(j=>j.profile_id===id)?.title||titleFor(room,id)).join(" · ");
  const card = room.visiting ? null : byID(room,m.assignment?.card);
  const claims = kind==="claim" && card && !card.request && !card.archived && card.revision===m.assignment.revision && phase?.status==="completed" ?
    jobs.filter(j=>j.office_choice==="volunteer" && room.office.members.includes(j.profile_id)).map(j=>
      `<button type="button" class="secondary" data-assign-card="${esc(card.id)}" data-volunteer="${esc(j.profile_id)}">${t("assign")} · ${esc(j.title)}</button>`).join("") : "";
  const meta = phase?.status==="summarizing" ? t("summarizing") :
    phase?.status==="running" ? (jobs.some(j=>j.office_response && ["completed","running","approval"].includes(j.status)) ? t("round2") : t(kind==="claim"?"collecting":"round1")) : "";
  return `<section class="ops-meeting-info"><b>${t(kind)}</b><span>${esc(names)}</span>${meta ? `<small>${meta}…</small>` : ""}${votes}${claims}</section>`;
}

export function meetingLabel(m,task) {
  if (!m.meeting) return "";
  const second = task.office_response, isClaim = m.meeting.kind==="claim";
  const expects = isClaim || (second && m.meeting.kind==="vote");
  const valid=(isClaim?["volunteer","pass"]:["yes","no","abstain"]).includes(task.office_choice);
  const choice = task.status==="completed" && expects ? (valid?task.office_choice:isClaim?"unanswered":"unrecorded") : "";
  return `<small class="ops-round">${t(isClaim?"claim":second?"round2":"round1")} ${choice?wrapped(choice,t(choice)):""}</small>`;
}

export function handoverOptions(room,member) {
  const rows = [];
  const transferred = new Set(room.office.messages.filter(m=>m.assignment?.from===member&&!m.canceled).map(m=>m.assignment.source));
  room.office.messages.forEach((m,i)=>{
    const phase = room.history?.[i] || (i === (room.history?.length || 0) ? room : null);
    if (!phase || m.meeting || m.canceled || transferred.has(m.request_id) || !["completed","canceled","failed"].includes(phase.status)) return;
    const task = phase.tasks?.find(j=>j.profile_id===member && !j.office_guest && !j.office_from);
    if (!task) return;
    const files = (phase.deliverables || []).filter(f=>f.task_id===task.id && f.download_url).map(f=>f.name);
    rows.push({m,task,files});
  });
  return rows.reverse();
}

// Persist only an account-scoped archive key and read time, never file titles or text.
export function libraryActivity({load,display,now=Date.now}) {
  const readTimes=new Map();
  let current;
  const key=folder=>"agentteam.office.read.records."+folder;
  function seen(folder) {
    const memory=readTimes.get(folder)||0;
    try {return Math.max(memory,Number(localStorage.getItem(key(folder))) || 0);}
    catch {return memory;}
  }
  function paint() {
    const view=current?.view;
    display(!!view && view.latest_ms>seen(view.folder));
  }
  function sync(room,selected,available) {
    if (!room || room.visiting || room.loan) {
      if (current) { current=undefined; paint(); }
      return;
    }
    const scope=selected || roomScope(room);
    const id=JSON.stringify([room.id,scope.device_id,scope.project_id || ""]);
    if (current?.id!==id) {
      current={id,room:room.id,scope,next:0};
      paint();
    }
    const check=current;
    if (!available || check.pending || check.next>now()) return;
    check.pending=true;
    check.next=now()+45000;
    const revision=check.view;
    void load(room,scope).then(view=>{
      if (current!==check || check.view!==revision) return;
      check.view=view;
      paint();
    }).catch(()=>{}).finally(()=>{check.pending=false;});
  }
  return {
    sync,paint,
    readLibrary(room,scope,view) {
      if (!view?.folder || room.visiting || room.loan) return;
      if (Number.isFinite(view.latest_ms) && view.latest_ms>seen(view.folder)) {
        readTimes.set(view.folder,view.latest_ms);
        try {localStorage.setItem(key(view.folder),String(view.latest_ms));} catch { /* Session fallback. */ }
      }
      if (current?.room===room.id && sameScope(scope,current.scope)) {
        current.view={folder:view.folder,latest_ms:view.latest_ms};
      }
      paint();
    },
    reset(){current=undefined;readTimes.clear();paint();},
  };
}
export function mountOfficeOperations({getRoom,dialog,esc,save,scopeLabel,getDraft,deviceFor,refresh,api,hire,chooseLocation,toast,statuses,onMeeting,displayActivity}) {
  const activity=libraryActivity({
    display:displayActivity,
    load:(room,scope)=>api(libraryPath(room),{method:"POST",body:{action:"activity",scope}}),
  });
  function syncActivity() {
    const room=getRoom();
    const selected=room && getDraft()?.scope;
    const pc=room && deviceFor((selected || roomScope(room)).device_id);
    activity.sync(room,selected,!document.hidden && !!pc);
  }
  const close = form => form.closest("dialog")?.close();
  const warn = (form,text) => {form.querySelector("[role=alert]").textContent=text;};
  const offline = (room,id) => deviceFor(seatScope(room,id).device_id)?.online===false;
  const seatOptions = (room,ids,selected) => ids.map(id=>`<option value="${esc(id)}" ${id===selected?"selected":""}>${nameFor(room,id,esc)} · ${esc(scopeLabel(seatScope(room,id)))}${offline(room,id)?" · "+tr("office.offline"):""}</option>`).join("");
  const locationLabel = room => `<small>${t("room")} · ${esc(room.title)}</small>`;
  const info = s => `<p class="ops-hint">${s}</p>`;
  const back = (form,fn) => form.querySelector("[data-return]")?.addEventListener("click",fn);
  const returnTo = key => `<button type="button" class="text-button" data-return>← ${t(key)}</button>`;
  const invite = form => {
    form.querySelector("[data-add-staff]")?.addEventListener("click",()=>{ close(form);void hire(); });
  };
  function post(form,build,done) {
    const id=requestID();
    form.onsubmit=async event=>{
      event.preventDefault();
      if (form.dataset.saving || !form.isConnected) return;
      const body=build();
      if (!body) return;
      if (await save(form,"POST","/office/messages",{request_id:id,...body})) done?.(body);
    };
  }
  function meeting(card) {
    const room=getRoom(), d=getDraft(), claim=!!card;
    const scope=claim ? undefined : d.scope;
    const ids=internal(room,scope);
    const enough=ids.length>=(claim?1:2);
    const mode=claim ? "" : `<div class="ops-modes">
      <label><input name="format" type="radio" value="discuss" checked>${t("discuss")}</label>
      <label><input name="format" type="radio" value="vote">${t("vote")}</label></div>`;
    const form=dialog(t(claim?"claim":"meet"),`<div class="ops-panel">
      ${mode}
      <label>${t(claim?"task":"agenda")}<textarea name="agenda" rows="3" maxlength="8000" required ${claim?"readonly":""} placeholder="${t("motion")}">${esc(claim ? card.text : d.text || "")}</textarea></label>
      <div class="ops-row"><strong>${t("attendees")}</strong><button type="button" data-all-seats class="text-button">${t("toggleAll")}</button></div>
      <div class="ops-grid">${ids.map(id=>`<label><input type="checkbox" name="seats" value="${esc(id)}" checked><span>${nameFor(room,id,esc)}<small>${esc(scopeLabel(seatScope(room,id)))}</small></span></label>`).join("")}</div>
      ${!enough?info(t("needSeats"))+`<button class="secondary" type="button" data-add-staff>＋ ${tr("office.add")}</button>`:""}
      ${info(t(claim?"claimHint":"meetHint"))}
      ${room.single_agent ? info(tr("connections.meeting")) : ""}
      ${scope?info(esc(scopeLabel(scope))):""}
      <small data-turn-count></small></div>`,enough?t(claim?"invite":"startMeeting"):null);
    invite(form);
    const boxes=Array.from(form.querySelectorAll('[name=seats]'));
    const checked=()=>boxes.filter(b=>b.checked).map(b=>b.value);
    const paint=()=>{
      const n=checked().length;
      form.querySelector("[data-turn-count]").textContent=t("turns")+" "+(claim?n:n*2+1);
      if (enough) form.querySelector("[type=submit]").disabled=n<(claim?1:2);
    };
    form.querySelector("[data-all-seats]").onclick=()=>{
      const all=checked().length===boxes.length;
      boxes.forEach(b=>b.checked=!all);
      paint();
    };
    form.onchange=paint;
    paint();
    if (enough) post(form,()=>({
      text:form.elements.agenda.value.trim(),scope,scope_tags:claim?undefined:d.scopeTags,
      meeting:{kind:claim?"claim":form.elements.format.value,participants:checked()},
      assignment:claim?{card:card.id,revision:card.revision}:undefined,
    }),body=>{if(!claim) onMeeting(d,body.text);});
  }

  function todo(card) {
    const room=getRoom(), ids=internal(room), id=card?.id || requestID();
    const form=dialog(t(card?"editTask":"newTask"),`<div class="ops-panel">
      ${locationLabel(room)}
      <label>${t("task")}<textarea rows="5" name="task" maxlength="8000" required placeholder="${t("taskHint")}">${esc(card?.text||"")}</textarea></label>
      <label>${t("owner")}<select name="owner"><option value="">${t("openSeat")}</option>${seatOptions(room,ids,card?.owner)}</select></label>
      <label>${t("deadline")}<input type="date" name="when" value="${esc(card?.due||"")}"></label>
      ${info(t("noWork"))}
      ${card?`<label class="ops-inline"><input type="checkbox" name="archive" ${card.archived?"checked":""}> ${t("archiveTask")}</label>`:""}</div>`,t("saveTask"));
    form.onsubmit=async e=>{
      e.preventDefault();
      const {task,owner,when,archive}=form.elements;
      if(await save(form,"PUT","/office/board/"+encodeURIComponent(id),{
        revision:card?.revision||0,text:task.value.trim(),owner:owner.value,due:when.value,archived:!!archive?.checked
      })) toast(t("savedTask"));
    };
  }
  function assign(card,preferred) {
    if (!card || card.request || card.archived) {toast(t("changed"));return;}
    const room=getRoom(), ids=internal(room);
    if (card.owner && !ids.includes(card.owner)) {todo(card);return;}
    const form=dialog(t("assign"),`<div class="ops-panel">
      ${locationLabel(room)}
      <p class="ops-paper">${esc(card.text)}</p>
      <label>${t("owner")}<select name="owner" ${card.owner?"disabled":""}><option value="">${tr("office.coordinator")}</option>${seatOptions(room,ids,card.owner||preferred)}</select></label>
      <label>${tr("office.criteria")}<textarea rows="3" name="checks" placeholder="${t("checkHint")}"></textarea></label>
      ${info(t("assignHint"))}</div>`,t("dispatch"));
    post(form,()=>{
      const to=form.elements.owner.value;
      return {text:card.text,assignment:{card:card.id,revision:card.revision,to},
        scope:to?seatScope(room,to):undefined,criteria:form.elements.checks.value.split("\n").map(s=>s.trim()).filter(Boolean)};
    });
  }
  function handover(id,request) {
    const room=getRoom(), ids=internal(room).filter(i=>i!==id).sort((a,b)=>Number(offline(room,a))-Number(offline(room,b))), options=handoverOptions(room,id);
    const enabled=ids.length&&options.length;
    const form=dialog(t("transfer"),`<div class="ops-panel">
      <strong>${nameFor(room,id,esc)} → ${t("takeover")}</strong>
      ${!options.length?info(t("nothing")):""}
      ${options.length?`<label>${t("fromTask")}<select name="source">${options.map(({m,task},i)=>`<option value="${i}" ${request===m.request_id?"selected":""}>${esc(stamp(m.sent_at)+" · "+(statuses.get(task.status)||task.status)+" · "+m.text.slice(0,94))}</option>`).join("")}</select></label>`:""}
      ${ids.length?`<label>${t("takeover")}<select name="to">${seatOptions(room,ids)}</select></label><small data-offline hidden>${t("offlineWarn")}</small>`:info(t("noSuccessor"))+`<button type="button" class="secondary" data-add-staff>＋ ${tr("office.add")}</button>`}
      ${options.length?`<label>${t("notes")}<textarea name="notes" maxlength="8000" rows="8" required></textarea></label>
        <label>${tr("office.criteria")}<textarea rows="2" name="checks" placeholder="${t("checkHint")}"></textarea></label>
        <button type="button" class="text-button" data-file-transfer>${t("fileNotes")}</button>`:""}
      ${info(t("transferHint"))}
      </div>`,enabled?t("sendHandoff"):null);
    invite(form);
    if (!options.length) return;
    const {source,to,notes,checks}=form.elements;
    if(to) {
      to.onchange=()=>{form.querySelector("[data-offline]").hidden=!offline(room,to.value);};
      to.onchange();
    }
    const current=()=>options[Number(source.value)];
    const fill=()=>{
      const {m,task,files}=current();
      checks.value=(m.criteria||[]).join("\n");
      notes.value=[
        t("original")+" · "+m.text.slice(0,650),
        t("lastState")+" · "+(statuses.get(task.status)||task.status),
        task.detail && task.detail!==task.title?task.detail.slice(0,420):"",
        (task.result||task.office_progress?.at(-1)||task.error||"").slice(0,850),
        files.length?t("fileNames")+" · "+files.join(" / ").slice(0,260):"",
        t("nextSteps"),
      ].filter(Boolean).join("\n\n");
    };
    source.onchange=fill;
    fill();
    form.querySelector("[data-file-transfer]").onclick=()=>writeNote("handover",titleFor(room,id)+" · "+t("transfer"),
      [notes.value,checks.value.trim() && tr("office.criteria")+"\n"+checks.value.trim()].filter(Boolean).join("\n\n"),seatScope(room,id));
    if (enabled) post(form,()=>({
      text:notes.value.trim(),scope:seatScope(room,to.value),
      criteria:checks.value.split("\n").map(s=>s.trim()).filter(Boolean),
      assignment:{from:id,to:to.value,source:current().m.request_id},
    }));
  }

  function desk(item) {
    const room=getRoom();
    const card=byID(room,item.cardID);
    if (item.cardID && !card) {toast(t("changed"));return true;}
    switch(item.action) {
      case "newTask": todo();return true;
      case "editTask": todo(card);return true;
      case "assign": assign(card,item.preferred);return true;
      case "claim": meeting(card);return true;
      case "transfer": handover(item.member,item.request);return true;
      case "library": library();return true;
    }
    return false;
  }

  const libraryPath=room=>"/api/collaborations/"+encodeURIComponent(room.id)+"/office/library";
  const libraryScope=()=>getDraft().scope || roomScope(getRoom());
  const kinds=["note","decision","guide","minutes","handover"];
  async function library(scope=libraryScope(),view) {
    const room=getRoom(), pc=deviceFor(scope.device_id);
    const form=dialog(t("library"),`<div class="ops-panel">
      ${locationLabel(room)}
      <div class="ops-row"><strong>${esc(scopeLabel(scope))}</strong>
      <button type="button" class="text-button" data-reselect>${t("changeScope")}</button></div>
      <p class="ops-hint">${t("howLibrary")}</p>
      <div class="ops-row"><input type="search" name="keywords" placeholder="${t("find")}" aria-label="${t("find")}">
      <button class="secondary" type="button" data-create-record>＋ ${t("addRecord")}</button></div>
      <div class="ops-shelf">${t("loading")}</div>
      <small data-folder></small></div>`);
    const valid=()=>form.isConnected && form.closest("dialog")?.open && room.id===getRoom()?.id;
    form.querySelector("[data-reselect]").onclick=()=>{close(form);chooseLocation();};
    form.querySelector("[data-create-record]").onclick=()=>writeNote("note","","",scope);
    const list=form.querySelector(".ops-shelf");
    const act=async body=>{
      if (form.dataset.saving || !valid()) return;
      form.dataset.saving="true";
      warn(form,"");
      try {
        const next=await api(libraryPath(room),{method:"POST",body:{scope,...body}});
        if (body.action!=="list" && body.action!=="read") void refresh();
        if (!valid()) return;
        view=next;
        paint();
        if (body.action==="read") {
          const entry=view.items.find(item=>item.id===body.id);
          const details=dialog(entry.title,`<div class="ops-panel">${returnTo("library")}
            <small class="ops-path">${esc(view.folder+"/"+entry.id+".md")}</small><div class="ops-paper">${esc(view.text)}</div>
            <button type="button" class="secondary" data-copy-record>${t("newCopy")}</button></div>`);
          back(details,()=>library(scope));
          details.querySelector("[data-copy-record]").onclick=()=>writeNote(entry.kind,entry.title,view.text,scope);
        }
      } catch(error) { if(valid()) {warn(form,error.message);if(!view)list.replaceChildren();} }
      finally { delete form.dataset.saving; }
    };
    function paint() {
      if (!view) return;
      if (valid()) activity.readLibrary(room,scope,view);
      const q=form.elements.keywords.value.trim().normalize("NFKC").toLowerCase();
      const pinned=item=>view.pinned.includes(item.id);
      const items=view.items.filter(item=>(item.title+" "+t(item.kind)).normalize("NFKC").toLowerCase().includes(q))
        .sort((a,b)=>Number(pinned(b))-Number(pinned(a)) || Date.parse(b.created)-Date.parse(a.created));
      list.innerHTML=items.map(item=>`<article class="ops-file" data-id="${esc(item.id)}">
        <button type="button" class="text-button" data-read><b>${pinned(item)?"★ ":""}${esc(item.title)}</b>
        <small>${t(item.kind)} · ${stamp(item.created)} · ${item.size} B</small></button>
        <button type="button" class="secondary" data-action-file="${pinned(item)?"unpin":"pin"}">${t(pinned(item)?"unpin":"pin")}</button>
        ${pinned(item)?"":`<button type="button" class="text-button" data-forget>${t("forget")}</button>`}
        </article>`).join("") || info(q?t("noHits"):t("empty"));
      form.querySelector("[data-folder]").textContent=(pc?.online?"":tr("office.offline")+" · ")+t("folder")+" · "+view.folder;
    }
    form.elements.keywords.oninput=paint;
    list.onclick=event=>{
      const b=event.target.closest("button"), id=b?.closest("article")?.dataset.id;
      if (!id) return;
      if ("forget" in b.dataset) {
        const confirmation=dialog(t("forget"),`<div class="ops-panel"><strong>${esc(view.items.find(item=>item.id===id).title)}</strong>${info(t("leaveFile"))}${returnTo("library")}</div>`,t("forget"));
        back(confirmation,()=>library(scope));
        confirmation.onsubmit=async e=>{
          e.preventDefault();
          if(confirmation.dataset.saving)return;
          confirmation.dataset.saving="true";
          try {
            const next=await api(libraryPath(room),{method:"POST",body:{scope,id,action:"forget"}});
            if (confirmation.isConnected && confirmation.closest("dialog")?.open) void library(scope,next);
          } catch(error){warn(confirmation,error.message);}
          finally {delete confirmation.dataset.saving;}
        };
      } else void act({id,action:b.dataset.actionFile || "read"});
    };
    if(view) paint();else await act({action:"list"});
  }

  function writeNote(kind,title,text,scope=libraryScope()) {
    const room=getRoom(),id=requestID();
    const form=dialog(t("file"),`<div class="ops-panel">
      ${returnTo("library")}<strong>${esc(scopeLabel(scope))}</strong>
      <label>${t("recordTitle")}<input name="caption" maxlength="80" required value="${esc(Array.from(title.replace(/\s+/g," ")).slice(0,80).join(""))}"></label>
      <label>${t("category")}<select name="category">${kinds.map(k=>`<option value="${k}" ${k===kind?"selected":""}>${t(k)}</option>`).join("")}</select></label>
      <label>${t("body")}<textarea rows="8" name="record" required>${esc(text)}</textarea></label>
      ${info(t("storage"))}<small data-bytes></small></div>`,t("store"));
    back(form,()=>library(scope));
    const {caption,record,category}=form.elements;
    const paint=()=>{
      const size=new TextEncoder().encode(record.value).length;
      form.querySelector("[data-bytes]").textContent=size+" / 16384 B";
      form.querySelector("[type=submit]").disabled=size>16384;
    };
    record.oninput=paint;
    paint();
    form.onsubmit=async e=>{
      e.preventDefault();
      if(form.dataset.saving)return;
      form.dataset.saving="true";
      try {
        const body={scope,id,action:"create",title:caption.value.trim(),text:record.value,kind:category.value};
        const next=await api(libraryPath(room),{method:"POST",body});
        if(form.isConnected && form.closest("dialog")?.open && room.id===getRoom()?.id)void library(scope,next);
      } catch(error){warn(form,error.message);}
      finally {delete form.dataset.saving;}
    };
  }
  return {meeting,library,writeNote,handover,desk,syncActivity,activity};
}
