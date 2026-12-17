import { planNote, commonRole, catalogBar, bindCatalog, preferenceActions, bindPreferences, favoritesFirst, previewSteps, matchesCatalog } from "./collaboration-catalog.js";
import { requestID } from "./browser.js";
import { createConnectionChooser, selectedConnections, openConnectionLibrary } from "./connection-library.js";
import { tr } from "./i18n.js";

import { attachCollaborationPixels, collaborationRoomStyle, collaborationPersonName, paintCollaborationPortrait } from "./collaboration-pixels.js";
import { mountCollaborationChat, sessionActivity } from "./collaboration-chat.js";
import { mountOffice } from "./collaboration-office.js";
import { scopeMachines, mountDeviceTags } from "./collaboration-tags.js";
import { deskButton, mountBossDesk } from "./collaboration-desk.js";
import { mountExchange } from "./collaboration-exchange.js";
import { drawWorkflowEdges, gateKinds, gateOutcomes, gateStates, layoutWorkflow } from "./collaboration-workflow.js";

import {roleFormat,teamFormat,roleDocument,teamDocument,teamFromRun,teamExample,teamGuide,parseDocument,downloadDocument,startTeamGeneration,generationResult} from "./collaboration-json.js";

const poolURL = "/api/collaboration/pool";
const runsURL = "/api/collaborations";
const teamsURL = "/api/collaboration/teams";
const roleCatalogURL = "/api/collaboration/roles";
const templatesURL = "/api/collaboration/templates";
const defaultTemplate = { id: "default", name: tr("collaboration.6ad2cb082c") };
const maxTasks = 12;
const maxGates = 12;
const maxDevices = 16;
const textSize = (text) => new TextEncoder().encode(text).length;
const roles = new Map([
  ["analyst", tr("collaboration-pixels.2af437d328")],
  ["implementer", tr("collaboration-pixels.11dd7ef8a8")],
  ["reviewer", tr("collaboration-pixels.66faf426cb")],
  ["tester", tr("collaboration-pixels.6aa8f49cc9")],
  ["writer", tr("collaboration-pixels.030fdb9a62")],
  ["custom", tr("collaboration.4eafa9e925")],
]);
const roleLabels = new Map([["coordinator", tr("collaboration-pixels.5e41d1d344")], ...roles]);
const profileKey = (p) => p ? `${p.id}/${p.version}` : "";
function profileReference(key) {
  const [id, version] = key.split("/");
  return { id, version: Number(version) };
}
function creatorText(system, author, createdAt) {
  if (system) return tr("templates.systemCreator");
  return [author, createdAt && new Date(createdAt).toLocaleString(document.documentElement?.lang || "en")].filter(Boolean).join(" · ");
}
function roleCreator(t) {
  return creatorText(t.builtin, (t.versions[0]?.github_author && "@"+t.versions[0].github_author) || t.creator || t.versions[0]?.author, t.created_at || t.versions[0]?.created_at);
}
function versionCreator(t, p) {
  return creatorText(t.builtin && p.version === 1, p.github_author ? "@"+p.github_author : p.author, p.created_at);
}
function mineOrSystemVersion(t, version) {
  return (t.builtin && version === 1) || t.my_versions?.includes(version);
}
function teamLabel(t) {
  // Older user team names already include the author and timestamp.
  if (!t.base_name && !t.builtin) return t.name;
  return [t.base_name || t.name, creatorText(t.builtin, t.github_author ? "@"+t.github_author : t.author, t.created_at)].filter(Boolean).join(" · ");
}
function profileOptions(catalog, role, selected) {
  return Object.values(catalog).filter(t => t.role === role).map(t =>
    [...t.versions].reverse().map(p => option(profileKey(p),
      `${p.name} · v${p.version} · ${versionCreator(t,p)}`, selected)).join("")
  ).join("");
}
function bindProfilePreview(select, preview, catalog) {
  const update = () => {
    const ref = profileReference(select.value);
    preview.textContent = catalog[ref.id]?.versions.find(p => p.version === ref.version)?.prompt || "";
  };
  select.addEventListener("change", update);
  update();
}
function assignedProfile(run, task) {
  const role = task?.role || "coordinator";
  const override = run.task_profiles?.[task?.id || ""];
  return override?.role === role ? override : run.role_profiles?.[task?.profile_id || role];
}
const executionModes = new Map([
  ["", tr("collaboration.bacf5b7303")],
  ["response", tr("collaboration.ee1aeabb45")],
  ["workspace", tr("collaboration.2ac6be2ca5")],
]);
const dependencyModes = new Map([["all", tr("collaboration.15d4dca37b")], ["any", tr("collaboration.cf720dc039")]]);
const offices = [
  { id: "coordination", label: tr("collaboration.c5ca4b83dc"), roles: ["coordinator"] },
  { id: "implementation", label: tr("collaboration.afaf3632ac"), roles: ["implementer"] },
  { id: "validation", label: tr("collaboration.2adc4e03d1"), roles: ["reviewer", "tester"] },
  { id: "writing", label: tr("collaboration.d245e73108"), roles: ["writer"] },
  { id: "analysis", label: tr("collaboration.7be7c039c7"), roles: ["analyst"] },
  { id: "custom", label: tr("collaboration.2cedc70854"), roles: ["custom"] },
];
const officeFor = (role) => offices.find((office) => office.roles.includes(role)) || offices[offices.length - 1];
function stationIdentity(run, task) {
  const profile = assignedProfile(run, task);
  const role = task.role;
  const specialized = profile && profile.id !== role;
  const name = profile?.name || roleLabels.get(role) || tr("collaboration.5253040db8");
  const style = specialized ? collaborationRoomStyle(profile.id) : role;
  const baseKey = `${run.id}/${task.id || "coordinator"}`;
  const office = specialized ? { id: "profile-" + profile.id, label: name + tr("collaboration.423bba6b21") } : officeFor(role);
  return { name, style, office, key: specialized ? baseKey + "/" + profile.id : baseKey };
}
const statuses = new Map([
  ...["guest_pending", "guest_working", "guest_review"].map(key => [key, tr("exchange." + key)]),
  ["awaiting_signature",tr("steps.await")],
  ["needs_answer",tr("ops.awaiting")],
  ["planning", tr("collaboration.ddd3523dda")],
  ["draft", tr("clients.a8b0bd9c65")],
  ["planned", tr("app.13d61fea9f")],
  ["queued", tr("collaboration.918dbc75a0")],
  ["waiting", tr("collaboration.37a3c543a1")],
  ["waiting_recheck", tr("collaboration.9cd94e67c3")],
  ["running", tr("collaboration.1f0eb99b7e")],
  ["approval", tr("collaboration.dcb49342a5")],
  ["summarizing", tr("collaboration.df6b2a755f")],
  ["canceling", tr("collaboration.af48159f38")],
  ["canceled", tr("app.f006455e3b")],
  ["completed", tr("collaboration.f28461bb49")],
  ["failed", tr("collaboration.28384d7afd")],
  ["unknown", tr("collaboration.cdea037991")],
  ["blocked", tr("collaboration.5727999ce1")],
  ["skipped", tr("collaboration-workflow.71e95b289a")],
]);
const activeStatuses = new Set(["planning", "running", "summarizing", "canceling"]);
const assignedTaskStatuses = new Set(["queued", "waiting", "waiting_recheck", "running", "approval", "canceling", "unknown"]);
const isDraftPhase = (run) => run.draft_phase === true || run.status === "planning" || run.status === "draft";
const startPhrases = new Set([tr("collaboration.1b78c66487"), tr("collaboration-chat.be3cab435c"), tr("collaboration.03747e2a68")]);
const recoveryActions = {
  cancel: {
    label: tr("collaboration.9fdcdb642c"),
    running: tr("collaboration.152256c527"),
    description: tr("collaboration.26edb3bba5"),
  },
  retry: {
    label: tr("collaboration.01c6949616"),
    running: tr("collaboration.ffd773ae95"),
    description: tr("collaboration.020c2d472a"),
  },
  stop_schedules: {
    label: tr("collaboration.c6601c100c"),
    running: tr("collaboration.c5feb347a1"),
    description: tr("collaboration.7def390145"),
  },
  reconcile: { label: tr("collaboration.be288f52f4"), running: tr("collaboration.9f7698381e") },
};
const scheduleStates = new Map([
  ["armed", tr("collaboration.9eb72b39d5")], ["queued", tr("collaboration.4f021f5912")], ["running", tr("app.5026a63b58")], ["approval", tr("collaboration.dcb49342a5")],
  ["completed", tr("collaboration.a00e904d04")], ["failed", tr("collaboration.a380e4e8c9")], ["unknown", tr("collaboration.cdea037991")], ["stopped", tr("app.f006455e3b")],
]);

function escapeHTML(value) {
  const entities = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
  return String(value ?? "").replace(/[&<>"']/g, (character) => entities[character]);
}

function option(value, label, selected) {
  return `<option value="${escapeHTML(value)}"${selected === value ? " selected" : ""}>${escapeHTML(label)}</option>`;
}

function badge(status, label = statuses.get(status), sessionTask) {
  const knownStatus = statuses.has(status) ? status : "";
  const session = sessionTask === undefined ? "" : ` data-session-task="${escapeHTML(sessionTask)}"`;
  return `<span class="collaboration-state ${knownStatus}"${session}>${label || tr("clients.a8b0bd9c65")}</span>`;
}

function deliverableURL(value, updatedAt) {
  if (typeof value !== "string" || !value.startsWith("/api/")) return "";
  const url = new URL(value, location.origin);
  if (url.origin !== location.origin || !url.pathname.startsWith("/api/")) return "";
  if (updatedAt) url.searchParams.set("v", updatedAt);
  return url.pathname + url.search;
}

const deliverableDate = new Intl.DateTimeFormat(document.documentElement.lang, { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" });

function renderDeliverable(item) {
  const mime = item.mimeType || "";
  const image = mime.startsWith("image/");
  const video = mime.startsWith("video/");
  const preview = deliverableURL(item.preview_url, item.updated_at);
  const download = deliverableURL(item.download_url, item.updated_at);
  const plainText = typeof item.text === "string" && item.text.trim();
  const name = item.name || item.task_title || tr("collaboration.91d9b5c26d");
  const date = new Date(item.updated_at);
  const type = item.archive ? tr("collaboration.611c453ad3") : image ? tr("app.d24c10d37d") : video ? tr("collaboration.c20f7618d3") : download ? tr("collaboration.2e971a1f7a") : tr("collaboration.14b69bd6ee");
  const size = item.size > 0 ? new Intl.NumberFormat(document.documentElement.lang, {
    style: "unit", unit: item.size >= 1048576 ? "megabyte" : "kilobyte", maximumFractionDigits: 1,
  }).format(item.size / (item.size >= 1048576 ? 1048576 : 1024)) : "";
  const metadata = [type, item.task_title && item.task_title !== name ? item.task_title : "", size,
    Number.isFinite(date.getTime()) ? deliverableDate.format(date) : ""].filter(Boolean).map(escapeHTML).join(" · ");
  let media = "";
  if (preview && image) media = `<img src="${escapeHTML(preview)}" alt="${escapeHTML(name)}" loading="lazy" decoding="async">`;
  if (preview && video) media = `<video src="${escapeHTML(preview)}" aria-label="${escapeHTML(name)}" controls playsinline preload="none"></video>`;
  const open = preview && image ? `<a href="${escapeHTML(preview)}" target="_blank" rel="noopener">${tr("collaboration.fbae1674bb")}</a>` : "";
  const save = download ? `<a href="${escapeHTML(download)}" download="${escapeHTML(name)}">${tr("app.4673a23061")}</a>` : "";
  const chart = download && /\.html$/i.test(name) ? `<button type="button" class="text-button" aria-haspopup="dialog" data-chart-href="${escapeHTML(download)}" data-chart-name="${escapeHTML(name)}">${tr("chart.preview")}</button>` : "";
  return `<h3 class="collaboration-deliverable-title">${escapeHTML(name)}</h3>
    <span class="fine collaboration-deliverable-meta">${metadata}</span>
    ${media ? `<div class="collaboration-deliverable-preview">${media}</div>` : ""}
    ${plainText ? `<div class="collaboration-deliverable-text">${escapeHTML(plainText)}</div>` : ""}
    ${open || save ? `<div class="collaboration-deliverable-actions">${open}${chart}${save}</div>` : ""}`;
}

const summaryGroups = [
  ["completed", tr("collaboration.f28461bb49")],
  ["verified", tr("collaboration.0a1b6f1b57")],
  ["blocked", tr("collaboration.999a459c3f")],
];

function parseSummary(summary) {
  const source = typeof summary === "string" ? summary.trim() : summary;
  if (!source) return null;
  let value;
  try {
    const fenced = typeof source === "string" && /^```(?:json)?\s*([\s\S]*?)\s*```$/i.exec(source);
    value = typeof source === "string" ? JSON.parse(fenced ? fenced[1] : source) : source;
  } catch {
    return null;
  }
  const result = value?.result ?? value;
  const isResultList = (key) =>
    Array.isArray(result?.[key]) && result[key].every((item) => typeof item === "string");
  if (!summaryGroups.some(([key]) => isResultList(key))) return null;
  if (summaryGroups.some(([key]) => result[key] !== undefined && !isResultList(key))) return null;
  return result;
}

function renderSummary(summary) {
  if (!summary) return "";
  const result = parseSummary(summary);
  const content = result
    ? `<div class="collaboration-summary-grid">${summaryGroups.map(([key, label]) => {
      const items = (result[key] || []).filter((item) => item.trim());
      return `<section class="collaboration-summary-group collaboration-summary-${key}">
        <h3>${label}</h3>
        ${items.length ? `<ul>${items.map((item) => `<li>${escapeHTML(item)}</li>`).join("")}</ul>` : ("<p class=\"fine\">"+tr("collaboration.46ca86da52")+"</p>")}
      </section>`;
    }).join("")}</div>`
    : `<p class="collaboration-goal">${escapeHTML(typeof summary === "string" ? summary : JSON.stringify(summary))}</p>`;
  return `<section class="collaboration-card collaboration-summary"><h2>${tr("collaboration.a9375a7258")}</h2>${content}</section>`;
}

const runPath = (id) => `${runsURL}/${encodeURIComponent(id)}`;
const isCollaborationDevice = ({ kind }) => !kind || kind === "codex";
const deviceType = (device) => "Codex";
const deviceLabel = (device) => `${device.name} · ${deviceType(device)}`;
const deviceCanJoin = (device) => isCollaborationDevice(device);
const deviceReady = (device) => device.online && deviceCanJoin(device);
const fullAccess = "full-access";
const taskScopedAccess = "task-scoped";
const accessOptions = {
  [fullAccess]: { label: tr("collaboration.ddd2ea32a4"), help: tr("collaboration.173eff51dd") },
  [taskScopedAccess]: { label: tr("collaboration.638a657cca"), help: tr("collaboration.83616cc565") },
};
const collaborationAccess = (run) => run.access_mode === fullAccess ? fullAccess : taskScopedAccess;
const lacksFullAccess = (device) => false;
const modelKey = (selection) => JSON.stringify([selection?.instanceId || "", selection?.model || ""]);
const defaultModel = tr("collaboration.ce6dd83a04");
const reasoningLabels = { none: tr("app.3fd47edce4"), minimal: tr("app.8b5f2a61b7"), low: tr("app.aa9e366f68"), medium: tr("app.a567bdaa11"), high: tr("app.b1c27820fe"), xhigh: tr("app.392d0dceb4"), max: tr("app.8672864e90"), ultra: tr("collaboration.8696c49ac5") };

export function mountCollaboration({
  root,
  api,
  isAdmin = () => false,
  getDevices = () => [],
  getProjects = (device) => device?.projects || [],
  getThreads = () => [],
  loadInventory = async () => {},
  openThread,
  openDevices,
  readChatThread,
  renderChatApprovals,
  toast = () => {},
}) {
  root.classList.add("collaboration-view");
  root.innerHTML = `
    <header class="exchange-visit-head" hidden><span>${tr("exchange.visiting")}</span>
      <button type="button" class="secondary" data-leave>↩ ${tr("exchange.leave")}</button></header>
    <div class="collaboration-nav">
      <header class="collaboration-head">
        <div><h1>Agent ${tr("collaboration.6e350af634")}</h1><p class="fine">${tr("collaboration.24fe9b39ff")}</p></div>
        <div class="collaboration-actions">
          ${deskButton}
          <button class="secondary" type="button" data-exchange title="${tr("exchange.title")}"><b class="nav-full">${tr("exchange.title")}</b><b class="nav-short">${tr("desk.exchange")}</b><span></span></button>
          <button class="secondary" type="button" data-action="role-settings">${tr("collaboration.df3d58c7d8")}</button>
          <button class="primary" type="button" data-action="create" title="${tr("collaboration.fd541e9938")}">＋ <b class="nav-full">${tr("collaboration.fd541e9938")}</b><b class="nav-short">${tr("desk.new")}</b></button>
        </div>
      </header>
      <div class="collaboration-toolbar" id="collaboration-tools">
        <div class="collaboration-run-picker">
          <label><span>${tr("collaboration-pixels.19bf536853")}</span><select data-run-list aria-label="${tr("collaboration.66c0decb39")}"></select></label>
          <button class="text-button collaboration-delete" type="button" data-action="delete" title="${tr("collaboration.03c642d793")}">
            <svg class="toolbar-icon" width="18" height="18" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8"/></svg><span>${tr("collaboration.03c642d793")}</span>
          </button>
        </div>
        <button class="text-button" type="button" data-action="refresh" title="${tr("app.802a407c77")}">
          <svg class="toolbar-icon" width="18" height="18" viewBox="0 0 24 24" aria-hidden="true"><path d="M20 4v6h-6M20 10a8 8 0 1 0 0 5" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8"/></svg><span>${tr("app.802a407c77")}</span>
        </button>
      </div>
    </div>
    <div data-feedback class="collaboration-feedback" role="status"></div>
    <div data-sign-inbox></div>
    <section data-office-room hidden></section>
    <div data-run-view></div>
    <section class="collaboration-panel collaboration-deliverables" data-deliverables-view aria-label="${tr("collaboration.be331fb137")}" hidden>
      <div class="collaboration-panel-head"><h2>${tr("collaboration.be331fb137")}</h2></div>
      <p class="fine collaboration-deliverables-empty">${tr("collaboration.ab0429a40c")}</p>
      <div class="collaboration-deliverables-list"></div>
    </section>
    <dialog class="collaboration-dialog" data-editor aria-labelledby="collaboration-editor-title"></dialog>`;

  const runView = root.querySelector("[data-run-view]");
  const deliverablesView = root.querySelector("[data-deliverables-view]");
  const deliverablesList = deliverablesView.querySelector(".collaboration-deliverables-list");
  const noDeliverables = deliverablesView.querySelector(".collaboration-deliverables-empty");
  const deliverableCards = new Map();
  root.addEventListener("error", (event) => {
    const preview = event.target.closest?.(".collaboration-deliverable-preview");
    if (!preview) return;
    preview.className = "fine";
    preview.textContent = tr("collaboration.8c211ea293");
  }, true);
  const runList = root.querySelector("[data-run-list]");
  const feedback = root.querySelector("[data-feedback]");
  const dialog = root.querySelector("[data-editor]");
  const pixels = attachCollaborationPixels(runView);
  const chatRoot = root.ownerDocument.createElement("section");
  chatRoot.className = "collaboration-chat";
  chatRoot.hidden = true;
  const chat = mountCollaborationChat({
    root: chatRoot,
    readThread: readChatThread,
    renderApprovals: renderChatApprovals,
    sendMessage: sendChatMessage,
    newRequestID: requestID,
    onAction: handleChatAction,
    onActivity: showChatActivity,
  });

  const createButton = root.querySelector('[data-action="create"]');
  const deleteButton = root.querySelector('[data-action="delete"]');
  const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
  let visible = false;
  let observeTransfers = false;
  let version = 0;
  let paused = reducedMotion.matches;
  let allowReducedMotion = false;
  let pool = [];
  let runs = [];
  let signatures=[],availableTeams=[];
  let activeRun = "";
  let activeTask = "";
  let activeGate = "";
  let currentChatActivity;
  let workflowEdges = [];
  let paintWorkflowActivity;
  let workflowFrame;
  let workflowInViewport = true;
  let workflowFrameAt = 0;
  const workflowObserver = typeof ResizeObserver === "function" ? new ResizeObserver(redrawWorkflow) : null;
  const workflowVisibility = typeof IntersectionObserver === "function" ? new IntersectionObserver(([entry]) => {
    workflowInViewport = entry.isIntersecting;
    syncWorkflowMotion();
  }) : null;
  document.addEventListener("visibilitychange", syncWorkflowMotion);
  let selectedFingerprint = "";
  let loaded = false;
  let pollTimer;
  let refreshInFlight;
  let pendingCreate;
  let catalog = {};
  let onlyMyRoles = false;
  let onlyMyTeams = false;
  let templates;
  let templateRead;
  let templateError = false;
  let draft;
  let busy = false;
  let loadError = "";
  let pendingAction;
  const catalogs = new Map();
  const inventoryRequests = new Map();
  const inventoryLookups = new WeakMap();

  const devices = () => getDevices().filter(isCollaborationDevice);
  const deviceFor = (id) => devices().find((device) => device.id === id);
  const deviceName = (id) => {
    const device = deviceFor(id);
    return device ? deviceLabel(device) : tr("collaboration.4bad70b795");
  };
  const pooled = () => devices().filter((device) => pool.some((entry) => entry.device_id === device.id));
  const online = () => pooled().filter(deviceReady);
  const current = () => runs.find(({ id }) => id === activeRun);
  let visiting, visitTimer, visitVersion = 0;
  const exchange = mountExchange({
    root, api, escapeHTML, deviceFor, deviceLabel, getProjects, deviceReady, openThread, refresh, toast,
    create: () => openCreate("", true),
    enter: async id => {
      const scope = version;
      const target = await api(runPath(id));
      if (version === scope && visible) updateRun(target);
    },
    visit: id => readVisit(id, ++visitVersion),
    remove: async id => {
      const scope = version;
      const target = await api(runPath(id));
      if (version === scope && visible) openDelete(target);
    },
    update: run => updateRun(run,{select:false}),
  });
  function leaveVisit(reopen = true) {
    ++visitVersion;
    clearTimeout(visitTimer);
    if (!visiting) return;
    visiting = null;
    activeTask = activeGate = "";
    if (visible) {
      render();
      void refresh();
      if (reopen) exchange.open();
    }
  }
  async function readVisit(id, scope) {
    clearTimeout(visitTimer);
    try {
      const next = await api("/api/office-exchange/visits/" + encodeURIComponent(id));
      if (!visible || scope !== visitVersion) return;
      if (!visiting) {
        clearTimeout(pollTimer);
        activeTask = activeGate = "";
        chat.hide();
      }
      visiting = { ...next, visiting: true };
      render();
      visitTimer = setTimeout(() => readVisit(id, scope), 2400);
    } catch (error) {
      if (scope !== visitVersion) return;
      leaveVisit(false);
      toast(error.message);
    }
  }
  const office = mountOffice({
    root: root.querySelector("[data-office-room]"), api, readChatThread, renderChatApprovals, openThread,
    deviceFor, deviceReady, statuses, renderDeliverable, escapeHTML, refresh, toast,
    getProjects, scopeDevices:()=>scopeMachines(pooled(),pool,runs,d=>current()?.access_mode !== fullAccess || !lacksFullAccess(d)),
    deviceTags:id=>pool.find(entry=>entry.device_id===id)?.tags || [],
    update: (run) => updateRun(run, { select: false }),
  });

  const desk = mountBossDesk({
    root, statuses, escapeHTML, deviceFor,
    onSelect(item) {
      if (!visible || visiting || !runs.some(r => r.id === item.room && r.office && !r.loan)) return;
      selectRun(item.room);
      office.openDeskItem(item);
    },
  });

  function selectRun(id) {
    activeRun = id;
    activeTask = "";
    activeGate = "";
    render();
    scheduleRefresh();
  }

  function setupHint() {
    if (!devices().length) return tr("collaboration.aba590629d");
    if (!pooled().length) return tr("collaboration.e92fd94a23");
    return tr("collaboration.05b92b9467");
  }

  function setFeedback(message = "") {
    feedback.textContent = message;
  }

  function scheduleRefresh() {
    clearTimeout(pollTimer);
    if (!visible || visiting) return;
    if (current()?.office) {
      pollTimer = setTimeout(() => void refresh(), activeStatuses.has(current().status) ? 1600 : 8000);
      return;
    }
    const scheduled = runs.flatMap((run) => (run.tasks || []).filter((task) => task.schedule));
    if (runs.some((run) => activeStatuses.has(run.status)) || scheduled.some((task) =>
      ["queued", "running", "approval"].includes(task.schedule_status))) {
      pollTimer = setTimeout(() => void refresh(), 3500);
      return;
    }
    const times = scheduled.map((task) => Date.parse(task.next_scheduled_at)).filter(Number.isFinite);
    if (times.length) {
      const delay = Math.min(30000, Math.max(1200, Math.min(...times) - Date.now() + 250));
      pollTimer = setTimeout(() => void refresh(), delay);
    }
  }

  async function refresh({ announce = false } = {}) {
    if (!visible) return;
    if (refreshInFlight) return refreshInFlight;
    const requestVersion = version;
    const refreshWork = async () => {
      try {
        const [poolResult, runResult, inbox, teamCatalog] = await Promise.all([api(poolURL), api(runsURL),api("/api/signoffs"),availableTeams.length ? Promise.resolve({teams:availableTeams}) : api(teamsURL)]);
        if (version !== requestVersion) return;
        const previous = current();
        signatures=inbox||[]; availableTeams=teamCatalog.teams||[];root.querySelector("[data-sign-inbox]").innerHTML=signingInbox(signatures);
          pool = poolResult.devices || [];
        const cached = new Map(runs.map(run => [run.id,run]));
        runs = runResult.map(run => cached.get(run.id)?.revision > run.revision ? cached.get(run.id) : run);
        loaded = true;
        if (!current()) {
          activeRun = runs[0]?.id || "";
          activeTask = "";
          activeGate = "";
        }
        if (announce) setFeedback(tr("collaboration.1b5e366feb"));
        else if (loadError && feedback.textContent === loadError) setFeedback();
        loadError = "";
        render();
        animateTransfers(previous, current());
        observeTransfers = visible;
      } catch (error) {
        if (version !== requestVersion) return;
        loadError = `${tr("collaboration.a1ead525a1")}${error.message} ${tr("collaboration.a155cd58a3")}`;
        setFeedback(loadError);
        render();
      } finally {
        if (version === requestVersion) scheduleRefresh();
      }
    };
    const flight = refreshWork();
    refreshInFlight = flight;
    try {
      await flight;
    } finally {
      if (refreshInFlight === flight) refreshInFlight = undefined;
    }
  }

  function render() {
    root.classList.toggle("is-visiting", !!visiting);
    root.querySelector(".exchange-visit-head").hidden = !visiting;
    createButton.disabled = !loaded;
    const runOptions = runs.length
      ? runs.map((run) => option(run.id, run.title + (run.single_agent ? " · " + tr("connections.single") : ""), activeRun)).join("")
      : option("", loaded ? tr("collaboration.580f0d793d") : tr("collaboration.f020e4630a"), "");
    if (runList.dataset.options !== runOptions) {
      runList.innerHTML = runOptions;
      runList.dataset.options = runOptions;
    }
    runList.disabled = !runs.length;
    const run = visiting || current();
    root.classList.toggle("has-office", !!run?.office);
    if (visible && !visiting) desk.update(runs, activeRun);
    else desk.clear();
    renderDeliverables(run?.office ? null : run);
    deleteButton.disabled = !run;
    if (run?.office) {
      if (!runView.hidden) {
        chat.hide();
        selectedFingerprint = "";
        runView.replaceChildren();
        runView.hidden = true;
        workflowObserver?.disconnect();
        workflowVisibility?.disconnect();
        paintWorkflowActivity = undefined;
        workflowEdges = [];
        syncWorkflowMotion();
      }
      if (visible) office.show(run);
      return;
    }
    office.hide();
    runView.hidden = false;
    if (activeTask && !run?.tasks?.some(({ id }) => id === activeTask)) activeTask = "";
    if (activeGate && !run?.gates?.some(({ id }) => id === activeGate)) activeGate = "";
    const { deliverables, ...runDetails } = run || {};
    const fingerprint = JSON.stringify([loaded, loadError, runDetails, activeTask, activeGate, pool, devices().map((device) =>
      [device.id, deviceLabel(device), deviceReady(device)])]);
    if (fingerprint === selectedFingerprint) {
      updateChat(run);
      syncSessionActivity();
      return;
    }
    selectedFingerprint = fingerprint;
    const focused = runView.contains(document.activeElement) ? document.activeElement : null;
    const chatFocused = focused && chatRoot.contains(focused);
    const previousGraph = runView.querySelector(".collaboration-flow-scroll");
    const graphOffset = previousGraph?.scrollLeft || 0;
    const openPhases = new Set([...runView.querySelectorAll("details[data-collaboration-phase][open]")]
      .map((item) => item.dataset.collaborationPhase));
    runView.innerHTML = run ? renderRun(run, openPhases) : renderEmpty();
    const graph = runView.querySelector(".collaboration-flow-scroll");
    const stage = graph?.querySelector("[data-workflow-stage]");
    workflowObserver?.disconnect();
    workflowVisibility?.disconnect();
    workflowInViewport = !workflowVisibility;
    if (stage) {
      graph.scrollLeft = graphOffset;
      workflowObserver?.observe(stage);
      workflowVisibility?.observe(stage);
    }
    redrawWorkflow();
    updateChat(run);
    syncSessionActivity();
    if (chatFocused && chatRoot.isConnected) focused.focus({ preventScroll: true });
    const task = focused?.dataset.task;
    const gate = focused?.dataset.gate;
    const action = focused?.dataset.action;
    if (task !== undefined || gate !== undefined || action) {
      const matching = [...runView.querySelectorAll("button")].find((button) =>
        button.dataset.task === task && button.dataset.gate === gate && button.dataset.action === action && button.className === focused.className);
      matching?.focus({ preventScroll: true });
    }
    pixels.refresh();
  }

  function renderDeliverables(run) {
    const items = run?.deliverables || [];
    deliverablesView.hidden = !run || (isDraftPhase(run) && items.length === 0);
    noDeliverables.hidden = items.length > 0;
    deliverablesList.hidden = items.length === 0;
    const next = new Set();
    let position = deliverablesList.firstElementChild;
    for (const item of items) {
      const key = `${run.id}/${item.device_id}/${item.id}`;
      if (next.has(key)) continue;
      next.add(key);
      const stamp = JSON.stringify(item);
      let card = deliverableCards.get(key);
      if (!card) {
        const element = root.ownerDocument.createElement("article");
        element.className = "collaboration-deliverable";
        card = { element, stamp: "" };
        deliverableCards.set(key, card);
      }
      if (stamp !== card.stamp) {
        card.element.innerHTML = renderDeliverable(item);
        card.stamp = stamp;
      }
      if (card.element !== position) deliverablesList.insertBefore(card.element, position);
      position = card.element.nextElementSibling;
    }
    for (const [key, { element }] of deliverableCards) {
      if (next.has(key)) continue;
      element.remove();
      deliverableCards.delete(key);
    }
  }

  function redrawWorkflow() {
    const stage = runView.querySelector("[data-workflow-stage]");
    paintWorkflowActivity = stage ? drawWorkflowEdges(stage, workflowEdges) : undefined;
    syncWorkflowMotion();
  }

  function syncWorkflowMotion() {
    const stage = runView.querySelector("[data-workflow-stage]");
    const motion = visible && !paused && !document.hidden && workflowInViewport;
    if (stage) stage.dataset.motion = motion ? "playing" : "paused";
    if (motion && paintWorkflowActivity) {
      workflowFrame ??= requestAnimationFrame(advanceWorkflow);
      return;
    }
    if (workflowFrame !== undefined) cancelAnimationFrame(workflowFrame);
    workflowFrame = undefined;
    paintWorkflowActivity?.();
  }

  function advanceWorkflow(now) {
    if (now - workflowFrameAt >= 40) {
      paintWorkflowActivity?.(now);
      workflowFrameAt = now;
    }
    workflowFrame = requestAnimationFrame(advanceWorkflow);
  }

  function updateChat(run) {
    if (run?.office || visiting || run?.tasks?.some(t => t.id===activeTask && t.office_guest)) {chat.hide(); return;}
    const modalSlot = dialog.open && draft?.runID === run?.id ? dialog.querySelector("[data-plan-chat]") : null;
    const chatSlot = modalSlot || runView.querySelector("[data-chat-slot]");
    if (chatSlot && chatRoot.parentElement !== chatSlot) chatSlot.append(chatRoot);
    if (!visible || !run || (!modalSlot && activeTask === null)) {
      chat.hide();
      return;
    }
    if (modalSlot && run.status !== "draft" && run.status !== "planning") {
      dialog.close();
      return;
    }
    if (modalSlot && draft.replanRequestID && draft.replanRequestID === run.draft_request_id) {
      draft.dirty = false;
      draft.replanRequestID = "";
    }
    if (modalSlot && run.status === "draft" && !draft.dirty && !busy && draft.revision !== run.revision) {
      openPlan(run, draft.focusTaskID);
      return;
    }
    if (modalSlot) {
      const updating = run.status === "planning";
      const changed = !updating && !draft.replanRequestID && run.revision !== draft.revision;
      const locked = updating || busy || !!draft.replanRequestID;
      dialog.querySelector("[data-plan-fields]").disabled = locked;
      dialog.querySelector("[data-plan-sync]").textContent = updating ? tr("collaboration.926de75b04") : changed ? tr("collaboration.4fab8abe22") : "";
      dialog.querySelector('[data-action="reload-plan"]').hidden = !changed;
    }
    const task = modalSlot ? null : (run.tasks || []).find(({ id }) => id === activeTask);
    const assignment = task || run;
    const device = deviceFor(assignment.device_id);
    const preparing = isDraftPhase(run);
    if (preparing) {
      if (task) {
        chat.hide();
        return;
      }
      const taskKey = `${run.id}/draft/coordinator`;
      const online = !!device && deviceReady(device);
      const running = run.status === "planning";
      const messages = [
        { id: "goal", role: "user", text: run.goal },
        { id: run.draft_request_id, role: "user", text: run.draft_instruction },
        { id: "draft-feedback", role: "assistant", text: run.draft_feedback },
      ];
      let guidance = "";
      if (run.coordinator_status === "approval") guidance = tr("collaboration.ba9f6c6e48");
      else if (running) guidance = tr("collaboration.0e6f21f571");
      else if (run.status === "unknown") guidance = tr("collaboration.be097fcb67");
      else if (run.status === "draft" && !online) guidance = tr("collaboration.11d6b6f555");
      chat.show({
        taskID: "", taskKey, title: tr("collaboration-chat.09f7ea9dfd"), online,
        id: run.thread_id, device_id: run.device_id, kind: device?.kind, project_id: run.project_id,
        continuation: { runID: run.id, requestID: run.continuation_request_id },
        locked: run.status !== "draft" || busy,
        action: modalSlot ? null : {
          kind: "start", runID: run.id, revision: run.revision,
          enabled: run.status === "draft" && run.tasks?.length > 0,
        },
        draft: {
          runID: run.id, revision: run.revision, requestID: run.draft_request_id, guidance, messages,
          canEdit: run.status === "draft" && !busy,
          inEditor: !!modalSlot,
          awaitingRevision: !!modalSlot && !!draft.replanRequestID,
          planMarkup: !modalSlot && (run.status === "draft" || run.tasks?.length) ? renderCoordinatorPlan(run) : "",
          status: running ? (run.coordinator_status === "approval" ? "approval" : "running") : "ready",
        },
      });
      return;
    }
    if (!readChatThread) {
      chat.hide();
      return;
    }
    const sameThread = (other) => other.thread_id === assignment.thread_id && other.device_id === assignment.device_id;
    const locked = !!assignment.thread_id && runs.some((other) =>
      ((activeStatuses.has(other.status) || other.status === "unknown") && sameThread(other)) ||
      (other.tasks || []).some((entry) => assignedTaskStatuses.has(entry.status) && sameThread(entry)));
    const canContinue = !task && run.status === "completed" && !!run.thread_id;
    chat.show({
      id: assignment.thread_id,
      sharedProfiles: run.single_agent ? run.role_profiles || {} : null,
      device_id: assignment.device_id,
      kind: device?.kind,
      project_id: assignment.project_id,
      profile: assignedProfile(run, task),
      title: task?.title || tr("collaboration.9163393091"),
      taskID: task?.id || "",
      taskKey: `${run.id}/${task?.id || "coordinator"}`,
      continuation: task ? null : { runID: run.id, requestID: run.continuation_request_id, enabled: canContinue },
      online: !!device && deviceReady(device),
      locked: locked || (canContinue && busy),
      completed: assignment.status === "completed",
      action: canContinue ? {
        kind: "continue", runID: run.id, finishedAt: run.completed_at || run.updated_at, enabled: true,
      } : null,
    });
  }

  function renderCoordinatorPlan(run) {
    const tasks = run.tasks || [];
    if (!tasks.length) {
      return ("<p class=\"fine\">"+tr("collaboration.a204639000")+"</p>");
    }
    const gates = run.gates || [];
    const assignments = new Map();
    for (const { device_id } of tasks) {
      assignments.set(device_id, (assignments.get(device_id) || 0) + 1);
    }
    const titles = new Map(tasks.map(({ id, title }) => [id, title]));
    const gateTitles = new Map(gates.map(({ id, title }) => [id, title]));
    const repairGates = new Map(gates.filter(({ kind }) => kind === "loop").map((gate) => [gate.repair_task_id, gate.title]));
    const automaticGates = new Map(gates.filter(({ kind }) => kind !== "decision").map((gate) => [gate.source_task_id, gate]));
    const cardList = tasks.map((task) => {
      const gateDependencies = task.gate_dependencies || [];
      const dependencies = (task.dependencies || []).map((id) => {
        const gate = automaticGates.get(id);
        const waitsForPass = gate && gate.repair_task_id !== task.id && !gateDependencies.some(({ gate_id }) => gate_id === gate.id);
        return waitsForPass ? `${gate.title} ${tr("collaboration-workflow.1e9f2561b7")}` : titles.get(id) || tr("collaboration.fe6037dfab");
      });
      const mode = dependencyModes.get(task.dependency_mode) || dependencyModes.get("all");
      const dependencyLabel = dependencies.join("、") + (dependencies.length > 1 ? `（${mode}）` : "");
      const repair = repairGates.get(task.id);
      const requirements = [
        dependencyLabel,
        ...gateDependencies.map(({ gate_id, outcome }) =>
          `${gateTitles.get(gate_id) || tr("collaboration.97f5fe3684")} ${gateOutcomes.get(outcome) || ""}`),
        repair ? `${repair} ${tr("collaboration.29c3ce4c16")}` : "",
      ].filter(Boolean);
      return `<li class="collaboration-plan-card">
        <h4>${escapeHTML(task.title)}</h4>
        <p class="collaboration-plan-meta">${escapeHTML(stationIdentity(run, task).name)} · ${escapeHTML(deviceName(task.device_id))}</p>
        <dl>
          <div><dt>${tr("collaboration.03c2827b3f")}</dt><dd>${requirements.length ? escapeHTML(requirements.join("；")) : tr("collaboration.e2cd0587fa")}</dd></div>
          <div><dt>${tr("collaboration.55dbac3fee")}</dt><dd>${escapeHTML(task.detail)}</dd></div>
        </dl>
      </li>`;
    });
    const gateList = gates.map((gate) => {
      const source = titles.get(gate.source_task_id) || tr("collaboration.fe6037dfab");
      const repair = titles.get(gate.repair_task_id) || tr("collaboration.fe6037dfab");
      return `<li class="collaboration-plan-card">
        <h4>${escapeHTML(gate.title)}</h4>
        <p class="collaboration-plan-meta">${escapeHTML(gateKinds.get(gate.kind) || tr("collaboration.15c58df576"))}</p>
        <dl>
          <div><dt>${tr("collaboration.b3e7efe43c")}</dt><dd>${escapeHTML(source)}</dd></div>
          ${gate.kind === "loop" ? `<div><dt>${tr("collaboration.1ac901d320")}</dt><dd>${escapeHTML(repair)} · ${tr("collaboration.eea3b2d2f0")} ${escapeHTML(gate.max_attempts)} ${tr("collaboration.172fb7e67b")}</dd></div>` : ""}
        </dl>
      </li>`;
    });
    const assignmentList = [...assignments].map(([deviceID, count]) => {
      const capacity = pool.find((device) => device.device_id === deviceID)?.capacity;
      return `<li>${escapeHTML(deviceName(deviceID))} · ${count} ${tr("collaboration.8d1eaae6a9")}${capacity ? ` · ${tr("collaboration.652a6f861b")} ${capacity}` : ""}</li>`;
    });
    return `<ul aria-label="${tr("collaboration.ccaecc239c")}" class="collaboration-plan-assignments">${assignmentList.join("")}</ul>
      <ul aria-label="${tr("collaboration.5253040db8")}" class="collaboration-plan-list">${cardList.join("")}</ul>
      ${gates.length ? `<h4 class="collaboration-plan-section-title">${tr("collaboration.feaef981e5")}</h4><ul aria-label="${tr("collaboration.feaef981e5")}" class="collaboration-plan-list">${gateList.join("")}</ul>` : ""}`;
  }

  function animateTransfers(previous, run) {
    if (run?.office) return;
    if (!observeTransfers || !visible || paused || document.hidden || !previous || !run ||
        previous.id !== run.id || previous.revision > run.revision) return;
    const rooms = runView.querySelector(".collaboration-rooms");
    const heading = (id) => rooms.querySelector(`[data-office="${id}"] .collaboration-room-head`);
    const coordinator = heading(stationIdentity(run, { role: "coordinator", id: "" }).office.id);
    const previousTasks = new Map((previous.tasks || []).map((task) => [task.id, task]));
    for (const task of run.tasks || []) {
      const before = previousTasks.get(task.id);
      if (!before) continue;
      const destination = heading(stationIdentity(run, task).office.id);
      const sent = task.dispatch_accepted === true && before.dispatch_accepted !== true;
      if (sent) animateTransfer(rooms, coordinator, destination, "dispatch");
      if (task.status === "completed" && before.status !== "completed") {
        animateTransfer(rooms, destination, coordinator, "report", sent ? 350 : 0);
      }
    }
  }

  function animateTransfer(rooms, from, to, type, delay = 0) {
    if (!from || !to || from === to) return;
    const bounds = rooms.getBoundingClientRect();
    const point = (element) => {
      const rect = element.getBoundingClientRect();
      return [rect.right - bounds.left - 16, rect.top - bounds.top + rect.height / 2];
    };
    const [x0, y0] = point(from);
    const [x1, y1] = point(to);
    const marker = root.ownerDocument.createElement("span");
    marker.className = "collaboration-transfer";
    marker.dataset.transfer = type;
    marker.setAttribute("aria-hidden", "true");
    rooms.append(marker);
    const animation = marker.animate([
      { translate: `${x0}px ${y0}px`, opacity: 0 },
      { translate: `${x0}px ${y0}px`, opacity: 1, offset: 0.1 },
      { translate: `${(x0 + x1) / 2}px ${(y0 + y1) / 2 - 12}px`, opacity: 1, offset: 0.46 },
      { translate: `${x1}px ${y1}px`, opacity: 1, offset: 0.84 },
      { translate: `${x1}px ${y1}px`, opacity: 0 },
    ], { duration: 1250, delay, easing: "ease-in-out" });
    animation.finished.then(() => marker.remove(), () => marker.remove());
  }

  function showChatActivity(target, state) {
    currentChatActivity = target ? { state, key: target.taskKey } : undefined;
    syncSessionActivity();
  }

  function syncSessionActivity() {
    const run = current();
    if (!visible || visiting || !run || run.office) return;
    const badgeByTask = new Map();
    const inventory = new Map();
    const coordinator = { ...run, id: "", status: run.coordinator_status || run.status };
    for (const { id, device_id, thread_id, status } of [coordinator, ...(run.tasks || [])]) {
      if (run.single_agent || status !== "completed" || !thread_id) continue;
      if (!inventory.has(device_id)) {
        const device = deviceFor(device_id);
        inventory.set(device_id, device && deviceReady(device) ? getThreads(device) : []);
      }
      const selected = currentChatActivity?.key === `${run.id}/${id || "coordinator"}`;
      const live = selected && currentChatActivity.state !== undefined
        ? currentChatActivity.state
        : sessionActivity(inventory.get(device_id).find((thread) => thread.id === thread_id)?.status);
      badgeByTask.set(id, {
        sending: ["running", tr("app.2d88d503d0")],
        planning: ["planning", statuses.get("planning")],
        working: ["running", tr("collaboration.f420822637")],
        approval: ["approval", tr("collaboration.dcb49342a5")],
        waiting: ["unknown", tr("collaboration.cdea037991")],
      }[live]);
    }
    for (const element of runView.querySelectorAll("[data-session-task]")) {
      const [status, label] = badgeByTask.get(element.dataset.sessionTask) || ["completed", statuses.get("completed")];
      const className = `collaboration-state ${status}`;
      if (element.className !== className) element.className = className;
      if (element.textContent !== label) element.textContent = label;
    }
    for (const station of runView.querySelectorAll(".collaboration-station")) {
      const id = station.dataset.task;
      const selected = currentChatActivity?.key === `${run.id}/${id || "coordinator"}` ||
        currentChatActivity?.key === `${run.id}/draft/${id || "coordinator"}`;
      const state = selected ? currentChatActivity.state : "";
      station.dataset.chatState = state === "approval" ? "waiting" : state === "planning" ? "working" : state || "";
      const canvas = station.querySelector("canvas[data-task-state]");
      const status = station.classList.contains("collaboration-station-planned") ? "" : badgeByTask.get(id)?.[0];
      const next = status === "running" || status === "planning" ? "running" : status ? "waiting" : canvas.dataset.taskState;
      if (canvas.dataset.state !== next) canvas.dataset.state = next;
    }
  }

  async function startDraft(runID, revision, actionVersion) {
    const result = await api(`${runPath(runID)}/start`, { method: "POST", body: { revision } });
    await refreshInFlight;
    if (version === actionVersion) updateRun(result, { select: false });
    return result;
  }

  async function submitCoordinatorAction(kind, runID, data) {
    if (busy) throw Object.assign(new Error(tr("collaboration.710e3e622b")), { http: 409 });
    if (kind === "continue" && textSize(data.goal) > 8000) {
      throw Object.assign(new Error(tr("collaboration.6c1dd5c624")), { http: 400 });
    }
    const actionVersion = version;
    busy = true;
    updateChat(current());
    try {
      if (kind === "start") {
        await startDraft(runID, data.revision, actionVersion);
        return;
      }
      if (data.context && textSize(data.context) > 8000) {
        data = { ...data, context: new TextDecoder().decode(new TextEncoder().encode(data.context).subarray(0, 8000)).replace(/\uFFFD$/u, "") };
      }
      const result = await api(`${runPath(runID)}/continue`, { method: "POST", body: data });
      await refreshInFlight;
      if (version === actionVersion) updateRun(result, { select: false });
    } catch (error) {
      if (version === actionVersion) void refresh();
      throw error;
    } finally {
      if (version === actionVersion) {
        busy = false;
        updateChat(current());
      }
    }
  }

  function handleChatAction(target, data) {
    const { kind, runID, revision } = target.action;
    return submitCoordinatorAction(kind, runID, kind === "start" ? { revision } : data);
  }

  async function sendDraftMessage(target, request) {
    const runID = target.draft.runID;
    const actionVersion = version;
    if (busy) return { status: "rejected", error: tr("collaboration.189a521f6a") };
    const inEditor = dialog.open && draft?.runID === runID && !!dialog.querySelector("[data-plan-chat]");
    const starting = request.draftCommand?.starting ?? (!inEditor && !target.draft.inEditor &&
      startPhrases.has(request.text.replace(/[。！.!]+$/u, "").trim()));
    if (!starting && textSize(request.text) > 8000)
      return { status: "rejected", error: tr("collaboration.a4ccb6ff19") };
    if (starting && !runs.find(({ id }) => id === runID)?.tasks?.length)
      return { status: "rejected", error: tr("collaboration.075d47fe73") };
    const editorForm = inEditor ? dialog.querySelector('[data-form="plan"]') : null;
    if (!request.draftCommand) {
      const revision = inEditor ? draft.revision : request.revision;
      const body = { revision, request_id: request.id, instruction: request.text };
      if (editorForm && draft.dirty) body.draft = editedDraftFields(editorForm);
      request.draftCommand = { starting, body };
    }
    if (editorForm) {
      clearDraftIssues(editorForm);
      editorError("");
      draft.replanRequestID = request.id;
    }
    busy = true;
    updateChat(current());
    try {
      if (starting) {
        await startDraft(runID, request.draftCommand.body.revision, actionVersion);
      } else {
        const result = await api(`${runPath(runID)}/revise`, {
          method: "POST",
          body: request.draftCommand.body,
        });
        await refreshInFlight;
        if (version === actionVersion) updateRun(result, { select: false });
      }
    } catch (error) {
      if (version === actionVersion && editorForm?.isConnected && draft?.replanRequestID === request.id && !possiblySubmitted(error)) {
        draft.replanRequestID = "";
        if (error.issues?.length) showDraftIssues(editorForm, error.issues);
      }
      if (version === actionVersion) void refresh();
      throw error;
    } finally {
      if (version === actionVersion) {
        busy = false;
        updateChat(current());
      }
    }
  }

  function sendChatMessage(target, request) {
    if (target.draft) return sendDraftMessage(target, request);
    if (target.continuation?.enabled) {
      return submitCoordinatorAction("continue", target.continuation.runID, { request_id: request.id, goal: request.text });
    }
    const device = encodeURIComponent(target.device_id);
    return api(`/api/threads/${device}/${encodeURIComponent(target.id)}/messages`, {
      method: "POST",
      body: { input: request.profileText || request.text, request_id: request.id, client_sent_at: request.sentAt },
    });
  }

  function renderEmpty() {
    if (!loaded) {
      const message = loadError ? tr("collaboration.fd27b831ae") : tr("app.8652aac576");
      return `<section class="collaboration-card collaboration-empty"><h2>${message}</h2></section>`;
    }
    const action = online().length ? "create" : devices().length || !openDevices ? "pool" : "devices";
    const label = { create: tr("collaboration.fd541e9938"), pool: tr("collaboration.c400213dbf"), devices: tr("collaboration.3a9ccdb86d") }[action];
    const hint = online().length ? tr("collaboration.46c0d2727d") : setupHint();
    return `<section class="collaboration-card collaboration-empty"><h2>${tr("collaboration.4b9b282d46")}</h2><p class="fine">${hint}</p>
      <button class="secondary" type="button" data-action="${action}">${label}</button></section>`;
  }

  function renderRun(run, openPhases) {
    const preparing = isDraftPhase(run);
    const tasks = run.tasks || [];
    const coordinatorStatus = preparing && !["queued", "waiting", "approval", "unknown"].includes(run.coordinator_status)
      ? run.status
      : run.coordinator_status || run.status;
    const coordinator = {
      id: "",
      title: tr("collaboration.9163393091"),
      role: "coordinator",
      detail: tr("collaboration.90b8accc99"),
      status: coordinatorStatus,
      device_id: run.device_id,
      project_id: run.project_id,
      thread_id: run.thread_id,
      model_selection: run.model_selection,
    };
    const selected = activeTask === null ? null : tasks.find((task) => task.id === activeTask) || coordinator;
    const selectedGate = (run.gates || []).find(({ id }) => id === activeGate);
    const selectedOffice = selected && stationIdentity(run, selected).office.id;
    const stations = new Map();
    const rooms = new Map(offices.map(room => [room.id, room]));
    for (const task of [coordinator, ...tasks]) {
      const { office } = stationIdentity(run, task);
      rooms.set(office.id, office);
      if (!stations.has(office.id)) stations.set(office.id, []);
      stations.get(office.id).push(task);
    }
    const officeDetail = run.visiting || selected?.office_guest
      ? selected && `<div class="exchange-shared-detail"><strong>${escapeHTML(selected.title)}</strong>
        ${selected.office_guest ? `<span class="office-guest">${tr("exchange.badge")}</span> ${escapeHTML(run.flow_room?.contractors?.[selected.guest_seat]?.name || "")}` : ""}
        <p>${escapeHTML(selected.result || statuses.get(selected.status) || "")}</p></div>`
      : selected
      ? preparing && selected.role !== "coordinator" ? renderDetails(selected, true) : '<div data-chat-slot></div>'
      : "";
    const done = tasks.filter((task) => task.status === "completed").length;
    const graph = tasks.length
      ? tasks.map((task) => renderTaskRow(task, tasks, preparing)).join("")
      : `<p class="fine">${run.status === "draft" ? tr("collaboration.90b77a5234") : tr("collaboration.024450f620")}</p>`;
    const planActions = run.status === "draft"
      ? ` <button class="secondary" type="button" data-action="edit">${tr("collaboration-chat.eae22a4671")}</button>${tasks.length ? ("<button class=\"primary collaboration-start\" type=\"button\" data-action=\"start\">"+tr("collaboration-chat.be3cab435c")+"</button>") : ""}`
      : "";
    const availableActions = (run.actions || []).filter((action) => Object.hasOwn(recoveryActions, action));
    const editFailed = run.actions?.includes("edit") ? ("<button class=\"secondary\" type=\"button\" data-action=\"edit\">"+tr("collaboration.01f9c0892c")+"</button>") : "";
    const runActions = availableActions.map((action) => `<button class="secondary" type="button" data-action="${action}">${recoveryActions[action].label}</button>`).join("");
    const issue = run.error ? `<p class="collaboration-feedback collaboration-issue">${escapeHTML(run.error)}</p>` : "";
    const nextStep = runGuidance(run);
    const officeTitle = preparing ? tr("collaboration.d355c79785") : tr("collaboration.8281455e69");
    const office = `<section class="collaboration-panel collaboration-office" aria-label="${officeTitle}">
        <div class="collaboration-panel-head">
          <h2>${officeTitle}</h2>
          <div class="collaboration-actions" ${run.visiting ? "hidden" : ""}>
            ${!run.flow_room ? `<button class="secondary" type="button" data-action="enable-flow-room">${tr("exchange.legacy")}</button>` : ""}
            ${run.flow_room && ["draft","failed"].includes(run.status) && (run.flow_room.members.length > 1 || tasks.some(t=>t.office_guest)) ?
              `<button class="secondary" type="button" data-action="flow-assign">${tr("exchange.assign")}</button>` : ""}
            <button class="secondary" type="button" data-action="station-profile">${tr("collaboration.a7005639c5")}</button>
            <span class="fine">${tasks.length + 1} ${tr(tasks.length ? "collaboration.9ea6952e63" : "office.station")}</span>
            <button class="secondary" type="button" data-action="motion">${paused ? tr("collaboration.ba51e0ff82") : tr("collaboration.2606b4fc61")}</button>
          </div>
        </div>
        <div class="collaboration-rooms">
          ${[...rooms.values()].filter(({ id }) => stations.has(id))
            .map((room) => renderRoom(run, room, stations.get(room.id), room.id === selectedOffice, preparing)).join("")}
        </div>
        ${officeDetail ? `<div data-office-detail>${officeDetail}</div>` : ""}
      </section>`;
    const workflow = tasks.length ? renderWorkflow(run, preparing) : "";
    if (run.visiting) {
      return `<section class="collaboration-card collaboration-banner"><div class="collaboration-head">
        <h2 class="collaboration-run-name">${escapeHTML(run.title)}</h2>${badge(run.status)}</div>
        <p class="collaboration-goal">${escapeHTML(run.goal)}</p></section>${office}${workflow}
        <section class="collaboration-panel"><div class="collaboration-task-list">${graph}</div></section>
        ${run.summary ? `<p class="exchange-message">${escapeHTML(run.summary)}</p>` : ""}`;
    }
    const showDetails = selected && (!preparing || selected.role === "coordinator");
    return `
      <section class="collaboration-card collaboration-banner">
        <div class="collaboration-head">
          <h2 class="collaboration-run-name">${escapeHTML(run.title)}</h2><div class="collaboration-actions">${badge(run.status)}${planActions}${editFailed}${runActions}${tasks.length ? ("<button class=\"secondary\" type=\"button\" data-action=\"save-run-team\">"+tr("collaboration.e59882ff5c")+"</button>") : ""}</div>
        </div>
        <p class="collaboration-goal">${escapeHTML(run.goal)}</p>
        ${run.based_on_team_id ? `<p>${tr("catalog.basedOn")} · ${escapeHTML(run.based_on_team_id.startsWith("builtin-") ? (tr("preset."+run.based_on_team_id.slice(8)) || run.based_on_team_name) : run.based_on_team_name)}</p>` : ""}
        <p class="fine collaboration-access-summary">${tr("collaboration.02d5453919")} · ${accessOptions[collaborationAccess(run)].label}</p>
        ${issue}
        ${nextStep ? `<p class="fine collaboration-next-step">${nextStep}</p>` : ""}
      </section>
      ${workflowResults(run)}
      ${renderTeamOperations(run)}
      ${office}
      ${workflow}
      <div class="collaboration-detail-grid">
        <section class="collaboration-panel">
          <div class="collaboration-panel-head"><h2>${tr("collaboration.bc49f099f9")}</h2><span class="fine">${preparing ? `${tasks.length} ${tr("collaboration.810da298a1")}` : `${done} / ${tasks.length} ${tr("collaboration.e637b84fcc")}`}</span></div>
          <div class="collaboration-task-list">${renderTaskRow(coordinator, tasks, preparing)}${graph}</div>
        </section>
        ${selectedGate ? renderGateDetails(selectedGate, tasks, run.status, preparing) : showDetails ? renderDetails(selected, preparing) : ""}
      </div>
      ${renderSummary(run.summary)}
      ${renderReviews(run,run,(run.history?.length || 0)+1)}
      ${renderDecisions(run)}
      ${renderPhaseHistory(run, openPhases)}`;
  }

  function stepFields(task,visual=false,locked=false){
    const attr=key=>visual?'data-setting="'+key+'"':'name="'+key+'"';
    const area=key=>`<label>${tr("steps."+key)}<textarea ${attr(key)} maxlength="1800" rows="2" ${locked?"readonly":""}>${escapeHTML(task[key]||"")}</textarea></label>`;
    const choices=availableTeams.map(t=>option(t.id,(t.base_name || t.name)+" · v"+(t.revision||1),task.child_team));
    if(task.child_team && !availableTeams.some(t=>t.id===task.child_team))choices.push(option(task.child_team,task.child_team,task.child_team));
    return `<details><summary>${tr("steps.configure")}</summary>${area("required_files")}${area("required_fields")}${area("reviewers")}
      <label>${tr("steps.child_team")}<select ${attr("child_team")} ${locked?"disabled":""}>${option("",tr("steps.none"),task.child_team)}${choices.join("")}</select></label>
      <label>${tr("steps.sign_mode")}<select ${attr("sign_mode")} ${locked?"disabled":""}>${["","all","any"].map(v=>option(v,tr("steps."+(v||"none")),task.sign_mode)).join("")}</select></label></details>`;
  }
  function signingInbox(rows){
    if(!rows?.length)return "";
    return `<section class="collaboration-card"><h2>${tr("steps.inbox")}</h2>${rows.map((s,i)=>`<article><h3>${escapeHTML(s.title)}</h3><p>${escapeHTML(s.owner)} · ${escapeHTML(s.version.slice(0,8))}</p><p class="collaboration-goal">${escapeHTML(s.material)}</p>
      ${(s.files||[]).map(f=>`<a href="/api/signoffs/${encodeURIComponent(s.run)}/${encodeURIComponent(s.version)}/files/${encodeURIComponent(f.key)}?download=1">${escapeHTML(f.name)}</a>`).join(" · ")}
      <button type="button" data-action="sign-vote" data-ix="${i}" data-yes="1">${tr("steps.approve")}</button>
      <button type="button" data-action="sign-vote" data-ix="${i}">${tr("steps.decline")}</button></article>`).join("")}</section>`;
  }
  function workflowResults(run){
    const signing=(run.tasks||[]).filter(t=>t.signoff || t.status==="awaiting_signature");
    let html=signing.map(t=>`<p>${escapeHTML(t.title)} · ${tr("steps.sign_mode")} · ${tr("steps."+t.sign_mode)} ${escapeHTML((t.signoff?.recipients||[]).map(r=>r+" "+(t.signoff?.votes?.[r]?(t.signoff.votes[r].accepted?"✓":"×"):"…")).join("、"))}
      ${t.status==="awaiting_signature"?`<button data-action="sign-invite" type="button" data-step="${escapeHTML(t.id)}">${tr("steps.invite")}</button>`:""}</p>`).join("");
    if(run.batch?.length)html+=`<details><summary>${tr("steps.batch")} · ${run.batch.length}</summary>${run.batch.map((b,i)=>{
      const tasks=(run.tasks||[]).filter(t=>t.batch_index===i+1);
      const failed=tasks.find(t=>t.status==="failed");return `<p>${i+1}. ${escapeHTML(b.name)} · ${tasks.filter(t=>t.status==="completed").length}/${tasks.length}${failed && ["failed","completed"].includes(run.status)?` <button type="button" data-action="batch-redo" data-step="${escapeHTML(failed.id)}">${tr("ops.redo")}</button>`:""}</p>`;
    }).join("")}</details>`;
    return html;
  }
  function inviteSigners(run,task){
    if(!task)return;
    const files=(run.review_history||[]).filter(item=>item.task_id===task.id).at(-1)?.files||[];
    const box=document.createElement("dialog");
    box.className="collaboration-dialog";
    box.innerHTML=`<form><h2>${tr("steps.invite")} · ${escapeHTML(task.title)}</h2>
      <label>${tr("steps.recipients")}<textarea required name="accounts">${escapeHTML((task.signoff?.recipients||[]).join("\n"))}</textarea></label>
      <label>${tr("steps.material")}<textarea name="material" required rows="6" maxlength="4000">${escapeHTML(task.signoff?.material||task.result||"")}</textarea></label>
      ${files.filter(f=>f.archive).map(f=>`<label><input type="checkbox" name="file" value="${escapeHTML(f.archive.split("/").at(-1))}">${escapeHTML(f.name)}</label>`).join("")}
      <p role="alert"></p><button type="submit">${tr("steps.send")}</button><button type="button">${tr("decision.cancel")}</button></form>`;
    const form=box.querySelector("form");form.querySelector("[type=button]").onclick=()=>box.close();
    form.onsubmit=async e=>{e.preventDefault();const submit=form.querySelector("[type=submit]");if(submit.disabled)return;submit.disabled=true;
      try{await api("/api/signoffs/"+encodeURIComponent(run.id),{method:"POST",body:{task:task.id,revision:run.revision,material:form.elements.material.value,recipients:form.elements.accounts.value.split(/[\n,，]+/).map(s=>s.trim()).filter(Boolean),keys:new FormData(form).getAll("file")}});box.close();await refresh();}
      catch(err){form.querySelector("[role=alert]").textContent=err.message;}finally{submit.disabled=false;}};
    box.addEventListener("close",()=>box.remove(),{once:true});document.body.append(box);box.showModal();
  }

  function assistantOptions(value) {
    return [["","Codex"],["claude","Claude Code"],["gemini","Gemini CLI"],["muse","Muse Code"],["qwen","Qwen3"],["deepseek","DeepSeek-R1"],["glm","GLM-4"]].map(([id,name])=>option(id,name,value || "")).join("");
  }
  function limitFields(run) {
    return `<label>${tr("ops.dispatchLimit")}<input name="max_dispatch" type="number" min="0" max="10000" value="${Number(run?.max_dispatch || 0)}"></label>
      <label>${tr("ops.timeLimit")}<input name="max_minutes" type="number" min="0" max="43200" value="${Number(run?.max_minutes || 0)}"></label>`;
  }
  function trialPicker() {
    const examples=runs.filter(r=>r.status==="completed" || r.status==="failed");
    if(!examples.length)return "";
    return `<label>${tr("ops.example")}<select data-trial-source>${examples.map(r=>option(r.id,r.title,"")).join("")}</select></label><button type="button" data-trial class="secondary">${tr("ops.trial")}</button>`;
  }
  async function startTrial(form, config) {
    const source=runs.find(r=>r.id===form.querySelector("[data-trial-source]").value);
    const request={title:tr("ops.trial")+" · "+source.title.slice(0,45),goal:source.goal,template_id:source.template_id,team_id:"",device_id:source.device_id,project_id:source.project_id,access_mode:source.access_mode,model_config:source.model_config,trial_of:source.id,...config};
    const fingerprint=JSON.stringify(request);
    if(form.trialFingerprint!==fingerprint){form.trialFingerprint=fingerprint;form.trialRequest=requestID();}
    const created=await api(runsURL,{method:"POST",body:{...request,request_id:form.trialRequest}});
    dialog.close();
    updateRun(created);
    await refresh();
    setFeedback(tr("ops.trialCreated")+" · "+created.title);
  }
  function renderTeamOperations(run) {
    const tasks=run.tasks || [];
    const pending=(run.questions || []).filter(q=>!q.answer && run.status==="running" && tasks.some(t=>t.id===q.task && t.status==="needs_answer"));
    const limited=run.max_dispatch && run.dispatch_count>=run.max_dispatch || run.max_minutes && Date.now()>=Date.parse(run.window_start)+run.max_minutes*60000;
    const waitingFor=id=>tasks.filter(t=>(t.dependencies||[]).includes(id) && ["waiting","queued"].includes(t.status)).map(t=>t.title).join("、");
    const uncertain=tasks.filter(t=>run.status==="unknown" && t.status==="unknown" && t.assistant_cli);
    const pendingApprovals=tasks.filter(t=>t.status==="approval" || t.schedule_status==="approval");
    const control=(action,label,attrs="")=>`<button type="button" class="secondary" data-action="${action}" ${attrs}>${tr(label)}</button>`;
    return `<section class="collaboration-card"><div class="collaboration-head"><h2>${tr("ops.inbox")} · ${pending.length}</h2></div>
      ${pending.map(q=>`<p><strong>${escapeHTML(tasks.find(t=>t.id===q.task)?.title)}</strong> · ${escapeHTML(q.text)} ${waitingFor(q.task) ? " · "+tr("ops.waiting")+escapeHTML(waitingFor(q.task)) : ""} ${control("team-answer","ops.answer",'data-id="'+escapeHTML(q.id)+'"')}</p>`).join("")}
      ${uncertain.map(t=>control("team-settled","ops.settled",'data-task-id="'+escapeHTML(t.id)+'"')+" · "+escapeHTML(t.title)).join(" ")}
      ${pendingApprovals.map(t=>`<p>${escapeHTML(t.title)} · ${tr("ops.approval")} ${reviewThread(t.device_id,t.status==="approval"?t.thread_id:t.scheduled_thread_id)}</p>`).join("")}
      ${(run.questions||[]).filter(q=>q.answer).map(q=>`<details><summary>${escapeHTML(q.text)}</summary><p>${escapeHTML(q.answer)}</p></details>`).join("")}
      <p class="fine">${tr("ops.dispatches")} · ${run.dispatch_count || 0}${run.max_dispatch?" / "+run.max_dispatch:""} ${run.max_minutes?" · "+run.max_minutes+" min":""} ${limited?tr("ops.paused"):""}</p>
      ${control("team-limits","ops.limits")} ${["completed","failed"].includes(run.status) ? control("team-redo","ops.redo"):""} ${runs.length>1?control("team-compare","ops.compare"):""}</section>`;
  }
  function runOperationDialog(run,action,button) {
    const box=document.createElement("dialog");
    box.className="collaboration-dialog";
    const questions=run.questions || [];
    const question=questions.find(q=>q.id===button.dataset.id);
    const other=runs.filter(r=>r.id!==run.id);
    const title={answer:"ops.answer",limits:"ops.limits",redo:"ops.redo",compare:"ops.compare"}[action];
    const fields={
      answer:`<label>${escapeHTML(question?.text || "")}<textarea required name="text" maxlength="800"></textarea></label><label><input type="checkbox" name="remember">${tr("ops.remember")}</label>`,
      limits:limitFields(run)+`<p>${tr("ops.renew")}</p>`,
      redo:`<select name="task">${(run.tasks||[]).map(t=>option(t.id,t.title,"")).join("")}</select><label>${tr("ops.change")}<textarea name="text" maxlength="800"></textarea></label>`,
      compare:`<select name="comparison">${other.map(r=>option(r.id,r.title,run.trial_of)).join("")}</select>`
    };
    box.innerHTML=`<form><h2>${tr(title)}</h2>${fields[action]}<section data-output></section><p role="alert"></p><button class="primary" type="submit">${tr(action==="redo"?"ops.preview":title)}</button><button type="button" class="secondary">${tr("decision.cancel")}</button></form>`;
    const form=box.querySelector("form"), output=form.querySelector("[data-output]"), submit=form.querySelector("[type=submit]");
    form.querySelector("[type=button]").onclick=()=>box.close();
    let preview=false;
    function comparison(){
      const selected=other.find(r=>r.id===form.elements.comparison.value);
      output.replaceChildren();
      for(const item of [selected,run]){
        if(!item)continue;
        const section=document.createElement("section");
        const heading=document.createElement("h3");heading.textContent=item.title;section.append(heading);
        const elapsed=Math.max(0,Math.round((Date.parse(item.updated_at)-Date.parse(item.created_at))/1000));
        const report=[item.goal, elapsed+" s · "+tr("ops.dispatches")+" "+(item.total_dispatches??item.dispatch_count??0)];
        for(const task of item.tasks||[]){
          report.push(task.title+" · "+(statuses.get(task.status)||task.status)+" · "+tr("review.attempt")+" "+((task.attempts?.length||0)+1));
          if(task.result)report.push(task.result);
        }
        for(const row of item.review_history||[])for(const c of row.checks||[])report.push(c.item+" · "+tr("review."+c.status));
        if(item.summary)report.push(item.summary);
        const body=document.createElement("p");body.className="collaboration-goal";body.textContent=report.join("\n");section.append(body);output.append(section);
      }
    }
    if(action==="compare"){submit.hidden=true;form.elements.comparison.onchange=comparison;comparison();}
    if(action==="redo" && button.dataset.step)form.elements.task.value=button.dataset.step;
    if(action==="redo")form.elements.task.onchange=()=>{preview=false;output.textContent="";submit.textContent=tr("ops.preview");};
    form.onsubmit=async event=>{
      event.preventDefault();if(submit.disabled)return;submit.disabled=true;
      try{
        const body={revision:run.revision};
        if(action==="limits"){body.max_dispatch=Number(form.elements.max_dispatch.value);body.max_minutes=Number(form.elements.max_minutes.value);}
        if(action==="answer"){body.id=question.id;body.text=form.elements.text.value;body.remember=form.elements.remember.checked;}
        if(action==="redo"){body.task=form.elements.task.value;body.text=form.elements.text.value;}
        const operation=action==="redo" && !preview?"redo-preview":action;
        const result=await api(runPath(run.id)+"/operations/"+operation,{method:"POST",body});
        if(operation==="redo-preview"){
          preview=true;output.textContent=tr("ops.redo")+" · "+result.redo.join("、")+" / "+tr("ops.keep")+" · "+(result.keep||[]).join("、");submit.textContent=tr("ops.confirmRedo");return;
        }
        box.close();updateRun(result);await refresh();
      }catch(error){form.querySelector("[role=alert]").textContent=error.message;}finally{submit.disabled=false;}
    };
    box.addEventListener("close",()=>box.remove(),{once:true});document.body.append(box);box.showModal();
  }

  function decisionButton(phase,task="",replaces="",attempt=0) {
    return `<button type="button" class="secondary" data-action="record-decision" data-phase="${phase}" data-attempt="${attempt}" data-source-task="${escapeHTML(task)}" data-replaces="${escapeHTML(replaces)}">${tr(replaces?"decision.replace":"decision.save")}</button>`;
  }

  function renderDecisions(run) {
    const phase=(run.history?.length || 0)+1;
    return `<section class="collaboration-card"><h2>${tr("decision.title")}</h2>${(run.decisions || []).map(d=>`<article><strong>${escapeHTML(d.text)}</strong> ${d.superseded_by?tr("decision.superseded"):""}<p>${escapeHTML(d.reason || "")}</p><small>${escapeHTML(d.source)} · ${tr("review.phase")} ${d.phase}</small>
      ${reviewThread(d.device_id,d.thread_id)} ${!d.superseded_by?decisionButton(phase,"",d.id):""}</article>`).join("")}${decisionButton(phase)}</section>`;
  }

  function reviewThread(device,thread) {
    return thread && openThread && deviceFor(device) ? `<button type="button" class="text-button" data-action="thread" data-device="${escapeHTML(device)}" data-thread="${escapeHTML(thread)}">${tr("collaboration.a64437a35f")} ↗</button>` : "";
  }

  function renderReviews(run,phase,number) {
    if (!phase.review_history?.length) return "";
    return `<section class="collaboration-card"><h2>${tr("review.history")}</h2>${phase.review_history.map(row=>`<details><summary>${escapeHTML(row.task)} · ${tr("review.attempt")} ${row.attempt} · ${badge(row.status)}</summary>
      ${(row.checks||[]).map(c=>`<p><b>${escapeHTML(c.item)}</b> · ${tr("review."+c.status)}<br>${escapeHTML(c.evidence||"")}</p>`).join("")}
      <p class="collaboration-goal">${escapeHTML(row.result)}</p>
      ${(row.files||[]).map(f=> f.archive ? `<a href="/api/collaborations/${f.archive.split("/").map(encodeURIComponent).join("/")}?download=1">${escapeHTML(f.name)}</a>` : escapeHTML(f.name)).join(" · ")}
      ${reviewThread(row.device,row.thread)} ${decisionButton(number,row.task_id,"",row.attempt)}</details>`).join("")}
      ${(phase.gates||[]).flatMap(g=>(g.history||[]).map(h=>`<p>${escapeHTML(g.title)} · ${tr("review.attempt")} ${h.attempt+1} · ${escapeHTML(gateOutcomes.get(h.outcome)||h.outcome)} · ${escapeHTML(h.report||"")}</p>`)).join("")}</section>`;
  }

  function editDecision(run,button) {
    const box=document.createElement("dialog");
    box.className="collaboration-dialog";
    box.innerHTML=`<form><h2>${tr("decision.save")}</h2><label>${tr("decision.text")}<textarea name="text" required maxlength="800"></textarea></label><label>${tr("decision.reason")}<textarea name="reason" maxlength="800"></textarea></label><p role="alert"></p><button type="submit" class="primary">${tr("decision.save")}</button><button type="button" class="secondary">${tr("decision.cancel")}</button></form>`;
    document.body.append(box);
    box.addEventListener("close",()=>box.remove(),{once:true});
    const form=box.querySelector("form");
    form.querySelector("[type=button]").onclick=()=>box.close();
    const original=run.decisions?.find(d=>d.id===button.dataset.replaces);
    if(original)form.elements.text.value=original.text;
    const id=requestID();
    form.onsubmit=async e=>{
      e.preventDefault();
      const submit=form.querySelector("[type=submit]");
      submit.disabled=true;
      try {
        await api(runPath(run.id)+"/decisions",{method:"POST",body:{id,text:form.elements.text.value,reason:form.elements.reason.value,phase:Number(button.dataset.phase),task_id:button.dataset.sourceTask,attempt:Number(button.dataset.attempt),replaces:button.dataset.replaces}});
        box.close();await refresh();
      } catch(error){form.querySelector("[role=alert]").textContent=error.message;submit.disabled=false;}
    };
    box.showModal();
  }

  function renderPhaseHistory(run, openPhases) {
    if (!run.history?.length) return "";
    return `<section class="collaboration-card collaboration-phase-history">
      <h2>${tr("collaboration.5e3387e997")}</h2>
      ${[...run.history].reverse().map((phase, index) => {
        const id = `${run.id}/${phase.completed_at}/${run.history.length - index}`;
        const when = new Date(phase.completed_at);
        const date = Number.isFinite(when.getTime()) ? when.toLocaleString(document.documentElement?.lang || "en", { dateStyle: "short", timeStyle: "short" }) : "";
        return `<details data-collaboration-phase="${escapeHTML(id)}"${openPhases.has(id) ? " open" : ""}>
          <summary><strong>${escapeHTML(phase.goal)}</strong><small class="fine">${escapeHTML(date)}</small></summary>
          ${renderSummary(phase.summary)}
          ${renderReviews(run,phase,run.history.length-index)}
          ${phase.deliverables?.length ? `<div class="collaboration-deliverables-list" aria-label="${tr("collaboration.71765db00f")}">${phase.deliverables.map((item) =>
            `<article class="collaboration-deliverable">${renderDeliverable(item)}</article>`).join("")}</div>` : ""}
          ${phase.gates?.length ? `<ul class="collaboration-history-tasks">${phase.gates.map((gate) => `<li>
            ${escapeHTML(gate.title)} · ${escapeHTML(gateOutcomes.get(gate.outcome) || gateStates.get(gate.status) || tr("collaboration-workflow.33037aadf0"))}
          </li>`).join("")}</ul>` : ""}
          <ul class="collaboration-history-tasks">${(phase.tasks || []).map((task) => `<li>
            <div class="collaboration-panel-head"><strong>${escapeHTML(task.title)}</strong>${badge(task.status)}</div>
            ${task.result ? `<p class="collaboration-goal">${escapeHTML(task.result)}</p>` : ""}
            ${task.plan_change ? `<p class="fine role-plan-note">${escapeHTML(planNote(task,phase.tasks))}</p>` : ""}
            ${task.thread_id && openThread && deviceFor(task.device_id)
              ? `<button type="button" class="text-button" data-action="thread" data-device="${escapeHTML(task.device_id)}" data-thread="${escapeHTML(task.thread_id)}">${tr("collaboration.a64437a35f")} ↗</button>` : ""}
          </li>`).join("")}</ul>
        </details>`;
      }).join("")}
    </section>`;
  }

  function renderWorkflow(run, preparing) {
    const { nodes, edges } = layoutWorkflow(run.tasks || [], run.gates || []);
    workflowEdges = edges;
    const title = preparing ? tr("collaboration.35d31439f9") : tr("collaboration.f6fdf82e9a");
    return `<section class="collaboration-panel collaboration-flow" aria-label="${title}">
      <div class="collaboration-panel-head"><h2>${title}</h2></div>
      <div class="collaboration-flow-scroll" tabindex="0" aria-label="${tr("collaboration.ef28552e68")}">
        <div class="collaboration-flow-stage" data-workflow-stage>
          <canvas data-workflow-lines aria-hidden="true"></canvas>
          <canvas data-workflow-activity aria-hidden="true" hidden></canvas>
          ${nodes.map(({ item, key, column, row, gate }) => {
            const kind = gate ? gateKinds.get(item.kind) : stationIdentity(run, item).name;
            const state = preparing ? statuses.get("planned") : gate ? gateOutcomes.get(item.outcome) || gateStates.get(item.status) : statuses.get(item.status);
            const selected = gate ? item.id === activeGate : item.id === activeTask;
            const outcome = !preparing && gateOutcomes.has(item.outcome) ? item.outcome : "";
            const status = preparing ? "planned" : (gate ? gateStates : statuses).has(item.status) ? item.status : "";
            const loopLabel = preparing ? `${tr("collaboration.13cbc8b7e0")} ${item.max_attempts} ${tr("collaboration.172fb7e67b")}` : `${tr("collaboration-json.895e131740")} ${item.attempt ?? 0} / ${item.max_attempts} ${tr("collaboration.172fb7e67b")}`;
            const loopCount = gate && item.kind === "loop" && item.max_attempts > 0
              ? `<span class="collaboration-flow-count">${escapeHTML(loopLabel)}</span>` : "";
            return `<button type="button" class="collaboration-flow-node" data-workflow-node="${escapeHTML(key)}"
              ${gate ? "data-gate" : "data-task"}="${escapeHTML(item.id)}" data-kind="${gate ? escapeHTML(item.kind) : "task"}"
              data-outcome="${outcome}" data-status="${status}" data-workflow-column="${column}" data-workflow-row="${row}" aria-pressed="${selected}">
              <small>${escapeHTML(kind || tr("collaboration.5253040db8"))}${!gate && item.dependencies?.length > 1 ? ` · ${dependencyModes.get(item.dependency_mode) || dependencyModes.get("all")}` : ""}</small><strong>${escapeHTML(item.title)}</strong>
              <span class="collaboration-flow-status"><span class="collaboration-flow-state">${escapeHTML(state || tr("clients.a8b0bd9c65"))}</span>${loopCount}</span>
            </button>`;
          }).join("")}
        </div>
      </div>
      ${edges.some(({ kind }) => kind !== "dependency") ? ("<p class=\"fine collaboration-flow-legend\">"+tr("collaboration.a47e080cdf")+"</p>") : ""}
    </section>`;
  }

  function renderGateDetails(gate, tasks, runStatus, preparing) {
    const source = tasks.find((task) => task.id === gate.source_task_id);
    const repair = tasks.find((task) => task.id === gate.repair_task_id);
    const condition = gate.kind === "decision" ? tr("collaboration.245261d449") : tr("collaboration.4efee8e98d");
    const repairing = gate.kind === "loop" ? `<div><dt>${tr("collaboration.1ac901d320")}</dt><dd>${escapeHTML(repair?.title || tr("collaboration.fe6037dfab"))}</dd></div>
      <div><dt>${preparing ? tr("collaboration.591f9c964a") : tr("collaboration.fc1e9bd74e")}</dt><dd>${preparing ? `${escapeHTML(gate.max_attempts || 0)} ${tr("collaboration.172fb7e67b")}` : `${escapeHTML(gate.attempt || 0)} / ${escapeHTML(gate.max_attempts || 0)}`}</dd></div>` : "";
    const awaiting = gate.status === "awaiting_decision" && runStatus === "running";
    const report = gate.history?.at(-1)?.report || (awaiting ? source?.result : "");
    return `<section class="collaboration-card" data-gate-details>
      <div class="collaboration-head"><h2>${escapeHTML(gate.title)}</h2>${preparing ? badge("planned") : `<span class="collaboration-state">${escapeHTML(gateOutcomes.get(gate.outcome) || gateStates.get(gate.status) || tr("collaboration-workflow.33037aadf0"))}</span>`}</div>
      <dl><div><dt>${tr("collaboration.ed80c95c8b")}</dt><dd>${escapeHTML(gateKinds.get(gate.kind))}</dd></div>
      <div><dt>${tr("collaboration.b3e7efe43c")}</dt><dd>${escapeHTML(source?.title || tr("collaboration.fe6037dfab"))}</dd></div>${repairing}</dl>
      <p class="fine">${escapeHTML(gate.message || condition)}</p>
      ${report ? `<p class="collaboration-goal collaboration-next-step">${escapeHTML(report)}</p>` : ""}
      ${awaiting ? `<div class="collaboration-actions collaboration-next-step">
        <button type="button" class="primary" data-action="decide-gate" data-outcome="pass">${tr("collaboration-workflow.1e9f2561b7")}</button>
        <button type="button" class="secondary" data-action="decide-gate" data-outcome="fail">${tr("collaboration-workflow.2caa51eaf3")}</button>
      </div>` : ""}
    </section>`;
  }

  function runGuidance(run) {
    if (run.coordinator_status === "approval") return tr("collaboration.4b970c3ead");
    return {
      planning: run.history?.length ? tr("collaboration.33649bc8ef") : "",
      draft: run.tasks?.length ? tr("collaboration.0505a29ca1") : tr("collaboration.754f5b908e"),
      running: tr("collaboration.d9a5c059a0"),
      summarizing: tr("collaboration.7cdc75db69"),
      canceling: tr("collaboration.dd84fd150a"),
      canceled: tr("collaboration.e99f217a3c"),
      failed: run.actions?.includes("edit") ? tr("collaboration.256e020a31") : tr("collaboration.cc2c19c1cd"),
      unknown: tr("collaboration.f360058f34"),
    }[run.status];
  }

  function renderRoom(run, office, assigned, selected, preparing) {
    return `<section class="collaboration-room" data-office="${escapeHTML(office.id)}" data-selected="${selected}">
      <div class="collaboration-room-head"><h3>${escapeHTML(office.label)}</h3><span class="fine">${assigned.length} ${tr(assigned.length === 1 ? "office.station" : "collaboration.9ea6952e63")}</span></div>
      <div class="collaboration-stations">${assigned.map((task) => {
        const coordinator = task.role === "coordinator";
        const { name: role, style: canvasRole, key: avatarKey } = stationIdentity(run, task);
        const planned = preparing && !coordinator;
        let state = task.status;
        if (planned || state === "draft") state = "idle";
        if (state === "waiting_recheck") state = "waiting";
        if (state === "summarizing") state = "running";
        const monitoring = coordinator && !preparing && (task.status === "running" || task.status === "waiting");
        if (monitoring) state = "waiting";
        return `<button class="collaboration-station${planned ? " collaboration-station-planned" : ""}" type="button" data-task="${escapeHTML(task.id)}" aria-label="${escapeHTML(task.title)}" aria-pressed="${task.id === activeTask}">
          <canvas width="128" height="80" data-role="${canvasRole}" data-avatar-key="${escapeHTML(avatarKey)}" data-state="${escapeHTML(state)}" data-task-state="${escapeHTML(state)}" aria-hidden="true"></canvas>
          <span class="collaboration-station-info"><strong>${escapeHTML(role)}${tr("office.sessionSuffix")}</strong>${planned ? badge("planned") : badge(task.status, monitoring ? tr("collaboration.3bb1a69df1") : undefined, task.status === "completed" ? task.id : undefined)}
            <small>${collaborationPersonName(avatarKey)}</small>
            ${coordinator ? "" : `<small title="${escapeHTML(task.title)}">${escapeHTML(task.title)}</small>`}
            ${task.office_guest ? `<small><span class="office-guest">${tr("exchange.badge")}</span> ${escapeHTML(run.flow_room?.contractors?.[task.guest_seat]?.name || "")}</small>` :
              run.visiting ? "" : `<small title="${escapeHTML(deviceName(task.device_id))}">${escapeHTML(deviceName(task.device_id))}</small>`}
          </span>
        </button>`;
      }).join("")}</div>
    </section>`;
  }

  function renderTaskRow(task, tasks, preparing) {
    const coordinator = task.role === "coordinator";
    const run = visiting || current();
    const role = stationIdentity(run, task).name;
    const target = task.office_guest ? tr("exchange.badge") + " · " + (run.flow_room?.contractors?.[task.guest_seat]?.name || "") :
      visiting ? "" : deviceName(task.device_id);
    const titles = (task.dependencies || []).map((id) => tasks.find((other) => other.id === id)?.title).filter(Boolean);
    const dependency = coordinator ? tr("collaboration.8e42af19bc") : titles.length
      ? `${tr("collaboration.7767404865")} ${titles.join("、")}${titles.length > 1 ? `（${dependencyModes.get(task.dependency_mode) || dependencyModes.get("all")}）` : ""}`
      : task.gate_dependencies?.length ? tr("collaboration.ed47355742") : tr("collaboration.e2cd0587fa");
    const wait = !preparing && ["queued", "waiting", "waiting_recheck", "blocked", "unknown"].includes(task.status) && task.error;
    return `<button class="collaboration-row" type="button" data-task="${escapeHTML(task.id)}" aria-pressed="${task.id === activeTask}">
      <span class="collaboration-row-info">
        <strong>${escapeHTML(task.title)}</strong>
        <small>${escapeHTML(role)}${target ? " · " + escapeHTML(target) : ""}</small>
        <small>${escapeHTML(dependency)}</small>
        ${wait ? `<small class="collaboration-task-wait">${escapeHTML(wait)}</small>` : ""}
      </span>
      ${preparing && !coordinator ? badge("planned") : badge(task.status, coordinator && !preparing && (task.status === "running" || task.status === "waiting") ? tr("collaboration.3bb1a69df1") : undefined, task.status === "completed" ? task.id : undefined)}
    </button>`;
  }

  function renderDetails(task, preparing) {
    const device = deviceFor(task.device_id);
    const planned = preparing && task.role !== "coordinator";
    const existingThread = planned && device && task.thread_id ? getThreads(device).find(({ id }) => id === task.thread_id) : null;
    const session = current()?.single_agent && !task.blind && !task.assistant_cli ? tr("connections.shared") : task.thread_id ? (existingThread?.title || tr("collaboration.15646b1ce7")) + tr("collaboration.db3f8877ce") : tr("collaboration.ea0093b8aa");
    const project = device ? getProjects(device).find((item) => item.id === task.project_id) : undefined;
    const hasThread = device && task.thread_id && typeof openThread === "function" &&
      (!preparing || (task.role === "coordinator" && task.status === "approval"));
    const awaitingDispatch = ["queued", "waiting", "waiting_recheck"].includes(task.status);
    const nextStep = {
      approval: tr("collaboration.d74137bf14"),
      waiting: tr("collaboration.9891d009ce"),
      waiting_recheck: tr("collaboration.b0281aa588"),
      queued: tr("collaboration.b01bde6b73"),
      unknown: tr("collaboration.36f4ffc67f"),
      blocked: tr("collaboration.41df37066d"),
    }[task.status];
    const guidance = !planned && ((awaitingDispatch && task.error) || nextStep);
    const threadLabel = task.status === "approval" ? tr("collaboration.8148c363a9") : tr("app.10663bb415");
    const previousResultLabel = task.status === "waiting_recheck" ? ("<p class=\"fine collaboration-next-step\">"+tr("collaboration.11ed4d3ca6")+"</p>") : "";
    return `<section class="collaboration-card${planned ? " collaboration-session-preview" : ""}">
      <div class="collaboration-head">${planned ? ("<h3>"+tr("collaboration.609a487acd")+"</h3>") : `<h2>${escapeHTML(task.title)}</h2>${badge(task.status, undefined, task.status === "completed" ? task.id : undefined)}`}</div>
      <dl>
        ${planned ? `<div><dt>${tr("collaboration-chat.a63280253f")}</dt><dd>${escapeHTML(session)}</dd></div>` : ""}
        <div><dt>${tr("collaboration.c47b54e84e")}</dt><dd>${escapeHTML(stationIdentity(current(), task).name)}</dd></div>
        ${task.role !== "coordinator" ? `<div><dt>${tr("collaboration.9474ec219e")}</dt><dd>${executionModes.get(task.execution_mode || "")}</dd></div>` : ""}
        <div><dt>${tr("app.e2a76ef1f1")}</dt><dd>${escapeHTML(deviceName(task.device_id))}</dd></div>
        <div><dt>${tr("app.79f326be44")}</dt><dd>${escapeHTML(project?.name || project?.path || (task.project_id ? tr("collaboration.f35faa2194") : tr("collaboration.b2aff3c676")))}</dd></div>
        <div><dt>${tr("collaboration.c98e118e0a")}</dt><dd>${escapeHTML(modelLabel(task.device_id, task.model_selection))}</dd></div>
        <div><dt>${tr("app.c8c14507b2")}</dt><dd>${escapeHTML(reasoningLabels[task.model_selection?.effort] || task.model_selection?.effort || defaultModel)}</dd></div>
      </dl>
      <p class="collaboration-goal">${escapeHTML(task.detail)}</p>
      ${task.plan_change && !planned ? `<p class="fine role-plan-note">${escapeHTML(planNote(task,tasks))}</p>` : ""}
      ${renderTaskSchedule(task, planned)}
      ${!planned && task.result ? `${previousResultLabel}<p class="collaboration-goal collaboration-next-step">${escapeHTML(task.result)}</p>` : ""}
      ${!planned && task.error && !awaitingDispatch ? `<p class="collaboration-feedback collaboration-issue">${escapeHTML(task.error)}</p>` : ""}
      ${guidance ? `<p class="fine collaboration-next-step">${escapeHTML(guidance)}</p>` : ""}
      ${hasThread ? `<div class="collaboration-actions collaboration-next-step"><button type="button" class="text-button" data-action="thread" data-device="${escapeHTML(task.device_id)}" data-thread="${escapeHTML(task.thread_id)}">${threadLabel}</button></div>` : ""}
    </section>`;
  }

  function renderTaskSchedule(task, planned) {
    const schedule = task.schedule;
    if (!schedule) return "";
    const formatTime = (value) => {
      const date = new Date(value);
      if (!value || !Number.isFinite(date.getTime())) return "";
      try {
        return new Intl.DateTimeFormat(document.documentElement.lang, {
          dateStyle: "medium", timeStyle: "short", timeZone: schedule.timezone || "Asia/Shanghai",
        }).format(date);
      } catch {
        return deliverableDate.format(date);
      }
    };
    const next = formatTime(task.next_scheduled_at);
    const latest = formatTime(task.last_scheduled_at);
    return `<section class="collaboration-task-schedule" aria-label="${tr("collaboration.a9123c249d")}">
      <h3>${tr("collaboration.a9123c249d")}</h3>
      <dl><div><dt>Cron</dt><dd>${escapeHTML(schedule.cron)} · ${escapeHTML(schedule.timezone)}</dd></div>
      <div><dt>${tr("collaboration.c049d3cfed")}</dt><dd>${escapeHTML(schedule.work)}</dd></div>
      ${!planned && task.schedule_status ? `<div><dt>${tr("collaboration.6320b4a872")}</dt><dd>${escapeHTML(scheduleStates.get(task.schedule_status) || tr("clients.a8b0bd9c65"))}</dd></div>` : ""}
      ${next ? `<div><dt>${tr("collaboration.de205e81c5")}</dt><dd>${escapeHTML(next)}</dd></div>` : ""}
      ${latest ? `<div><dt>${tr("collaboration.2b9bbc49d0")}</dt><dd>${escapeHTML(latest)}</dd></div>` : ""}</dl>
      ${task.schedule_error ? `<p class="fine">${escapeHTML(task.schedule_error)}</p>` : ""}
      ${task.scheduled_result ? `<details><summary>${tr("collaboration.4bc5e7887d")}</summary><p class="collaboration-goal">${escapeHTML(task.scheduled_result)}</p></details>` : ""}
      ${task.scheduled_thread_id && openThread ? `<button type="button" class="text-button" data-action="thread" data-device="${escapeHTML(task.device_id)}" data-thread="${escapeHTML(task.scheduled_thread_id)}">${tr("collaboration.34e6d2c72e")} ↗</button>` : ""}
    </section>`;
  }


  function projectOptions(deviceID, selected) {
    const device = deviceFor(deviceID);
    const projects = device ? getProjects(device) : [];
    let options = option("", tr("collaboration.b2aff3c676"), selected);
    if (selected && !projects.some(({ id }) => id === selected)) {
      options += option(selected, tr("collaboration.eebc362015"), selected);
    }
    return options + projects.map((item) => option(item.id, item.name || item.path || item.id, selected)).join("");
  }

  function threadOptions(deviceID, projectID, selected) {
    const device = deviceFor(deviceID);
    const threads = device ? getThreads(device) : [];
    const idle = threads.filter((thread) => !thread.external && !thread.draft && thread.device_id === deviceID
      && thread.status === "idle" && (thread.project_id || "") === projectID);
    let result = option("", tr("collaboration.878b4046c6"), selected);
    for (const thread of idle) result += option(thread.id, `${tr("collaboration.ecbe27b140")} · ${thread.title || thread.id}`, selected);
    if (selected && !idle.some((thread) => thread.id === selected)) result += option(selected, tr("collaboration.0c54b82acb"), selected);
    return result;
  }

  function deviceOptions(selected, includeOffline = false) {
    const choices = includeOffline ? pooled() : online();
    let result = choices.length ? "" : option("", tr("collaboration.921ba29197"), "");
    if (selected && !choices.some((device) => device.id === selected)) {
      result += option(selected, `${deviceName(selected)} · ${tr("collaboration.8d2c69445d")}`, selected);
    }
    return result + choices.map((device) => option(device.id, deviceReady(device) ? deviceLabel(device) : `${deviceLabel(device)} · ${device.online ? tr("collaboration.99ae4899f4") : tr("collaboration.be1b4f3c6c")}`, selected)).join("");
  }

  function modelLabel(deviceID, selection) {
    if (!selection?.model) return defaultModel;
    const match = findCatalogModel(catalogs.get(deviceID), selection);
    return match?.label || (selection.instanceId ? `${selection.instanceId} · ${selection.model}` : selection.model);
  }

  function findCatalogModel(catalog, selection) {
    if (!catalog || !selection?.model) return undefined;
    return catalog.models.find((model) => modelKey(model.selection) === modelKey(selection))
      || catalog.models.find((model) => selection.instanceId && model.selection.instanceId === selection.instanceId
        && Array.isArray(model.aliases) && model.aliases.includes(selection.model));
  }

  function modelOptions(deviceID, selection) {
    const selected = selection?.model ? JSON.stringify(selection) : "";
    const models = catalogs.get(deviceID)?.models || [];
    let result = option("", defaultModel, selected);
    for (const model of models) {
      const value = selection?.model && modelKey(selection) === modelKey(model.selection) ? selected : JSON.stringify(model.selection);
      result += option(value, model.label || model.selection.model, selected);
    }
    if (selection?.model && !models.some((model) => modelKey(model.selection) === modelKey(selection))) {
      result += option(selected, modelLabel(deviceID, selection), selected);
    }
    return result;
  }

  function modelField(deviceID, selection, label = tr("collaboration.c98e118e0a"), threadID = "") {
    return `<div class="collaboration-model">
      <label>${label}<select data-model-device="${escapeHTML(deviceID)}">${modelOptions(deviceID, selection)}</select></label>
      <label>${tr("app.c8c14507b2")}<select data-model-effort data-thread="${escapeHTML(threadID)}"${selection?.effort ? "" : " disabled"}>
        ${reasoningOptions([], selection?.effort, true)}
      </select></label>
      <small class="fine" data-reasoning-status role="status"></small>
      <small class="fine" data-model-status role="status"></small>
      <button type="button" class="text-button" data-action="reload-models" hidden>${tr("collaboration.428538c451")}</button>
    </div>`;
  }

  function modelChoice(select) {
    return select?.value ? JSON.parse(select.value) : null;
  }

  function selectedModel(select) {
    if (!select) return null;
    const model = modelChoice(select);
    const effort = select.closest(".collaboration-model").querySelector("[data-model-effort]").value;
    if (effort) return { ...model, effort };
    if (!model) return null;
    delete model.effort;
    return model;
  }

  function reasoningOptions(choices, effort, keep) {
    const selected = choices.some((choice) => choice.id === effort) || keep ? effort || "" : "";
    let result = option("", defaultModel, selected);
    for (const choice of choices) {
      result += option(choice.id, reasoningLabels[choice.id] || choice.label || choice.id, selected);
    }
    if (selected && !choices.some((choice) => choice.id === selected)) {
      result += option(selected, reasoningLabels[selected] || selected, selected);
    }
    return result;
  }

  async function updateReasoning(select, keep = false) {
    const wrapper = select.closest(".collaboration-model");
    const field = wrapper.querySelector("[data-model-effort]");
    const status = wrapper.querySelector("[data-reasoning-status]");
    const deviceID = select.dataset.modelDevice;
    const catalog = catalogs.get(deviceID);
    const threadField = wrapper.closest("[data-draft-task], form").querySelector('[name="thread_id"]');
    const workerOverride = select.closest("[data-role-model]")?.dataset.duty;
    const threadID = workerOverride && workerOverride !== "coordinator" ? "" : threadField?.value ?? field.dataset.thread;
    const request = String(Number(field.dataset.request || "0") + 1);
    const requestVersion = version;
    field.dataset.request = request;
    const prior = field.value;
    let target = modelChoice(select) || catalog?.currentSelection;
    let missingSettings = false;
    if (!select.value && threadID && catalog?.models.length) {
      field.disabled = true;
      if (!keep) field.innerHTML = option("", defaultModel, "");
      status.textContent = tr("collaboration.0f7ab1b7de");
      try {
        const settings = await api("/api/threads/" + encodeURIComponent(deviceID) + "/" + encodeURIComponent(threadID) + "/settings");
        target = settings.modelSelection;
      } catch {
        missingSettings = true;
        target = null;
      }
      if (version !== requestVersion || !dialog.open || !select.isConnected ||
          field.dataset.request !== request || select.dataset.modelDevice !== deviceID) return;
    }
    const match = findCatalogModel(catalog, target);
    const choices = Array.isArray(match?.reasoning) ? match.reasoning.filter((choice) => typeof choice.id === "string" && choice.id !== "") : [];
    field.innerHTML = reasoningOptions(choices, prior, keep);
    field.disabled = field.options.length === 1;
    status.textContent = missingSettings ? tr("collaboration.1960ded574")
      : !catalog || catalog.pending || catalog.error ? ""
      : !target ? tr("collaboration.9fe0cd8ee2")
      : !match ? tr("collaboration.d3212e54d9")
      : choices.length ? "" : tr("collaboration.f7c9edbce2");
  }

  async function readCatalog(deviceID, force) {
    const existing = catalogs.get(deviceID);
    if (existing?.pending) return existing.pending;
    if (existing && !force && Date.now() - existing.loadedAt < 60_000) return existing;
    const requestVersion = version;
    const entry = { models: existing?.models || [], currentSelection: existing?.currentSelection };
    catalogs.set(deviceID, entry);
    entry.pending = (async () => {
      try {
        const response = await api(`/api/devices/${encodeURIComponent(deviceID)}/models`);
        if (version !== requestVersion) return entry;
        entry.models = Array.isArray(response.models) ? response.models.filter((model) => model.selection?.model) : [];
        entry.currentSelection = response.currentSelection;
        entry.loadedAt = Date.now();
      } catch {
        entry.error = true;
      } finally {
        entry.pending = undefined;
      }
      return entry;
    })();
    return entry.pending;
  }

  async function loadModels(select, force = false) {
    const deviceID = select.dataset.modelDevice;
    const device = deviceFor(deviceID);
    const wrapper = select.closest(".collaboration-model");
    const status = wrapper.querySelector("[data-model-status]");
    const retry = wrapper.querySelector('[data-action="reload-models"]');
    retry.hidden = true;
    if (!device || !deviceReady(device)) {
      status.textContent = tr("collaboration.66b9ae0d70");
      return;
    }
    status.textContent = tr("collaboration.0381bfc7f6");
    const requestVersion = version;
    const entry = await readCatalog(deviceID, force);
    if (version !== requestVersion || !dialog.open || !select.isConnected || select.dataset.modelDevice !== deviceID) return;
    select.innerHTML = modelOptions(deviceID, modelChoice(select));
    void updateReasoning(select, true);
    status.textContent = entry.error ? tr("collaboration.fa1492b126") : entry.models.length ? "" : tr("collaboration.0402031bc4");
    retry.hidden = !entry.error;
  }


  function hydrateTarget(container) {
    for (const model of container.querySelectorAll("[data-model-device]")) void loadModels(model);
  }

  function editor(kind, title, body, submitLabel, extra = "", afterForm = "") {
    dialog.querySelector("[data-flow-preview]")?.flowObserver?.disconnect();
    const previous = dialog.open && dialog.querySelector("form[data-form]");
    let parent;
    if (previous) {
      const from = previous.dataset.form;
      if (from === "role-settings" && ["pool","role-manager","fixed-teams"].includes(kind) ||
          from === "role-manager" && kind === "edit-role" ||
          from === "fixed-teams" && kind === "edit-team") {
        parent = previous;
      } else if (from === kind) {
        parent = previous.settingsParent;
      } else if (previous.settingsParent?.dataset.form === kind) {
        parent = previous.settingsParent.settingsParent;
      }
    }
    const dismissAction = parent ? "back-settings" : "close";
    const dismissLabel = kind === "fixed-teams" ? (parent ? tr("collaboration.2bab713fde") : tr("app.3fd47edce4")) : tr("collaboration-chat.2cd0f3be87");
    dialog.classList.toggle("collaboration-plan", kind === "plan");
    dialog.innerHTML = `
      <form data-form="${kind}"${kind === "plan" ? ' id="collaboration-draft-editor" novalidate' : ""}>
        <div class="dialog-heading">
          <h2 id="collaboration-editor-title">${title}</h2>
          <button type="button" class="icon-button" data-action="${dismissAction}" aria-label="${parent ? tr("collaboration.2bab713fde") : tr("app.3fd47edce4")}">×</button>
        </div>
        ${body}
        <div class="collaboration-feedback" data-editor-error role="status"></div>
        <div class="collaboration-actions">${extra}${afterForm ? "" : `
          <button type="button" class="secondary" data-action="${dismissAction}">${dismissLabel}</button>
          ${submitLabel ? `<button type="submit" class="${kind === "delete" ? "danger" : "primary"}">${submitLabel}</button>` : ""}
        `}
        </div>
      </form>${afterForm}`;
    dialog.querySelector("form").settingsParent = parent;
    dialog.scrollTop = 0;
    if (!dialog.open) dialog.showModal();
  }

  function editorError(message) {
    const error = dialog.querySelector("[data-editor-error]");
    if (error) error.textContent = message;
  }

  function clearDraftIssues(form) {
    for (const field of form.querySelectorAll("[data-draft-invalid]")) {
      field.removeAttribute("aria-invalid");
      field.removeAttribute("aria-describedby");
      field.removeAttribute("data-draft-invalid");
    }
    form.querySelectorAll(".collaboration-draft-issue").forEach((issue) => issue.remove());
  }

  function showDraftIssues(form, issues) {
    const gateFields = {
      title: "[data-gate-title]", kind: "[data-gate-kind]", source_task_id: "[data-gate-source]",
      repair_task_id: "[data-gate-repair]", max_attempts: "[data-gate-attempts]",
    };
    let first;
    for (const [index, issue] of issues.entries()) {
      const row = issue.task_id ? form.querySelector(`[data-draft-task="${CSS.escape(issue.task_id)}"]`) :
        issue.gate_id ? form.querySelector(`[data-draft-gate="${CSS.escape(issue.gate_id)}"]`) : null;
      const container = row || form;
      const fieldSelector = issue.gate_id ? gateFields[issue.field] : issue.field === "dependencies" ? "[data-dependency]" :
        issue.field === "gate_dependencies" ? "[data-gate-dependency]" : `[name="${CSS.escape(issue.field || "")}"]`;
      const field = fieldSelector ? container.querySelector(fieldSelector) : null;
      const host = field?.closest("label") || row;
      const feedback = root.ownerDocument.createElement("p");
      feedback.id = `collaboration-draft-issue-${index}`;
      feedback.className = "collaboration-draft-issue";
      feedback.textContent = [issue.message, issue.suggestion].filter(Boolean).join(" ");
      if (host) host.append(feedback);
      else form.querySelector("[data-editor-error]").before(feedback);
      if (field) {
        field.dataset.draftInvalid = "";
        field.setAttribute("aria-invalid", "true");
        const descriptions = field.getAttribute("aria-describedby");
        field.setAttribute("aria-describedby", descriptions ? `${descriptions} ${feedback.id}` : feedback.id);
      }
      for (let detail = feedback.closest("details"); detail; detail = detail.parentElement.closest("details")) detail.open = true;
      first ||= field || feedback;
    }
    editorError(`${tr("collaboration.10493d06b9")} ${issues.length} ${tr("collaboration.f6e8ee6665")}`);
    first?.scrollIntoView({ block: "nearest" });
    if (first?.matches("input, select, textarea")) first.focus({ preventScroll: true });
  }

  function openPool() {
    const choices = devices();
    const rows = choices.map((device) => {
      const configured = pool.find((entry) => entry.device_id === device.id);
      const capacity = configured?.capacity ?? 1;
      const canJoin = deviceCanJoin(device);
      const status = !device.online ? tr("collaboration.be1b4f3c6c") : !canJoin ? tr("collaboration.173cd1a7e0") : deviceReady(device) ? tr("collaboration.b9086662b1") : tr("collaboration.99ae4899f4");
      return `<div class="collaboration-pool-item" data-pool-device="${escapeHTML(device.id)}">
        <label class="collaboration-device-choice">
          <input type="checkbox" data-pool-enabled${configured ? " checked" : canJoin ? "" : " disabled"}>
          <span>${escapeHTML(deviceLabel(device))}<small>${status}</small></span>
        </label>
        <label>${tr("collaboration.652a6f861b")}<select data-capacity aria-label="${escapeHTML(deviceLabel(device))}${tr("collaboration.b61f530d48")}"${configured ? "" : " disabled"}>
          ${[1, 2, 3, 4].map((count) => option(String(count), count, String(capacity))).join("")}
        </select></label>
      </div>`;
    }).join("");
    editor("pool", tr("collaboration.28d4296d39"), `
      <p class="fine">${tr("collaboration.d0aa22c3d9")} ${tr("tags.info")}</p>
      ${rows || `<p class="fine collaboration-next-step">${setupHint()}</p>`}`, choices.length ? tr("collaboration.ccd91d5b3d") : "",
      openDevices ? ("<button type=\"button\" class=\"text-button\" data-action=\"devices\">"+tr("collaboration.3a9ccdb86d")+"</button>") : "");
    mountDeviceTags(dialog.querySelector("form"),pool);
  }

  function catalogRoleName(t) {
    return (t.builtin ? t.versions[0] : t.versions.at(-1)).name;
  }

  function jsonTools(kind) {
    const team = kind === "team";
    const example = team ? teamExample : roleDocument(teamExample.members[0].profile);
    return `<div class="team-settings-actions"><button type="button" class="secondary" data-action="import-json">${tr("collaboration.576d81bb06")} JSON</button>
      <button type="button" class="secondary" data-action="community-browse">${tr("community.browse")}</button><button type="button" class="secondary" data-action="json-help" aria-expanded="false">JSON ${tr("collaboration.c03ceb17c9")}</button></div>
      <section data-community class="community-panel" hidden></section><input hidden type="file" data-json-file="${kind}" accept=".json,application/json">
      <section data-json-help hidden><p class="fine">${team ? escapeHTML(teamGuide) : tr("collaboration.f3070f0811") + [...roleLabels.keys()].join("、") + tr("collaboration.5cb32f52a8")} ${tr("collaboration.60fd6e9998")} UTF-8 JSON。</p>
      <pre style="white-space:pre-wrap;overflow-wrap:anywhere">${escapeHTML(JSON.stringify(example,null,2))}</pre></section>`;
  }

  async function previewTeam(doc,form,job) {
    const {github_author, ...portable} = doc;
    const view = await api(teamsURL+"/preview",{method:"POST",body:portable});
    if (!dialog.open || !form.isConnected) return;
    if (job && job.draftVersion !== form.draftVersion) {
      form.querySelector("[data-generation-status]").textContent=tr("collaboration.4e95101cf3");
      return;
    }
    editTeam({...teamDocument(view),github_author},form.editingTeam);
    const source = job || form.lastGeneration;
    if (source?.thread) {
      const next = dialog.querySelector("form");
      next.lastGeneration = source;
      next.querySelector('[data-action="view-generation"]').hidden = false;
      next.querySelector("[data-generator]").open = true;
      next.querySelector("[data-generation-status]").textContent=tr("collaboration.ed5352ee1a");
    }
  }

  const communityRepo = "https://github.com/xO-ox-ai/AgentTeam";
  const communityAPI = "https://api.github.com/repos/xO-ox-ai/AgentTeam/contents/community/";

  async function shareTemplate(form, id, kind, version) {
    const source=await api("/api/collaboration/share/"+kind+"/"+encodeURIComponent(id)+(version?"?version="+version:""));
    if(!form.isConnected)return;
    const doc=kind==="role"?roleDocument(source):teamDocument(source);
    const panel=form.querySelector("[data-community]");
    panel.hidden=false;
    const portable={...doc,format:"agentteam."+kind+".v1"};
    // Model names and device installation identifiers belong to this deployment.
    if (kind === "team") portable.members = doc.members.map(({model_selection, ...member}) => member);
    const body=JSON.stringify(portable,null,2);
    const url=new URL(communityRepo+"/issues/new");
    url.searchParams.set("title","[Community template] "+doc.name);
    panel.innerHTML=`<p>${tr("community.public")}</p><textarea readonly rows="6" data-share-body aria-label="JSON"></textarea><p><a target="_blank" rel="noopener noreferrer" data-share-link></a></p><p class="fine">${tr("community.account")} <a href="https://github.com/signup" target="_blank" rel="noopener noreferrer">${tr("community.signup")}</a></p>`;
    const field=panel.querySelector("textarea");
    field.value=body;
    const link=panel.querySelector("a");
    url.searchParams.set("body",body);
    if(url.href.length>7000){
      url.searchParams.delete("body");
      field.focus();field.select();
      link.textContent=tr("community.paste");
    } else link.textContent=tr("community.confirm");
    link.href=url.href;
  }

  async function communityRequest(path, raw=false) {
    const res=await fetch(communityAPI+path+"?ref=main",{
      credentials:"omit",referrerPolicy:"no-referrer",redirect:"error",
      headers:{Accept:raw?"application/vnd.github.raw+json":"application/vnd.github+json"},
      signal:AbortSignal.timeout(15000)
    });
    if(!res.ok)throw new Error(tr("community.unavailable")+" (HTTP "+res.status+")");
    return raw?res.text():res.json();
  }

  async function browseCommunity(form) {
    const kind=form.querySelector("[data-json-file]").dataset.jsonFile;
    const dir=kind==="role"?"roles":"teams";
    const panel=form.querySelector("[data-community]");
    panel.hidden=false;
    const loading = document.createTextNode(tr("community.loading"));
    panel.replaceChildren(loading);
    try {
      const entries=await communityRequest(dir);
      if (!loading.isConnected) return;
      const files = entries.filter(f => f.type === "file" && f.name.endsWith(".json") && f.size <= 512*1024);
      if (!files.length) { panel.textContent = tr("community.empty"); return; }
      panel.innerHTML = `<input type="search" data-community-query placeholder="${tr("browse.findCommunity")}" aria-label="${tr("browse.findCommunity")}">
        <label>${tr("community.pick")}<select></select></label>
        <div data-preview role="status"></div>
        <div data-preview-steps></div>
        <details data-community-prompts hidden><summary>${tr("browse.details")}</summary></details>
        <details data-community-source hidden><summary>${tr("browse.source")}</summary><pre></pre></details>
        <p class="fine">${tr("browse.review")}</p>
        <button type="button" class="secondary" disabled data-use-community>${tr("community.use")}</button>`;
      const select = panel.querySelector("select"), preview = panel.querySelector("[data-preview]");
      const query = panel.querySelector("[data-community-query]"), use = panel.querySelector("[data-use-community]");
      const steps = panel.querySelector("[data-preview-steps]"), prompts = panel.querySelector("[data-community-prompts]");
      const source = panel.querySelector("[data-community-source]");
      const cache = new Map();
      let epoch = 0;
      async function show() {
        const file = select.value, request = ++epoch;
        use.disabled = true;
        use.onclick = null;
        prompts.hidden = source.hidden = true;
        prompts.open = source.open = false;
        steps.replaceChildren();
        prompts.querySelectorAll("p").forEach(el => el.remove());
        source.querySelector("pre").textContent = "";
        if (!file) { preview.textContent = tr("browse.none"); return; }
        preview.textContent = tr("community.loading");
        try {
          const raw = cache.get(file) ?? await communityRequest(dir + "/" + encodeURIComponent(file), true);
          if (request !== epoch || !select.isConnected) return;
          if (new TextEncoder().encode(raw).length > 512*1024) throw new Error(tr("collaboration.aeaf5c41ba"));
          const doc = parseDocument(raw, "agentteam." + kind + ".v1");
          doc.format = kind === "team" ? teamFormat : roleFormat;
          if (typeof doc.name !== "string" || !doc.name.trim()) throw new Error(tr("collaboration.52ad76cb09"));
          if (kind === "team") {
            if (!Array.isArray(doc.members) || !doc.members.length || doc.members.length > 13 ||
                doc.workflow && (!Array.isArray(doc.workflow.tasks) || doc.workflow.tasks.length > 12 || (doc.workflow.gates || []).length > 12)) {
              throw new Error(tr("collaboration.52ad76cb09"));
            }
            steps.append(previewSteps(doc, true));
            for (const {profile} of doc.members) {
              const line = document.createElement("p");
              line.textContent = profile.name + "\n" + profile.prompt;
              prompts.append(line);
            }
            prompts.hidden = false;
          } else if (!roleLabels.has(doc.role) || typeof doc.prompt !== "string" || !doc.prompt.trim()) {
            throw new Error(tr("collaboration.52ad76cb09"));
          }
          cache.set(file, raw);
          preview.textContent = doc.name + (doc.github_author ? " · @" + doc.github_author : "") +
            (kind === "role" ? "\n\n" + doc.prompt : "");
          source.querySelector("pre").textContent = raw;
          source.hidden = use.disabled = false;
          use.onclick = () => applyImportedDocument(doc, kind === "team", form).catch(e => editorError(e.message));
        } catch(error) {
          if (request === epoch && select.isConnected) preview.textContent = error.message;
        }
      }
      function filterFiles() {
        const last = select.value;
        const words = query.value.toLowerCase().trim().split(/\s+/);
        const matches = files.filter(f => words.every(word => f.name.toLowerCase().includes(word)));
        select.replaceChildren(...matches.map(f => new Option(f.name.slice(0,-5), f.name)));
        if (matches.some(f => f.name === last)) select.value = last;
        select.disabled = !matches.length;
        if (!last || last !== select.value) void show();
      }
      query.onkeydown = e => { if (e.key === "Enter") e.preventDefault(); };
      query.oninput = filterFiles;
      select.onchange = show;
      filterFiles();
      panel.scrollIntoView({block:"nearest"});
    } catch(error) { if (loading.isConnected) panel.textContent = error.message; }
  }

  async function applyImportedDocument(doc, team, form) {
        if (team) await previewTeam(doc,form);
        else {
          if (!roleLabels.has(doc.role) || typeof doc.name!=="string" || !doc.name.trim() || typeof doc.prompt!=="string" || !doc.prompt.trim()) throw new Error(tr("collaboration.52ad76cb09"));
          editRole();
          const editorForm=dialog.querySelector("form");
          editorForm.elements.role.value=doc.role;
          editorForm.elements.namedItem("name").value=doc.name;
          editorForm.elements.prompt.value=doc.prompt;
          editorForm.dataset.githubAuthor=doc.github_author || "";
        }
  }

  function bindJsonImport(form) {
    const field = form.querySelector("[data-json-file]");
    field.onchange = async () => {
      try {
        const file = field.files[0];
        if (!file) return;
        if (file.size > 512*1024) throw new Error(tr("collaboration.aeaf5c41ba"));
        const team = field.dataset.jsonFile==="team";
        const doc = parseDocument(await file.text(),team ? teamFormat : roleFormat);
        if (!form.isConnected || !dialog.open) return;
        await applyImportedDocument(doc,team,form);
      } catch(error) { if (form.isConnected) editorError(error.message); }
      finally {field.value="";}
    };
  }

  function showTeams(settings) {
    availableTeams = settings.teams || [];
    editor("fixed-teams", tr("collaboration.8845ebefcc"), `
      <div class="team-catalog">
        <div class="team-filters">
          <p class="fine" data-team-hint>${tr("team.reuseHint")}</p>
          ${catalogBar("team")}<label class="template-owner-filter"><input type="checkbox" name="myTeams" ${onlyMyTeams ? "checked" : ""}>${tr("collaboration.5014345a8d")}</label>
          <label>${tr("team.manageTemplate")}<select name="team"></select></label><p class="fine" data-team-filter-note hidden></p>
        </div>
        <div data-team-detail>
          <div class="catalog-team-actions">
            <div data-team-preferences></div>
            <button class="primary" type="button" data-start-team>${tr("browse.launch")}</button>
          </div>
          <div data-team-steps></div>
        </div>
        <details class="catalog-members" ${matchMedia("(min-width: 960px)").matches ? "open" : ""}>
          <summary>${tr("browse.members")}</summary>
          <div class="team-preview" data-team-preview></div><div class="fine" data-team-flow-preview></div>
        </details>
        <div class="team-settings-actions"><button type="button" class="secondary" data-action="new-team">${tr("collaboration.60f98341da")}</button><button type="button" class="secondary" data-edit-team>${tr("collaboration.a8cc2c5d31")}</button><button type="button" class="secondary" data-export-team>${tr("collaboration.76420433f2")} JSON</button><button type="button" class="secondary" data-share-team>${tr("community.share")}</button></div>
        <section data-flow-preview></section>
      </div>
      ${trialPicker()}
      ${jsonTools("team")}`);
    const form = dialog.querySelector("form");
    bindJsonImport(form);
    const preview = () => {
      const team = settings.teams.find(t => t.id === form.elements.team.value);
      form.querySelector("[data-team-detail]").hidden = !team;
      form.querySelector(".catalog-members").hidden = !team;
      form.querySelector("[data-flow-preview]").hidden = !team;
      form.querySelector("[data-team-preferences]").innerHTML = team ? preferenceActions(team) : "";
      const steps = form.querySelector("[data-team-steps]");
      steps.replaceChildren();
      if (team) steps.append(previewSteps(team, true));
      const start = form.querySelector("[data-start-team]");
      start.textContent = tr(online().length ? "browse.launch" : "browse.pool");
      start.title = online().length ? "" : tr("browse.needDevice");
      start.disabled = !team || !!pendingCreate?.uncertain;
      start.onclick = () => openCreate(team.id);
        const edit=form.querySelector("[data-edit-team]"), exp=form.querySelector("[data-export-team]");
        edit.disabled=exp.disabled=!team;
        edit.textContent=team && !team.can_edit ? tr("collaboration.d34d1a2050") : tr("collaboration.a8cc2c5d31");
        edit.onclick=()=>editTeam(teamDocument(team),team.can_edit ? team : null);
        exp.onclick=()=>downloadDocument(teamDocument(team));
 const share=form.querySelector("[data-share-team]");share.hidden=!team?.can_edit;share.onclick=()=>shareTemplate(form,team.id,"team").catch(e=>editorError(e.message));
        const flow = form.querySelector("[data-team-flow-preview]");
        flow.innerHTML = team ? `<p>${team.allow_additional_roles ? tr("collaboration.ea6c57190c") : tr("collaboration.014f87a6e3")} · ${tr("collaboration.662cb9ca5c")} ${team.failure_retries || 0} ${tr("collaboration.172fb7e67b")} · ${tr("collaboration.3f94ca9bc1")} ${team.task_timeout_minutes || 120} ${tr("collaboration.bd957bc497")}</p>` : "";
      form.querySelector("[data-team-preview]").innerHTML = (team?.members || []).map(m =>
        `<article>${teamPortrait(m.profile.id)}<div><strong>${escapeHTML(teamPreviewName(m.profile))}</strong>
          <small>v${m.profile.version} · ${m.profile.role === "coordinator" ? tr("collaboration.e13877e3ee") : m.count ? (team.workflow ? tr("browse.stepsForRole").replace("{n}",m.count) : m.count + tr("collaboration.d63842643d")) : tr("collaboration.613dd2498d")}</small>
          <small>${escapeHTML(executionModes.get(m.execution_mode || ""))} · ${escapeHTML(m.model_selection?.model || tr("collaboration.3b62bfcfdf"))} ${escapeHTML(m.model_selection?.effort || "")}</small></div></article>`).join("");
      const names = new Map((team?.members || []).map(m => [m.profile.id,teamPreviewName(m.profile)]));
      showFlowDiagram(form,team?.workflow,names);
      paintTeamPortraits(form.querySelector("[data-team-preview]"));
    };
    const updateOptions = bindCatalog(form, "team", matches => {
      const picker = form.elements.team;
      const current = picker.value;
      const teams = settings.teams.filter(t => (!onlyMyTeams || t.builtin || t.can_edit) && matches(t)).sort(favoritesFirst);
      picker.innerHTML = teams.map(t => option(t.id, (t.preference === "favorite" ? "★ " : "") + teamLabel(t), current)).join("");
      picker.disabled = !teams.length;
      const note = form.querySelector("[data-team-filter-note]");
      note.hidden = !!teams.length;
      note.textContent = tr("team.noTemplates");
      const trial = form.querySelector("[data-trial]");
      if (trial) trial.disabled = !teams.length;
      preview();
      return teams.length;
    });
    bindPreferences(form, "team", () => settings.teams.find(t => t.id === form.elements.team.value), api, updateOptions, editorError);
    form.elements.team.onchange = preview;
    form.elements.myTeams.onchange=()=>{
      onlyMyTeams=form.elements.myTeams.checked;
      updateOptions();
    };
  }

  function showFlowDiagram(form, graph, names, selectStep, selected) {
    const panel = form.querySelector("[data-flow-preview]");
    panel.flowObserver?.disconnect();
    const title = `<h3>${tr("flow.preview")}</h3>`;
    if (!graph?.tasks?.length) {
      panel.innerHTML = title + `<p class="fine">${tr("flow.planned")}</p>`;
      return;
    }
    const {nodes,edges,cyclic} = layoutWorkflow(graph.tasks,graph.gates || []);
    const taskNames = new Map(graph.tasks.map(task => [task.id,task.title]));
    panel.innerHTML = title + `<div class="collaboration-flow-scroll" tabindex="0" aria-label="${tr("flow.preview")}">
      <div class="collaboration-flow-stage"><canvas data-workflow-lines aria-hidden="true"></canvas>
        <canvas data-workflow-activity aria-hidden="true" hidden></canvas>
        ${nodes.map(({item,key,column,row,gate}) => {
          const id = item.profile_id || item.role;
          const label = gate ? gateKinds.get(item.kind) : names.get(id) || id;
          const tag = selectStep && !gate ? "button" : "div";
          const attr = tag === "button" ? `type="button" data-pick-step="${escapeHTML(item.id)}" aria-pressed="${selected===item.id}"` : "";
          return `<${tag} ${attr} class="collaboration-flow-node" data-workflow-node="${escapeHTML(key)}" data-kind="${gate ? escapeHTML(item.kind) : "task"}"
            data-workflow-column="${column}" data-workflow-row="${row}"><small>${escapeHTML(label)}</small><strong>${escapeHTML(item.title || tr("flow.untitled"))}</strong>
            ${!gate && item.dependencies?.length > 1 ? `<small>${escapeHTML(dependencyModes.get(item.dependency_mode || "all"))}</small>` : ""}
            ${gate && item.kind === "loop" ? `<small>${escapeHTML(taskNames.get(item.repair_task_id))} × ${escapeHTML(item.max_attempts)}</small>` : ""}</${tag}>`;
        }).join("")}</div></div>${cyclic ? `<p role="status">${tr("flow.cycle")}</p>` : ""}`;
    panel.onclick = event => {
      const node = event.target.closest("[data-pick-step]");
      if (node) selectStep(node.dataset.pickStep);
    };
    const stage = panel.querySelector(".collaboration-flow-stage");
    const draw = () => drawWorkflowEdges(stage,edges);
    draw();
    panel.flowObserver = new ResizeObserver(draw);
    panel.flowObserver.observe(stage);
  }

  function bindVisualWorkflow(form) {
    const source = form.elements.workflowSource;
    const raw = form.querySelector("[data-graph-json]");
    const panel = form.querySelector("[data-step-editor]");
    const add = form.querySelector("[data-add-step]");
    const build = form.querySelector("[data-build-roster]");
    const preview = form.querySelector("[data-flow-preview]");
    let selected;
    let graph;
    const workers = () => readTeamMembers(form).filter(m => m.profile.role !== "coordinator");
    const names = () => new Map([...form.querySelectorAll("[data-team-member]")].map(row =>
      [row.dataset.teamMember,row.querySelector("[data-roster-name]").textContent]));
    const draw = () => showFlowDiagram(form,graph,names(),source.value === "visual" ? pick : null,selected);
    function pick(id) {
      selected = id;
      render();
      const input = panel.querySelector("[data-step-title]");
      input?.focus();
      input?.select();
    }
    function commit() {
      raw.value = JSON.stringify(graph,null,2);
      form.draftVersion++;
    }
    function append(member,previous) {
      let serial = 1;
      while (graph.tasks.some(t => t.id === "step-"+serial)) serial++;
      const id = member.profile.id;
      const title = form.memberCatalog[id].builtin && tr("team.duty."+id) !== "team.duty."+id ? tr("team.duty."+id) : names().get(id);
      const task = {id:"step-"+serial,title,dependencies:previous ? [previous] : []};
      assign(task,member);
      graph.tasks.push(task);
      return task;
    }
    function assign(task,member) {
      task.role = member.profile.role;
      task.profile_id = member.profile.id;
      task.execution_mode = member.execution_mode || "";
    }
    function bindReview(task,others) {
      const section = panel.querySelector("[data-step-review]");
      const gates = graph.gates || [];
      const reviews = gates.filter(g => g.kind === "decision" && g.source_task_id === task.id);
      const targets = others.filter(t => !gates.some(g => g.repair_task_id === t.id));
      const outcomes = [["",tr("flow.unlinked")],...gateOutcomes];
      for (const gate of reviews) {
        const group = document.createElement("fieldset");
        group.innerHTML = `<legend>${escapeHTML(gate.title)}</legend>${targets.map(t => {
          const outcome = t.gate_dependencies?.find(d => d.gate_id === gate.id)?.outcome || "";
          return `<label>${escapeHTML(t.title || tr("flow.untitled"))}<select data-review-target="${escapeHTML(t.id)}">${outcomes.map(([key,label])=>option(key,label,outcome)).join("")}</select></label>`;
        }).join("")}<button type="button" class="text-button" data-delete-review>${tr("flow.dropReview")}</button>`;
        section.append(group);
        for (const select of group.querySelectorAll("[data-review-target]")) select.onchange = () => {
          const target = targets.find(t => t.id === select.dataset.reviewTarget);
          const previous = target.gate_dependencies || [];
          const links = previous.filter(d => d.gate_id !== gate.id);
          if (select.value) links.push({gate_id:gate.id,outcome:select.value});
          target.gate_dependencies = links;
          if (layoutWorkflow(graph.tasks,gates).cyclic) {
            target.gate_dependencies = previous;
            select.value = previous.find(d => d.gate_id === gate.id)?.outcome || "";
            panel.querySelector("[data-step-note]").textContent = tr("flow.cycle");
            return;
          }
          commit(); draw();
        };
        group.querySelector("[data-delete-review]").onclick = () => {
          graph.gates = gates.filter(g => g !== gate);
          for (const t of others) t.gate_dependencies = (t.gate_dependencies || []).filter(d=>d.gate_id !== gate.id);
          commit(); render();
        };
      }
      const create = section.querySelector("[data-add-review]");
      create.hidden = !!reviews.length;
      create.disabled = gates.length >= maxGates || gates.some(g => g.repair_task_id === task.id);
      create.onclick = () => {
        let serial = 1;
        while (gates.some(g => g.id === "review-"+serial)) serial++;
        graph.gates = [...gates,{id:"review-"+serial,title:tr("flow.review"),kind:"decision",source_task_id:task.id}];
        commit(); render();
        panel.querySelector("[data-step-review]").open = true;
      };
    }
    function render() {
      const roster = workers();
      const labels = names();
      const tasks = graph.tasks;
      build.hidden = tasks.length > 0;
      build.disabled = !roster.length || roster.reduce((n,m) => n+(m.count || 1),0) > maxTasks;
      add.disabled = !roster.length || tasks.length >= maxTasks;
      const task = tasks.find(t => t.id === selected) || tasks[0];
      selected = task?.id;
      if (!task) {
        panel.innerHTML = `<p class="fine">${tr(roster.length ? "flow.start" : "flow.chooseRoles")}</p>`;
        draw();
        return;
      }
      const role = task.profile_id || task.role;
      const referenced = (graph.gates || []).some(g => [g.source_task_id,g.repair_task_id].includes(task.id));
      const others = tasks.filter(t => t !== task);
      panel.innerHTML = `<div class="flow-step-fields"><label>${tr("flow.step")}<select data-current-step>${tasks.map(t=>option(t.id,t.title || tr("flow.untitled"),selected)).join("")}</select></label>
        ${stepFields(task,true)}
        <label>${tr("review.criteria")}<textarea data-step-criteria rows="3" maxlength="1800">${escapeHTML(task.criteria || "")}</textarea></label>
        <label>${tr("flow.title")}<input data-step-title maxlength="100" value="${escapeHTML(task.title)}"></label>
        <label>${tr("flow.owner")}<select data-step-owner>${labels.has(role) ? "" : option(role,tr("flow.missingRole"),role)}${roster.map(m=>option(m.profile.id,labels.get(m.profile.id),role)).join("")}</select></label></div>
        ${others.length ? `<fieldset class="flow-dependencies"><legend>${tr("flow.after")}</legend>${others.map(t=>`<label><input type="checkbox" data-step-after="${escapeHTML(t.id)}" ${task.dependencies?.includes(t.id) ? "checked" : ""}>${escapeHTML(t.title || tr("flow.untitled"))}</label>`).join("")}</fieldset>` : ""}
        ${task.dependencies?.length > 1 ? `<label>${tr("flow.join")}<select data-step-join>${[...dependencyModes].map(([k,v])=>option(k,v,task.dependency_mode || "all")).join("")}</select></label>` : ""}
        <details data-step-review><summary>${tr("flow.approvalBranches")}</summary>
          <p class="fine">${tr("flow.reviewHint")}</p><button type="button" class="secondary" data-add-review>${tr("flow.addReview")}</button></details>
        <button class="text-button" type="button" data-remove-step ${referenced ? "disabled" : ""}>${tr("flow.remove")}</button>
        <small class="fine" role="status" data-step-note>${referenced ? tr("flow.gateLinked") : ""}</small>`;
      draw();
      bindReview(task,others);
      panel.querySelector("[data-current-step]").onchange = e => pick(e.target.value);
      for(const field of panel.querySelectorAll("[data-setting]"))field.oninput=()=>{task[field.dataset.setting]=field.value;commit();};
      panel.querySelector("[data-step-criteria]").oninput = event => {task.criteria = event.target.value; commit();};
      const title = panel.querySelector("[data-step-title]");
      title.oninput = () => {
        task.title = title.value;
        panel.querySelector("[data-current-step]").selectedOptions[0].textContent = task.title || tr("flow.untitled");
        commit(); draw();
      };
      panel.querySelector("[data-step-owner]").onchange = e => {
        assign(task,roster.find(m => m.profile.id === e.target.value));
        commit(); render();
      };
      panel.querySelector("[data-remove-step]").onclick = () => {
        graph.tasks = others;
        for (const t of others) t.dependencies = (t.dependencies || []).filter(id => id !== task.id);
        commit(); render();
      };
      for (const box of panel.querySelectorAll("[data-step-after]")) box.onchange = () => {
        const previous = task.dependencies;
        task.dependencies = [...panel.querySelectorAll("[data-step-after]:checked")].map(el => el.dataset.stepAfter);
        if (layoutWorkflow(tasks,graph.gates || []).cyclic) {
          task.dependencies = previous;
          box.checked = !box.checked;
          panel.querySelector("[data-step-note]").textContent = tr("flow.cycle");
          return;
        }
        commit(); render();
        [...panel.querySelectorAll("[data-step-after]")].find(el=>el.dataset.stepAfter===box.dataset.stepAfter)?.focus();
      };
      const join = panel.querySelector("[data-step-join]");
      if (join) join.onchange = () => {task.dependency_mode=join.value; commit(); draw();};
    }
    add.onclick = () => {
      const roster = workers();
      const member = roster.find(m => !graph.tasks.some(t => (t.profile_id || t.role) === m.profile.id)) || roster[0];
      const task = append(member,selected);
      commit(); pick(task.id);
    };
    build.onclick = () => {
      for (const member of workers()) {
        for (let i=0;i<(member.count || 1);i++) append(member,graph.tasks.at(-1)?.id);
      }
      commit(); pick(graph.tasks[0].id);
    };
    return () => {
      const visual = source.value === "visual";
      form.querySelector("[data-visual-controls]").hidden = !visual;
      form.querySelector("[data-graph-editor]").hidden = source.value !== "json";
      if (visual || source.value === "json") {
        try {
          graph = JSON.parse(raw.value);
          if (!Array.isArray(graph.tasks) || graph.tasks.length > maxTasks || (graph.gates?.length || 0) > maxGates ||
              (graph.gates != null && !Array.isArray(graph.gates)) ||
              graph.tasks.some(t => typeof t?.id !== "string" || (t.gate_dependencies || []).some(d => !gateOutcomes.has(d?.outcome)))) throw Error();
          if (visual) render(); else draw();
        } catch {
          source.value = "json";
          form.querySelector("[data-visual-controls]").hidden = true;
          form.querySelector("[data-graph-editor]").hidden = false;
          preview.flowObserver?.disconnect();
          preview.textContent = tr("collaboration.49a8750597");
        }
      } else {
        showFlowDiagram(form,runs.find(r => r.id === source.value),names());
      }
    };
  }

  function editTeam(doc,editingTeam) {
    editor("edit-team",editingTeam ? tr("collaboration.70b189e0a8") : tr("collaboration.1d108913d3"), `<label>${tr("collaboration.d6c9d8e880")}<input name="teamName" required maxlength="80"></label>
      <div class="team-builder">
        <section><h3>${tr("team.choose")}</h3><label><input type="search" data-find-role aria-label="${tr("team.search")}" placeholder="${tr("team.search")}"></label>
          <div class="team-picker" data-team-picker></div><p class="fine" data-no-roles hidden>${tr("team.noResults")}</p></section>
        <section><h3>${tr("team.roster")} <span data-roster-total></span></h3>
          <p class="fine" data-roster-note role="status"></p><div data-team-members></div></section>
      </div>
      <section class="team-flow-controls"><h3>${tr("flow.heading")}</h3>
      <label>${tr("flow.method")}<select name="workflowSource">${option("visual",tr("flow.visual"),"visual")}${option("",tr("collaboration.39def11730"),"visual")}${option("json",tr("collaboration.5a82d22d58"),"visual")}${runs.filter(r => r.tasks?.length).map(r => option(r.id,tr("collaboration.5c2c0e4c1c") + r.title,"visual")).join("")}</select></label>
      <div data-visual-controls><div class="team-settings-actions">
        <button type="button" class="secondary" data-build-roster>${tr("flow.fromTeam")}</button>
        <button type="button" class="secondary" data-add-step>${tr("flow.add")}</button></div>
        <div data-step-editor></div></div>
      <div data-flow-settings></div>
      <label data-graph-editor hidden>${tr("flow.json")}<textarea data-graph-json rows="10"></textarea></label>
      <details data-generator><summary>${tr("collaboration.3dad46514d")}</summary><label>${tr("collaboration.da9a87a681")}<select data-generator-device>${devices().filter(deviceReady).map(d=>option(d.id,deviceLabel(d),"")).join("")}</select></label><label>${tr("collaboration.e94304731b")}<textarea data-generator-goal rows="3"></textarea></label><button type="button" class="secondary" data-action="generate-flow">${tr("collaboration.42e04dc9d3")}</button><p data-generation-status role="status"></p><button type="button" class="text-button" data-action="view-generation" hidden>${tr("collaboration.b4f18a3496")}</button><label hidden data-result-repair>${tr("collaboration.cfa096dbf8")} JSON<textarea data-result-json rows="8"></textarea><button type="button" class="secondary" data-action="apply-result">${tr("collaboration.c9e82b25e8")}</button></label></details></section>
      <details class="team-advanced"><summary>${tr("flow.advanced")}</summary>
      ${jsonTools("team")}
      <label><input type="checkbox" name="allowAdditionalRoles">${tr("collaboration.c627fb312d")}</label>
      <label>${tr("collaboration.c28974c7cf")}<input type="number" name="failureRetries" min="0" max="5" value="0" required></label>
      <label>${tr("collaboration.0db981ec3c")}<input type="number" name="taskTimeout" min="1" max="1440" placeholder="${tr("collaboration.daddf59dc6")}"></label>
      </details>
      <section data-flow-preview></section>
      ${trialPicker()}
      <p class="fine">${tr("collaboration.92c45d7f23")}</p>`, tr("collaboration.bbba898d6e"));
    const form = dialog.querySelector("form");
    bindJsonImport(form);
    form.editingTeam=editingTeam;
    form.dataset.githubAuthor=doc?.github_author || "";
    form.draftVersion=0;
    form.addEventListener("input",event=>{
      if (!event.target.closest("[data-generator]")) form.draftVersion++;
    });
    form.memberCatalog=Object.assign(Object.create(null),catalog);
    for (const member of doc?.members || []) {
      const p=member.profile;
      const t=form.memberCatalog[p.id];
      const versions=(t?.versions || []).filter(v=>v.version!==p.version);
      form.memberCatalog[p.id]={...t,id:p.id,role:p.role,preferred_version:p.version,versions:[...versions,p].sort((a,b)=>a.version-b.version)};
    }
    if (doc) {
      form.elements.teamName.value=doc.name;
      form.elements.allowAdditionalRoles.checked=!!doc.allow_additional_roles;
      form.elements.failureRetries.value=doc.failure_retries;
      form.elements.taskTimeout.value=doc.task_timeout_minutes || "";
      for (const m of doc.members) addTeamMember(form,m);
    }
    const picker = form.querySelector("[data-team-picker]");
    const sortName = catalogRoleName;
    const choices = Object.values(form.memberCatalog).sort((a,b) => sortName(a).localeCompare(sortName(b),document.documentElement.lang));
    picker.innerHTML = choices.map(t => {
      const name = teamRoleName(t);
      const duty = t.builtin && tr("team.duty."+t.id) !== "team.duty."+t.id ? tr("team.duty."+t.id) : (t.versions.at(-1).prompt || roleLabels.get(t.role));
      return `<button type="button" class="secondary team-choice" data-add-role="${escapeHTML(t.id)}">
        ${teamPortrait(t.id)}<span><strong>${escapeHTML(name)}</strong><small>${escapeHTML(roleCreator(t))}</small><small>${escapeHTML(duty)}</small></span>
        <b aria-hidden="true" data-choice-mark>+</b></button>`;
    }).join("");
    paintTeamPortraits(picker);
    const search = form.querySelector("[data-find-role]");
    search.oninput = () => {
      const term = search.value.trim().toLocaleLowerCase();
      for (const button of picker.children) {
        button.hidden = !button.textContent.toLocaleLowerCase().includes(term);
      }
      form.querySelector("[data-no-roles]").hidden = !!picker.querySelector("button:not([hidden])");
    };
    picker.onclick = event => {
      const choice = event.target.closest("[data-add-role]");
      if (!choice || choice.disabled) return;
      addTeamMember(form, undefined, choice.dataset.addRole);
      form.draftVersion++;
      syncTeamRoster(form);
    };
    form.addEventListener("input",event => {
      if (event.target.matches("[data-team-count]")) syncTeamRoster(form);
    });
    syncTeamRoster(form);
    const graph=form.querySelector("[data-graph-json]");
    form.elements.workflowSource.value="visual";
    graph.value=JSON.stringify(doc?.workflow || {tasks:[],gates:[]},null,2);
    form.refreshWorkflow = bindVisualWorkflow(form);
    graph.oninput = form.refreshWorkflow;
    form.refreshWorkflow();
    form.elements.workflowSource.onchange = () => {
      const source = runs.find(r => r.id === form.elements.workflowSource.value);
      form.dataset.sourceRevision = source?.revision || 0;
      const flow = form.querySelector("[data-flow-settings]");
      form.refreshWorkflow();
      flow.innerHTML = source ? `<p class="fine">${tr("collaboration.7475afde3a")}</p>` : "";
      if (!source) return;
      for (const g of source.gates || []) {
        if (g.kind === "loop") flow.insertAdjacentHTML("beforeend", `<label>${escapeHTML(g.title)} · ${tr("collaboration.95de85dc5a")}<input type="number" min="1" max="5" required data-loop-limit="${escapeHTML(g.id)}" value="${g.max_attempts}"></label>`);
      }
      const members = new Map();
      for (const task of source.tasks) {
        const key = task.profile_id || task.role;
        const member = members.get(key) || {profile:source.role_profiles?.[key] || {id:key},count:0};
        member.count++;
        members.set(key,member);
      }
      form.querySelector("[data-team-members]").replaceChildren();
      if (source.role_profiles?.coordinator) addTeamMember(form,{profile:source.role_profiles.coordinator,count:1});
      for (const m of members.values()) addTeamMember(form,m);
      syncTeamRoster(form);
    };
  }

  function readTeamMembers(form) {
    return [...form.querySelectorAll("[data-team-member]")].map(row => {
      const ref = profileReference(row.querySelector("[data-team-version]").value);
      return {
        profile: {...ref, role:form.memberCatalog[ref.id].role, name:row.querySelector("[data-member-name]").value.trim(), prompt:row.querySelector("[data-member-prompt]").value.trim()},
        count: Number(row.querySelector("[data-team-count]").value),
        assistant_cli:row.querySelector("[data-team-cli]").value,
          execution_mode: row.querySelector("[data-team-mode]").value,
        model_selection: selectedModel(row.querySelector("[data-model-device]")),
      };
    });
  }

  async function generateFlow(form,button) {
    const device=deviceFor(form.querySelector("[data-generator-device]").value);
    const goal=form.querySelector("[data-generator-goal]").value.trim();
    if (!form.generationJob && (!device || !goal)) return editorError(tr("collaboration.f5722d4dff"));
    const status=form.querySelector("[data-generation-status]");
    const open=form.querySelector('[data-action="view-generation"]');
    const initialVersion=version;
    const isCurrent=()=>form.isConnected && dialog.open && visible && version===initialVersion;
    const job=form.generationJob || {};
    const fresh=!form.generationJob;
    form.generationJob=job;
    button.disabled=true;
    editorError("");
    try {
      if (fresh) {
        job.draftVersion=form.draftVersion;
        status.textContent=tr("collaboration.1e3bcefd79");
        const context = {
          name: form.elements.teamName.value,
          members: readTeamMembers(form),
          allow_additional_roles: form.elements.allowAdditionalRoles.checked,
          failure_retries: Number(form.elements.failureRetries.value),
          task_timeout_minutes: Number(form.elements.taskTimeout.value),
        };
        const workflowText = form.querySelector("[data-graph-json]").value;
        if (form.elements.workflowSource.value === "json" || form.elements.workflowSource.value === "visual" && JSON.parse(workflowText).tasks.length) context.workflow = workflowText;
        await startTeamGeneration(api,job,device,goal,isCurrent,context);
      }
      open.hidden=!job.thread;
      status.textContent=tr("collaboration.2597955143");
      const until=Date.now()+10*60*1000;
      while (isCurrent() && Date.now()<until) {
        const answer=await generationResult(api,job);
        if (!isCurrent()) return;
        if (answer) {
          form.querySelector("[data-result-json]").value=answer;
          form.querySelector("[data-result-repair]").hidden=false;
          form.generationJob=null;
          status.textContent=tr("collaboration.0d1b1a6921");
          const document=parseDocument(answer,teamFormat);
          if (!document.workflow?.tasks?.length) throw new Error(tr("collaboration.ddee9f59ff"));
          await previewTeam(document,form,job);
          return;
        }
        await new Promise(resolve=>setTimeout(resolve,1500));
      }
      if (isCurrent()) status.textContent=tr("collaboration.2bb9044a3e");
    } catch(error) {
      if (isCurrent()) {
        if (!job.thread || error.terminal || fresh && error.http>=400 && error.http<500) form.generationJob=null;
        status.textContent=error.message;
      }
    } finally {
      if (isCurrent()) {
        form.lastGeneration=job;
        open.hidden=!job.thread;
        button.disabled=false;
        button.textContent=form.generationJob ? tr("collaboration.4c70c96246") : tr("collaboration.42e04dc9d3");
      }
    }
  }

  function teamPortrait(id) {
    return `<canvas width="128" height="80" data-team-portrait="${escapeHTML(id)}" aria-hidden="true"></canvas>`;
  }

  function paintTeamPortraits(container) {
    for (const canvas of container.querySelectorAll("[data-team-portrait]")) {
      const id = canvas.dataset.teamPortrait;
      paintCollaborationPortrait(canvas, id === catalog[id]?.role ? id : collaborationRoomStyle(id), id);
    }
  }

  function teamPreviewName(profile) {
    const t = catalog[profile.id];
    return t?.builtin && profile.version === 1 && profile.name === t.versions[0].name ? teamRoleName(t) : profile.name;
  }

  function teamRoleName(t) {
    return catalogRoleName(t);
  }

  function syncTeamRoster(form) {
    const rows = [...form.querySelectorAll("[data-team-member]")];
    const selected = new Set(rows.map(row => row.dataset.teamMember));
    const hasLead = rows.some(row => form.memberCatalog[row.dataset.teamMember].role === "coordinator");
    let workers = 0;
    for (const row of rows) {
      if (form.memberCatalog[row.dataset.teamMember].role !== "coordinator") {
        workers += Number(row.querySelector("[data-team-count]").value) || 1;
      }
    }
    for (const choice of form.querySelectorAll("[data-add-role]")) {
      const id = choice.dataset.addRole;
      const joined = selected.has(id);
      choice.dataset.joined = String(joined);
      choice.disabled = joined || (form.memberCatalog[id].role === "coordinator" ? hasLead : workers >= maxTasks);
      choice.querySelector("[data-choice-mark]").textContent = joined ? "✓" : "+";
    }
    form.querySelector("[data-roster-total]").textContent = rows.length;
    form.querySelector("[data-roster-note]").textContent = workers > maxTasks ? tr("team.limit") :
      workers ? tr("team.ready") : tr("team.empty");
    form.querySelector('[type="submit"]').disabled = !workers || workers > maxTasks;
    form.refreshWorkflow?.();
  }

  function addTeamMember(form,member,id = member?.profile.id) {
    const catalog = form.memberCatalog;
    const t = catalog[id];
    if (!t) return;
    const lead=t.role==="coordinator";
    const deviceID = online()[0]?.id || "";
    form.querySelector("[data-team-members]").insertAdjacentHTML("beforeend", `<section class="team-member-card" data-team-member="${escapeHTML(id)}">
      <header>${teamPortrait(id)}<strong data-roster-name></strong>
        <button type="button" class="text-button" data-action="remove-team-member">${tr("collaboration.f9255a79ce")}</button></header>
      <label>${tr("collaboration.389485a87c")}<input type="number" min="1" max="12" data-team-count placeholder="${tr("collaboration.eb49f0607e")}"></label>
      <details><summary>${tr("team.memberSettings")}</summary>
      <label>${tr("collaboration.b3f4ec01e4")}<select data-team-version required></select></label>
      <details><summary>${tr("collaboration.817ee126dd")}</summary><label>${tr("collaboration.519006fe53")}<input data-member-name required maxlength="80"></label><label>${tr("collaboration.6d513de90d")}<textarea data-member-prompt required rows="4"></textarea></label></details>
      <label>${tr("ops.assistant")}<select data-team-cli ${lead?"disabled":""}>${assistantOptions(member?.assistant_cli)}</select></label>
      <label>${tr("collaboration.9474ec219e")}<select data-team-mode>${[...executionModes].map(([key,label]) => option(key,label,"")).join("")}</select></label>
      ${modelField(deviceID,member?.model_selection)}
      </details></section>`);
    const row = form.querySelector("[data-team-members]").lastElementChild;
    paintTeamPortraits(row);
    const versions = row.querySelector("[data-team-version]");
    versions.innerHTML = profileOptions({[id]:t},t.role,profileKey(t.versions.find(v => v.version === t.preferred_version) || t.versions.at(-1)));
    const count = row.querySelector("[data-team-count]");
    count.disabled = lead;
    count.value = lead ? "1" : "";
    row.querySelector("[data-team-mode]").disabled = lead;
    const name = row.querySelector("[data-member-name]");
    const updateName = () => {
      row.querySelector("[data-roster-name]").textContent = teamPreviewName({
        ...profileReference(versions.value), name: name.value
      });
    };
    name.oninput = updateName;
    versions.onchange = () => {
      const ref = profileReference(versions.value);
      const p=catalog[ref.id]?.versions.find(v=>v.version===ref.version);
      row.querySelector("[data-member-name]").value=p?.name || "";
      row.querySelector("[data-member-prompt]").value=p?.prompt || "";
      updateName();
    };
    versions.onchange();
    if (member) {
      row.querySelector("[data-team-count]").value = member.count || "";
      row.querySelector("[data-team-mode]").value=member.execution_mode || "";
      const key = profileKey(member.profile);
      if ([...versions.options].some(o => o.value === key)) {versions.value=key;versions.onchange();}
    }
    void loadModels(row.querySelector("[data-model-device]"));
  }

  function showRoleManager() {
    const sortName = catalogRoleName;
    const cards = Object.values(catalog).sort((a,b)=>sortName(a).localeCompare(sortName(b),document.documentElement.lang,{numeric:true,sensitivity:"base"}) || a.id.localeCompare(b.id)).map(t => {
      const versions = onlyMyRoles ? t.versions.filter(v=>mineOrSystemVersion(t,v.version)) : t.versions;
      if (!versions.length && !t.mine) return "";
      const p = t.builtin ? t.versions[0] : versions.at(-1) || t.versions.at(-1);
      const button = (action, label, version = "") => `<button type="button" class="secondary" data-action="${action}" data-profile-id="${escapeHTML(t.id)}" data-version="${version}">${label}</button>`;
      return `<section class="role-template-card" data-catalog-id="${escapeHTML(t.id)}">
        <header class="role-profile"><canvas width="128" height="80" data-portrait="${escapeHTML(t.id)}" aria-hidden="true"></canvas><div><h3>${escapeHTML(p.name)}${t.id === "custom" ? tr("collaboration.cb1e6a04e1") : ""}</h3>${t.id === "custom" ? ("<p class=\"fine\">"+tr("collaboration.61e3a33de4")+"</p>") : ""}<p class="fine">${roleLabels.get(t.role)}${tr("collaboration.7538f659fa")} · v${p.version} · ${t.builtin ? tr("collaboration.89e7b08810") : t.locked ? tr("collaboration.56cee90958") : tr("collaboration.f558463f1f")} · ${escapeHTML(roleCreator(t))}</p></div></header>
        ${preferenceActions(t)}
        <p class="role-prompt">${escapeHTML(p.prompt)}</p>
        <details><summary>${tr("collaboration.4c937b2665")}${versions.length}）</summary>${[...versions].reverse().map(v =>
          `<article class="role-version"><p><strong>v${v.version} · ${escapeHTML(v.name)}</strong> · ${escapeHTML(versionCreator(t,v))} ${t.my_versions?.includes(v.version) ? button("share-role",tr("community.share"),v.version) : ""}</p><p class="role-prompt">${escapeHTML(v.prompt)}</p><small>${t.builtin && v.version === 1 ? tr("collaboration.6b98f0bb98") : v.locked ? tr("collaboration.6145d49563") : tr("collaboration.778616c66a")}</small>${isAdmin() && (t.mine || t.builtin) && !(t.builtin && v.version === 1) ? `<div class="collaboration-actions">${button("lock-role",v.locked ? tr("collaboration.e7e675f239") : tr("collaboration.afbec5cb07"),v.version)}${button("delete-role",tr("collaboration.885b729091"),v.version)}</div>` : ""}</article>`).join("")}</details>
        <div class="collaboration-actions">${button("export-role",tr("collaboration.fb48367b48"),p.version)}${t.builtin ? button("add-role-version",tr("collaboration.38d43b165d")) + button("copy-role",tr("collaboration.670d440331"),p.version) : t.mine ? button("edit-role",tr("collaboration.0518365699"),p.version) : button("copy-role",tr("collaboration.670d440331"),p.version)}${isAdmin() && t.mine && !t.builtin ? button("lock-role",t.locked ? tr("collaboration.70fba17fff") : tr("collaboration.ff9872a023")) + button("delete-role",tr("app.2f9daa8289")) : ""}</div></section>`;
    }).join("");
    editor("role-manager",tr("collaboration.514a417583"),`${catalogBar("role")}<label class="template-owner-filter"><input type="checkbox" name="myRoles" ${onlyMyRoles ? "checked" : ""}>${tr("collaboration.7109469938")}</label><button type="button" class="primary" data-action="new-role">${tr("collaboration.e30a0989d0")}</button>${jsonTools("role")}<div class="role-directory">${cards || ("<p class=\"fine\">"+tr("collaboration.792031a171")+"</p>")}</div>`);
    const form=dialog.querySelector("form");
    const directory = form.querySelector(".role-directory");
    const sections = [...directory.querySelectorAll("[data-catalog-id]")];
    const item = card => catalog[card.dataset.catalogId];
    const refresh = bindCatalog(form, "role", matches => {
      let visible = 0;
      for (const card of [...sections].sort((a,b) => favoritesFirst(item(a),item(b)))) {
        card.hidden = !matches(item(card));
        if (!card.hidden) visible++;
        directory.append(card);
      }
      directory.hidden = !visible;
      return visible;
    });
    bindPreferences(form, "role", b => item(b.closest("[data-catalog-id]")), api, refresh, editorError);
    for(const canvas of form.querySelectorAll("canvas[data-portrait]")){
      const template=catalog[canvas.dataset.portrait];
      paintCollaborationPortrait(canvas, template.id===template.role ? template.role : collaborationRoomStyle(template.id), template.id);
    }
    bindJsonImport(form);
    form.elements.myRoles.onchange=()=>{
      onlyMyRoles=form.elements.myRoles.checked;
      showRoleManager();
      dialog.querySelector('[name="myRoles"]').focus();
    };
  }

  async function copyLockedRole(template, button) {
    const source = template.versions.find(v=>v.version===Number(button.dataset.version)) || template.versions.at(-1);
    if (!template.builtin && !window.confirm(`「${source.name}」${tr("collaboration.fc9ffa2b1e")} v${source.version} ${tr("collaboration.28f895a3dd")}`)) return;
    const suffix = tr("collaboration.f60abace35");
    let name = "";
    for (const character of source.name) {
      if (name.length + character.length + suffix.length > 80) break;
      name += character;
    }
    editRole();
    const form=dialog.querySelector("form");
    form.elements.role.value=template.role;
    form.elements.namedItem("name").value=name+suffix;
    form.elements.prompt.value=source.prompt;
    form.elements.prompt.focus();
  }

  function editRole(t,sourceVersion) {
    const p = t?.versions.find(v=>v.version===sourceVersion) || t?.versions.at(-1);
    editor("edit-role", t?.builtin ? tr("collaboration.38d43b165d") : t ? tr("collaboration.05caf15749") : tr("collaboration.e30a0989d0"), `
      <label>${tr("collaboration.bf07daf3d4")}<select name="role" ${t ? "disabled" : ""}>${[...roleLabels].map(([key,label]) => option(key,label,t?.role || "custom")).join("")}</select></label>
      <label>${t?.builtin ? tr("collaboration.f7816a356d") : tr("collaboration.519006fe53")}<input name="name" required maxlength="80" value="${escapeHTML(p?.name)}"></label>
      <label>${tr("collaboration.420e5f407c")}<textarea name="prompt" rows="8" required aria-describedby="role-selection-help">${escapeHTML(p?.prompt)}</textarea></label>
      <p class="fine" id="role-selection-help">${tr("collaboration.roleSelectionHelp")}</p>
      ${trialPicker()}
      <p class="fine">${tr("collaboration.1006b667d0")}</p>`, tr("collaboration.3c652be5cb"));
    dialog.querySelector("form").dataset.profileId = t?.id || "";
  }

  function showStationEditor(run, taskID) {
    const task = run.tasks?.find(t => t.id === taskID);
    const selected = assignedProfile(run, task);
    const role = task?.role || "coordinator";
    editor("station-profile",tr("collaboration.a7005639c5"),`
      <label>${tr("collaboration-chat.a63280253f")}<select data-station>${option("", tr("collaboration.9163393091"),taskID)}${(run.tasks || []).map(t => option(t.id,t.title,taskID)).join("")}</select></label>
      <p class="fine">${tr("collaboration.5402ed2ebd")} · ${selected ? escapeHTML(selected.name) + " · v" + selected.version : tr("collaboration.388cb11e30")}</p>
      <label>${tr("collaboration.c75d0fb235")}<select required name="profile">${option("",tr("collaboration.979d4fa079"),profileKey(selected))}${profileOptions(catalog,role,profileKey(selected))}</select></label><p class="role-prompt fine" data-profile-preview></p>
      <p class="fine">${tr("collaboration.e9847afbbf")}</p>`,tr("collaboration.a3030bf8f1"));
    const form = dialog.querySelector("form");
    form.dataset.runId = run.id;
    form.dataset.revision = run.revision;
    bindProfilePreview(form.elements.profile, form.querySelector("[data-profile-preview]"), catalog);
    form.querySelector("[data-station]").onchange = event => showStationEditor(run,event.target.value);
  }

  async function loadCreateRoles(saved) {
    const slot = dialog.querySelector("[data-role-models]");
    try {
      const [result,settings] = await Promise.all([api(roleCatalogURL), api(teamsURL)]);
      if (!slot.isConnected) return;
      const form = slot.closest("form");
      const picker = form.elements.team_id;
      const mine = form.querySelector("[data-create-mine]");
      const additional = form.querySelector("[data-create-additional]");
      const roster = form.querySelector("[data-create-roster]");
      const entries = Object.values(result);
      const coordinators = entries.filter(t => t.role === "coordinator");
      const deviceID = slot.closest("form").elements.device_id.value;
      const coordinatorPicker = coordinators.length ? `<label>${tr("collaboration.9964540a54")}<select data-coordinator-role>${coordinators.map(t => option(t.id,catalogRoleName(t),saved?.coordinator_role || "coordinator")).join("")}</select></label>` : "";
      slot.innerHTML = coordinatorPicker + `<label class="template-owner-filter"><input type="checkbox" data-more-roles>${tr("browse.specialists")}</label>` + entries.map(t => {
        const selected = saved?.roles?.[t.id] || t.versions.find(p => p.version === t.preferred_version);
        const custom = Object.hasOwn(saved?.model_config?.roles || {},t.id);
        return `<fieldset data-role-model="${escapeHTML(t.id)}" data-duty="${escapeHTML(t.role)}"><legend>${escapeHTML(catalogRoleName(t))} · ${escapeHTML(roleCreator(t))}</legend>
          <label>${tr("collaboration.da4aced00c")}<select data-role-choice="${escapeHTML(t.id)}">${t.preferred_version ? "" : option("", tr("collaboration.463c59d30c"), profileKey(selected))}${profileOptions({[t.id]:t}, t.role, profileKey(selected))}</select></label>
          <small class="role-prompt fine" data-profile-preview></small>
          <label>${tr("collaboration.96f4576454")}<select data-role-model-mode>${option("inherit",tr("collaboration.819c4df67b"),custom ? "custom" : "inherit")}${option("custom",tr("collaboration.aa3341e735"),custom ? "custom" : "inherit")}</select></label>
          <div data-role-model-fields>${custom ? modelField(deviceID,saved.model_config.roles[t.id]) : ""}</div></fieldset>`;
      }).join("");
      for (const row of slot.querySelectorAll("[data-role-model]")) {
        const choice = row.querySelector("[data-role-choice]");
        if (saved?.roles?.[row.dataset.roleModel] || !result[row.dataset.roleModel].builtin) row.dataset.pinned = "1";
        bindProfilePreview(choice,row.querySelector("[data-profile-preview]"),result);
        choice.addEventListener("change", () => { row.dataset.chosen = "1"; });
      }
      const leader = slot.querySelector("[data-coordinator-role]");
      const moreRoles = slot.querySelector("[data-more-roles]");
      moreRoles.onchange = () => filterTemplates(picker.value);
      function showTeam() {
        const team = settings.teams.find(t => t.id === picker.value);
        roster.dataset.team = team?.id || "";
        additional.disabled = !team;
        additional.checked = !!team?.allow_additional_roles;
        roster.textContent = team?.members.map(m => teamPreviewName(m.profile) + (m.assistant_cli ? " · "+m.assistant_cli+" · "+(pooled().filter(d=>d.assistant_cli===m.assistant_cli).map(d=>d.name).join(", ") || tr("ops.missing")) : "") + " × " + (m.count || tr("app.7eb336e42c"))).join("、") || "";
        if (team) roster.append(previewSteps(team));
        slot.closest("details").hidden = !!team;
      }
      function filterTemplates(selectedTeam) {
        const teams = settings.teams.filter(t => t.id === selectedTeam ||
          (t.preference !== "hidden" && (!mine.checked || t.builtin || t.can_edit))).sort(favoritesFirst);
        picker.innerHTML = option("", tr("collaboration.491c7d1cc6"), selectedTeam) +
          teams.map(t => option(t.id, (t.preference === "favorite" ? "★ " : "") + teamLabel(t), selectedTeam)).join("");
        if (selectedTeam && !teams.some(t => t.id === selectedTeam)) {
          picker.add(new Option(tr("browse.missing"), selectedTeam, true, true));
          picker.setCustomValidity(tr("browse.missing"));
        }
        const previousLeader = leader?.value;
        const visibleLeaders = coordinators.filter(t => !mine.checked || t.builtin || t.mine || t.my_versions?.length);
        if (leader) {
          leader.innerHTML = option("", tr("collaboration.491c7d1cc6"), "") +
            visibleLeaders.map(t => option(t.id, catalogRoleName(t) + " · " + roleCreator(t), previousLeader)).join("");
          leader.closest("label").hidden = !visibleLeaders.length;
        }
        let visible = 0;
        for (const row of slot.querySelectorAll("[data-role-model]")) {
          const t = result[row.dataset.roleModel];
          const chosen = row.dataset.chosen || saved?.roles?.[t.id] || row.querySelector("[data-role-model-mode]").value === "custom";
          row.hidden = row.disabled = (mine.checked && !t.builtin && !t.mine && !t.my_versions?.length) ||
            (!moreRoles.checked && !chosen && !commonRole(t));
          if (row.hidden) continue;
          visible++;
          const field = row.querySelector("[data-role-choice]");
          for (const item of field.options) {
            const version = profileReference(item.value).version;
            item.hidden = item.disabled = !!(mine.checked && version && !mineOrSystemVersion(t,version));
          }
          if (field.selectedOptions[0]?.disabled) {
            field.value = [...field.options].find(o => !o.disabled)?.value || "";
            field.dispatchEvent(new Event("change"));
          }
        }
        form.querySelector("[data-create-empty]").hidden = !!visible;
        const sameTeam = selectedTeam && selectedTeam === roster.dataset.team;
        const wasChecked = additional.checked;
        showTeam();
        if (sameTeam) additional.checked = wasChecked;
      }
      const refreshTeams = bindCatalog(form, "team", matches => {
        const list = form.querySelector("[data-team-results]");
        const choices = settings.teams.filter(t => (!mine.checked || t.builtin || t.can_edit) && matches(t)).sort(favoritesFirst);
        list.replaceChildren();
        for (const team of choices) {
          const b = document.createElement("button");
          b.type = "button";
          b.className = "secondary";
          b.textContent = (team.preference === "favorite" ? "★ " : "") + teamLabel(team);
          b.onclick = () => {
            if (pendingCreate?.uncertain) return;
            picker.setCustomValidity("");
            filterTemplates(team.id);
            list.closest("details").open = false;
            picker.focus();
          };
          list.append(b);
        }
        return choices.length;
      });
      mine.onchange = () => { filterTemplates(picker.value); refreshTeams(); };
      picker.onchange = () => { picker.setCustomValidity(""); showTeam(); };
      filterTemplates(saved?.team_id || "");
      showTeam();
      if (saved?.team_id && saved.allow_additional_roles != null) additional.checked = saved.allow_additional_roles;
      if (pendingCreate?.uncertain) confirmCreateReceipt();
    } catch {
      if (slot.isConnected) slot.innerHTML = (""+tr("collaboration.e4f5654ea8")+"<button type=\"button\" class=\"text-button\" data-action=\"retry-role-catalog\">"+tr("collaboration.7bdd5ce1e2")+"</button>");
    }
  }

  function openCreate(selectedTeam = "", preferOffice = false) {
    const choices = online();
    if (!choices.length && !pendingCreate?.uncertain) {
      openPool();
      return;
    }
    const saved = pendingCreate?.body || (selectedTeam ? {team_id:selectedTeam} : undefined);
    const accessMode = saved?.access_mode || fullAccess;
    const previouslySelected = pendingCreate?.uncertain || choices.some(({ id }) => id === saved?.device_id);
    const preferred = choices.find((device) => accessMode !== fullAccess || !lacksFullAccess(device));
    const deviceID = previouslySelected ? saved.device_id : (preferred || choices[0]).id;
    const projectID = saved?.device_id === deviceID ? saved.project_id : "";
    editor("create", tr("collaboration.fd541e9938"), `
      <label>${tr("collaboration.9712e4b457")}<select name="template_id" aria-describedby="collaboration-template-status">${option(saved?.template_id || defaultTemplate.id, defaultTemplate.name, saved?.template_id || defaultTemplate.id)}</select></label>
      <div class="collaboration-template-help">
        <p id="collaboration-template-status" class="fine" role="status"></p>
        <button class="text-button" type="button" data-action="reload-templates" hidden>${tr("collaboration.527fdc550a")}</button>
      </div>
      <label>${tr("collaboration.99ea8470fa")}<input name="title" required maxlength="80" value="${escapeHTML(saved?.title)}" placeholder="${tr("collaboration.b8a882abac")}"></label>
      <p class="fine" data-office-intro hidden>${tr("office.intro")}</p>
      <section class="connection-mode"><label class="template-owner-filter">
        <input type="checkbox" name="single_agent" ${saved?.single_agent ? "checked" : ""} aria-describedby="single-agent-hint">${tr("connections.single")}
      </label><p class="fine" id="single-agent-hint">${tr("connections.singleHint")}</p></section>
      <details class="connection-chooser" data-connection-chooser><summary>${tr("connections.choose")}</summary>
        <p class="fine">${tr("connections.grantHint")}</p><div data-grants></div>
        <button type="button" class="text-button" data-library>${tr("connections.title")} ↗</button></details>
      <section class="exchange-create"><div class="exchange-flags">
        <label><input type="checkbox" name="outsourcing" ${saved?.outsourcing===false ? "" : "checked"}> ${tr("exchange.open")}</label>
        <label><input type="checkbox" name="allow_visits" ${saved?.allow_visits ? "checked" : ""}> ${tr("exchange.allowVisits")}</label>
      </div><p class="fine" data-public-hint></p></section>
      <fieldset data-workflow-only class="workflow-create">
      <label>${tr("collaboration.954dac7b50")}<textarea name="goal" data-skill-goal title="${tr("skills.hint")}" required rows="4" maxlength="4000">${escapeHTML(saved?.goal)}</textarea></label>
      <label>${tr("team.eliteTeam")}<select name="team_id">${option("", tr("collaboration.491c7d1cc6"), "")}</select></label>
      <details class="catalog-find"><summary>${tr("browse.findTemplate")}</summary>${catalogBar("team")}
        <div class="catalog-choices" data-team-results></div>
      </details>
      <label class="template-owner-filter"><input type="checkbox" data-create-additional disabled>${tr("collaboration.c627fb312d")}</label>
      <label class="template-owner-filter"><input type="checkbox" data-create-mine>${tr("team.mineInCreate")}</label>
      <div class="fine" data-create-roster></div>
      <details><summary>${tr("steps.batch")}</summary><label>${tr("steps.batchNames")}<textarea data-batch-lines rows="3"></textarea></label><label>${tr("steps.upload")}<input type="file" data-batch-files multiple accept=".txt,.md,.csv,.json,.tsv,.log"></label><p class="fine">${tr("steps.batchSize")}</p></details>
      ${limitFields(saved)}
      </fieldset>
      ${accessField(accessMode)}
      ${coordinatorFields(deviceID, projectID, saved?.thread_id, saved?.model_config?.overall, true)}
      <div data-workflow-only><details><summary>${tr("collaboration.f2aa6dd342")}</summary>
        <div data-role-models>${tr("collaboration.0ac6d0f230")}</div>
        <p class="fine" data-create-empty hidden>${tr("collaboration.792031a171")}</p>
      </details>
      <p class="fine">${tr("collaboration.492a8177a8")}</p></div>`, tr("collaboration.f891827be7"));
    updateAccessHint(dialog.querySelector("form"));
    createConnectionChooser(dialog.querySelector("form"), api, saved?.connection_ids);
    void loadCreateRoles(saved);
    if (preferOffice && !saved) {
      const field = dialog.querySelector('[name="template_id"]');
      field.innerHTML = option("office",tr("office.mode"),"office");
    }
    renderTemplateField();
    if (!templates) void loadTemplates();
    if (pendingCreate?.uncertain) confirmCreateReceipt();
    else hydrateTarget(dialog.querySelector("form"));
  }

  function renderTemplateField() {
    const field = dialog.querySelector('[data-form="create"] [name="template_id"]');
    if (!dialog.open || !field) return;
    const options = templates?.length ? templates : [defaultTemplate];
    const current = field.value || defaultTemplate.id;
    const selected = options.find(({ id }) => id === current);
    const unavailable = !selected && current !== defaultTemplate.id;
    const entries = options.map(({ id, name }) => option(id, name, current)).join("");
    field.innerHTML = entries + (unavailable ? option(current, tr("collaboration.439ac18260"), current) : "");
    updateCreateMode(field.form);
    const status = dialog.querySelector("#collaboration-template-status");
    status.textContent = templateRead ? tr("collaboration.c500eb769b") : templateError
      ? templates?.length ? tr("collaboration.9a4be4f47b") : tr("collaboration.b3dba2d165")
      : "";
    dialog.querySelector('[data-action="reload-templates"]').hidden = !templateError || !!templateRead || !!pendingCreate?.uncertain;
  }

  function updateCreateMode(form) {
    const office = form.elements.template_id.value === "office";
    const e = form.elements;
    if (!pendingCreate?.uncertain && !form.dataset.permissionEdited && !pendingCreate?.body) {
      e.access_mode.value = office ? taskScopedAccess : fullAccess;
      updateAccessHint(form);
    }
    if (!e.outsourcing.checked) e.allow_visits.checked = false;
    e.allow_visits.disabled = !e.outsourcing.checked;
    form.querySelector("[data-public-hint]").textContent = !e.outsourcing.checked ? "" :
      tr("exchange.blurb") + (e.allow_visits.checked ? " " + tr(office ? "exchange.visitHint" : "exchange.flowVisits") : "");
    for (const group of form.querySelectorAll("[data-workflow-only]")) {
      group.hidden = office;
      if (group.tagName === "FIELDSET") group.disabled = office;
    }
    form.querySelector("[data-office-intro]").hidden = !office;
    const thread = form.elements.thread_id;
    thread.closest("label").hidden = office;
    if (office) thread.value = "";
    if (pendingCreate?.uncertain) return;
    form.querySelector('button[type="submit"]').textContent = tr(office ? "office.join" : "collaboration.f891827be7");
  }

  function loadTemplates() {
    if (templateRead) return templateRead;
    const templateVersion = version;
    templateError = false;
    templateRead = api(templatesURL).then((result) => {
      if (version !== templateVersion) return;
      if (!Array.isArray(result) ||
          result.some((item) => typeof item?.id !== "string" || !item.id || typeof item.name !== "string" || !item.name) ||
          !result.some(({ id }) => id === defaultTemplate.id)) {
        throw new Error(tr("collaboration.06357a0853"));
      }
      templates = result;
    }).catch((error) => {
      if (version !== templateVersion) return;
      if (error.http === 404 || error.http === 405) templates = [];
      else templateError = true;
    }).finally(() => {
      if (version !== templateVersion) return;
      templateRead = undefined;
      renderTemplateField();
    });
    renderTemplateField();
    return templateRead;
  }

  function accessField(mode) {
    const choices = Object.keys(accessOptions).map((value) => option(value, accessOptions[value].label, mode)).join("");
    return `<label>${tr("collaboration.02d5453919")}<select name="access_mode" aria-describedby="collaboration-access-help">${choices}</select></label>
      <p id="collaboration-access-help" class="fine collaboration-access-help" role="status"></p>`;
  }

  function accessIssue(mode, deviceIDs, canChangeMode = false) {
    if (mode !== fullAccess) return "";
    const incompatible = [...new Set(deviceIDs)].map(deviceFor).filter(lacksFullAccess);
    if (!incompatible.length) return "";
    const names = incompatible.map(deviceLabel).join("、");
    const change = canChangeMode ? tr("collaboration.02665c621f") : tr("collaboration.a3b9d561f6");
    return `${names}${tr("collaboration.5b594c8e49")}${change}`;
  }

  function updateAccessHint(form) {
    const field = form.elements.namedItem("access_mode");
    if (!field) return;
    const deviceIDs = [...form.querySelectorAll('[name="device_id"]')].map((select) => select.value);
    if (form.dataset.form === "plan") deviceIDs.unshift(draft.coordinatorID);
    const changingDraft = form.dataset.form === "plan" && field.value !== draft.accessMode;
    const guidance = accessIssue(field.value, deviceIDs, true) || accessOptions[field.value].help;
    form.querySelector("#collaboration-access-help").textContent = changingDraft
      ? `${guidance}${tr("collaboration.0acdf3d831")}` : guidance;
  }

  function coordinatorFields(deviceID, projectID, threadID, selection, creating = false) {
    return `<div class="collaboration-fields">
      <label>${tr("collaboration.0728db6a1c")}<select name="device_id" required>${deviceOptions(deviceID)}</select></label>
      <label>${tr("app.79f326be44")}<select name="project_id">${projectOptions(deviceID, projectID)}</select></label>
      <label>${tr("collaboration.9163393091")}<select name="thread_id">${threadOptions(deviceID, projectID, threadID)}</select></label>
      ${creating ? `<fieldset><legend>${tr("collaboration.eb700b91c4")}</legend>${modelField(deviceID, selection)}</fieldset>` : modelField(deviceID, selection, tr("collaboration.0541bd50fd"))}
    </div>`;
  }

  function confirmCreateReceipt() {
    for (const field of dialog.querySelectorAll("input, select, textarea")) field.disabled = true;
    dialog.querySelector('button[type="submit"]').textContent = tr("collaboration.4971ee2d28");
    editorError(tr("collaboration.0ac1a443a7"));
  }

  function refreshTarget(container) {
    const device = container.querySelector('[name="device_id"]');
    const project = container.querySelector('[name="project_id"]');
    const thread = container.querySelector('[name="thread_id"]');
    const model = container.querySelector("[data-model-device]");
    project.innerHTML = projectOptions(device.value, "");
    thread.innerHTML = threadOptions(device.value, project.value, "");
    if (model) {
      model.dataset.modelDevice = device.value;
      model.innerHTML = modelOptions(device.value, null);
      const wrapper = model.closest(".collaboration-model");
      const reasoning = wrapper.querySelector("[data-model-effort]");
      reasoning.innerHTML = option("", defaultModel, "");
      reasoning.disabled = true;
      wrapper.querySelector("[data-reasoning-status]").textContent = "";
    }
    const roleFields = container.querySelector("[data-role-models]");
    for (const row of roleFields?.querySelectorAll("[data-role-model]") || []) {
      row.querySelector("[data-role-model-mode]").value = "inherit";
      row.querySelector("[data-role-model-fields]").replaceChildren();
    }
    hydrateTarget(container);
  }

  function openPlan(run, focusTaskID = "") {
    const tasks = (run.tasks || []).map(({ id, title, role, profile_id, detail, criteria, required_fields, required_files, reviewers, child_team, sign_mode, assistant_cli, device_id, project_id, thread_id, dependencies, dependency_mode, execution_mode, model_selection, gate_dependencies, schedule }) =>
      ({ id, title, role, profile_id, detail, criteria, required_fields, required_files, reviewers, child_team, sign_mode, assistant_cli, device_id, project_id, thread_id, dependencies: dependencies || [], dependency_mode, execution_mode, model_selection, gate_dependencies: gate_dependencies || [], schedule }));
    const completed = new Map(tasks.filter(({ id }) => run.tasks.some((task) => task.id === id && task.status === "completed")).map((task) => [task.id, task]));
    const reviewing = run.status === "failed";
    draft = {
      runID: run.id,
      revision: run.revision,
      accessMode: collaborationAccess(run),
      coordinatorID: run.device_id,
      tasks,
      completed,
      gates: (run.gates || []).map(({ id, title, kind, source_task_id, repair_task_id, max_attempts }) =>
        ({ id, title, kind, source_task_id, repair_task_id, max_attempts })),
      editGates: !reviewing,
      focusTaskID,
      dirty: false,
    };
    const guidance = run.fixed_team?.workflow ? tr("collaboration.cff572ba97") : reviewing ? tr("collaboration.59bf9644f0") : tasks.length ? tr("collaboration.d5f08cb7d5") : tr("collaboration.20c7bb54fc");
    editor("plan", reviewing ? tr("collaboration.01f9c0892c") : tr("collaboration.8d7e70f75c"), `<fieldset class="collaboration-draft-fields" data-plan-fields>
      <p class="fine collaboration-next-step">${guidance}</p>${reviewing ? "" : accessField(draft.accessMode)}
      <div class="collaboration-draft-toolbar">
        <h3>${tr("collaboration.b9fd8642f0")}</h3><button type="button" class="secondary" data-action="add">＋ ${tr("collaboration.bf9503e295")}</button>
      </div>
      <div class="collaboration-task-editor" data-task-editor></div>
      ${draft.editGates ? `<section class="collaboration-gate-editor" aria-label="${tr("collaboration.feaef981e5")}">
        <div class="collaboration-panel-head"><h3>${tr("collaboration.feaef981e5")}</h3><button type="button" class="secondary" data-action="add-gate">＋ ${tr("collaboration.771b4e0346")}</button></div>
        <div class="collaboration-task-editor" data-gate-editor></div>
      </section>` : ""}
      </fieldset><p class="fine" data-plan-sync role="status"></p>`, reviewing ? tr("collaboration.8678c28e6d") : tr("collaboration-chat.ccd81dfc02"),
      ("<button type=\"button\" class=\"text-button\" data-action=\"reload-plan\" hidden>"+tr("collaboration.73c2b804ba")+"</button>"),
      reviewing ? "" : ("<section class=\"collaboration-draft-chat\" data-plan-chat aria-label=\""+tr("collaboration.a35e6ea455")+"\"></section>"));
    renderDraft();
    updateChat(run);
    if (focusTaskID) {
      const row = [...dialog.querySelectorAll("[data-draft-task]")].find((item) => item.dataset.draftTask === focusTaskID);
      row?.querySelector("[name=detail]")?.focus({ preventScroll: true });
      row?.scrollIntoView({ block: "nearest" });
    }
  }

  function renderDraft() {
    const expanded = new Set([...dialog.querySelectorAll("[data-draft-task]:has(.collaboration-draft-advanced[open])")]
      .map((row) => row.dataset.draftTask));
    const gateEditor = dialog.querySelector("[data-gate-editor]");
    if (gateEditor) {
      gateEditor.innerHTML = draft.gates.map(renderDraftGate).join("");
      dialog.querySelector('[data-action="add-gate"]').disabled = !draft.tasks.length || draft.gates.length >= maxGates;
    }
    dialog.querySelector("[data-task-editor]").innerHTML = draft.tasks.map((task) => {
      if (draft.completed.has(task.id)) {
        return `<section class="collaboration-task-draft collaboration-draft-row" data-draft-task="${escapeHTML(task.id)}">
          ${renderDraftIdentity(task)}
          <div class="collaboration-draft-content"><div class="collaboration-draft-toolbar"><strong>${escapeHTML(task.title)}</strong>${badge("completed")}</div>
          <p class="fine">${escapeHTML(task.detail)}</p></div>
        </section>`;
      }
      const dependencyOptions = draft.tasks.filter((other) => other.id !== task.id)
        .map((other) => `<label><input type="checkbox" data-dependency="${escapeHTML(other.id)}"${task.dependencies.includes(other.id) ? " checked" : ""}><span>${escapeHTML(other.title || tr("collaboration.e23ff8b80f"))}</span></label>`)
        .join("");
      const gateOptions = draft.editGates ? draft.gates
        .map((gate) => `<label><span data-gate-dependency-title>${escapeHTML(gate.title || gateKinds.get(gate.kind))}</span>
          <select data-gate-dependency="${escapeHTML(gate.id)}" aria-label="${escapeHTML(gate.title || gateKinds.get(gate.kind))}${tr("collaboration.b3802e88eb")}">
            ${option("", tr("collaboration.394da6f1e5"), task.gate_dependencies?.find(({ gate_id }) => gate_id === gate.id)?.outcome || "")}
            ${[...gateOutcomes].map(([value, label]) => option(value, label, task.gate_dependencies?.find(({ gate_id }) => gate_id === gate.id)?.outcome)).join("")}
          </select></label>`).join("") : "";
      const usedByGate = draft.gates.some((gate) => [gate.source_task_id, gate.repair_task_id].includes(task.id));
      return `<section class="collaboration-task-draft collaboration-draft-row" data-draft-task="${escapeHTML(task.id)}">
        ${renderDraftIdentity(task)}
        <div class="collaboration-draft-content">
        <div class="collaboration-draft-header">
          <label>${tr("collaboration.5253040db8")}<input name="title" value="${escapeHTML(task.title)}" required maxlength="100"></label>
          <button type="button" class="icon-button" data-action="remove" aria-label="${tr("app.6135d4159e")}${escapeHTML(task.title || tr("collaboration.5253040db8"))}"${draft.tasks.length - draft.completed.size === 1 || usedByGate ? " disabled" : ""}${usedByGate ? tr("collaboration.bda11976dc") : ""}>×</button>
        </div>
        <label>${tr("ops.assistant")}<select name="assistant_cli">${assistantOptions(task.assistant_cli)}</select></label>
        ${stepFields(task,false,!!current().fixed_team?.workflow?.tasks?.some(t=>t.id===task.id))}
        <label>${tr("review.criteria")}<textarea name="criteria" rows="2" maxlength="1800" ${current().fixed_team?.workflow?.tasks?.some(t=>t.id===task.id)?"readonly":""}>${escapeHTML(task.criteria || "")}</textarea></label>
        <label>${tr("collaboration.1165499475")}<textarea name="detail" required rows="3" maxlength="2400">${escapeHTML(task.detail)}</textarea></label>
        <details class="collaboration-draft-advanced"${expanded.has(task.id) ? " open" : ""}><summary>${tr("collaboration.e25200503d")}</summary>
        <div class="collaboration-fields">
          <label>${tr("collaboration.c47b54e84e")}<select name="role">${[...roles].filter(([key]) => !current().fixed_team || current().role_profiles?.[key]).map(([key,label]) => option(key,current().role_profiles?.[key]?.name || label,task.profile_id || task.role)).join("")}${Object.entries(current().role_profiles || {}).filter(([key,p]) => !roleLabels.has(key) && p.role !== "coordinator").map(([key,p]) => option(key,p.name,task.profile_id || task.role)).join("")}</select></label>
          <label>${tr("collaboration.9474ec219e")}<select name="execution_mode">${[...executionModes].map(([value, label]) => option(value, label, task.execution_mode || "")).join("")}</select></label>
          <label>${tr("app.e2a76ef1f1")}<select name="device_id">${deviceOptions(task.device_id, true)}</select></label>
          <label>${tr("app.79f326be44")}<select name="project_id">${projectOptions(task.device_id, task.project_id)}</select></label>
          <label ${current().single_agent ? "hidden" : ""}>${tr("collaboration-chat.a63280253f")}<select name="thread_id">${threadOptions(task.device_id, task.project_id || "", task.thread_id)}</select></label>
          ${modelField(task.device_id, task.model_selection)}
        </div>
        ${dependencyOptions ? `<fieldset class="collaboration-dependencies"><legend>${tr("collaboration.9b7fe0e62d")}</legend>${dependencyOptions}
          <label data-dependency-mode${task.dependencies.length > 1 ? "" : " hidden"}>${tr("collaboration.3c7b79b734")}
            <select name="dependency_mode">${[...dependencyModes].map(([value, label]) => option(value, label, task.dependency_mode || "all")).join("")}</select>
          </label>
        </fieldset>` : ""}
        ${gateOptions ? `<fieldset class="collaboration-dependencies collaboration-gate-dependencies"><legend>${tr("collaboration.e5cf9be83c")}</legend>${gateOptions}</fieldset>` : ""}
        ${renderDraftSchedule(task.schedule)}
        </details>
        </div>
      </section>`;
    }).join("");
    dialog.querySelector('[data-action="add"]').disabled = draft.tasks.length >= maxTasks || !pooled().length;
    if (current()?.fixed_team?.workflow) {
      for (const field of dialog.querySelectorAll('[data-action="add"],[data-action="remove"],[data-action="add-gate"],[data-gate-editor] :is(input,select,button),[name="role"],[name="title"],[name="execution_mode"],[name="dependency_mode"],[data-dependency],[data-gate-dependency]')) field.disabled = true;
    }
    for (const field of dialog.querySelectorAll("[data-draft-task]")) hydrateTarget(field);
    const avatars = new Map([...runView.querySelectorAll("canvas[data-avatar-key]")].map((canvas) => [canvas.dataset.avatarKey, canvas]));
    for (const canvas of dialog.querySelectorAll("[data-draft-avatar]")) {
      const { role, avatarKey } = canvas.dataset;
      paintCollaborationPortrait(canvas, role, avatarKey, avatars.get(avatarKey));
    }
    updateAccessHint(dialog.querySelector("form"));
  }

  function renderDraftIdentity(task) {
    const { name, key, style } = stationIdentity(current(), task);
    return `<div class="collaboration-draft-identity">
      <canvas width="128" height="80" data-draft-avatar data-role="${escapeHTML(style)}" data-avatar-key="${escapeHTML(key)}" aria-hidden="true"></canvas>
      <strong data-draft-person-name>${escapeHTML(collaborationPersonName(key))}</strong>
      <span class="fine" data-draft-person-role>${escapeHTML(name)}</span>
    </div>`;
  }

  function renderDraftSchedule(schedule) {
    const enabled = !!schedule;
    return `<fieldset class="collaboration-dependencies collaboration-draft-schedule">
      <legend>${tr("collaboration.a9123c249d")}</legend>
      <label><input type="checkbox" data-task-schedule${enabled ? " checked" : ""}>${tr("collaboration.534abf3888")}</label>
      <fieldset data-task-schedule-fields${enabled ? "" : " disabled hidden"}>
        <div class="collaboration-fields">
          <label>Cron<input name="schedule_cron" data-schedule-value value="${escapeHTML(schedule?.cron)}" placeholder="0 9 * * 1-5" maxlength="160"></label>
          <label>${tr("collaboration.b5d72c5c00")}<input name="schedule_timezone" data-schedule-value value="${escapeHTML(schedule?.timezone || "Asia/Shanghai")}" maxlength="100"></label>
        </div>
        <label>${tr("collaboration.f031f5173a")}<textarea name="schedule_work" data-schedule-value rows="2" maxlength="2400">${escapeHTML(schedule?.work)}</textarea></label>
        <p class="fine">${tr("collaboration.281f451ea4")}<code>0 9 * * 1-5</code> ${tr("collaboration.c9cf10f849")}</p>
      </fieldset>
    </fieldset>`;
  }

  function renderDraftGate(gate) {
    const taskOptions = (selected, disabled) => option("", tr("collaboration.08e2123890"), "") +
      draft.tasks.map((task) => `<option value="${escapeHTML(task.id)}"${task.id === selected ? " selected" : ""}${task.id === disabled ? " disabled" : ""}>${escapeHTML(task.title || tr("collaboration.e23ff8b80f"))}</option>`).join("");
    const loop = gate.kind === "loop";
    return `<section class="collaboration-task-draft" data-draft-gate="${escapeHTML(gate.id)}">
      <div class="collaboration-draft-header">
        <label>${tr("collaboration.452c173a06")}<input data-gate-title value="${escapeHTML(gate.title)}" maxlength="100" required></label>
        <button type="button" class="icon-button" data-action="remove-gate" aria-label="${tr("app.6135d4159e")}${escapeHTML(gate.title || tr("collaboration.2410d860f0"))}">×</button>
      </div>
      <div class="collaboration-fields">
        <label>${tr("collaboration.ed80c95c8b")}<select data-gate-kind>${[...gateKinds].map(([value, label]) => option(value, label, gate.kind)).join("")}</select></label>
        <label>${tr("collaboration.b3e7efe43c")}<select data-gate-source required>${taskOptions(gate.source_task_id)}</select></label>
        <label data-loop-field${loop ? "" : " hidden"}>${tr("collaboration.1ac901d320")}<select data-gate-repair required${loop ? "" : " disabled"}>${taskOptions(gate.repair_task_id, gate.source_task_id)}</select></label>
        <div data-loop-field${loop ? "" : " hidden"}>
          <span class="fine">${tr("collaboration.95de85dc5a")}</span>
          <div class="collaboration-loop-count">
            <button type="button" class="secondary" data-count-step="-1" aria-label="${tr("collaboration.802963d8be")}">−</button>
            <input data-gate-attempts aria-label="${tr("collaboration.95de85dc5a")}" type="number" min="1" max="5" step="1" value="${escapeHTML(gate.max_attempts ?? 1)}" required${loop ? "" : " disabled"}>
            <button type="button" class="secondary" data-count-step="1" aria-label="${tr("collaboration.4fba914d75")}">＋</button>
          </div>
        </div>
      </div>
      <p class="fine" data-gate-guidance>${gateGuidance(gate.kind)}</p>
    </section>`;
  }

  function gateGuidance(kind) {
    return {
      loop: tr("collaboration.a130e96111"),
      condition: tr("collaboration.c7eb83d671"),
      decision: tr("collaboration.72046e93f2"),
    }[kind];
  }

  function updateDraftGate(row) {
    const id = row.dataset.draftGate;
    const kind = row.querySelector("[data-gate-kind]").value;
    const source = row.querySelector("[data-gate-source]").value;
    const repair = row.querySelector("[data-gate-repair]");
    const title = row.querySelector("[data-gate-title]").value.trim();
    for (const option of repair.options) option.disabled = !!source && option.value === source;
    if (repair.value === source) repair.value = "";
    for (const field of row.querySelectorAll("[data-loop-field]")) {
      field.hidden = kind !== "loop";
      field.querySelector("select, input").disabled = field.hidden;
    }
    row.querySelector("[data-gate-guidance]").textContent = gateGuidance(kind);
    row.querySelector('[data-action="remove-gate"]').setAttribute("aria-label", `${tr("app.6135d4159e")}${title || tr("collaboration.2410d860f0")}`);
    for (const dependency of dialog.querySelectorAll("[data-gate-dependency]")) {
      if (dependency.dataset.gateDependency !== id) continue;
      const label = title || gateKinds.get(kind);
      dependency.setAttribute("aria-label", `${label}${tr("collaboration.b3802e88eb")}`);
      dependency.previousElementSibling.textContent = label;
    }
    readDraft();
    for (const task of dialog.querySelectorAll("[data-draft-task]")) {
      const remove = task.querySelector('[data-action="remove"]');
      if (!remove) continue;
      const used = draft.gates.some((gate) => [gate.source_task_id, gate.repair_task_id].includes(task.dataset.draftTask));
      remove.disabled = used || draft.tasks.length - draft.completed.size === 1;
      remove.title = used ? tr("collaboration.10369d0d09") : "";
    }
  }

  function readDraft() {
    if (draft.editGates) draft.gates = [...dialog.querySelectorAll("[data-draft-gate]")].map((row) => {
      const kind = row.querySelector("[data-gate-kind]").value;
      const gate = { id: row.dataset.draftGate, title: row.querySelector("[data-gate-title]").value.trim(),
        kind, source_task_id: row.querySelector("[data-gate-source]").value };
      if (kind === "loop") {
        gate.repair_task_id = row.querySelector("[data-gate-repair]")?.value || "";
        gate.max_attempts = Number(row.querySelector("[data-gate-attempts]")?.value || 1);
      }
      return gate;
    });
    draft.tasks = [...dialog.querySelectorAll("[data-draft-task]")].map((row) => {
      const completed = draft.completed.get(row.dataset.draftTask);
      if (completed) return completed;
      const task = { id: row.dataset.draftTask };
      for (const field of row.querySelectorAll("[name]:not([data-schedule-value])")) task[field.name] = field.value.trim();
      if (current().single_agent) task.thread_id = "";
      if (!roles.has(task.role) && current().role_profiles?.[task.role]) {
        task.profile_id = task.role;
        task.role = current().role_profiles[task.profile_id].role;
      }
      if (row.querySelector("[data-task-schedule]").checked) {
        task.schedule = {
          cron: row.querySelector("[name=schedule_cron]").value.trim(),
          timezone: row.querySelector("[name=schedule_timezone]").value.trim(),
          work: row.querySelector("[name=schedule_work]").value.trim(),
        };
      }
      task.dependencies = [...row.querySelectorAll("[data-dependency]:checked")].map((input) => input.dataset.dependency);
      if (task.dependencies.length < 2 || task.dependency_mode !== "any") delete task.dependency_mode;
      task.gate_dependencies = draft.editGates ? [...row.querySelectorAll("[data-gate-dependency]")]
        .filter((field) => gateOutcomes.has(field.value))
        .map((field) => ({ gate_id: field.dataset.gateDependency, outcome: field.value }))
        : draft.tasks.find(({ id }) => id === task.id)?.gate_dependencies || [];
      const selection = selectedModel(row.querySelector("[data-model-device]"));
      if (selection) task.model_selection = selection;
      return task;
    });
  }

  function updateRun(run, { select = true } = {}) {
    const previous = current();
    const index = runs.findIndex(({ id }) => id === run.id);
    if (index < 0) runs.unshift(run);
    else if (runs[index].revision <= run.revision) runs[index] = run;
    if (select) {
      if (activeRun !== run.id) {
        activeTask = "";
        activeGate = "";
      }
      activeRun = run.id;
    }
    if (activeRun === run.id) setFeedback();
    render();
    animateTransfers(previous, current());
    scheduleRefresh();
  }

  async function actionWithButton(button, label, callback, onError) {
    if (busy) return;
    const actionVersion = version;
    busy = true;
    updateChat(current());
    const text = button.textContent;
    button.textContent = label;
    button.disabled = true;
    button.setAttribute("aria-busy", "true");
    try {
      await callback(() => version === actionVersion && visible);
    } catch (error) {
      if (version === actionVersion && visible) onError(error);
    } finally {
      if (version === actionVersion) {
        busy = false;
        updateChat(current());
      }
      button.removeAttribute("aria-busy");
      button.disabled = false;
      if (button.textContent === label) button.textContent = text;
    }
  }

  const possiblySubmitted = (error) => !error.http || error.http >= 500 || error.http === 408;

  function editorSaveError(error) {
    editorError(`${error.message} ${tr("collaboration.51be97bcd2")}`);
  }

  function openRunAction(run, action) {
    pendingAction = { run, action };
    const details = recoveryActions[action];
    const replaceCoordinator = action === "retry" && run.coordinator_unavailable;
    let selection = "";
    if (replaceCoordinator) {
      const choices = online();
      const device = choices.find((entry) => collaborationAccess(run) !== fullAccess || !lacksFullAccess(entry)) || choices[0];
      if (!device) {
        openPool();
        editorError(`${tr("collaboration.32ff81ae03")}${setupHint()}`);
        return;
      }
      selection = `<p class="fine">${tr("collaboration.cce78795e4")}</p>${coordinatorFields(device.id, "", "", null)}`;
    } else if (action === "retry") {
      selection = modelField(run.device_id, run.model_selection, tr("collaboration.0541bd50fd"), run.thread_id);
    }
    editor("action", details.label, `<p class="fine">${details.description}</p>${selection}`, details.label);
    if (action === "retry") hydrateTarget(dialog.querySelector("form"));
  }

  function openDelete(run) {
    pendingAction = { run, action: "delete" };
    editor("delete", tr("collaboration.03c642d793"),
      `<p>${tr("app.2f9daa8289")} <strong>${escapeHTML(run.title)}</strong> ${tr("collaboration.1735bfcb07")}</p><p class="fine">${tr("collaboration.f33308b211")}</p>
      ${(run.office || run.flow_room) && !runs.some(r => r.id!==run.id && (r.office || r.flow_room)) ? `<p class="exchange-error">${tr("exchange.lastOffice")}</p>` : ""}`,
      tr("collaboration.a3ea3c17b4"));
  }

  async function deleteRun(run, button) {
    await actionWithButton(button, tr("app.5e8e7af57a"), async (isCurrent) => {
      try {
        await api(runPath(run.id), { method: "DELETE" });
      } catch (error) {
        if (error.http !== 404) throw error;
      }
      await refreshInFlight;
      if (!isCurrent()) return;
      runs = runs.filter(({ id }) => id !== run.id);
      if (activeRun === run.id) {
        activeRun = runs[0]?.id || "";
        activeTask = "";
        activeGate = "";
      }
      pendingAction = undefined;
      dialog.close();
      setFeedback(tr("collaboration.fa6b02a6f1"));
      render();
      (current() ? runList : createButton).focus({ preventScroll: true });
      scheduleRefresh();
    }, (error) => {
      editorError(possiblySubmitted(error) ? `${error.message} ${tr("collaboration.4ea525ecc9")}` : error.message);
    });
  }

  async function performRunAction(run, action, button, form) {
    const details = recoveryActions[action];
    const body = { action, revision: run.revision };
    if (form) {
      Object.assign(body, Object.fromEntries(new FormData(form)));
      const model = form.querySelector("[data-model-device]");
      if (model) body.model_selection = selectedModel(model);
    }
    if (action === "retry") {
      const issue = accessIssue(collaborationAccess(run), [body.device_id || run.device_id]);
      if (issue) return editorError(issue);
    }
    await actionWithButton(button, details.running, async (isCurrent) => {
      const result = await api(`${runPath(run.id)}/action`, { method: "POST", body });
      await refreshInFlight;
      if (!isCurrent()) return;
      if (form) dialog.close();
      pendingAction = undefined;
      updateRun(result);
      if (action === "reconcile") setFeedback(result.status === "unknown" ? tr("collaboration.1b9ba6baf4") : tr("collaboration.0ff47c4209"));
    }, (error) => {
      if (form) dialog.close();
      pendingAction = undefined;
      const nextStep = possiblySubmitted(error) ? tr("collaboration.ff71137e23") : tr("collaboration.50b45ead0c");
      setFeedback(`${error.message} ${nextStep}`);
      void refresh();
    });
  }

  function editedDraftFields(form) {
    readDraft();
    const fields = { tasks: draft.tasks };
    if (draft.editGates) fields.gates = draft.gates;
    const accessMode = form.elements.namedItem("access_mode")?.value;
    if (accessMode && accessMode !== draft.accessMode) fields.access_mode = accessMode;
    return fields;
  }

  async function submitEditor(form, button) {
    const kind = form.dataset.form;
    editorError("");
    if (kind === "delete") {
      if (pendingAction?.action === "delete") await deleteRun(pendingAction.run, button);
      return;
    }
    if (kind === "action") {
      if (pendingAction) await performRunAction(pendingAction.run, pendingAction.action, button, form);
      return;
    }
    if (kind === "fixed-teams") {
      const team = availableTeams.find(t => t.id === form.elements.team.value);
      if (team && button?.hasAttribute("data-trial")) {
        await actionWithButton(button, tr("ops.trial"), () => startTrial(form, {trial_team:team}), editorSaveError);
      }
      return;
    }
    if (kind === "edit-team") {
      const importedGraph=["visual","json"].includes(form.elements.workflowSource.value);
      let workflow;
      if(importedGraph) {
        try {workflow=JSON.parse(form.querySelector("[data-graph-json]").value);}
        catch(error){return editorError(tr("collaboration.5671bfcda3")+error.message);}
        if (!workflow || !Array.isArray(workflow.tasks)) return editorError(tr("collaboration.a8710ad11f"));
        if (form.elements.workflowSource.value === "visual" && !workflow.tasks.length && !workflow.gates?.length) workflow = undefined;
      }
      const body = {
        template_only: true,
        name: form.elements.teamName.value.trim(),
        format:teamFormat, workflow,
        allow_additional_roles:form.elements.allowAdditionalRoles.checked,
        revision:form.editingTeam?.revision || 0,
        github_author:form.dataset.githubAuthor || "",
        workflow_source: importedGraph ? "" : form.elements.workflowSource.value,
        source_revision: Number(form.dataset.sourceRevision || 0),
        loop_limits: Object.fromEntries([...form.querySelectorAll("[data-loop-limit]")].map(el => [el.dataset.loopLimit, Number(el.value)])),
        failure_retries: Number(form.elements.failureRetries.value),
        task_timeout_minutes: Number(form.elements.taskTimeout.value),
        members: readTeamMembers(form),
      };
      await actionWithButton(button, tr("app.ff509c9ba0"), async current => {
        if(button?.hasAttribute("data-trial")){
          const snapshot=await api(teamsURL+"/preview",{method:"POST",body});
          await startTrial(form,{trial_team:snapshot});return;
        }
        const editing=form.editingTeam;
        await api(editing ? teamsURL+"/"+encodeURIComponent(editing.id) : teamsURL,{method:editing ? "PATCH" : "POST",body});
        if (current()) {dialog.close();setFeedback(tr("team.savedTemplate"));}
      },editorSaveError);
      return;
    }
    if (kind === "edit-role") {
      const id = form.dataset.profileId;
      const body = { github_author: form.dataset.githubAuthor || "", role: form.elements.role.value, name: form.elements.namedItem("name").value, prompt: form.elements.prompt.value, revision: catalog[id]?.revision || 0 };
      await actionWithButton(button,tr("app.ff509c9ba0"),async current => {
        if(button?.hasAttribute("data-trial")){
          await startTrial(form,{trial_role:{...body,id:id || body.role,version:1}});return;
        }
        const t = await api(id ? roleCatalogURL + "/" + id : roleCatalogURL,{method:id ? "PATCH" : "POST",body});
        if (current()) { catalog[t.id] = t; showRoleManager(); editorError(`${tr("collaboration.a3c81477d5")}${t.versions.at(-1).name}」v${t.versions.at(-1).version}。`); }
      },editorSaveError);
      return;
    }
    if (kind === "station-profile") {
      const body = { ...profileReference(form.elements.profile.value), task_id:form.querySelector("[data-station]").value, revision:Number(form.dataset.revision) };
      await actionWithButton(button,tr("app.ff509c9ba0"),async current => {
        const result = await api(runPath(form.dataset.runId) + "/role-template",{method:"PUT",body});
        await refreshInFlight;
        if (current()) { dialog.close(); updateRun(result); setFeedback(tr("collaboration.d0d29ae805")); }
      },editorSaveError);
      return;
    }
    if (kind === "pool") {
      const selected = [...form.querySelectorAll("[data-pool-enabled]:checked")];
      if (selected.length > maxDevices) return editorError(`${tr("collaboration.8f3a89b5fb")} ${maxDevices} ${tr("collaboration.008edee923")}`);
      const selectedPool = [];
      for (const input of selected) {
        const row = input.closest("[data-pool-device]");
        const labels = row.readTags();
        if (!labels) return editorError(tr("error.tags.invalid"));
        selectedPool.push({ device_id: row.dataset.poolDevice, capacity: Number(row.querySelector("[data-capacity]").value), ...labels });
      }
      await actionWithButton(button, tr("app.ff509c9ba0"), async (isCurrent) => {
        const result = await api(poolURL, { method: "PUT", body: { devices: selectedPool } });
        await refreshInFlight;
        if (!isCurrent()) return;
        pool = result.devices || [];
        dialog.close();
        setFeedback(online().length ? tr("collaboration.a0aecd221c") : `${tr("collaboration.a0aecd221c")}${setupHint()}`);
        render();
      }, editorSaveError);
      return;
    }
    if (kind === "create") {
      const body = pendingCreate?.uncertain ? pendingCreate.body : Object.fromEntries([...new FormData(form)].map(([key, value]) => [key, value.trim()]));
      const isOffice = body.template_id === "office";
      if (!pendingCreate?.uncertain) {
        body.single_agent = form.elements.single_agent.checked;
        const grants = selectedConnections(form);
        if (grants.length) body.connection_ids = grants;
        body.outsourcing = form.elements.outsourcing.checked;
        body.allow_visits = body.outsourcing && form.elements.allow_visits.checked;
      }
      if (isOffice && !pendingCreate?.uncertain) {
        body.goal = body.team_id = body.thread_id = "";
      }
      if(!isOffice && !pendingCreate?.uncertain){
        const batch=form.querySelector("[data-batch-lines]").value.split(/\r?\n/).map(x=>x.trim()).filter(Boolean).map(name=>({name:name.slice(0,80),text:name}));
        const files=[...form.querySelector("[data-batch-files]").files];
        if(batch.length+files.length>100 || files.some(f=>f.size>16000) || files.reduce((a,f)=>a+f.size,0)>96000)return editorError(tr("steps.batchSize"));
        for(const f of files)batch.push({name:f.name,text:await f.text()});
        if(batch.length)body.batch=batch;
      }
      body.max_minutes=Number(body.max_minutes || 0);body.max_dispatch=Number(body.max_dispatch || 0);
      if (!body.title || !isOffice && !body.goal) return editorError(tr("collaboration.2077eeb762"));
      if (textSize(body.title) > 300 || textSize(body.goal) > 8000) return editorError(tr("collaboration.6a8622ddf5"));
      if (!pendingCreate?.uncertain) {
        if (!online().some(({ id }) => id === body.device_id)) return editorError(tr("collaboration.a88dfe3999"));
        const issue = accessIssue(body.access_mode, [body.device_id], true);
        if (issue) return editorError(issue);
        if (body.template_id === defaultTemplate.id && !templates?.length) {
          delete body.template_id;
        } else if (!templates?.some(({ id }) => id === body.template_id)) {
          return editorError(tr("collaboration.71d548ef5c"));
        }
        if (body.team_id) body.allow_additional_roles = form.querySelector("[data-create-additional]").checked;
        const leader = !isOffice && !body.team_id && form.querySelector("[data-coordinator-role]")?.value;
        if (leader) body.coordinator_role = leader;
        const refs = {};
        for (const field of isOffice || body.team_id ? [] : form.querySelectorAll("[data-role-model]:not([hidden]) [data-role-choice]")) {
          const row = field.closest("[data-role-model]");
          if (field.value && (row.dataset.chosen || profileReference(field.value).version !== 1 ||
              row.querySelector("[data-role-model-mode]").value === "custom" || row.dataset.pinned)) {
            refs[field.dataset.roleChoice] = profileReference(field.value);
          }
        }
        if (Object.keys(refs).length) body.roles = refs;
        const overall = selectedModel(form.querySelector("[data-model-device]"));
        const overrides = {};
        for (const row of isOffice || body.team_id ? [] : form.querySelectorAll("[data-role-model]:not([hidden])")) {
          if (row.querySelector("[data-role-model-mode]").value === "custom") {
            overrides[row.dataset.roleModel] = selectedModel(row.querySelector("[data-model-device]"));
          }
        }
        body.model_config = { overall, roles: overrides };
        const fingerprint = JSON.stringify(body);
        if (pendingCreate?.fingerprint !== fingerprint) {
          pendingCreate = { fingerprint, body: { ...body, request_id: requestID() } };
        }
      }
      await actionWithButton(button, tr("collaboration.18931020ad"), async (isCurrent) => {
        const run = await api(runsURL, { method: "POST", body: pendingCreate.body });
        await refreshInFlight;
        if (!isCurrent()) return;
        pendingCreate = undefined;
        dialog.close();
        updateRun(run);
      }, (error) => {
        if (possiblySubmitted(error)) {
          pendingCreate.uncertain = true;
          confirmCreateReceipt();
        } else {
          pendingCreate = undefined;
          for (const field of dialog.querySelectorAll("input, select, textarea")) field.disabled = false;
          updateCreateMode(form);
          editorSaveError(error);
        }
      });
      return;
    }
    clearDraftIssues(form);
    const body = { revision: draft.revision, ...editedDraftFields(form) };
    const path = runPath(draft.runID);
    await actionWithButton(button, tr("collaboration.ebc5d30947"), async (isCurrent) => {
      await api(path, { method: "PATCH", body: { ...body, validate_only: true } });
      if (!isCurrent()) return;
      const run = await api(path, { method: "PATCH", body });
      await refreshInFlight;
      if (!isCurrent()) return;
      dialog.close();
      updateRun(run);
      if (run.status === "draft") setFeedback(tr("collaboration.06be5e73c8"));
    }, (error) => {
      if (error.issues?.length) {
        showDraftIssues(form, error.issues);
      } else if (error.http === 409 || possiblySubmitted(error)) {
        dialog.querySelector('[data-action="reload-plan"]').hidden = false;
        editorError(`${error.message} ${tr("collaboration.49f651abc1")}`);
      } else editorSaveError(error);
    });
  }

  root.addEventListener("change", (event) => {
    const input = event.target;
    if (["template_id","outsourcing","allow_visits"].includes(input.name) && input.form?.dataset.form === "create") updateCreateMode(input.form);
    if (input.name === "access_mode" && input.form?.dataset.form === "create") input.form.dataset.permissionEdited = "true";
    if (draft && input.closest('[data-form="plan"]')) draft.dirty = true;
    if (input === runList) {
      selectRun(runList.value);
      return;
    }
    if (input.matches("[data-role-model-mode]")) {
      const fields = input.closest("[data-role-model]").querySelector("[data-role-model-fields]");
      fields.replaceChildren();
      if (input.value === "custom") {
        const overall = input.form.querySelector("[data-model-device]");
        fields.innerHTML = modelField(overall.dataset.modelDevice, selectedModel(overall));
        void loadModels(fields.querySelector("[data-model-device]"));
      }
      return;
    }
    if (input.matches("[data-pool-enabled]")) {
      input.closest("[data-pool-device]").querySelector("[data-capacity]").disabled = !input.checked;
      return;
    }
    if (draft?.editGates && input.matches("[data-gate-title], [data-gate-kind], [data-gate-source], [data-gate-repair]")) {
      updateDraftGate(input.closest("[data-draft-gate]"));
      return;
    }
    if (input.matches("[data-dependency]")) {
      const dependencies = input.closest("fieldset");
      dependencies.querySelector("[data-dependency-mode]").hidden =
        dependencies.querySelectorAll("[data-dependency]:checked").length < 2;
      return;
    }
    if (["access_mode", "device_id"].includes(input.name)) updateAccessHint(input.form);
    const target = input.closest("[data-draft-task], [data-form='create'], [data-form='action']");
    if (!target) return;
    if (input.matches("[data-task-schedule]")) {
      const fields = target.querySelector("[data-task-schedule-fields]");
      fields.hidden = fields.disabled = !input.checked;
      return;
    }
    if (input.name === "role") {
      const config = current()?.model_config;
      if (config && target.matches("[data-draft-task]")) {
        const selected = Object.hasOwn(config.roles || {}, input.value) ? config.roles[input.value] : config.overall;
        const widget = target.querySelector(".collaboration-model");
        widget.outerHTML = modelField(target.querySelector('[name="device_id"]').value, selected);
        void loadModels(target.querySelector("[data-model-device]"));
      }
      const avatar = target.querySelector("[data-draft-avatar]");
      const role = target.querySelector("[data-draft-person-role]");
      if (avatar && role) {
        const identity = stationIdentity(current(), { id: target.dataset.draftTask, role: current().role_profiles?.[input.value]?.role || input.value, profile_id: input.value });
        avatar.dataset.role = identity.style;
        avatar.dataset.avatarKey = identity.key;
        role.textContent = identity.name;
        target.querySelector("[data-draft-person-name]").textContent = collaborationPersonName(identity.key);
        paintCollaborationPortrait(avatar, identity.style, identity.key);
      }
    }
    if (input.name === "device_id") refreshTarget(target);
    if (input.name === "project_id") {
      target.querySelector('[name="thread_id"]').innerHTML = threadOptions(
        target.querySelector('[name="device_id"]').value, input.value, "");
    }
    if (input.matches("[data-model-device]")) void updateReasoning(input);
    if (["project_id", "thread_id"].includes(input.name)) {
      for (const select of target.querySelectorAll("[data-model-device]")) void updateReasoning(select);
    }
    if (input.name === "title" && draft && target.matches("[data-draft-task]")) {
      for (const dependency of dialog.querySelectorAll("[data-dependency]")) {
        if (dependency.dataset.dependency === target.dataset.draftTask) {
          dependency.nextElementSibling.textContent = input.value || tr("collaboration.e23ff8b80f");
        }
      }
      target.querySelector('[data-action="remove"]').setAttribute("aria-label", `${tr("app.6135d4159e")}${input.value || tr("collaboration.5253040db8")}`);
      for (const entry of dialog.querySelectorAll("[data-gate-source] option, [data-gate-repair] option")) {
        if (entry.value === target.dataset.draftTask) entry.textContent = input.value || tr("collaboration.e23ff8b80f");
      }
    }
  });

  dialog.addEventListener("input", (event) => {
    if (draft && event.target.closest('[data-form="plan"]')) draft.dirty = true;
  });

  dialog.addEventListener("submit", (event) => {
    if (!event.target.matches("form[data-form]")) return;
    event.preventDefault();
    if (!busy && event.submitter && !draft?.replanRequestID) void submitEditor(event.target, event.submitter);
  });
  dialog.addEventListener("cancel", (event) => {
    if (busy) event.preventDefault();
  });
  function isOutsideDialog(event) {
    if (event.target !== dialog) return false;
    const { left, right, top, bottom } = dialog.getBoundingClientRect();
    return event.clientX < left || event.clientX >= right || event.clientY < top || event.clientY >= bottom;
  }
  let pointerStartedOutside = false;
  dialog.addEventListener("pointerdown", (event) => {
    pointerStartedOutside = isOutsideDialog(event);
  });
  dialog.addEventListener("click", (event) => {
    if (!busy && pointerStartedOutside && isOutsideDialog(event)) dialog.close();
    pointerStartedOutside = false;
  });
  dialog.addEventListener("close", () => {
    if (dialog.open) return;
    dialog.querySelector("[data-flow-preview]")?.flowObserver?.disconnect();
    draft = undefined;
    updateChat(current());
  });
  document.addEventListener("click", (event) => {
    if (!visible || activeTask === null || dialog.open || current()?.office) return;
    // A station or task-row click may replace its DOM before the event reaches the document.
    const insideSession = event.composedPath().some(el => el.matches?.(
      '.collaboration-room, [data-office-detail], button[data-task], [data-action="station-profile"], dialog',
    ));
    if (!insideSession) {
      activeTask = null;
      render();
    }
  });
  root.addEventListener("click", async (event) => {
    const target = event.target;
    const button = target.closest("button");
    if (!button || busy) return;
    const run = current();
    const action = button.dataset.action;
    if (visiting) {
      if (button.hasAttribute("data-leave")) leaveVisit();
      else if (button.dataset.task !== undefined) { activeTask = button.dataset.task; activeGate = ""; render(); }
      else if (button.dataset.gate) { activeGate = button.dataset.gate; render(); }
      return;
    }
    if (action === "enable-flow-room" && run) {
      await actionWithButton(button, tr("exchange.saving"), async valid => {
        const result = await api("/api/office-exchange/rooms/" + encodeURIComponent(run.id), {method:"PUT",body:{open:false,revision:run.revision}});
        if (valid()) {updateRun(result);exchange.open();}
      },error=>toast(error.message));
      return;
    }
    if (action === "flow-assign" && run) {
      try {await exchange.assign(run.id,"",activeTask);} catch (error) {toast(error.message);}
      return;
    }
    if(action==="batch-redo" && run){runOperationDialog(run,"redo",button);return;}
    if(action==="sign-invite" && run){inviteSigners(run,run.tasks.find(t=>t.id===button.dataset.step));return;}
    if(action==="sign-vote"){
      const item=signatures[Number(button.dataset.ix)];if(!item)return;
      const note=window.prompt(tr("steps.note"),"");if(note===null)return;
      try{await api("/api/signoffs/"+encodeURIComponent(item.run),{method:"POST",body:{task:item.task,version:item.version,accepted:button.dataset.yes==="1",note}});await refresh();}catch(error){toast(error.message);}return;
    }
    if(button.hasAttribute("data-trial")){
      const form=button.closest("form");if(form.reportValidity())await submitEditor(form,button);return;
    }
    if(action==="team-settled" && run){
      if(window.confirm(tr("ops.verifyStopped"))){try{updateRun(await api(runPath(run.id)+"/operations/cli-settled",{method:"POST",body:{revision:run.revision,task:button.dataset.taskId}}));}catch(error){toast(error.message);}}
      return;
    }
    if (["team-redo","team-limits","team-answer","team-compare"].includes(action) && run){runOperationDialog(run,action.slice(5),button);return;}
    if (action==="record-decision" && run) {editDecision(run,button);return;}
    if (button.dataset.countStep) {
      const input = button.parentElement.querySelector("[data-gate-attempts]");
      const current = input.valueAsNumber || Number(input.min);
      input.value = Math.min(Number(input.max), Math.max(Number(input.min), Math.round(current) + Number(button.dataset.countStep)));
      input.dispatchEvent(new Event("input", { bubbles: true }));
      return;
    }
    if (Object.hasOwn(button.dataset, "task")) {
      activeTask = button.dataset.task;
      activeGate = "";
      render();
      if (run?.status === "draft" && (!activeTask || run.tasks?.some((task) => task.id === activeTask && task.role === "reviewer"))) {
        openPlan(run, activeTask);
      }
    } else if (button.dataset.gate) {
      activeTask = null;
      activeGate = button.dataset.gate;
      render();
      if (event.detail) runView.querySelector("[data-gate-details]")?.scrollIntoView({ block: "nearest" });
    } else if (action === "decide-gate" && run?.status === "running") {
      const gate = run.gates?.find(({ id }) => id === activeGate);
      const outcome = button.dataset.outcome;
      if (gate?.status !== "awaiting_decision" || !gateOutcomes.has(outcome)) return;
      await actionWithButton(button, tr("collaboration.b67b728307"), async (isCurrent) => {
        const result = await api(`${runPath(run.id)}/gate`, {
          method: "POST", body: { gate_id: gate.id, outcome, revision: run.revision },
        });
        await refreshInFlight;
        if (isCurrent()) updateRun(result, { select: false });
      }, (error) => {
        setFeedback(`${error.message} ${tr("collaboration.33b2b80c73")}`);
        void refresh();
      });
    } else if (action === "refresh") {
      await refresh({ announce: true });
    } else if (action === "devices") {
      if (dialog.open) dialog.close();
      openDevices?.();
    } else if (action === "generate-flow") {
      await generateFlow(button.closest("form"),button);
    } else if (action === "view-generation") {
      const form=button.closest("form"),job=form.generationJob || form.lastGeneration;
      if(job?.thread){dialog.close();openThread?.(job.device,job.thread);}
    } else if (action === "apply-result") {
      const form=button.closest("form");
      try {await previewTeam(parseDocument(form.querySelector("[data-result-json]").value,teamFormat),form);}
      catch(error){editorError(error.message);}
    } else if (action === "community-browse") {
 await browseCommunity(button.closest("form"));
 } else if (action === "import-json") {
      button.closest("form").querySelector("[data-json-file]").click();
    } else if (action === "json-help") {
      const help=button.closest("form").querySelector("[data-json-help]");
      help.hidden=!help.hidden;
      button.setAttribute("aria-expanded",String(!help.hidden));
    } else if (action === "share-role" || action === "export-role") {
      const profile=catalog[button.dataset.profileId].versions.find(p=>p.version===Number(button.dataset.version));
      if(action==="share-role"){const form=button.closest("form");await shareTemplate(form,button.dataset.profileId,"role",profile.version);form.querySelector("[data-community]").scrollIntoView({block:"center"});}else downloadDocument(roleDocument(profile));
    } else if (action === "save-run-team" && run) {
      await actionWithButton(button,tr("collaboration.ec81f207f3"),async stillCurrent=>{
        const templates=await api(roleCatalogURL);
        const doc=teamFromRun(run,templates);
        const team=await api(teamsURL+"/preview",{method:"POST",body:doc});
        if (stillCurrent() && current()?.id===run.id) {
          catalog=templates;
          editTeam(teamDocument(team));
          dialog.querySelector('[name="teamName"]').select();
        }
      },error=>setFeedback(error.message));
    } else if (action === "role-settings") {
      editor("role-settings",tr("collaboration.17fadb347f"),`<div class="team-settings-actions"><button type="button" class="secondary" data-action="pool" ${loaded ? "" : "disabled"}>${tr("collaboration.6d82233e74")}</button><button type="button" class="secondary" data-action="role-manager">${tr("collaboration.514a417583")}</button><button type="button" class="secondary" data-action="fixed-teams">${tr("collaboration.8845ebefcc")}</button><button type="button" class="secondary" data-action="connections">${tr("connections.title")}</button></div>`);
    } else if (action === "connections") {
      openConnectionLibrary(api, current, updateRun);
    } else if (action === "fixed-teams") {
      await actionWithButton(button, tr("collaboration.346ff60e6c"), async current => {
        const [settings, templates] = await Promise.all([api(teamsURL), api(roleCatalogURL)]);
        if (current() && dialog.open) { catalog = templates; showTeams(settings); }
      }, editorSaveError);
    } else if (action === "new-team") {
      editTeam();
    } else if (action === "remove-team-member") {
      const form = button.closest("form");
      const row = button.closest("[data-team-member]");
      const id = row.dataset.teamMember;
      row.remove();
      form.draftVersion++;
      syncTeamRoster(form);
      const choice = [...form.querySelectorAll("[data-add-role]")].find(el => el.dataset.addRole === id);
      (choice && !choice.hidden && !choice.disabled ? choice : form.querySelector("[data-find-role]")).focus();
    } else if (action === "role-manager" || (action === "station-profile" && run)) {
      await actionWithButton(button,tr("collaboration.346ff60e6c"), async current => {
        const result = await api(roleCatalogURL);
        if (!current()) return;
        catalog = result;
        if (action === "role-manager") showRoleManager();
        else showStationEditor(run, activeTask || "");
      }, error => dialog.open ? editorSaveError(error) : setFeedback(error.message));
    } else if (action === "copy-role") {
      await copyLockedRole(catalog[button.dataset.profileId],button);
    } else if (action === "add-role-version") {
      editRole(catalog[button.dataset.profileId]);
    } else if (action === "new-role" || action === "edit-role") {
      const template = catalog[button.dataset.profileId];
      if (template?.locked || template?.versions.at(-1)?.locked) await copyLockedRole(template, button);
      else editRole(template,Number(button.dataset.version));
    } else if (action === "lock-role" || action === "delete-role") {
      const t = catalog[button.dataset.profileId];
      const deleting = action === "delete-role";
      const v = t.versions.find(p => p.version === Number(button.dataset.version));
      const deletingTemplate = deleting && (!v || t.versions.length === 1);
      if (deleting && !window.confirm(deletingTemplate ? tr("collaboration.014d277e70") : `${tr("collaboration.9fad3beb44")}${v.name}」v${v.version}？${tr("collaboration.0c8e581564")}`)) return;
      await actionWithButton(button,tr("app.ff509c9ba0"),async current => {
        const body = {revision:t.revision};
        if (v) body.version = v.version;
        if (!deleting) body.locked = !(v ? v.locked : t.locked);
        const result = await api(roleCatalogURL + "/" + t.id,{method:deleting ? "DELETE" : "PATCH",body});
        if (!current()) return;
        if (deletingTemplate) delete catalog[t.id];
        else catalog[t.id] = result;
        showRoleManager();
      },editorSaveError);
    } else if (action === "pool" && loaded) {
      openPool();
    } else if (action === "create" && loaded) {
      openCreate();
    } else if (action === "retry-role-catalog") {
      void loadCreateRoles(pendingCreate?.body);
    } else if (action === "reload-templates") {
      void loadTemplates();
    } else if (action === "delete" && run) {
      openDelete(run);
    } else if (action === "reload-models") {
      const select = button.closest(".collaboration-model").querySelector("[data-model-device]");
      await loadModels(select, true);
    } else if (action === "edit" && (run?.status === "draft" || run?.actions?.includes("edit"))) {
      openPlan(run);
    } else if (action === "reload-plan" && draft) {
      await actionWithButton(button, tr("collaboration.85ab30269d"), async (isCurrent) => {
        const latest = await api(runPath(draft.runID));
        await refreshInFlight;
        if (!isCurrent()) return;
        updateRun(latest);
        if (latest.status === "draft" || latest.actions?.includes("edit")) openPlan(latest);
        else {
          dialog.close();
          setFeedback(tr("collaboration.894aba53d5"));
        }
      }, editorSaveError);
    } else if (action === "back-settings") {
      const form = button.closest("form");
      const parent = form.settingsParent;
      if (parent.dataset.form === "role-manager") {
        showRoleManager();
      } else {
        dialog.querySelector("[data-flow-preview]")?.flowObserver?.disconnect();
        dialog.replaceChildren(parent);
        if (parent.dataset.form === "fixed-teams") parent.elements.team.onchange();
      }
      dialog.querySelector("h2")?.scrollIntoView({block:"nearest"});
      dialog.querySelector(".dialog-heading button")?.focus({preventScroll:true});
    } else if (action === "close") {
      dialog.close();
      pendingAction = undefined;
    } else if ((action === "add-gate" || action === "remove-gate") && draft?.editGates) {
      draft.dirty = true;
      readDraft();
      if (action === "add-gate" && draft.tasks.length && draft.gates.length < maxGates) {
        draft.gates.push({ id: requestID(), kind: "decision", title: "", source_task_id: draft.tasks[0].id });
        renderDraft();
        dialog.querySelector("[data-gate-editor] > :last-child [data-gate-title]")?.focus();
      } else if (action === "remove-gate") {
        const id = button.closest("[data-draft-gate]").dataset.draftGate;
        draft.gates = draft.gates.filter((gate) => gate.id !== id);
        for (const task of draft.tasks)
          task.gate_dependencies = (task.gate_dependencies || []).filter(({ gate_id }) => gate_id !== id);
        renderDraft();
        dialog.querySelector('[data-action="add-gate"]').focus();
      }
    } else if (action === "add" || action === "remove") {
      draft.dirty = true;
      readDraft();
      if (action === "add" && draft.tasks.length < maxTasks) {
        const choices = [...online(), ...pooled()];
        const mode = dialog.querySelector('[name="access_mode"]')?.value || draft.accessMode;
        const device = choices.find((entry) => mode !== fullAccess || !lacksFullAccess(entry)) || choices[0];
        const task = { id: requestID(), role: "implementer", device_id: device?.id || "", dependencies: [] };
        const config = run.model_config;
        task.model_selection = Object.hasOwn(config?.roles || {}, task.role) ? config.roles[task.role] : config?.overall;
        draft.tasks.push(task);
        renderDraft();
        dialog.querySelector("[data-task-editor] > :last-child input")?.focus();
      } else if (action === "remove" && draft.tasks.length - draft.completed.size > 1) {
        const id = button.closest("[data-draft-task]").dataset.draftTask;
        draft.tasks = draft.tasks.filter((task) => task.id !== id);
        for (const task of draft.tasks) task.dependencies = task.dependencies.filter((dependency) => dependency !== id);
        renderDraft();
        dialog.querySelector('[data-action="add"]').focus();
      }
    } else if (action === "start" && run?.status === "draft") {
      const actionVersion = version;
      await actionWithButton(button, tr("collaboration.cf676a141e"), () => startDraft(run.id, run.revision, actionVersion), (error) => {
        setFeedback(`${error.message} ${tr("collaboration.907a451fa6")}`);
        void refresh();
      });
    } else if (run?.actions?.includes(action) && Object.hasOwn(recoveryActions, action)) {
      if (action === "reconcile") await performRunAction(run, action, button);
      else openRunAction(run, action);
    } else if (action === "thread") {
      await actionWithButton(button, tr("collaboration.67d676d9a4"), () => openThread(button.dataset.device, button.dataset.thread), (error) => toast(error.message));
    } else if (action === "motion") {
      paused = !paused;
      allowReducedMotion = reducedMotion.matches && !paused;
      button.textContent = paused ? tr("collaboration.ba51e0ff82") : tr("collaboration.2606b4fc61");
      pixels.setPaused(paused, { allowReducedMotion });
      syncWorkflowMotion();
      if (paused) runView.querySelectorAll(".collaboration-transfer").forEach((transfer) => transfer.remove());
    }
  });

  reducedMotion.addEventListener("change", (event) => {
    paused = event.matches;
    allowReducedMotion = false;
    const toggle = runView.querySelector('[data-action="motion"]');
    if (toggle) toggle.textContent = paused ? tr("collaboration.ba51e0ff82") : tr("collaboration.2606b4fc61");
    pixels.setPaused(!visible || paused, { allowReducedMotion });
    syncWorkflowMotion();
    if (paused) runView.querySelectorAll(".collaboration-transfer").forEach((transfer) => transfer.remove());
  });

  function show() {
    visible = true;
    root.hidden = false;
    exchange.watch(true);
    pixels.setPaused(paused, { allowReducedMotion });
    render();
    syncWorkflowMotion();
    return refresh();
  }

  function hide() {
    visible = false;
    leaveVisit(false);
    exchange.watch(false);
    exchange.hide();
    desk.clear();
    office.hide();
    observeTransfers = false;
    root.hidden = true;
    if (dialog.open) dialog.close();
    clearTimeout(pollTimer);
    pixels.setPaused(true);
    syncWorkflowMotion();
    runView.querySelectorAll(".collaboration-transfer").forEach((transfer) => transfer.remove());
    chat?.hide();
  }

  function reset() {
    hide();
    exchange.paintButton(0);
    office.reset();
    version++;
    loaded = false;
    loadError = "";
    busy = false;
    refreshInFlight = undefined;
    pendingCreate = undefined;
    onlyMyRoles = false;
    onlyMyTeams = false;
    catalog = {};
    templates = undefined;
    templateRead = undefined;
    templateError = false;
    pendingAction = undefined;
    draft = undefined;
    chat?.reset();
    catalogs.clear();
    inventoryRequests.clear();
    pool = [];
    runs = [];
    activeRun = "";
    activeTask = "";
    activeGate = "";
    setFeedback();
    render();
  }

  render();
  return { show, hide, refresh, reset, syncSessionActivity, refreshChatApprovals(event) {
    chat.refreshApprovals(event);
    office.refreshApprovals(event);
  } };
}
