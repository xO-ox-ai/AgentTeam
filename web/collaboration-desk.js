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

const icon = `<svg width="24" height="22" aria-hidden="true" viewBox="0 0 24 22" shape-rendering="crispEdges">
  <path fill="#132224" d="M0 7h24v14H0z"/><path fill="#8fa6a6" d="M3 1h18v12H3z"/>
  <path fill="#d4e7de" d="M5 2h14v12H5z"/><path fill="#57766b" d="M7 5h10v2H7zM7 9h7v2H7z"/>
  <path fill="#9d7952" d="M1 10h5v4h12v-4h5v10H1z"/><path fill="#e6b971" d="M1 10h5v3h12v-3h5v3h-3v3H4v-3H1z"/>
  <path fill="#ffd8a0" d="M9 17h6v2H9z"/></svg>`;
const tabs = ["inbox","board","shelf","brief","report"];
export const deskButton = `<button class="secondary boss-desk-button" type="button" data-boss-desk aria-haspopup="dialog" hidden>
  ${icon}<span>${t("title")}</span><b hidden></b>
</button>`;

export function mountBossDesk({ root, statuses, escapeHTML:esc, onSelect, deviceFor }) {
  const launch = root.querySelector("[data-boss-desk]");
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
  launch.addEventListener("click", () => {
    if (!view || !view.brief.length) return;
    tab = "inbox";
    stage="";archived=false;
    filter.value = scope.value = "";
    drawer.showModal();
    resetList();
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
    paint();
  }
  return { update, clear };
}
