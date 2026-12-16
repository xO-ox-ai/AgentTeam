import { tr, language } from "./i18n.js";
import { boardRows, boardMarkup, reportMarkup } from "./collaboration-board.js";
import { deliveryFor } from "./collaboration-review.js";
import { inScope } from "./collaboration-scope.js";

const t = key => tr("desk." + key);
const active = new Set(["planning", "running", "summarizing", "canceling"]);
const date = new Intl.DateTimeFormat(language, { month:"short", day:"numeric", hour:"2-digit", minute:"2-digit", hour12:false });
const order = { approval:0, verify:1, hire:2, hired:2, failed:3, review:4 };
const newest = (a,b) => b.at - a.at;
const when = value => Date.parse(value || "") || 0;
const stamp = value => value ? date.format(value) : "";
const normalize = value => value.normalize("NFKC").trim().toLowerCase();

// Build from the same account-scoped snapshots as chat. A visit, loan or
// workflow must never contribute data, including to counts and search.
export function deskItems(runs, now) {
  const inbox = [], shelf = [], brief = [];
  for (const room of runs) {
    if (!room.office || room.visiting || room.loan) continue;
    const office = room.office, history = room.history || [], tasks = room.tasks || [];
    const messages = office.messages || [];
    const asOf = now ?? (when(office.server_time) || Date.now());
    const current = messages[history.length];
    const base = {room:room.id, title:room.title};
    const pending = [];
    if (current && !current.canceled) {
      const action = {...base, request:current.request_id, at:when(current.sent_at), text:current.text};
      if (["planning","summarizing"].includes(room.status) && room.coordinator_status === "approval") {
        pending.push({...action, action:"approval", member:"coordinator", thread:room.thread_id,
          who:room.role_profiles.coordinator.name});
      }
      for (const task of tasks) {
        if (task.status === "approval" && !task.office_guest) {
          pending.push({...action, action:"approval", member:task.profile_id, thread:task.thread_id, who:task.title, text:task.detail || current.text});
        }
      }
      // Only the latest outstanding hiring request can block the next step.
      if (current.suggestions?.length && current === messages.at(-1) && room.status === "completed") {
        const hired = new Set(office.members.filter(id=>inScope(room,id,current.scope)).map(id => room.role_profiles[id]?.id));
        const missing = current.suggestions.filter(s => !hired.has(s.id));
        pending.push({...action, action:missing.length ? "hire" : "hired",
          who:(missing.length ? missing : current.suggestions).map(s=>s.name).join(" · "),
          text:room.summary || current.text, key:current.request_id + "/reply"});
      }
      if (room.status === "unknown" || room.status === "failed") {
        pending.push({...action, action:room.status === "unknown" ? "verify" : "failed",
          text:room.error || current.text, key:current.request_id + (room.error ? "/error" : "")});
      }
    }
    let count = 0;
    for (let i = 0; i <= history.length && i < messages.length; i++) {
      const m = messages[i], phase = history[i] || room;
      const delivery = deliveryFor(m,phase);
      if (!delivery) continue;
      const at = when(m.finished_at || phase.completed_at || m.sent_at);
      const { jobs, files, status } = delivery;
      const item = { ...base, action:"review", request:m.request_id, at, status, text:m.text, key:m.request_id,
        who:jobs.map(j => j.title).join(" · "), jobs, files, criteria:m.criteria || [] };
      shelf.push(item);
      if (at >= asOf - 86400000 && at <= asOf) count++;
      if (status === "pending" && (m.criteria?.length || m.review)) pending.push(item);
    }
    inbox.push(...pending);
    const last = messages.findLast(m=>!m.canceled);
    const primary = tasks.filter(j=>!j.office_from);
    brief.push({ ...base, action:"brief", at:when(last?.finished_at || last?.sent_at || room.created_at),
      status:room.status, live:active.has(room.status), waiting:pending.length, delivered:count,
      total:primary.length, done:primary.filter(j=>j.status === "completed").length,
      queued:messages.slice(history.length+1).filter(m=>!m.canceled).length,
      text:current?.text || last?.text || "", members:office.members.length });
  }
  inbox.sort((a,b) => order[a.action] - order[b.action] || newest(a,b));
  shelf.sort(newest);
  brief.sort((a,b) => b.waiting - a.waiting || Number(b.live)-Number(a.live) || newest(a,b));
  return {inbox, shelf, brief};
}

export function matchesDesk(item, query) {
  const q = normalize(query);
  if (!q) return true;
  const fields = [item.title, item.who, item.text, ...(item.criteria || [])];
  for (const job of item.jobs || []) fields.push(job.detail, job.result);
  for (const file of item.files || []) fields.push(file.name);
  const all = normalize(fields.join(" "));
  return q.split(/\s+/).every(word => all.includes(word));
}

// Small pixel scene shared by both entry points. Only the larger sidebar
// version has room for moving sheets. Keep both layers in the same viewBox.
const sheet = `<path fill="#f7f1dd" d="M0 0h5v1h1v6H0z"/><path fill="#8297ab" d="M1 2h4v1H1zm0 2h3v1H1z"/><path fill="#a9c6ce" d="M5 0v2H4V0z"/>`;
const icon = `<svg width="33" height="22" aria-hidden="true" viewBox="0 0 48 32" shape-rendering="crispEdges">
  <path fill="#101820" d="M2 27h44v3H2z"/>
  <!-- Brass-trimmed leather chair -->
  <path fill="#241725" d="M18 1h12v1h2v2h2v13H14V4h2V2h2z"/>
  <path fill="#d08b3c" d="M18 2h12v1h2v2h1v10H15V5h1V3h2z"/>
  <path fill="#ffe29a" d="M18 2h11v1H18zm-2 2h1v6h-1zm14-1h2v1h-2z"/>
  <path fill="#642531" d="M19 3h10v1h2v2h1v9H16V6h1V4h2z"/>
  <path fill="#ae4445" d="M19 4h10v1h1v7H18V5h1z"/>
  <path fill="#d66352" d="M19 4h8v1h-8zm-1 2h1v4h-1z"/>
  <path fill="#762f36" d="M20 6h2v2h-2zm5 0h2v2h-2zm-3 3h2v2h-2zm5 0h2v2h-2z"/>
  <path fill="#f5b863" d="M20 6h1v1h-1zm5 0h1v1h-1zm-3 3h1v1h-1zm5 0h1v1h-1z"/>
  <!-- Carved walnut double pedestal desk and leather writing pad -->
  <path fill="#21141c" d="M5 11h38v2h1v2h2v5h-2v9h-6v-2h-5v-2H15v2h-5v2H4v-9H2v-5h2v-2h1z"/>
  <path fill="#793928" d="M5 18h38v9h-4v-1h-6v-2H15v2H9v1H5z"/>
  <path fill="#b3582e" d="M6 19h8v7H6zm28 0h8v7h-8z"/>
  <path fill="#542529" d="M7 20h6v2H7zm0 3h6v2H7zm28-3h6v2h-6zm0 3h6v2h-6zM16 19h16v5H16z"/>
  <path fill="#ffa84d" d="M5 19h1v7H5zm8 0h1v6h-1zm21 0h1v6h-1zm7 0h1v7h-1zM16 19h16v1H16z"/>
  <path fill="#ffdd7e" d="M9 20h2v1H9zm0 3h2v1H9zm28-3h2v1h-2zm0 3h2v1h-2zM5 27h4v1H5zm34 0h4v1h-4z"/>
  <path fill="#cc7334" d="M18 21h12v1H18zm2 1h8v1h-8z"/>
  <path fill="#ffdc76" d="M22 20h4v3h-4zm1 3h2v1h-2z"/>
  <path fill="#a45229" d="M3 16h42v3H3z"/>
  <path fill="#ffcd72" d="M3 16h42v1H3z"/>
  <path fill="#e38a44" d="M6 12h36v2h1v1h1v1H4v-1h1v-1h1z"/>
  <path fill="#b75a2f" d="M6 12h36v1H6zM7 14h7v1H7zm26 0h8v1h-8z"/>
  <path fill="#512729" d="M16 12h16v1h1v2H15v-2h1z"/>
  <path fill="#285c51" d="M17 12h14v1h1v2H16v-2h1z"/>
  <path fill="#598064" d="M17 12h13v1H17z"/>
  <!-- Green glass banker's lamp -->
  <path fill="#202029" d="M7 4h6v1h2v5h-4v2h2v2H6v-2h2v-2H5V6h1V5h1z"/>
  <path fill="#ffbf48" d="M9 9h1v4H9zm-2 3h5v1H7zM6 8h8v1H6z"/>
  <path fill="#249577" d="M7 5h6v1h1v2H6V6h1z"/>
  <path fill="#85f0af" d="M7 5h5v1H7zm0 1h1v1H7z"/>
  <path fill="#fff5b2" d="M7 8h6v1H7zm2 2h1v1H9z"/>
  <!-- A gold cup on a lacquered plinth -->
  <path fill="#4c2730" d="M33 4h10v5h-1v1h-2v2h2v2h-8v-2h2v-2h-2V9h-1z"/>
  <path fill="#e79322" d="M33 5h10v3h-1v1h-2v1h-1v2h2v1h-6v-1h2v-2h-1V9h-2V8h-1z"/>
  <path fill="#724125" d="M34 6h1v2h-1zm7 0h1v2h-1z"/>
  <path fill="#ffdc50" d="M35 4h6v2h-1v2h-1v1h-3V8h-1zm2 6h1v2h-1zm-1 2h4v1h-4z"/>
  <path fill="#fff7b9" d="M35 4h6v1h-6zm1 2h1v2h-1z"/>
  <g class="desk-pile">
    <!-- Jumbled folders, a sheet over the edge and papers on the floor -->
    <path fill="#293044" d="M4 14h8V9h2V5h9v1h1v7h6V8h9v4h4v3h2v3H4z"/>
    <path fill="#85a7b9" d="M5 14h9V9h-1V7h1V5h8v2h1v7h6v-4h2V8h8v5h4v2h1v2H5z"/>
    <path fill="#fff5df" d="M14 5h9v2h-9zM13 8h9v1h-9zm0 2h10v2H13zm-3 3h12v1H10zm-5 2h12v2H5zM31 8h8v2h-8zm-1 3h10v1H30zm-1 2h14v2H29zm3 3h12v1H32z"/>
    <path fill="#e48039" d="M11 12h12v1H11zm6 3h9v2h-9zm11-3h11v1H28z"/>
    <path fill="#ffce59" d="M11 11h4v1h-4zm6 4h8v1h-8zm11-4h3v1h-3z"/>
    <path fill="#e9554a" d="M15 6h2v2h-2zm19 3h2v2h-2z"/>
    <g transform="translate(24 13)">${sheet}</g>
    <path fill="#adc6ce" d="M1 27h3v-2h9v2h4v3H6v-1H1zm30 1h4v-2h2v-2h8v4h2v2H31z"/>
    <path fill="#fff3d6" d="M1 26h8v2H1zm4-2h8v2H5zm3 3h9v2H8zm22 0h8v2h-8zm6-2h9v2h-9zm2-2h7v1h-7zm2 5h7v1h-7z"/>
    <path fill="#eca035" d="M4 26h9v1H4zm32 1h8v1h-8z"/>
    <path fill="#748b9a" d="M10 28h4v1h-4zm21 0h3v1h-3zm8-3h4v1h-4z"/>
    <g class="desk-sheet">${sheet}</g>
    <g class="desk-sheet">${sheet}</g>
    <g class="desk-sheet">${sheet}</g>
  </g>
</svg>`;
const tabs = ["inbox","board","shelf","brief","report"];
export const deskButton = `<button class="secondary boss-desk-button" type="button" data-boss-desk aria-haspopup="dialog" hidden>
  ${icon}<span>${t("title")}</span><b hidden></b>
</button>`;
export const officeDeskButton = `<button type="button" data-office-desk aria-haspopup="dialog" hidden>
  <span class="office-tool-art">${icon}</span><span>${t("title")}</span>
</button>`;

// An unchanged count can hide a new approval. Keep the identities of pending
// decisions and a delivery watermark, never chat text, titles or file names.
export function deskNotices() {
  const memory=new Map();
  const key=id=>"agentteam.office.read.desk."+id;
  function read(id) {
    if (memory.has(id)) return memory.get(id);
    try {
      const saved=JSON.parse(localStorage.getItem(key(id)) || "null");
      if (Array.isArray(saved?.inbox) && Number.isFinite(saved.latest)) return saved;
    } catch { /* Storage may be disabled. */ }
    return {inbox:[],latest:0};
  }
  function check(view,acknowledge=false) {
    const rooms=new Map();
    for (const item of view.brief) {
      const seen=read(item.room);
      rooms.set(item.room,{seen:new Set(seen.inbox),inbox:[],latest:seen.latest});
    }
    let first="";
    for (const item of view.inbox) {
      const state=rooms.get(item.room);
      if (!state) continue;
      const id=JSON.stringify([item.request,item.action,item.member || ""]);
      state.inbox.push(id);
      if (!state.seen.has(id)) first="inbox";
    }
    for (const item of view.shelf) {
      const state=rooms.get(item.room);
      if (!state || item.at<=state.latest) continue;
      first ||= "shelf";
      state.latest=item.at;
    }
    if (acknowledge) for (const [id,{inbox,latest}] of rooms) {
      const record={inbox,latest};
      try {
        localStorage.setItem(key(id),JSON.stringify(record));
        memory.delete(id);
      } catch { memory.set(id,record); }
    }
    return first;
  }
  return {check,clear:()=>memory.clear()};
}

export function mountBossDesk({ root, statuses, escapeHTML:esc, onSelect, deviceFor }) {
  const launch = root.querySelector("[data-boss-desk]");
  const shortcut = root.querySelector("[data-office-desk]");
  const notices = deskNotices();
  const drawer = document.createElement("dialog");
  drawer.className = "boss-desk";
  drawer.setAttribute("aria-label", t("title"));
  drawer.innerHTML = `<header>
    <h2>${icon} ${t("title")}</h2>
    <button type="button" class="icon-button" aria-label="${tr("office.close")}" data-desk-close autofocus>×</button>
  </header>
  <div class="desk-tabs">
    ${tabs.map(tab=>`<button type="button" data-tab="${tab}" aria-label="${t(tab)}"><strong>${t(tab)}</strong><em>${t(tab+"Short")}</em><span></span></button>`).join("")}
  </div>
  <div class="desk-filter">
    <input type="search" autocomplete="off" placeholder="${t("searchShort")}" title="${t("search")}" aria-label="${t("search")}" />
    <select aria-label="${t("scope")}"></select>
  </div>
  <section class="desk-list"></section>`;
  root.append(drawer);
  const $ = selector => drawer.querySelector(selector);
  const list = $(".desk-list"), filter = $("input"), scope = $("select");
  const badge = launch.querySelector("b");
  let tab = "inbox", view, rows = [], max = 40, current = "";

  function card(item,i) {
    const when = stamp(item.at);
    const delivery = item.action === "review";
    const status = delivery && tab === "shelf" ? (item.status === "accepted" ? "completed" : item.status) : item.action;
    const notes = delivery ? [
      item.criteria.length ? tr("office.criteria") + " " + item.criteria.length : "",
      item.files.length ? t("files") + " " + item.files.length : "",
    ].filter(Boolean).join(" · ") : "";
    const text = delivery ? item.jobs.find(job=>job.result)?.result || item.files[0]?.name : item.text;
    return `<article class="desk-card" data-kind="${esc(status)}">
      <header><strong>${esc(item.title)}</strong><span class="desk-tag">${t(status)}</span></header>
      <div class="desk-who">${item.who ? `<b>${esc(item.who)}</b>` : ""}<time>${when}</time></div>
      ${delivery ? `<h3>${esc(item.text.slice(0,220))}</h3>` : ""}
      <p>${esc((text || "").slice(0,260))}</p>
      ${notes ? `<small>${esc(notes)}</small>` : ""}
      <footer>
        ${delivery ? `<button type="button" class="text-button" data-jump="${i}">${t("open")}</button>` : ""}
        <button type="button" class="secondary" data-select="${i}">${t(delivery ? "openReview" : item.action === "approval" ? "viewThread" : "decide")} ↗</button>
      </footer>
    </article>`;
  }
  function briefCard(item,i) {
    const status = statuses.get(item.status) || tr("office.idle");
    return `<article class="desk-card desk-brief">
      <header><strong>${esc(item.title)}</strong><span class="desk-tag" data-live="${item.live}">${esc(status)}</span></header>
      <div class="desk-who"><b>${t("staff")} ${item.members}</b><time>${stamp(item.at)}</time></div>
      <p>${esc(item.text.slice(0,250) || t("idle"))}</p>
      ${item.total ? `<label>${tr("office.workPlan")} ${item.done}/${item.total}<progress value="${item.done}" max="${item.total}"></progress></label>` : ""}
      <footer><small>${t("done")} ${item.delivered} · ${t("waiting")} ${item.waiting}${item.queued ? " · " + t("queued") + " " + item.queued : ""}</small>
        <button type="button" class="secondary" data-select="${i}">${t("openRoom")} ↗</button>
      </footer>
    </article>`;
  }
  function summary() {
    const metrics = [
      ["done",rows.reduce((n,item)=>n+item.delivered,0)],
      ["running",rows.filter(item=>item.live).length],
      ["waiting",rows.reduce((n,item)=>n+item.waiting,0)],
    ];
    return `<section class="desk-summary"><h3>${t("snap")}</h3>
      <div>${metrics.map(([key,n])=>`<span><b>${n}</b>${t(key)}</span>`).join("")}</div>
      <p>${t("tracking")}</p></section>`;
  }
  function empty() {
    if (scope.value || filter.value.trim()) return `<p class="desk-empty">${t("noMatch")}</p>`;
    return `<section class="desk-empty">${icon}
      <h3>${t(tab === "inbox" ? "noDecisions" : "noResults")}</h3>
      <p>${t(tab === "inbox" ? "when" : "whenResults")}</p></section>`;
  }

  let lastOptions = "", content = "", source=[], stage="", days=7, archived=false;
  function paint(reset = false) {
    if (!drawer.open || !view) return;
    const options = `<option value="">${t("all")}</option>` + view.brief.slice().sort((a,b)=>a.title.localeCompare(b.title,language)).map(item=>
      `<option value="${esc(item.room)}">${esc(item.title)}${item.room === current ? " · " + t("current") : ""}</option>`).join("");
    if (lastOptions !== options) {
      const previous = scope.value;
      scope.innerHTML = lastOptions = options;
      if (view.brief.some(item=>item.room === previous)) scope.value = previous;
    }
    drawer.dataset.section=tab;
    filter.hidden=tab==="report";
    for (const key of tabs) {
      const button = $('[data-tab="' + key + '"]');
      button.setAttribute("aria-pressed",String(key === tab));
      if(key==="report")continue;
      const n = view[key].filter(item=>(!scope.value || item.room === scope.value)&&!item.archived).length;
      button.querySelector("span").textContent = String(n);
    }
    rows = (view[tab]||[]).filter(item=>(!scope.value || item.room === scope.value) && matchesDesk(item,filter.value));
    const cards = tab==="board" || tab==="report" ? "" : rows.slice(0,max).map(tab === "brief" ? briefCard : card).join("");
    const html = tab==="board" ? boardMarkup(rows,esc,statuses,stage,max,archived) :
      tab==="report" ? reportMarkup(source.filter(r=>!scope.value||r.id===scope.value),days,deviceFor,esc) :
      (tab === "brief" && rows.length ? summary() : "") + (cards || empty()) +
      (rows.length > max ? `<button type="button" class="secondary" data-more-items>${t("more")} (${rows.length - max})</button>` : "");
    if (html !== content || reset) {
      // Keep each column in place when live replies or usage counters arrive.
      const offsets=new Map(), y=reset?0:list.scrollTop;
      const scrollAreas=()=>list.querySelectorAll(".board-columns, [data-stage]");
      if (!reset) for (const area of scrollAreas()) offsets.set(area.dataset.stage,area.scrollTop);
      if (html !== content) list.innerHTML = content = html;
      list.scrollTop = y;
      if (tab==="board") for (const area of scrollAreas()) area.scrollTop=offsets.get(area.dataset.stage)||0;
    }
  }
  function resetList() { max = 40; paint(true); }
  function indicator(unread) {
    shortcut.hidden=!view;
    launch.toggleAttribute("data-unread",!!unread);
    shortcut.toggleAttribute("data-unread",!!unread);
    shortcut.title=t("title")+(unread?" · "+t("unread"):"");
    shortcut.setAttribute("aria-label",shortcut.title);
  }
  function openDesk() {
    if (!view || drawer.open || !view.brief.length) return;
    tab = notices.check(view) || "inbox";
    stage="";archived=false;
    filter.value = scope.value = "";
    drawer.showModal();
    resetList();
    notices.check(view,true);
    indicator(false);
  }
  launch.addEventListener("click",openDesk);
  shortcut.addEventListener("click",openDesk);
  window.addEventListener("storage",event=>{
    if (view && event.key?.startsWith("agentteam.office.read.desk.")) indicator(notices.check(view));
  });
  drawer.addEventListener("click", event => {
    const button = event.target.closest("button");
    if (!button) return;
    const d = button.dataset;
    if ("deskClose" in d) drawer.close();
    else if ("tab" in d) { tab = d.tab; stage=""; resetList(); }
    else if ("lane" in d) {stage=d.lane;resetList();}
    else if ("days" in d) {days=Number(d.days);resetList();}
    else if ("archives" in d) {archived=!archived;stage=archived?"done":"";resetList();}
    else if ("newTask" in d || "openLibrary" in d) {
      const room=scope.value||view.brief.find(r=>r.room===current)?.room||view.brief[0]?.room;
      if (!room) return;
      drawer.close();
      onSelect({room,action:"newTask" in d?"newTask":"library"});
    }
    else if ("boardAction" in d) {
      const item=rows[Number(d.row)];
      if(!item)return;
      drawer.close();
      onSelect({...item,action:d.boardAction,member:d.choice,preferred:d.choice});
    }
    else if ("moreItems" in d) { max += 40; paint(); }
    else if ("select" in d || "jump" in d) {
      const item = rows[Number(d.select ?? d.jump)];
      if (!item) return;
      drawer.close();
      onSelect("jump" in d ? {...item, action:"jump"} : item);
    }
  });
  function filterList() { stage=""; resetList(); }
  filter.addEventListener("input", filterList);
  scope.addEventListener("change", filterList);
  function clear() {
    if (drawer.open) drawer.close();
    filter.value = lastOptions = content = current = "";
    scope.replaceChildren();
    list.replaceChildren();
    view = null;
    source=[];
    rows = [];
    launch.hidden = true;
    notices.clear();
    indicator(false);
    badge.textContent = "";
    launch.removeAttribute("aria-label");
  }
  function update(rooms, currentID) {
    current = currentID;
    source=rooms.filter(r=>r.office&&!r.visiting&&!r.loan);
    view = {...deskItems(source),board:boardRows(source)};
    if (!view.brief.length) { clear(); return; }
    const total = view.inbox.length;
    launch.hidden = false;
    launch.title = t("title");
    launch.setAttribute("aria-label", t("title") + (total ? " · " + t("inbox") + " " + total : ""));
    badge.hidden = !total;
    badge.textContent = total > 99 ? "99+" : String(total);
    indicator(notices.check(view));
    paint();
  }
  return { update, clear };
}
