import { tr, language } from "./i18n.js";
import { requestID } from "./browser.js";
import { attachCollaborationPixels, collaborationRoomStyle, paintCollaborationPortrait, paintOfficeAvatar } from "./collaboration-pixels.js";
import { roleFormat, roleDocument, parseDocument, downloadDocument } from "./collaboration-json.js";

const t = key => tr("office." + key);
const exchange = key => tr("exchange." + key);
const clock = new Intl.DateTimeFormat(language, { hour: "2-digit", minute: "2-digit", hour12: false });
const time = value => value ? clock.format(new Date(value)) : "";
const running = new Set(["planning", "running", "canceling"]);
const busy = new Set(["running", "approval", "queued", "waiting"]);
const isNearEnd = el => el.scrollHeight - el.scrollTop - el.clientHeight < 64;
const style = profile => profile.id === profile.role ? profile.id : collaborationRoomStyle(profile.id);

// Mirror the server's longest-name matching and return recipients in roster
// order. The server will refuse a send if the guest list has since changed.
function officeExternalRecipients(text, room, profiles) {
  const guests = room.members.filter(id => room.guests?.[id]);
  if (!guests.length) return [];
  const names = [...room.members.map(id => [id, profiles[id].name]), ["*", "全体"], ["*", "all"]]
    .sort((a,b) => b[1].length - a[1].length);
  const mentioned = new Set();
  for (const match of text.matchAll(/(^|[^A-Za-z0-9._+-])@/g)) {
    const tail = text.slice(match.index + match[0].length);
    const seat = names.find(([, name]) => tail.slice(0,name.length).toLowerCase() === name.toLowerCase() &&
      !/^[./+-]?[A-Za-z0-9_]/.test(tail.slice(name.length)));
    if (seat) mentioned.add(seat[0]);
  }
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

export function mountOffice({ root, api, deviceFor, deviceReady, statuses, readChatThread, renderChatApprovals,
  openThread, update, refresh, toast, escapeHTML: esc, renderDeliverable }) {
  root.innerHTML = `
    <header class="office-head">
      <div class="office-title"><span class="office-live"></span><div><h2></h2><small></small></div></div>
      <div class="office-controls">
        <button type="button" class="office-clock" data-timer title="${t("timerHelp")}" aria-label="${t("timer")}">${bomb}<time></time></button>
        <button type="button" class="office-stop" data-stop title="${t("stopHint")}">${stopIcon}<span>${t("stop")}</span></button>
      </div>
    </header>
    <div class="office-grid">
      <aside class="office-people">
        <div class="office-section"><h3>${t("members")} <span data-count></span></h3><button type="button" class="office-add" data-invite>＋ ${t("add")}</button></div>
        <div class="office-roster"></div>
      </aside>
      <section class="office-main" aria-label="${t("room")}">
        <div class="office-transcript">
          <div class="office-log" role="log" aria-live="polite"></div>
          <button type="button" class="office-new" hidden>↓ ${t("newer")}</button>
        </div>
        <form class="office-compose">
          <div class="office-shortcuts">
            <button type="button" data-at><b>@</b> ${t("members")}</button>
            <button type="button" data-everyone><b>@</b> ${t("everyone")}</button>
            <button type="button" data-pick="rework"><b>↶</b> ${t("rework")}</button>
            <button type="button" data-pick="forward"><b>↗</b> ${t("forwardOutput")}</button>
          </div>
          <div class="office-warning" role="status"></div>
          <div data-forwarding hidden><span></span><button type="button" data-unforward aria-label="${t("cancelForward")}">×</button></div>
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
  const pixels = attachCollaborationPixels(roster);
  const drafts = new Map(), entries = new Map();
  let run, selected = "", selectedThread = "", detailTimer, tick, detailVersion = 0, generation = 0;
  let suggestionStart = -1, highlight = 0, suggestions = [], stopping = false, rosterStamp = "", detailStamp = "";
  let serverOffset = 0;
  const profile = id => run.role_profiles[id];
  const guest = id => !!run.office.guests?.[id];
  const badge = id => guest(id) ? `<span class="office-guest">${exchange("badge")}</span>` : "";
  const draft = () => drafts.get(run.id);
  const device = () => deviceFor(run.device_id);
  const online = () => !!device() && deviceReady(device());
  const active = () => running.has(run.status);
  const label = status => status?.startsWith("guest_") ? exchange(status) : statuses.get(status) || t("idle");
  const path = (id, suffix) => "/api/collaborations/" + encodeURIComponent(id) + suffix;
  const key = id => run.id + "/office/" + id;
  const person = (id, name, thread) => `<button type="button" class="office-avatar" data-person="${esc(id)}" data-thread="${esc(thread || "")}" aria-label="${esc(name || profile(id).name)}">
    <canvas width="28" height="28" data-face="${esc(id)}" aria-hidden="true"></canvas></button>`;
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
    if (id === "coordinator") return run.status === "planning" ? run.coordinator_status || "planning" : "idle";
    const tasks = (run.tasks || []).filter(task => task.profile_id === id);
    return tasks.find(task => task.status === "approval" || task.status === "running")?.status ||
      tasks.find(task => busy.has(task.status))?.status || tasks.at(-1)?.status || "idle";
  }
  function paintRoster() {
    const members = run.office.members;
    $("[data-count]").textContent = members.length;
    const add = $("[data-invite]");
    add.disabled = members.length >= 13;
    add.title = t(add.disabled ? "limit" : "addMember");
    const markup = members.map(id => {
      const p = profile(id), state = activity(id);
      return `<div class="office-seat" data-office="${esc(id)}" data-active="${id === selected}">
        <button type="button" class="office-seat-main" data-person="${esc(id)}" title="${esc(p.name)} · ${t("session")}">
          <canvas width="128" height="80" data-role="${esc(style(p))}" data-state="${esc(state)}" data-avatar-key="${esc(key(id))}" aria-hidden="true"></canvas>
          <span>${badge(id)}<strong>${esc(p.name)}</strong><small data-status="${esc(state)}">${state === "planning" ? t("routing") : label(state)}</small></span>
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
    $(".office-title small").textContent = run.visiting ? t("mode") : [t("mode"), device()?.name, online() ? t("online") : t("offline")].filter(Boolean).join(" · ");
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
    const current = new Set(run.office.members.map(id => profile(id).id));
    const choices = message.suggestions.filter(p => !current.has(p.id) && run.office.members.length < 13);
    return `<div class="office-hiring">
      ${choices.map(p => `<button type="button" class="secondary" data-recruit="${esc(p.id)}">＋ ${t("hire")} · ${esc(p.name)}</button>`).join("")}
      <button type="button" class="secondary" data-resume-request="${esc(message.request_id)}">${t("useCurrent")}</button>
    </div>`;
  }

  function resumeRequest(id) {
    const message = run.office.messages.find(m => m.request_id === id);
    if (!message || input.readOnly || input.disabled) return;
    if (input.value || draft().forward) return toast(t("draftInUse"));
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
      add("event/" + i, `<div class="office-notice"><time>${time(event.at)}</time>${badge(event.member)}<span>${esc(event.name)} ${action}</span></div>`, event.at);
    });
    if (!messages.length) {
      rows.push(["welcome", `<div class="office-welcome">
        <canvas width="128" height="80" data-face="coordinator" aria-hidden="true"></canvas>
        <h3>${run.visiting ? esc(run.title) : t("start")}</h3><p>${run.visiting ? exchange("watchHint") : t(run.office.members.length === 1 ? "welcome" : "guide")}</p>
        ${run.office.members.length === 1 ? `<button type="button" class="secondary" data-invite>＋ ${t("addMember")}</button>` : ""}
      </div>`]);
    }
    const bubble = (id, body, at, name, thread) => `<div class="office-line">${person(id, name, thread)}
      <div class="office-content"><div class="office-author"><strong>${esc(name || profile(id).name)}</strong>${badge(id)}<time>${time(at)}</time></div>${body}</div></div>`;
    messages.forEach((m, i) => {
      const phase = phases[i], prefix = m.request_id;
      const wait = m.canceled ? label("canceled") : !phase ? t("queued") : "";
      add(prefix, `<div class="office-line mine"><div class="office-content">
        <div class="office-author">${wait}<time>${time(m.sent_at)}</time><strong>${run.visiting ? exchange("owner") : t("me")}</strong></div>
        <div class="office-bubble">${m.file_name ? `<small>↗ ${esc(m.file_name)}</small>` : ""}${esc(m.text)}</div></div></div>`, m.sent_at);
      if (!phase || m.canceled) return;
      if (phase.status === "planning") {
        const status = run.coordinator_status;
        add(prefix + "/routing", bubble("coordinator", `<span class="office-pending">${status === "approval" ? label(status) : t("routing")} …</span>`));
      }
      const end = m.finished_at || phase.completed_at || phase.updated_at;
      if (phase.summary) add(prefix + "/reply", bubble("coordinator", `<div class="office-bubble">${esc(phase.summary)}</div>${hiringActions(m)}`, end, "", phase.coordinator_thread_id || phase.thread_id), end);
      const tasks = phase.tasks || [];
      const plan = workPlan(m, tasks);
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
        const header = task.office_from ? `<small>↳ @${esc(sender?.title || profile(task.office_from).name)}</small>` :
          task.detail !== task.title ? `<small>${t("assignment")} · ${esc(task.detail)}</small>` : "";
        const state = task.status === "completed" && (result || files.length) ? "" :
          `<span class="office-pending" data-status="${esc(task.status)}">${label(task.status)}${busy.has(task.status) ? " …" : ""}</span>`;
        const progress = (task.office_progress || []).map(line => `<p class="office-progress">${esc(line)}</p>`).join("");
        const controls = result && !run.visiting ? `<div class="office-text-controls">
          <button type="button" data-quote>↗ ${t("forward")}</button>
          ${!guest(id) && run.office.members.includes(id) ? `<button type="button" data-rework>↶ ${t("rework")}</button>` : ""}
          <button type="button" data-save>↓ ${t("textFile")}</button></div>` : "";
        events.push([task.office_finished_at, k, bubble(id, `<div class="office-bubble" data-phase="${i}" data-result="${esc(task.id)}">${header}${progress}${state}${task.error ? `<small class="office-error">${esc(task.error)}</small>` : ""}${result ? `<p>${esc(result)}</p>` : ""}${controls}</div>`, task.office_finished_at, task.title, task.thread_id)]);
        for (const file of files) {
          events.push([task.office_finished_at, k + "/" + file.id, `<article class="office-file collaboration-deliverable" data-phase="${i}" data-result="${esc(task.id)}">
            ${renderDeliverable(file)}${run.visiting ? "" : `<button type="button" class="office-forward" data-file="${esc(file.id)}">↗ ${t("forward")}</button>`}</article>`]);
        }
      }
      for (const [at, k, markup] of events) add(k, markup, at || (phase !== run || !active() ? end : null));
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
    return officeExternalRecipients(input.value, run.office, run.role_profiles);
  }
  function paintComposer() {
    const d = draft();
    const outside = externalRecipients();
    input.readOnly = !!d.pending;
    input.disabled = ["unknown", "canceling"].includes(run.status);
    send.disabled = input.disabled || !!d.sending || !input.value.trim();
    send.textContent = !d.pending && outside.length ? exchange("send") : t(d.sending ? "sending" : d.pending ? "retry" : "send");
    for (const button of root.querySelectorAll(".office-shortcuts button")) {
      button.disabled = input.disabled || input.readOnly;
    }
    warning.textContent = d.error || (input.disabled ? run.status === "unknown" ? t("disabled") : t("stopping") : "");
    if (!warning.textContent && outside.length) {
      warning.textContent = d.forward ? tr("error.exchange.recipients") :
        exchange("disclose") + " · " + outside.map(id => profile(id).name).join(" / ");
      if (d.forward) send.disabled = true;
    }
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
    const workers = run.office.members.filter(id => id !== "coordinator");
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
    d.pending ??= { request_id: requestID(), text: input.value.trim(), forward: d.forward, share_with: externalRecipients() };
    d.sending = true;
    d.error = "";
    paintComposer();
    clearSuggestions();
    try {
      const result = await api(path(id, "/office/messages"), { method: "POST", body: d.pending });
      if (generation !== scope) return;
      drafts.set(id, { text: "" });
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

  function detailThread() {
    if (!selected || run?.visiting || guest(selected)) return;
    const id = selectedThread || latest(selected);
    if (id) return { id, device_id: run.device_id, kind: device()?.kind };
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
    drawer.hidden = true;
    clearThread();
    if (run) paintRoster();
  }
  function showDetail(id, thread = "") {
    clearThread();
    selected = id;
    selectedThread = thread;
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
    return `<article class="${mine ? "mine" : ""}"><div class="office-author">${mine ? at : ""}<b>${esc(name)}</b>${mine ? "" : at}</div>${body}</article>`;
  }
  async function readDetail() {
    clearTimeout(detailTimer);
    if (!run || !selected || document.hidden) return;
    const scope = ++detailVersion;
    const dest = detailThread();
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
    if (!dest || !online()) {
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
      const current = () => run && detailThread()?.id === dest.id && run.device_id === dest.device_id;
      renderChatApprovals?.(thread, approvals, {
        canRespond: online(), isCurrent: current,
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
  async function hire(suggestedID) {
    const form = dialog(t("addMember"), `<input type="search" autofocus aria-label="${t("search")}" placeholder="${t("search")}">
      <div class="office-candidates">${t("loading")}</div>`);
    const list = form.querySelector(".office-candidates");
    const search = form.querySelector("input");
    if (suggestedID) search.hidden = true;
    try {
      const catalog = await api("/api/collaboration/roles");
      if (!modal.open || !modal.contains(form)) return;
      const candidates = Object.values(catalog).filter(p => p.role !== "coordinator" && p.versions.length)
        .sort((a,b) => Number(b.preference === "favorite") - Number(a.preference === "favorite") || Number(b.builtin) - Number(a.builtin));
      function paint() {
        const query = search.value.trim().toLowerCase();
        const used = new Set(run.office.members.map(id => profile(id).id));
        list.innerHTML = candidates.filter(c => (!suggestedID || c.id === suggestedID) && !used.has(c.id) && (query || c.preference !== "hidden") &&
          c.versions.some(v => (v.name + " " + v.prompt).toLowerCase().includes(query))).map(c => {
          const p = c.versions.find(v => v.version === c.preferred_version) || c.versions.at(-1);
          return `<article data-candidate="${esc(c.id)}"><canvas width="128" height="80" aria-hidden="true"></canvas>
            <div><strong>${esc(p.name)}</strong>
            <select aria-label="${t("version")}" ${c.versions.length === 1 ? "hidden" : ""}>${c.versions.map(v => `<option value="${v.version}" ${p.version === v.version ? "selected" : ""}>v${v.version} · ${esc(v.name)}</option>`).join("")}</select>
            <details><summary>${t("roleInfo")}</summary><p>${esc(p.prompt)}</p></details></div>
            <button type="button" class="secondary" data-hire ${run.office.members.length >= 13 ? "disabled" : ""}>${t("hire")}</button></article>`;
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
            await save(form, "POST", "/office/members", { id, version: Number(field.value) }, !suggestedID);
            if (modal.open && modal.contains(form)) paint();
          };
        }
      }
      search.oninput = paint;
      paint();
    } catch (error) { list.textContent = error.message; }
  }

  function more(button) {
    const id = button.dataset.more;
    const actions = guest(id) ? ["mention","rename","release"] :
      [...(id === "coordinator" ? [] : ["mention"]), "rename", "edit", "import", "export", ...(id === "coordinator" ? [] : ["fire"])];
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

  function reference(index, task, file, rework) {
    if (input.disabled || input.readOnly) return;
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
    if (run.visiting && !("person" in data || "dismiss" in data || b.matches(".office-new"))) return;
    if ("handoff" in data) return showHandoff(run.office.events[Number(data.handoff)]);
    if ("invite" in data) { clearSuggestions(); void hire(); }
    else if ("recruit" in data) void hire(data.recruit);
    else if ("resumeRequest" in data) resumeRequest(data.resumeRequest);
    else if ("more" in data) more(b);
    else if ("option" in data) void memberAction(menu.dataset.member, data.option);
    else if ("back" in data) modal.close();
    else if ("timer" in data) changeTimer();
    else if ("stop" in data) void stop();
    else if (("at" in data || "everyone" in data) && run.office.members.length === 1) void hire();
    else if ("pick" in data) pickOutput(data.pick);
    else if ("everyone" in data) mention("*");
    else if ("at" in data) { insert(/[A-Za-z0-9._+-]/.test(input.value[input.selectionStart-1] || "") ? " @" : "@"); suggest(); }
    else if ("suggest" in data) mention(suggestions[Number(data.suggest)], suggestionStart);
    else if ("person" in data) showDetail(data.person, b.dataset.thread);
    else if ("dismiss" in data) closeDetail();
    else if ("full" in data && detailThread()) void openThread(run.device_id, detailThread().id);
    else if ("file" in data || "quote" in data || "rework" in data || "save" in data) resultAction(b);
    else if ("unforward" in data) { delete draft().forward; paintComposer(); }
    else if (b.matches(".office-new")) log.scrollTop = log.scrollHeight;
  });
  document.addEventListener("pointerdown", e => {
    if (!run) return;
    if (!menu.contains(e.target) && !e.target.closest("[data-more]")) menu.hidden = true;
    if (!mentions.contains(e.target) && e.target !== input) clearSuggestions();
  });
  document.addEventListener("keydown", e => {
    if (!run || e.key !== "Escape" || modal.open || e.target === input) return;
    if (!menu.hidden) menu.hidden = true;
    else closeDetail();
  });
  const jump = $(".office-new");
  log.addEventListener("scroll", () => jump.hidden = isNearEnd(log));
  function followLatest() {
    if (run && jump.hidden) log.scrollTop = log.scrollHeight;
  }
  log.addEventListener("load", followLatest, true);
  log.addEventListener("loadedmetadata", followLatest, true);
  new ResizeObserver(followLatest).observe(log);
  document.addEventListener("visibilitychange", () => {
    if (run && !document.hidden) { countdown(); void readDetail(); }
  });

  function show(next) {
    const changed = run?.id !== next.id;
    if (changed) hide();
    const oldTarget = detailThread()?.id, oldMembers = run?.office.edit_revision;
    run = next;
    serverOffset = next.office.server_time ? Date.parse(next.office.server_time) - Date.now() : 0;
    root.hidden = false;
    if (!drafts.has(run.id)) drafts.set(run.id, { text: "" });
    const d = draft();
    if (d.pending && !d.sending && run.office.messages.some(m => m.request_id === d.pending.request_id)) {
      drafts.set(run.id, { text: "" });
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
      if (run.visiting || guest(selected) || oldTarget !== detailThread()?.id || !detailStamp || !online()) void readDetail();
    }
  }
  function hide() {
    if (!run) return;
    run = undefined;
    root.hidden = true;
    clearInterval(tick);
    closeDetail();
    clearSuggestions();
    menu.hidden = true;
    menu.replaceChildren();
    mentions.replaceChildren();
    $(".office-detail h3").textContent = "";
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
    reset() { generation++; hide(); drafts.clear(); },
    refreshApprovals(event) {
      if (!run || event.device_id !== run.device_id) return;
      if (detailThread()?.id === event.thread_id) void readDetail();
      void refresh();
    },
  };
}
