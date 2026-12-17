import { tr, language } from "./i18n.js";
import { commonRole, planNote } from "./collaboration-catalog.js";
import { officeDeskButton } from "./collaboration-desk.js";
import { mountOfficeOperations, meetingLabel, meetingMarkup, minutesMarkup, meetingNotes, handoverOptions } from "./collaboration-operations.js";
const ops = key=>tr("ops."+key);
import { requestID, skillTarget, threadCharts } from "./browser.js";
import { uploadButton, mountUploads, hasUploads, attachmentMarkup, prepareUploads } from "./collaboration-uploads.js";
import { tagLabel, shortName, matchesTags } from "./collaboration-tags.js";
import { roomScope, seatScope, sameScope, inScope, describeScope, scopeFields, bindScope } from "./collaboration-scope.js";
import { deliveryFor, criteriaMarkup, receiptMarkup, editCriteria, openReview } from "./collaboration-review.js";
import { attachCollaborationPixels, collaborationRoomStyle, paintCollaborationPortrait, paintOfficeAvatar } from "./collaboration-pixels.js";
import { roleFormat, roleDocument, parseDocument, downloadDocument } from "./collaboration-json.js";

const t = key => tr("office." + key);
const exchange = key => tr("exchange." + key);
const clock = new Intl.DateTimeFormat(language, { hour: "2-digit", minute: "2-digit", hour12: false });
const time = value => value ? clock.format(new Date(value)) : "";
const running = new Set(["planning", "running", "summarizing", "canceling"]);
const busy = new Set(["running", "approval", "queued", "waiting"]);
const isNearEnd = el => el.scrollHeight - el.scrollTop - el.clientHeight < 64;
const style = profile => profile.id === profile.role ? profile.id : collaborationRoomStyle(profile.id);

// Mirror the server's longest-name matching and return recipients in roster
// order. The server will refuse a send if the guest list has since changed.
function officeMentions(text, room, profiles) {
  if (!text.includes("@")) return [];
  const names = [...room.members.map(id => [id, profiles[id].name]), ["*", "全体"], ["*", "all"]]
    .sort((a,b) => b[1].length - a[1].length);
  const found = [];
  for (const match of text.matchAll(/(^|[^A-Za-z0-9._+-])@/g)) {
    const tail = text.slice(match.index + match[0].length);
    const seat = names.find(([, name]) => tail.slice(0,name.length).toLowerCase() === name.toLowerCase() &&
      !/^[./+-]?[A-Za-z0-9_]/.test(tail.slice(name.length)));
    if (seat) found.push({ id:seat[0], at:text.length-tail.length, length:seat[1].length });
  }
  return found;
}

function officeExternalRecipients(text, room, profiles) {
  const guests = room.members.filter(id => room.guests?.[id]);
  if (!guests.length) return [];
  const mentioned = new Set(officeMentions(text,room,profiles).map(m=>m.id));
  return guests.filter(id => mentioned.has("*") || mentioned.has(id));
}

const bomb = `<svg viewBox="0 0 24 22" shape-rendering="crispEdges" aria-hidden="true">
  <path fill="#e3b470" d="M10 7V3h6v2h-4v2z"/>
  <path fill="#090c11" d="M7 5h7v3h3v3h2v7h-3v2H5v-2H2v-7h2V9h3z"/>
  <path fill="#75879d" d="M8 6h5v3h3v2h2v6h-3v2H6v-2H3v-5h2v-2h3z"/>
  <path fill="#374451" d="M10 9h4v2h3v5h-3v2H7v-2H4v-3h6z"/>
  <path fill="#e2f7ff" d="M6 11h3v2H6v2H5v-3h1z"/><path fill="#ffc868" d="M9 7h4v2H9z"/>
  <g class="office-spark"><path fill="#ff8559" d="M17 0h2v8h-2zM14 3h9v2h-9z"/><path fill="#fff7a6" d="M16 2h4v4h-4z"/></g></svg>`;
const stopIcon = `<svg viewBox="0 0 30 24" shape-rendering="crispEdges" aria-hidden="true">
  <path fill="#0d1116" d="M2 13h26v9H2z"/><path fill="#999ba6" d="M3 14h24v6H3z"/>
  <path fill="#f6bd58" d="M4 15h22v3H4z"/><path stroke="#211d23" stroke-width="3" d="M9 15l-3 4m10-4-3 4m10-4-3 4"/>
  <g class="office-plunger"><path fill="#6b1e34" d="M4 5h22v8h-3v2H7v-2H4z"/>
  <path fill="#ff5f65" d="M5 5h3V3h14v2h3v5h-3v2H8v-2H5z"/><path fill="#ffc0ad" d="M9 5h10v2H9v2H7V6h2z"/></g></svg>`;

const libraryArt = `<svg viewBox="0 0 28 24" shape-rendering="crispEdges" aria-hidden="true">
  <path fill="#10171c" d="M2 21h24v2H2zM3 4h22v18H3z"/>
  <path fill="#95643f" d="M4 4h20v17H4z"/><path fill="#cc9053" d="M4 4h18v17H4z"/>
  <path fill="#f1c984" d="M3 3h21v2H3zM4 6h1v14H4zM5 13h16v1H5z"/>
  <path fill="#825939" d="M22 5h3v15h-3zM4 20h18v1H4z"/>
  <path fill="#3a3233" d="M6 6h15v7H6zM6 14h15v6H6z"/>
  <path fill="#ea805b" d="M7 7h2v5H7z"/><path fill="#85b68d" d="M9 6h3v6H9z"/>
  <path fill="#73a7bb" d="M13 7h3v5h-3z"/><path fill="#edba62" d="M16 6h2v6h-2z"/>
  <path fill="#f4e3b4" d="M7 8h2v1H7zM10 7h1v1h-1zM13 9h3v1h-3zM18 8h2v4h-2z"/>
  <path fill="#ce8f53" d="M7 15h13v4H7z"/><path fill="#f2bc77" d="M7 15h13v1H7z"/>
  <path fill="#765039" d="M11 16h5v2h-5z"/><path fill="#fff0c5" d="M12 16h3v1h-3z"/>
  <path fill="#805235" d="M17 15h5v1h5v6H17z"/><path fill="#e6a64b" d="M17 15h5v2h5v4H17z"/>
  <path fill="#e6eee1" d="M18 14h7v5h-7z"/><path fill="#91b8b3" d="M19 15h4v1h-4z"/>
  <path fill="#f6cb70" d="M17 17h10v4H17z"/><path fill="#ffdf96" d="M17 17h10v1H17z"/>
</svg>`;

export function mountOffice({ root, api, deviceFor, deviceReady, statuses, readChatThread, renderChatApprovals,
  openThread, update, refresh, toast, escapeHTML: esc, renderDeliverable, getProjects, scopeDevices, deviceTags }) {
  root.innerHTML = `
    <header class="office-head">
      <div class="office-title">
        <span class="office-live"></span><div><h2></h2><small></small></div>
        <button type="button" data-switch-rooms aria-expanded="false" aria-controls="collaboration-tools" aria-label="${t("roomTools")}">
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m3 6 5 5 5-5" fill="none" stroke="currentColor" stroke-width="1.7"/></svg>
        </button>
      </div>
      <div class="office-controls">
        <button type="button" class="office-clock" data-timer title="${t("timerHelp")}" aria-label="${t("timer")}">${bomb}<time></time></button>
        <button type="button" class="office-stop" data-stop title="${t("stopHint")}">${stopIcon}<span>${t("stop")}</span></button>
      </div>
    </header>
    <div class="office-grid">
      <aside class="office-people">
        <div class="office-section">
          <h3>${t("members")} <span data-count></span>
            <button type="button" data-roster-toggle aria-controls="office-roster" aria-expanded="false" aria-label="${t("showRoster")}">
              <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m3 6 5 5 5-5" fill="none" stroke="currentColor" stroke-width="1.7"/></svg>
            </button>
          </h3>
          <button type="button" class="office-add" data-invite>＋ ${t("add")}</button>
        </div>
        <div class="office-roster" id="office-roster"></div>
        <div class="office-room-tools">
          ${officeDeskButton}
          <button type="button" data-library aria-haspopup="dialog"><span class="office-tool-art">${libraryArt}</span><span data-library-label>${ops("libraryShort")}</span></button>
        </div>
      </aside>
      <section class="office-main" aria-label="${t("room")}">
        <div class="office-transcript">
          <div class="office-log" role="log" aria-live="polite"></div>
          <button type="button" class="office-new" hidden>↓ ${t("newer")}</button>
        </div>
        <form class="office-compose">
          <div class="office-context-bar">
            <button type="button" data-work-scope><b aria-hidden="true">▣</b><span></span><b aria-hidden="true">⌄</b></button>
            ${uploadButton}
            <button type="button" data-meet><b aria-hidden="true">◎</b><span>${ops("meet")}</span></button>
          </div>
          <div class="office-shortcuts">
            <button type="button" data-pick="rework"><b>↶</b> ${t("rework")}</button>
            <button type="button" data-pick="forward" title="${t("forwardOutput")}"><b>↗</b> ${t("quickForward")}</button>
            <button type="button" data-checks title="${t("criteria")}" aria-label="${t("criteria")}"><b>☑</b> <span>${t("quickCriteria")}</span></button>
          </div>
          <div class="office-route" hidden></div>
          <div class="office-warning" role="status"></div>
          <div data-forwarding hidden><span></span><button type="button" data-unforward aria-label="${t("cancelForward")}">×</button></div>
          <div class="office-uploads" hidden></div>
          <div class="office-editor">
            <div class="office-mentions" id="office-mentions" role="listbox" aria-label="${t("mention")}" hidden></div>
            <textarea rows="2" maxlength="8000" placeholder="${t("placeholder")}" aria-label="${t("room")}" aria-autocomplete="list" aria-controls="office-mentions"></textarea>
            <div class="office-compose-actions">
              <small>${t("help")}</small>
              <button class="primary" type="submit" data-send>${t("send")}</button>
            </div>
          </div>
        </form>
      </section>
      <aside class="office-detail" hidden>
        <div class="office-section"><h3></h3><button type="button" data-dismiss aria-label="${t("close")}">×</button></div>
        <div class="office-seat-details" hidden></div>
        <div class="office-thread"></div>
        <div class="collaboration-chat-approvals" hidden></div>
        <button class="secondary" type="button" data-full>${t("open")}</button>
      </aside>
    </div>
    <div class="office-menu" hidden></div>
    <dialog class="office-modal collaboration-dialog"></dialog>`;
  const $ = selector => root.querySelector(selector);
  const roster = $(".office-roster"), log = $(".office-log"), drawer = $(".office-detail");
  const threadLog = $(".office-thread"), approvals = $(".collaboration-chat-approvals");
  const input = $("textarea"), send = $("[data-send]"), mentions = $(".office-mentions");
  const warning = $(".office-warning"), modal = $("dialog"), menu = $(".office-menu");
  const people = $(".office-people"), rosterToggle = $("[data-roster-toggle]");
  const pixels = attachCollaborationPixels(roster);
  const drafts = new Map(), entries = new Map();
  let run, selected = "", selectedThread = "", detailTimer, tick, detailVersion = 0, generation = 0;
  let suggestionStart = -1, highlight = 0, suggestions = [], stopping = false, rosterStamp = "", detailStamp = "";
  let serverOffset = 0, selectedLocation;
  const profile = id => run.role_profiles[id];
  const guest = id => !!run.office.guests?.[id];
  const badge = id => guest(id) ? `<span class="office-guest">${exchange("badge")}</span>` : "";
  const draft = () => drafts.get(run.id);
  // Keep an explicitly chosen device/project visible until the boss clears
  // it. A focus hint and any delivery criteria apply to just one message.
  const nextDraft = d => ({ text:"", scope:d.scope, scopeTags:d.scopeTags });
  const uploads = mountUploads({ input, draft, repaint:paintComposer,
    canEdit:()=>!!run && !run.visiting && !input.disabled && !input.readOnly });
  const device = () => deviceFor(activeLocation().device_id);
  const online = () => !!device() && deviceReady(device());
  const active = () => running.has(run.status);
  const scopeLabel = scope => describeScope(scope, deviceFor, getProjects);
  const activeLocation = () => run.office.messages[run.history?.length || 0]?.scope || roomScope(run);
  const sameScopeChoice = (a,b) => a && b ? sameScope(a,b) : !a && !b;
  const selectedScope = () => draft()?.scope;
  const eligible = id => inScope(run,id,selectedScope());
  const scopeConfig = () => ({ room:run, devices:scopeDevices, getProjects, deviceReady });
  const label = status => status?.startsWith("guest_") ? exchange(status) : statuses.get(status) || t("idle");
  const path = (id, suffix) => "/api/collaborations/" + encodeURIComponent(id) + suffix;
  const key = id => run.id + "/office/" + id;
  const person = (id, name, thread, index) => `<button type="button" class="office-avatar" data-person="${esc(id)}" data-thread="${esc(thread || "")}" data-message="${index ?? ""}" aria-label="${esc(name || profile(id).name)}">
    <canvas width="28" height="28" data-face="${esc(id)}" aria-hidden="true"></canvas></button>`;
  const operations = mountOfficeOperations({getRoom:()=>run, dialog,esc,save,scopeLabel,getDraft:draft,deviceFor,refresh,api,hire,chooseLocation,toast,statuses,
    displayActivity(unread) {
      const button=$("[data-library]");
      button.toggleAttribute("data-unread",unread);
      button.title=unread?ops("newRecords"):ops("libraryShort");
      if (unread) button.setAttribute("aria-label",button.textContent.trim()+" · "+ops("newRecords"));
      else button.removeAttribute("aria-label");
    },
    onMeeting(d,agenda) {
      if (!run || draft()!==d || d.pending || d.forward || hasUploads(d) || d.criteria?.length || d.reworkRevision!=null ||
          d.focus || input.value.trim()!==agenda || d.text.trim()!==agenda) return;
      d.text=input.value="";
      d.error="";
      clearSuggestions();
      paintComposer();
    },
  });
  function portraits(parent) {
    for (const canvas of parent.querySelectorAll("[data-face]")) {
      const id = canvas.dataset.face;
      const draw = canvas.width === 28 ? paintOfficeAvatar : paintCollaborationPortrait;
      draw(canvas, style(profile(id)), key(id));
    }
  }
  function latest(id) {
    if (id === "coordinator") return run.thread_id;
    for (const phase of [run, ...(run.history || []).slice().reverse()]) {
      const task = phase.tasks?.findLast(task => task.profile_id === id && task.thread_id);
      if (task) return task.thread_id;
    }
  }
  function activity(id) {
    if (id === "coordinator") return ["planning","summarizing"].includes(run.status) ? run.coordinator_status || run.status : "idle";
    const tasks = (run.tasks || []).filter(task => task.profile_id === id);
    return tasks.find(task => task.status === "approval" || task.status === "running")?.status ||
      tasks.find(task => busy.has(task.status))?.status || tasks.at(-1)?.status || "idle";
  }
  // Reuse the same desks and menu in both the compact strip and the full list.
  function expandRoster(expanded) {
    people.toggleAttribute("data-expanded", expanded);
    rosterToggle.setAttribute("aria-expanded", String(expanded));
    rosterToggle.setAttribute("aria-label", t(expanded ? "hideRoster" : "showRoster"));
    menu.hidden = true;
    if (expanded) roster.scrollTo(0, 0);
  }

  function paintRoster() {
    const members = run.office.members;
    $("[data-count]").textContent = members.length;
    const add = $("[data-invite]");
    add.disabled = members.length >= 13;
    add.title = t(add.disabled ? "limit" : "addMember");
    const markup = members.map(id => {
      const p = profile(id), state = activity(id);
      const loc = id === "coordinator" ? activeLocation() : seatScope(run,id);
      const machine = !run.visiting && !guest(id) ? deviceFor(loc.device_id) : null;
      const offline = machine && !machine.online;
      const place = machine ? [scopeLabel(loc),...deviceTags(machine.id).map(tagLabel)].join(" · ") : "";
      return `<div class="office-seat" data-office="${esc(id)}" data-active="${id === selected}">
        <button type="button" class="office-seat-main" data-person="${esc(id)}" title="${esc(p.name)} · ${t("session")}${place ? " · " + esc(place) : ""}">
          <span class="office-station">
          <canvas width="128" height="80" data-role="${esc(style(p))}" data-state="${esc(state)}" data-avatar-key="${esc(key(id))}" aria-hidden="true"></canvas>
          ${machine ? `<em>${esc(shortName(machine.name))}</em>` : ""}</span>
          <span>${badge(id)}<strong>${esc(p.name)}</strong><small data-status="${offline?"offline":esc(state)}">${offline?t("offline"):state === "planning" ? t("routing") : label(state)}</small></span>
        </button>
        <button type="button" class="office-more" data-more="${esc(id)}" aria-label="${esc(p.name)} · ${t("more")}" aria-haspopup="true">⋯</button>
      </div>`;
    }).join("");
    if (markup !== rosterStamp) {
      rosterStamp = markup;
      roster.innerHTML = markup;
      pixels.refresh();
    }
  }
  function countdown() {
    if (!run) return;
    operations.syncActivity();
    const o = run.office;
    const seconds = o.deadline ? Math.max(0, Math.ceil((Date.parse(o.deadline) - Date.now() - serverOffset) / 1000)) : o.timed_out ? 0 : o.minutes * 60;
    const digits = n => String(n).padStart(2, "0");
    const timer = $("[data-timer]");
    const hours = Math.floor(seconds / 3600);
    const clockText = (hours ? digits(hours) + ":" : "") + digits(Math.floor(seconds / 60) % 60) + ":" + digits(seconds % 60);
    timer.querySelector("time").textContent = o.timer_disabled ? t("timerOff") : clockText;
    timer.setAttribute("aria-label", t("timer") + " · " + (o.timer_disabled ? t("timerOff") : clockText));
    timer.classList.toggle("timer-off", !!o.timer_disabled);
    timer.classList.toggle("ticking", !!o.deadline);
    timer.classList.toggle("urgent", !!o.deadline && seconds <= 60);
  }
  function paintHeader() {
    $(".office-title h2").textContent = run.title;
    $(".office-title small").textContent = run.visiting ? t("mode") : [t("mode"), run.single_agent && tr("connections.single"), device()?.name, online() ? t("online") : t("offline")].filter(Boolean).join(" · ");
    $(".office-live").classList.toggle("online", run.visiting ? active() : online());
    const stop = $("[data-stop]");
    stop.disabled = !active() || run.status === "canceling" || stopping;
    stop.querySelector("span").textContent = t(run.status === "canceling" || stopping ? "stopping" : "stop");
    $("[data-timer]").disabled = run.visiting || ["canceling", "unknown"].includes(run.status);
    countdown();
  }

  function workPlan(message, tasks) {
    if (run.visiting) return "";
    const jobs = tasks.filter(task => !task.office_from);
    const source = message.team_reference ? `<span>${t("teamSource")} · ${esc(message.team_reference)}</span>` : "";
    if (!jobs.length) return source && message.suggestions?.length ? `<div class="office-source">${source}</div>` : "";
    if (jobs.length === 1 && !source && tasks.length === 1) return "";
    const byID = new Map(tasks.map(task => [task.id, task]));
    const done = jobs.filter(task => task.status === "completed").length;
    const rows = jobs.map(task => {
      const pending = (task.dependencies || []).map(id => byID.get(id)).filter(dep => dep && dep.status !== "completed");
      const waits = [...new Set(pending.map(dep => dep.title))];
      const note = task.status === "waiting" && waits.length ? t("waitingFor") + " " + waits.join(" / ") : label(task.status);
      return `<li><strong>${esc(task.title)}</strong><span>${esc(note)}</span>
        ${task.detail && task.detail !== task.title ? `<p>${esc(task.detail)}</p>` : ""}</li>`;
    }).join("");
    return `<details class="office-plan"><summary>${t("workPlan")} · ${done}/${jobs.length} ${source}</summary><ol>${rows}</ol></details>`;
  }

  function hiringActions(message) {
    if (run.visiting || !message.suggestions?.length) return "";
    const current = new Set(run.office.members.filter(id=>inScope(run,id,message.scope)).map(id => profile(id).id));
    const choices = message.suggestions.filter(p => !current.has(p.id) && run.office.members.length < 13);
    return `<div class="office-hiring">
      ${message.scope ? `<small>${t("scopeApprove")} · ${esc(scopeLabel(message.scope))}</small>` : ""}
      ${choices.map(p => `<button type="button" class="secondary" data-recruit="${esc(p.id)}" data-for="${esc(message.request_id)}">＋ ${t("hire")} · ${esc(p.name)}</button>`).join("")}
      <button type="button" class="secondary" data-resume-request="${esc(message.request_id)}">${t("useCurrent")}</button>
    </div>`;
  }

  function resumeRequest(id) {
    const message = run.office.messages.find(m => m.request_id === id);
    if (!message || input.readOnly || input.disabled) return;
    if (input.value || draft().forward || draft().criteria?.length || hasUploads(draft())) return toast(t("draftInUse"));
    if (message.attachments?.length) draft().source = message;
    draft().criteria = message.criteria;
    draft().scope = message.scope;
    draft().scopeTags = message.scope_tags;
    draft().focus = message.focus;
    if (message.forward) {
      draft().forward = message.forward;
      draft().fileName = message.file_name;
    }
    insert(t("currentOnly") + "\n" + message.text);
  }

  function messageRows() {
    const rows = [];
    const phases = [...(run.history || []), run];
    const messages = run.office.messages;
    const add = (id, html, at) => rows.push([id, html, at ? Date.parse(at) : Infinity]);
    (run.office.events || []).forEach((event, i) => {
      const handoff = event.kind === "handoff" && event.handoffs?.length;
      const action = handoff ? `${t("handoff")} ${esc(event.recipient)}
        <button type="button" data-handoff="${i}">${t("handoffView")} (${event.handoffs.length})</button>` :
        t(event.kind === "handoff" ? "handoffEmpty" : event.kind);
      const pickup = event.kind==="left" && !run.visiting && !guest(event.member) && handoverOptions(run,event.member).length ?
        ` <button type="button" data-handover-from="${esc(event.member)}">${ops("pickup")}</button>` : "";
      add("event/" + i, `<div class="office-notice"><time>${time(event.at)}</time>${badge(event.member)}<span>${esc(event.name)} ${action}${pickup}</span></div>`, event.at);
    });
    if (!messages.length) {
      rows.push(["welcome", `<div class="office-welcome">
        <canvas width="128" height="80" data-face="coordinator" aria-hidden="true"></canvas>
        <h3>${run.visiting ? esc(run.title) : t("start")}</h3><p>${run.visiting ? exchange("watchHint") : t(run.office.members.length === 1 ? "welcome" : "guide")}</p>
        ${run.office.members.length === 1 ? `<button type="button" class="secondary" data-invite>＋ ${t("addMember")}</button>` : ""}
      </div>`]);
    }
    const bubble = (id, body, at, name, thread, index) => `<div class="office-line">${person(id, name, thread, index)}
      <div class="office-content"><div class="office-author"><strong>${esc(name || profile(id).name)}</strong>${badge(id)}<time>${time(at)}</time></div>${body}</div></div>`;
    messages.forEach((m, i) => {
      const phase = phases[i], prefix = m.request_id;
      const wait = m.canceled ? label("canceled") : !phase ? t("queued") : "";
      add(prefix, `<div class="office-line mine"><div class="office-content">
        <div class="office-author">${wait}<time>${time(m.sent_at)}</time><strong>${run.visiting ? exchange("owner") : t("me")}</strong></div>
        <div class="office-bubble">${m.private && !run.visiting ? `<small>▣ ${ops("private")}${m.assignment?.from?" · "+ops("transfer"):""}${m.references?.length?" · "+ops("libraryShort")+" "+m.references.length:""}</small>` : ""}${m.scope && !run.visiting ? `<small>▣ ${esc(scopeLabel(m.scope))}${m.focus ? " · " + esc(m.focus) : ""}</small>` : ""}${m.file_name ? `<small>↗ ${esc(m.file_name)}</small>` : ""}${esc(m.text)}${run.visiting ? "" : attachmentMarkup(m,run.id,esc) + criteriaMarkup(m.criteria, esc)}</div></div></div>`, m.sent_at);
      if (!phase || m.canceled) return;
      if (m.meeting) add(prefix+"/meeting",meetingMarkup(run,m,phase,esc),m.sent_at);
      if (phase.status === "planning") {
        const status = run.coordinator_status;
        add(prefix + "/routing", bubble("coordinator", `<span class="office-pending">${status === "approval" ? label(status) : t("routing")} …</span>`));
      }
      const end = m.finished_at || phase.completed_at || phase.updated_at;
      if (phase.summary) add(prefix + "/reply", bubble("coordinator", `<div class="office-bubble">${m.meeting ? minutesMarkup(m,phase):""}${esc(phase.summary)}${!run.visiting ? `<div class="office-text-controls"><button type="button" data-file-summary="${i}">▥ ${ops("file")}</button></div>`:""}</div>${hiringActions(m)}`, end, "", phase.coordinator_thread_id || phase.thread_id, i), end);
      if (!run.visiting) for (const file of phase.deliverables || []) {
        if (!file.task_id && file.download_url && /\.html$/i.test(file.name || "")) {
          add(prefix + "/chart/" + file.id, `<article class="office-file collaboration-deliverable">${renderDeliverable(file)}</article>`, end);
        }
      }
      const tasks = phase.tasks || [];
      const plan = m.meeting?"":workPlan(m, tasks);
      if (plan) add(prefix + "/plan", plan, m.sent_at);
      const events = [];
      for (const task of tasks) {
        const id = task.profile_id, k = prefix + "/" + task.id;
        const sender = task.office_from && tasks.find(other => other.profile_id === task.office_from);
        if (task.office_from) {
          events.push([task.office_asked_at, k + "/ask", bubble(task.office_from,
            `<div class="office-bubble"><b>@${esc(task.title)}</b> ${esc(task.detail)}</div>`, task.office_asked_at, sender?.title, sender?.thread_id)]);
        }
        const result = task.result;
        const files = (phase.deliverables || []).filter(f => f.task_id === task.id && (f.download_url || run.visiting && f.preview_url));
        const header = m.meeting ? meetingLabel(m,task) : task.office_from ? `<small>↳ @${esc(sender?.title || profile(task.office_from).name)}</small>` :
          task.detail !== task.title ? `<small>${t("assignment")} · ${esc(task.detail)}</small>` : "";
        const state = task.status === "completed" && (result || files.length) ? "" :
          `<span class="office-pending" data-status="${esc(task.status)}">${label(task.status)}${busy.has(task.status) ? " …" : ""}</span>`;
        const progress = (task.office_progress || []).map(line => `<p class="office-progress">${esc(line)}</p>`).join("");
        const controls = result && !run.visiting ? `<div class="office-text-controls">
          <button type="button" data-quote>↗ ${t("forward")}</button>
          ${!guest(id) && run.office.members.includes(id) ? `<button type="button" data-rework>↶ ${t("rework")}</button>` : ""}
          <button type="button" data-save>↓ ${t("textFile")}</button>
          <button type="button" data-file-record>▥ ${ops("file")}</button></div>` : "";
        events.push([task.office_finished_at, k, bubble(id, `<div class="office-bubble" data-phase="${i}" data-result="${esc(task.id)}">${header}${progress}${state}${task.error ? `<small class="office-error">${esc(task.error)}</small>` : ""}${result ? `<p>${esc(result)}</p>` : ""}${task.plan_change && !run.visiting ? `<small class="role-plan-note">${esc(planNote(task,phase.tasks))}</small>` : ""}${controls}</div>`, task.office_finished_at, task.title, task.thread_id)]);
        for (const file of files) {
          events.push([task.office_finished_at, k + "/" + file.id, `<article class="office-file collaboration-deliverable" data-phase="${i}" data-result="${esc(task.id)}">
            ${renderDeliverable(file)}${run.visiting ? "" : `<button type="button" class="office-forward" data-file="${esc(file.id)}">↗ ${t("forward")}</button>`}</article>`]);
        }
      }
      for (const [at, k, markup] of events) add(k, markup, at || (phase !== run || !active() ? end : null));
      const delivery = !run.visiting && deliveryFor(m,phase);
      if (delivery) add(prefix + "/review", receiptMarkup(m, delivery, esc), end);
      if (phase.error) add(prefix + "/error", `<div class="office-note">${esc(phase.error)} ${phase.status === "unknown" ? `<button type="button" class="secondary" data-action="reconcile">${t("reconcile")}</button>` : ""}</div>`, end);
      if (phase.status === "canceled" || phase.status === "canceling") add(prefix + "/stop", `<div class="office-note">${phase.status === "canceling" ? t("stopping") : t(m.timed_out || phase === run && run.office.timed_out ? "expired" : "stopped")}</div>`, end);
    });
    return messages.length ? rows.sort((a,b) => a[2] - b[2]) : rows;
  }

  function paintLog() {
    const follow = !entries.size || isNearEnd(log);
    let cursor = log.firstElementChild;
    const keep = new Set();
    for (const [id, html] of messageRows()) {
      keep.add(id);
      let el = entries.get(id);
      if (!el) {
        el = document.createElement("div");
        entries.set(id, el);
      }
      if (el.markup !== html) {
        const expanded = el.querySelector(".office-plan[open]");
        el.innerHTML = html;
        if (expanded) el.querySelector(".office-plan")?.setAttribute("open", "");
        el.markup = html;
        portraits(el);
      }
      if (el !== cursor) log.insertBefore(el, cursor);
      cursor = el.nextElementSibling;
    }
    for (const [id, el] of entries) {
      if (!keep.has(id)) { el.remove(); entries.delete(id); }
    }
    if (follow) log.scrollTop = log.scrollHeight;
    $(".office-new").hidden = isNearEnd(log);
  }

  function externalRecipients() {
    return selectedScope() ? [] : officeExternalRecipients(input.value, run.office, run.role_profiles);
  }
  function wrongMentions() {
    if (!selectedScope()) return [];
    return officeMentions(input.value,run.office,run.role_profiles).filter(m=>m.id !== "*" && !eligible(m.id));
  }

  function paintLocation(d) {
    const button = $("[data-work-scope]"), route = $(".office-route");
    button.disabled = input.disabled || input.readOnly;
    button.toggleAttribute("data-pinned", !!d.scope);
    const label = d.scope ? scopeLabel(d.scope) + (d.focus ? " · " + d.focus : "") : t("anyScope");
    button.querySelector("span").textContent = t("scope") + " · " + label;
    button.title = label;
    const wrong = wrongMentions()[0];
    const available = run.office.members.slice(1).filter(eligible);
    const pc = d.scope && deviceFor(d.scope.device_id);
    let html = "";
    if (d.scope && !d.pending && !matchesTags({tags:deviceTags(d.scope.device_id)},d.scopeTags || [])) {
      send.disabled = true;
      html = `<span>${tr("error.tags.mismatch")}</span>`;
    } else if (wrong && !d.pending) {
      send.disabled = true;
      const suggested = profile(wrong.id);
      const options = available.map(id=>`<button type="button" data-reassign="${esc(id)}">${t("scopeUse")} @${esc(profile(id).name)}</button>`).join("");
      const hireRole = !guest(wrong.id) && !available.some(id=>profile(id).id === suggested.id);
      html = `<span>@${esc(suggested.name)} · ${t("scopeMismatch")}</span>
        ${options}<button type="button" data-hire-local="${hireRole ? esc(suggested.id) : ""}">＋ ${t(hireRole ? "scopeRole" : "scopeNew")}</button>`;
    } else if (d.scope && (!pc || !deviceReady(pc))) {
      html = `<span>${t("scopeWait")}</span>`;
    } else if (d.scope && !available.length && (input.value.trim() || !run.office.messages.at(-1)?.suggestions?.length)) {
      html = `<span>${t("scopeMissing")}</span><button type="button" data-hire-local="">＋ ${t("scopeNew")}</button>`;
    }
    if (route.markup !== html) route.innerHTML = route.markup = html;
    route.hidden = !html;
  }

  function chooseLocation() {
    const d = draft();
    if (input.disabled || input.readOnly) return;
    const form = dialog(t("scope"),scopeFields(false),t("scopeApply"));
    const picker = bindScope({form, initial:d.scope, initialTags:d.scopeTags, focus:d.focus, ...scopeConfig()});
    const apply = (clear,quick) => {
      if (!clear && !picker.validate()) return;
      d.scope = clear ? undefined : picker.value();
      d.scopeTags = clear ? undefined : picker.tags();
      d.focus = clear ? "" : form.querySelector("[data-scope-focus]").value.trim();
      d.error = "";
      modal.close();
      clearSuggestions();
      paintComposer();
      if (quick) insert(t("scope"+quick+"Text"));
    };
    form.onsubmit = event=>{event.preventDefault(); apply(false);};
    form.querySelector("[data-clear-scope]").onclick = ()=>apply(true);
    for (const b of form.querySelectorAll("[data-quick]")) b.onclick = ()=>apply(false,b.dataset.quick);
  }

  function reassign(id) {
    const from = wrongMentions()[0];
    if (!from || !eligible(id) || input.disabled || input.readOnly) return;
    for (const part of wrongMentions().reverse()) {
      if (part.id === from.id) input.setRangeText(profile(id).name,part.at,part.at+part.length,"preserve");
    }
    draft().text = input.value;
    draft().error = "";
    paintComposer();
  }

  function paintComposer() {
    const d = draft();
    const outside = externalRecipients();
    const named = officeMentions(input.value,run.office,run.role_profiles);
    const worker = named.length === 1 && named[0].id !== "*" ? named[0].id : "";
    const scope = d.scope || (worker ? seatScope(run,worker) : roomScope(run));
    const target = deviceFor(scope.device_id);
    skillTarget(input, run.visiting || outside.length || !target?.online ? "" : scope.device_id, scope.project_id);
    input.title = input.dataset.skillTarget ? tr("skills.hint") : "";
    input.readOnly = !!d.pending;
    input.disabled = ["unknown", "canceling"].includes(run.status);
    send.disabled = input.disabled || !!d.sending || !input.value.trim();
    send.textContent = !d.pending && outside.length ? exchange("send") : t(d.sending ? "sending" : d.pending ? "retry" : "send");
    for (const button of root.querySelectorAll(".office-shortcuts button")) {
      button.disabled = input.disabled || input.readOnly;
    }
    $("[data-meet]").disabled = input.disabled || input.readOnly;
    const pinCount = run.office.pins?.filter(p=>sameScope(p.scope,d.scope||roomScope(run))).length || 0;
    $("[data-library-label]").textContent=ops("libraryShort")+(pinCount?" · "+pinCount:"");
    operations.syncActivity();
    const count = d.criteria?.length || 0;
    const checks = $("[data-checks]");
    checks.querySelector("span").textContent = count ? t("quickCriteria") + " " + count : t("quickCriteria");
    checks.setAttribute("aria-label", t("criteria") + (count ? " · " + count : ""));
    checks.toggleAttribute("data-filled", !!count);
    warning.textContent = d.error || (input.disabled ? run.status === "unknown" ? t("disabled") : t("stopping") : "");
    if (d.reworkRevision != null && !run.office.members.includes(d.reworkTarget)) {
      warning.textContent = t("revoked");
      send.disabled = true;
    }
    if (outside.length && (count || hasUploads(d))) {
      warning.textContent = tr(hasUploads(d) ? "error.office.filesPrivate" : "error.office.private");
      send.disabled = true;
    }
    if (!warning.textContent && outside.length) {
      warning.textContent = d.forward ? tr("error.exchange.recipients") :
        exchange("disclose") + " · " + outside.map(id => profile(id).name).join(" / ");
      if (d.forward) send.disabled = true;
    }
    if (d.source && !sameScopeChoice(d.scope,d.source.scope)) {
      warning.textContent = tr("error.office.filesSource");
      send.disabled = true;
    }
    if (!warning.textContent && hasUploads(d) && !input.value.trim()) warning.textContent = t("fileInstruction");
    uploads.paint(d);
    paintLocation(d);
    const forwarding = $("[data-forwarding]");
    forwarding.hidden = !d.forward;
    forwarding.querySelector("span").textContent = d.forward ? "↗ " + d.fileName + " · " + t("forwardHelp") : "";
    $("[data-unforward]").disabled = input.readOnly;
  }

  function clearSuggestions() {
    suggestionStart = -1;
    suggestions = [];
    mentions.hidden = true;
    input.removeAttribute("aria-activedescendant");
  }
  function suggest() {
    if (!run || input.disabled || input.readOnly || input.selectionStart !== input.selectionEnd) return clearSuggestions();
    const before = input.value.slice(0, input.selectionStart);
    const start = before.lastIndexOf("@");
    if (start < 0 || /[A-Za-z0-9._+-]/.test(before[start - 1] || "")) return clearSuggestions();
    const query = before.slice(start + 1).toLowerCase();
    if (/[\r\n]/.test(query)) return clearSuggestions();
    const workers = run.office.members.filter(id => id !== "coordinator" && eligible(id));
    suggestions = workers.filter(id => profile(id).name.toLowerCase().includes(query));
    if (workers.length && [t("everyone"), "all", "全体"].some(name => name.toLowerCase().includes(query))) suggestions.unshift("*");
    if (!suggestions.length) {
      clearSuggestions();
      if (workers.length || query) return;
      mentions.innerHTML = `<button type="button" data-invite>＋ ${t("addMember")}</button>`;
      mentions.hidden = false;
      return;
    }
    suggestionStart = start;
    highlight = 0;
    mentions.innerHTML = suggestions.map((id, i) => `<button type="button" tabindex="-1" id="office-option-${i}" role="option" data-suggest="${i}">${id === "*" ? `<b>＠</b> ${t("everyone")} · ${workers.length}` : `<canvas width="28" height="28" data-face="${esc(id)}"></canvas>${esc(profile(id).name)}${badge(id)}`}</button>`).join("");
    portraits(mentions);
    mentions.hidden = false;
    highlightSuggestion();
  }
  function highlightSuggestion() {
    for (const [i, item] of Array.from(mentions.children).entries()) item.setAttribute("aria-selected", String(i === highlight));
    input.setAttribute("aria-activedescendant", "office-option-" + highlight);
    mentions.children[highlight]?.scrollIntoView({ block: "nearest" });
  }
  function insert(text, start = input.selectionStart) {
    if (input.disabled || input.readOnly) return;
    input.focus();
    input.setRangeText(text, start, input.selectionEnd, "end");
    draft().text = input.value;
    paintComposer();
    clearSuggestions();
  }
  function mention(id, start = input.selectionStart) {
    const space = /[A-Za-z0-9._+-]/.test(input.value[start - 1] || "") ? " " : "";
    insert(space + "@" + (id === "*" ? t("everyone") : profile(id).name) + " ", start);
  }
  input.addEventListener("input", event => {
    draft().text = input.value;
    draft().error = "";
    paintComposer();
    if (!event.isComposing) suggest();
  });
  input.addEventListener("compositionend", suggest);
  input.addEventListener("click", suggest);
  input.addEventListener("keydown", event => {
    if (event.isComposing || event.keyCode === 229) return;
    if (!mentions.hidden) {
      if (!suggestions.length) {
        clearSuggestions();
        if (event.key === "Enter" && !event.shiftKey) {
          event.preventDefault();
          void hire();
        }
        return;
      }
      if (["ArrowDown", "ArrowUp"].includes(event.key)) {
        event.preventDefault();
        highlight = (highlight + (event.key === "ArrowDown" ? 1 : -1) + suggestions.length) % suggestions.length;
        highlightSuggestion();
        return;
      }
      if (event.key === "Escape") { clearSuggestions(); return; }
      if (event.key === "Tab" || event.key === "Enter" && !event.shiftKey) {
        event.preventDefault();
        mention(suggestions[highlight], suggestionStart);
        return;
      }
      if (["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) clearSuggestions();
    }
    if (event.key === "Enter" && !event.shiftKey && !send.disabled) {
      event.preventDefault();
      send.form.requestSubmit(send);
    }
  });
  mentions.addEventListener("mousedown", event => event.preventDefault());
  send.form.addEventListener("submit", async event => {
    event.preventDefault();
    if (send.disabled || !run || run.visiting) return;
    const id = run.id, d = draft(), scope = generation;
    if (new TextEncoder().encode(input.value.trim()).length > 8000) {
      d.error = t("tooLong");
      paintComposer();
      return;
    }
    d.pending ??= { request_id: requestID(), text: input.value.trim(), forward: d.forward,
      share_with: externalRecipients(), criteria: d.criteria, rework_revision: d.reworkRevision,
      scope: d.scope, scope_tags:d.scopeTags, focus: d.focus };
    d.sending = true;
    d.error = "";
    paintComposer();
    clearSuggestions();
    try {
      await prepareUploads(d);
      if (generation !== scope) return;
    } catch {
      d.pending = null;
      d.sending = false;
      d.error = t("fileReadError");
      if (scope === generation && run?.id === id) paintComposer();
      return;
    }
    try {
      const result = await api(path(id, "/office/messages"), { method: "POST", body: d.pending });
      if (generation !== scope) return;
      drafts.set(id, nextDraft(d));
      if (run?.id === id) input.value = "";
      update(result);
      if (run?.id === id) {
        log.scrollTop = log.scrollHeight;
        input.focus();
      }
    } catch (error) {
      if (generation !== scope) return;
      if (error.http >= 400 && error.http < 500 && error.http !== 408) {
        d.pending = null;
        d.error = error.message;
      } else {
        d.error = t("uncertain");
        void refresh();
      }
    } finally {
      d.sending = false;
      if (scope === generation && run?.id === id) paintComposer();
    }
  });

  const detailLocation = () => selectedLocation ||
    (selected === "coordinator" ? activeLocation() : seatScope(run,selected));
  function detailThread() {
    if (!selected || run?.visiting || guest(selected)) return;
    const id = selectedThread || latest(selected);
    if (!id) return;
    const target = detailLocation();
    return { id, device_id:target.device_id, kind:deviceFor(target.device_id)?.kind };
  }
  function clearThread() {
    clearTimeout(detailTimer);
    detailVersion++;
    detailStamp = "";
    renderChatApprovals?.(null, approvals);
    approvals.hidden = true;
    threadLog.replaceChildren();
  }
  function closeDetail() {
    selected = selectedThread = "";
    selectedLocation = undefined;
    drawer.hidden = true;
    clearThread();
    if (run) paintRoster();
  }
  function showDetail(id, thread = "", index = "") {
    clearThread();
    selected = id;
    selectedThread = thread;
    selectedLocation = id === "coordinator" && thread && index !== "" ?
      run.office.messages[Number(index)]?.scope || roomScope(run) : undefined;
    drawer.hidden = false;
    $(".office-detail h3").textContent = profile(id).name + " · " + t("session");
    paintRoster();
    void readDetail();
  }
  function threadRow(m) {
    const text = m.text || "", at = `<time>${time(m.created_at)}</time>`;
    const raw = title => `<details><summary>${esc(title)}</summary><p>${esc(text)}</p></details>`;
    if (m.role === "tool") return raw(tr("app.17337902d6") + " · " + time(m.created_at));
    const mine = m.role === "user";
    let body = `<p>${esc(text)}</p>`;
    if (mine && /AgentTeam office(?: coordinator)?\./.test(text)) {
      // Only surface verbatim user text from this room. Keep the complete
      // model input inspectable without attributing routing instructions to the user.
      const message = run.office.messages.findLast(msg => text.includes("Current user message: " + msg.text + "\n") ||
        text.endsWith("Current user message: " + msg.text));
      if (!message) return raw(t("originalInput") + " · " + time(m.created_at));
      const after = text.slice(text.lastIndexOf("Current user message: " + message.text) + "Current user message: ".length + message.text.length);
      const relay = after.match(/\nDirect (?:question|reply) from ([^\n]+?): ([\s\S]*?)\n(?:Answer that specific question|Resume your original assignment now)/);
      if (relay) {
        return `<article><div class="office-author"><b>${esc(relay[1])}</b>${at}</div><p>${esc(relay[2])}</p>${raw(t("originalInput"))}</article>`;
      }
      body = `<p>${esc(message.text)}</p>${raw(t("originalInput"))}`;
    } else if (m.role === "assistant" && /"(office_ask|assignments|reply)"\s*:/.test(text)) {
      let data;
      try { data = JSON.parse(text.trim().replace(/^\x60{3}(?:json)?\s*|\x60{3}$/gi, "")); } catch { /* ordinary text */ }
      const ask = data?.office_ask;
      let brief;
      if (ask && typeof ask.text === "string" && profile(ask.to)?.name) brief = "@" + profile(ask.to).name + " " + ask.text;
      if (selected === "coordinator" && Array.isArray(data?.assignments)) {
        brief = data.assignments.filter(a => a && profile(a.member_id)?.name && typeof a.detail === "string")
          .map(a => "@" + profile(a.member_id).name + " " + a.detail).join("\n");
      }
      if (selected === "coordinator" && typeof data?.reply === "string") brief = data.reply;
      if (brief) body = `<p>${esc(brief)}</p>${raw(t("originalReply"))}`;
    }
    const name = mine ? t("me") : m.role === "assistant" ? profile(selected).name : "AgentTeam";
    const charts = threadCharts(m,detailThread(),tr);
    return `<article class="${mine ? "mine" : ""}"><div class="office-author">${mine ? at : ""}<b>${esc(name)}</b>${mine ? "" : at}</div>${body}${charts?.outerHTML || ""}</article>`;
  }
  async function readDetail() {
    clearTimeout(detailTimer);
    if (!run || !selected || document.hidden) return;
    const scope = ++detailVersion;
    const dest = detailThread();
    const place = $(".office-seat-details");
    place.hidden = run.visiting || guest(selected);
    const loc = detailLocation();
    place.textContent = place.hidden ? "" : [scopeLabel(loc),...deviceTags(loc.device_id).map(tagLabel)].join(" · ");
    $("[data-full]").hidden = !dest;
    if (run.visiting || guest(selected)) {
      const rows = [];
      for (const phase of [...(run.history || []),run]) {
        if (selected === "coordinator" && phase.summary) rows.push(phase.summary);
        for (const task of phase.tasks || []) {
          if (task.office_from === selected) rows.push("@" + task.title + " " + task.detail);
          if (task.profile_id === selected) rows.push(...(task.office_progress || []), task.result || label(task.status));
        }
      }
      const html = `<p class="fine">${exchange(guest(selected) ? "externalDetail" : "watchHint")}</p>` +
        rows.map(text=>`<article><p>${esc(text)}</p></article>`).join("");
      if (detailStamp !== html) { threadLog.innerHTML = detailStamp = html; threadLog.scrollTop = threadLog.scrollHeight; }
      return;
    }
    const canRead = () => !!dest && !!deviceFor(dest.device_id) && deviceReady(deviceFor(dest.device_id));
    if (!canRead()) {
      threadLog.textContent = t(dest ? "threadOffline" : "noThread");
      renderChatApprovals?.(null, approvals);
      approvals.hidden = true;
      detailStamp = "";
      return;
    }
    if (!detailStamp) threadLog.textContent = t("threadLoading");
    try {
      const thread = await readChatThread(dest);
      if (scope !== detailVersion) return;
      const rows = (thread.messages || []).map(threadRow).join("") || esc(t("noThread"));
      if (detailStamp !== rows) {
        const follow = !detailStamp || isNearEnd(threadLog);
        const expanded = [...threadLog.querySelectorAll("details")].map(el => el.open);
        threadLog.innerHTML = rows;
        threadLog.querySelectorAll("details").forEach((el, i) => el.open = !!expanded[i]);
        detailStamp = rows;
        if (follow) threadLog.scrollTop = threadLog.scrollHeight;
      }
      const current = () => run && detailThread()?.id === dest.id && detailThread()?.device_id === dest.device_id;
      renderChatApprovals?.(thread, approvals, {
        canRespond: canRead(), isCurrent: current,
        onUpdate: () => { if (current()) { void readDetail(); void refresh(); } },
      });
      approvals.hidden = !approvals.childElementCount;
    } catch (error) {
      if (scope !== detailVersion) return;
      threadLog.textContent = error.message;
      detailStamp = "";
    }
    if (scope === detailVersion) detailTimer = setTimeout(readDetail, active() ? 1800 : 6000);
  }

  function dialog(title, html, submit) {
    modal.innerHTML = `<form>
      <div class="dialog-heading"><h2>${esc(title)}</h2><button class="icon-button" type="button" data-back aria-label="${t("close")}">×</button></div>
      ${html}<div class="office-error" role="alert"></div>
      ${submit ? `<div class="collaboration-actions"><button class="secondary" type="button" data-back>${t("close")}</button><button type="submit" class="primary">${esc(submit)}</button></div>` : ""}
    </form>`;
    modal.setAttribute("aria-label", title);
    const form = modal.querySelector("form");
    form.onsubmit = e => e.preventDefault();
    if (!modal.open) modal.showModal();
    modal.scrollTop = 0;
    return form;
  }
  async function save(form, method, suffix, body, keepOpen = false) {
    const id = run.id, scope = generation;
    const errorBox = form.querySelector("[role=alert]");
    if (form.dataset.saving) return;
    form.dataset.saving = "true";
    errorBox.textContent = "";
    try {
      const result = await api(path(id, suffix), { method, body });
      if (scope !== generation) return;
      if (!keepOpen && modal.contains(form)) modal.close();
      update(result);
      return true;
    } catch (error) {
      errorBox.textContent = error.message;
      if (scope === generation) void refresh();
    } finally {
      delete form.dataset.saving;
    }
  }
  function saveMember(form, id, changes) {
    const edit_revision = run.office.edit_revision;
    form.onsubmit = event => {
      event.preventDefault();
      void save(form, "PUT", "/office/members/" + encodeURIComponent(id), { edit_revision, ...changes() });
    };
  }
  async function hire(suggestedID, initial = selectedScope(), initialTags = draft().scopeTags) {
    const form = dialog(t("addMember"), `${scopeFields(true)}<input type="search" autofocus aria-label="${t("search")}" placeholder="${t("search")}">
      <label class="template-owner-filter" ${suggestedID ? "hidden" : ""}><input type="checkbox" data-more-roles>${tr("browse.specialists")}</label>
      <div class="office-candidates">${t("loading")}</div>`);
    const list = form.querySelector(".office-candidates");
    const search = form.querySelector('[type="search"]');
    if (suggestedID) search.hidden = true;
    const picker = bindScope({form, initial, initialTags, ...scopeConfig(), changed:()=>search.oninput?.()});
    try {
      const catalog = await api("/api/collaboration/roles");
      if (!modal.open || !modal.contains(form)) return;
      const candidates = Object.values(catalog).filter(p => p.role !== "coordinator" && p.versions.length)
        .sort((a,b) => Number(b.preference === "favorite") - Number(a.preference === "favorite") || Number(b.builtin) - Number(a.builtin));
      function paint() {
        const query = search.value.trim().toLowerCase();
        const used = new Set(run.office.members.filter(id=>inScope(run,id,picker.value())).map(id => profile(id).id));
        list.innerHTML = candidates.filter(c => (!suggestedID || c.id === suggestedID) && !used.has(c.id) && (suggestedID || query || c.preference !== "hidden" && (form.querySelector("[data-more-roles]").checked || commonRole(c))) &&
          c.versions.some(v => (c.id + " " + v.name + " " + v.prompt).toLowerCase().includes(query))).map(c => {
          const p = c.versions.find(v => v.version === c.preferred_version) || c.versions.at(-1);
          return `<article data-candidate="${esc(c.id)}"><canvas width="128" height="80" aria-hidden="true"></canvas>
            <div><strong>${esc(p.name)}</strong>
            <select aria-label="${t("version")}" ${c.versions.length === 1 ? "hidden" : ""}>${c.versions.map(v => `<option value="${v.version}" ${p.version === v.version ? "selected" : ""}>v${v.version} · ${esc(v.name)}</option>`).join("")}</select>
            <details><summary>${t("roleInfo")}</summary><p>${esc(p.prompt)}</p></details></div>
            <button type="button" class="secondary" data-hire ${!picker.ready() || run.office.members.length >= 13 ? "disabled" : ""}>${t("hire")}</button></article>`;
        }).join("") || `<p class="fine">${t("none")}</p>`;
        for (const row of list.querySelectorAll("[data-candidate]")) {
          const id = row.dataset.candidate, c = catalog[id], field = row.querySelector("select");
          paintCollaborationPortrait(row.querySelector("canvas"), style(c), key(id));
          field.onchange = () => {
            const p = c.versions.find(v => v.version === Number(field.value));
            row.querySelector("strong").textContent = p.name;
            row.querySelector("p").textContent = p.prompt;
          };
          row.querySelector("button").onclick = async () => {
            if (!picker.validate()) return;
            await save(form, "POST", "/office/members", { id, version: Number(field.value), scope:picker.value(), tags:picker.tags() }, !suggestedID);
            if (modal.open && modal.contains(form)) paint();
          };
        }
      }
      search.oninput = form.querySelector("[data-more-roles]").onchange = paint;
      paint();
    } catch (error) { list.textContent = error.message; }
  }

  function more(button) {
    const id = button.dataset.more;
    const actions = guest(id) ? ["mention","rename","release"] :
      [...(id === "coordinator" ? [] : ["mention"]), "rename", "edit", "import", "export", ...(id === "coordinator" ? [] : ["handover","fire"])];
    menu.innerHTML = actions.map(k => `<button type="button" data-option="${k}">${k === "release" ? exchange(k) : t(k)}</button>`).join("");
    menu.dataset.member = id;
    menu.hidden = false;
    const box = button.getBoundingClientRect();
    menu.style.left = Math.max(8, Math.min(box.left, innerWidth - menu.offsetWidth - 8)) + "px";
    menu.style.top = Math.max(8, Math.min(box.bottom, innerHeight - menu.offsetHeight - 8)) + "px";
    menu.querySelector("button").focus({ preventScroll: true });
  }

  async function memberAction(id, action) {
    menu.hidden = true;
    if (!run.office.members.includes(id)) return;
    const p = profile(id);
    const name = `<label>${t("name")}<input name="member" required maxlength="100" value="${esc(p.name)}"></label>`;
    if (action === "handover") return operations.handover(id);
    if (action === "mention") return mention(id);
    if (action === "export") return downloadDocument(roleDocument(p));
    if (action === "fire" || action === "release") {
      const title = guest(id) ? exchange("release") : t("fire");
      const form = dialog(title, `<p>${esc(p.name)}</p><p class="fine">${guest(id) ? exchange("releaseConfirm") : t("fireConfirm")}</p>`, title);
      form.querySelector("[type=submit]").className = "danger";
      form.onsubmit = event => {
        event.preventDefault();
        void save(form, "DELETE", "/office/members/" + encodeURIComponent(id));
      };
      return;
    }
    if (action === "rename") {
      const form = dialog(t("rename"), name, t("save"));
      saveMember(form, id, () => ({ name: form.elements.member.value, prompt: p.prompt }));
      form.elements.member.select();
      return;
    }
    const form = dialog(t(action), `<p class="fine">${t("local")}</p>
      <label>${t("version")}<select name="version"><option value="0">${t("current")}</option></select></label>
      ${name}<label>${t("prompt")}<textarea name="prompt" rows="10" required>${esc(p.prompt)}</textarea></label>
      <label>${t("import")}<input name="file" type="file" accept=".json,application/json"></label>`, t("save"));
    const { version, member, prompt, file } = form.elements;
    const fields = item => { member.value = item.name; prompt.value = item.prompt; };
    member.oninput = prompt.oninput = () => version.value = "0";
    file.onchange = async () => {
      const errorBox = form.querySelector("[role=alert]");
      try {
        if (!file.files.length) return;
        if (file.files[0].size > 128 * 1024) throw new Error(t("wrongRole"));
        const doc = parseDocument(await file.files[0].text(), roleFormat);
        if (doc.role !== p.role || typeof doc.name !== "string" || typeof doc.prompt !== "string") throw new Error(t("wrongRole"));
        version.value = "0";
        fields(doc);
        errorBox.textContent = "";
      } catch (error) { errorBox.textContent = error.message; }
    };
    saveMember(form, id, () => version.value !== "0" ? { version: Number(version.value) } : { name: member.value, prompt: prompt.value });
    if (action === "import") file.click();
    try {
      const catalog = await api("/api/collaboration/roles");
      const versions = (catalog[p.id]?.versions || []).map(v =>
        id === "coordinator" && v.version === 1 && !v.created_at && run?.office.language === document.documentElement.lang
          ? { ...v, name: t("coordinator"), prompt: t("secretaryPrompt") } : v);
      for (const v of versions) version.add(new Option("v" + v.version + " · " + v.name, v.version));
      version.onchange = () => fields(versions.find(v => v.version === Number(version.value)) || p);
    } catch (error) { form.querySelector("[role=alert]").textContent = error.message; }
  }

  function changeTimer() {
    const target = { revision: run.revision, timer_revision: run.office.timer_revision, session_id: run.office.session_id };
    const form = dialog(t("timer"), `<label>${t("minutes")}<input name="minutes" type="number" min="1" max="4320" required value="${run.office.minutes}"></label>
      <p class="fine">${t("timerHelp")}</p>`, t("timerStart"));
    const off = form.querySelector(".collaboration-actions [data-back]");
    off.removeAttribute("data-back");
    off.setAttribute("data-timer-off", "");
    off.textContent = t("timerDisable");
    off.disabled = !!run.office.timer_disabled;
    off.onclick = () => void save(form, "PUT", "/office/timer", { ...target, disable: true });
    form.onsubmit = event => {
      event.preventDefault();
      void save(form, "PUT", "/office/timer", { ...target, minutes: Number(form.elements.minutes.value) });
    };
    form.elements.minutes.select();
  }
  async function stop() {
    if (!run || stopping || !active()) return;
    const button = $("[data-stop]"), scope = generation, id = run.id;
    stopping = true;
    if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
      const animation = new Image();
      animation.alt = "";
      animation.onload = () => {
        if (!button.contains(animation)) return;
        animation.className = "playing";
        setTimeout(() => animation.remove(), 800);
      };
      animation.onerror = () => animation.remove();
      animation.src = "/brand/office-stop.gif?press=" + requestID();
      button.querySelector("img")?.remove();
      button.prepend(animation);
      button.animate?.([{ boxShadow: "0 0 0 0 #ff7373" }, { boxShadow: "0 0 0 14px transparent" }], 760);
    }
    paintHeader();
    try {
      const result = await api(path(id, "/action"), { method: "POST",
        body: { action: "cancel", revision: run.revision, office_session: run.office.session_id } });
      if (scope === generation) update(result);
    } catch (error) {
      if (scope === generation) { toast(error.message); void refresh(); }
    } finally {
      if (run?.id === id && generation === scope) { stopping = false; paintHeader(); }
    }
  }

  function showHandoff(event) {
    const rows = event.handoffs.map(ref => {
      const index = run.office.messages.findIndex(m => m.request_id === ref.message_id);
      const phase = run.history?.[index] || run;
      const task = phase.tasks.find(t => t.id === ref.task_id);
      if (!task) return "";
      const files = (phase.deliverables || []).filter(f=>f.task_id === task.id && f.download_url);
      return `<article><strong>${esc(task.title)}</strong><p class="exchange-message">${esc(task.result || "")}</p>
        ${files.map(file=>`<div class="collaboration-deliverable">${renderDeliverable(file)}</div>`).join("")}</article>`;
    });
    dialog(event.name+" · "+t("handoffView"),rows.join(""));
  }
  function pickOutput(action) {
    const items = [];
    const phases = [...(run.history || []), run];
    for (let index = phases.length - 1; index >= 0; index--) {
      const phase = phases[index];
      for (const task of phase.tasks || []) {
        if (task.status !== "completed" || action === "rework" && (!run.office.members.includes(task.profile_id) || guest(task.profile_id))) continue;
        for (const file of phase.deliverables || []) {
          if (file.download_url && file.task_id === task.id) items.push({ index, task, file });
        }
        if (task.result) items.push({ index, task });
      }
    }
    const options = items.map(({task, file}, i) => `<button type="button" data-choice="${i}">
      <strong>${esc(task.title)}</strong> <time>${time(task.office_finished_at)}</time>
      <span>${file ? "↗ " + esc(file.name) : esc(task.result.slice(0, 130))}</span></button>`).join("");
    const form = dialog(t(action === "rework" ? "rework" : "forwardOutput"),
      `<div class="office-outputs">${options || esc(t("noOutputs"))}</div>`);
    form.onclick = event => {
      const b = event.target.closest("[data-choice]");
      if (!b) return;
      const {index, task, file} = items[Number(b.dataset.choice)];
      modal.close();
      reference(index, task, file, action === "rework");
    };
  }

  function jumpTo(key) {
    const row = entries.get(key);
    if (!row) return toast(tr("desk.noLongerAvailable"));
    if (modal.open) modal.close();
    closeDetail();
    expandRoster(false);
    row.scrollIntoView({ block:"center" });
    row.tabIndex = -1;
    row.focus({ preventScroll:true });
    row.classList.add("office-target");
    setTimeout(() => row.classList.remove("office-target"), 2400);
  }

  function review(request) {
    openReview({ run, request, dialog, save, esc, toast, renderDeliverable, jump:jumpTo,
      returnDraft(index, worker, revision, remaining, error) {
        const d = draft();
        if (input.readOnly || input.disabled || input.value.trim() || d.criteria?.length || d.forward || hasUploads(d)) {
          error.textContent = t("draftInUse");
          return;
        }
        const m = run.office.messages[index];
        if (!worker || !run.office.members.includes(worker.profile_id) || m?.request_id !== request ||
            (m.review?.revision || 0) !== revision) {
          error.textContent = t("reviewOld");
          return;
        }
        modal.close();
        d.forward = {message_id:request, task_id:worker.id, file_id:""};
        d.fileName = t("reviewRequest") + " · " + worker.title + " · " + worker.result.slice(0,60);
        d.scope = m.scope || seatScope(run,worker.profile_id);
        d.scopeTags = m.scope_tags;
        d.focus = m.focus;
        d.reworkRevision = revision;
        d.reworkTarget = worker.profile_id;
        d.criteria = remaining;
        input.select();
        insert("@" + profile(worker.profile_id).name + " " + t(remaining.length ? "reviewFix" : "reworkPrompt") + " ");
      },
    });
  }

  function removeReference() {
    const d = draft();
    delete d.forward;
    delete d.reworkRevision;
    delete d.reworkTarget;
    d.error = "";
    paintComposer();
  }

  function reference(index, task, file, rework) {
    if (input.disabled || input.readOnly) return;
    if (draft().reworkRevision != null) return toast(t("draftInUse"));
    draft().forward = { message_id: run.office.messages[index].request_id, task_id: task.id, file_id: file?.id || "" };
    draft().fileName = file?.name || task.title + " · " + task.result.slice(0, 60);
    paintComposer();
    input.focus();
    input.setSelectionRange(0, 0);
    if (rework) insert("@" + profile(task.profile_id).name + " " + t("reworkPrompt") + " ");
    else if (run.office.members.length > 1) { insert("@"); suggest(); }
  }
  function resultAction(button) {
    const el = button.closest("[data-result]");
    const index = Number(el.dataset.phase), phase = run.history?.[index] || run;
    const task = phase.tasks.find(task => task.id === el.dataset.result);
    if (button.hasAttribute("data-file-record")) {
      const m=run.office.messages[index];
      const scope=m.scope || (guest(task.profile_id)?roomScope(run):seatScope(run,task.profile_id));
      return operations.writeNote("note",task.title+" · "+m.text,task.result,scope);
    }
    if (button.hasAttribute("data-save")) {
      const a = document.createElement("a");
      a.href = URL.createObjectURL(new Blob([task.result], { type: "text/plain;charset=utf-8" }));
      a.download = task.title.replace(/[\\/:*?"<>|]/g, "_") + ".txt";
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 1000);
      return;
    }
    if (input.disabled || input.readOnly) return;
    const file = phase.deliverables?.find(f => f.id === button.dataset.file && f.task_id === task.id);
    reference(index, task, file, button.hasAttribute("data-rework"));
  }

  root.addEventListener("click", event => {
    const b = event.target.closest("button");
    if (!run || !b) return;
    const data = b.dataset;
    if ("switchRooms" in data && !run.visiting) {
      const open = b.getAttribute("aria-expanded") === "true";
      b.setAttribute("aria-expanded", String(!open));
      if (!open) root.parentElement.querySelector("[data-run-list]").focus({ preventScroll: true });
      return;
    }
    $("[data-switch-rooms]").setAttribute("aria-expanded", "false");
    if ("rosterToggle" in data) {
      expandRoster(!people.hasAttribute("data-expanded"));
      return;
    }
    if (people.hasAttribute("data-expanded") && !("more" in data)) expandRoster(false);
    if (run.visiting && !("person" in data || "dismiss" in data || b.matches(".office-new"))) return;
    if ("handoff" in data) return showHandoff(run.office.events[Number(data.handoff)]);
    if ("handoverFrom" in data) return operations.handover(data.handoverFrom);
    if ("meet" in data) return operations.meeting();
    if ("library" in data) return void operations.library();
    if ("assignCard" in data) return operations.desk({action:"assign",cardID:data.assignCard,preferred:data.volunteer});
    if ("fileRecord" in data) return resultAction(b);
    if ("fileSummary" in data) {
      const i=Number(data.fileSummary), m=run.office.messages[i], phase=run.history?.[i]||run;
      return operations.writeNote(m.meeting?"minutes":"note",m.text,meetingNotes(run,m,phase),m.scope || roomScope(run));
    }
    if ("workScope" in data) chooseLocation();
    else if ("reassign" in data) reassign(data.reassign);
    else if ("hireLocal" in data) void hire(data.hireLocal);
    else if ("invite" in data) { clearSuggestions(); void hire(); }
    else if ("recruit" in data) {
      const message = run.office.messages.find(m=>m.request_id === data.for);
      if (message) void hire(data.recruit,message.scope || roomScope(run),message.scope_tags || []);
    }
    else if ("resumeRequest" in data) resumeRequest(data.resumeRequest);
    else if ("more" in data) more(b);
    else if ("option" in data) void memberAction(menu.dataset.member, data.option);
    else if ("back" in data) modal.close();
    else if ("timer" in data) changeTimer();
    else if ("stop" in data) void stop();
    else if ("pick" in data) pickOutput(data.pick);
    else if ("suggest" in data) mention(suggestions[Number(data.suggest)], suggestionStart);
    else if ("person" in data) showDetail(data.person, data.thread, data.message);
    else if ("dismiss" in data) closeDetail();
    else if ("full" in data && detailThread()) void openThread(detailThread().device_id, detailThread().id);
    else if ("file" in data || "quote" in data || "rework" in data || "save" in data) resultAction(b);
    else if ("unforward" in data) removeReference();
    else if ("checks" in data) editCriteria({ dialog, esc, criteria:draft().criteria, apply(checks) {
      draft().criteria = checks;
      draft().error = "";
      modal.close();
      paintComposer();
      input.focus();
    }});
    else if ("review" in data) review(data.review);
    else if (b.matches(".office-new")) log.scrollTop = log.scrollHeight;
  });
  document.addEventListener("pointerdown", e => {
    if (!run) return;
    if (!menu.contains(e.target) && !e.target.closest("[data-more]")) {
      menu.hidden = true;
      if (people.hasAttribute("data-expanded") && !people.contains(e.target)) expandRoster(false);
    }
    if (!mentions.contains(e.target) && e.target !== input) clearSuggestions();
  });
  document.addEventListener("keydown", e => {
    if (!run || e.key !== "Escape" || modal.open || e.target === input) return;
    if (!menu.hidden) menu.hidden = true;
    else if ($("[data-switch-rooms]").getAttribute("aria-expanded") === "true") {
      $("[data-switch-rooms]").setAttribute("aria-expanded", "false");
      $("[data-switch-rooms]").focus({ preventScroll: true });
    } else if (people.hasAttribute("data-expanded")) {
      expandRoster(false);
      rosterToggle.focus({ preventScroll: true });
    } else closeDetail();
  });
  const jump = $(".office-new");
  log.addEventListener("scroll", () => jump.hidden = isNearEnd(log));
  function followLatest() {
    if (run && jump.hidden) log.scrollTop = log.scrollHeight;
  }
  log.addEventListener("load", followLatest, true);
  log.addEventListener("loadedmetadata", followLatest, true);
  new ResizeObserver(followLatest).observe(log);
  new ResizeObserver(() => {
    if (people.hasAttribute("data-expanded") && !rosterToggle.offsetWidth) expandRoster(false);
  }).observe(root);
  document.addEventListener("visibilitychange", () => {
    if (run && !document.hidden) { countdown(); void readDetail(); }
  });
  window.addEventListener("storage",event=>{
    if (run && event.key?.startsWith("agentteam.office.read.")) operations.activity.paint();
  });

  function show(next) {
    const changed = run?.id !== next.id;
    if (changed) hide();
    const oldTarget = detailThread(), oldMembers = run?.office.edit_revision;
    run = next;
    $(".office-room-tools").hidden = !!run.visiting;
    serverOffset = next.office.server_time ? Date.parse(next.office.server_time) - Date.now() : 0;
    root.hidden = false;
    if (!drafts.has(run.id)) drafts.set(run.id, { text: "" });
    const d = draft();
    if (d.pending && !d.sending && run.office.messages.some(m => m.request_id === d.pending.request_id)) {
      drafts.set(run.id, nextDraft(d));
      input.value = "";
    }
    if (changed) {
      input.value = draft().text;
      tick = setInterval(countdown, 1000);
      pixels.setPaused(false);
    }
    if (oldMembers !== run.office.edit_revision) {
      clearSuggestions();
      menu.hidden = true;
    }
    paintHeader();
    paintRoster();
    paintLog();
    paintComposer();
    if (selected) {
      $(".office-detail h3").textContent = profile(selected).name + " · " + t("session");
      if (run.visiting || guest(selected) || oldTarget?.id !== detailThread()?.id || oldTarget?.device_id !== detailThread()?.device_id || !detailStamp || !deviceFor(oldTarget?.device_id)?.online) void readDetail();
    }
  }
  function hide() {
    if (!run) return;
    run = undefined;
    operations.syncActivity();
    uploads.clear();
    root.hidden = true;
    $("[data-switch-rooms]").setAttribute("aria-expanded", "false");
    expandRoster(false);
    clearInterval(tick);
    closeDetail();
    clearSuggestions();
    menu.hidden = true;
    menu.replaceChildren();
    mentions.replaceChildren();
    $(".office-detail h3").textContent = "";
    $(".office-seat-details").textContent = "";
    warning.textContent = "";
    $("[data-forwarding] span").textContent = "";
    if (modal.open) modal.close();
    modal.replaceChildren();
    pixels.setPaused(true);
    roster.replaceChildren();
    rosterStamp = "";
    stopping = false;
    input.value = "";
    entries.clear();
    log.replaceChildren();
  }
  return {
    show, hide,
    openDeskItem(item) {
      if (!run || run.visiting || run.id !== item.room) return;
      menu.hidden = true;
      expandRoster(false);
      clearSuggestions();
      if (operations.desk(item)) return;
      if (item.action === "approval") showDetail(item.member, item.thread);
      else if (item.action === "review") review(item.request);
      else if (item.key) jumpTo(item.key);
      else { closeDetail(); log.scrollTop = log.scrollHeight; }
    },
    reset() { generation++; hide(); drafts.clear(); operations.activity.reset(); },
    refreshApprovals(event) {
      if (!run || run.visiting) return;
      const dest = detailThread();
      if (dest && event.device_id === dest.device_id && dest.id === event.thread_id) void readDetail();
      void refresh();
    },
  };
}
