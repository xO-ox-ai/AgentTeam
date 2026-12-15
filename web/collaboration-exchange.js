import { tr, language } from "./i18n.js";
import { requestID } from "./browser.js";

const t = key => tr("exchange." + key);
const base = "/api/office-exchange";
const clock = new Intl.DateTimeFormat(language, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
const office = key => tr("office." + key);
const disabled = when => when ? "disabled" : "";
const checked = when => when ? "checked" : "";

export function mountExchange({ root, api, escapeHTML: esc, deviceFor, deviceLabel, getProjects, deviceReady,
  openThread, create, enter, visit, remove, update, refresh, toast }) {
  const button = root.querySelector("[data-exchange]");
  const panel = document.createElement("dialog");
  panel.className = "office-exchange";
  panel.setAttribute("aria-label", t("title"));
  const modal = document.createElement("dialog");
  modal.className = "office-exchange-form collaboration-dialog";
  root.append(panel, modal);
  // Scope our form events to the exchange. The controller has separate
  // keyboard and delegated action handlers for the workflow editor.
  for (const dialog of [panel, modal]) {
    for (const event of ["click", "change", "submit"]) dialog.addEventListener(event, e => e.stopPropagation());
  }
  const $ = selector => panel.querySelector(selector);
  const options = (items, value) => items.map(([id,name]) =>
    `<option value="${esc(id)}" ${id === value ? "selected" : ""}>${esc(name)}</option>`).join("");
  const closeButton = `<button type="button" class="icon-button" data-close aria-label="${t("dismiss")}">×</button>`;
  let state, timer, controllerVersion = 0, request = 0, editing = false, filter = "all";
  let saving = false;
  function hide() {
    controllerVersion++;
    clearTimeout(timer);
    if (modal.open) modal.close();
    if (panel.open) panel.close();
    panel.replaceChildren();
    modal.replaceChildren();
    state = null;
    editing = false;
    filter = "all";
    saving = false;
  }
  function status(text = "", error = false) {
    const box = $("[data-exchange-status]");
    if (!box) return;
    box.textContent = text;
    box.classList.toggle("issue", error);
  }
  function paintButton(total) {
    button.querySelector("span").textContent = total > 0 ? String(total) : "";
    button.title = total ? t("requestNotice") + " · " + total : t("title");
  }
  let badgePoll;
  function watch(enabled) {
    clearInterval(badgePoll);
    if (!enabled) return;
    const check = async () => {
      if (document.hidden || panel.open || root.hidden) return;
      const scope = controllerVersion;
      try {
        const { pending } = await api(base + "?pending=1");
        if (scope === controllerVersion && !panel.open && !root.hidden) paintButton(pending);
      } catch { /* Keep the last observed count while disconnected. */ }
    };
    void check();
    badgePoll = setInterval(check, 9000);
  }
  function leaseCard(item, incoming) {
    const act = (name, kind = "secondary", off = false) => `<button type="button" class="${kind}" data-contract="${name}" ${disabled(off)}>${t(name)}</button>`;
    const online = deviceReady(deviceFor(item.device_id) || {});
    const buttons = [];
    if (incoming) {
      if (item.status === "offered") buttons.push(act("decline"), act("join","primary"));
      else {
        const room = state.rooms.find(x => x.id === item.listing_id);
        buttons.push(act("release"));
        if (room?.mode === "default") buttons.push(act("assign", "primary"));
      }
    } else {
      if (item.status === "offered") buttons.push(act("withdraw"));
      if (item.thread_id) buttons.push(act("show"));
      if (item.busy) buttons.push(act("stop", "danger"));
      if (item.unknown) buttons.push(`<button type="button" class="secondary" data-contract="reconcile">${office("reconcile")}</button>`);
      if (item.can_recall) buttons.push(act("recall"));
      if (["requested","review","failed"].includes(item.status)) buttons.push(act("reject"));
      if (item.status === "requested") buttons.push(act("start","primary",!online));
      if (item.status === "review") buttons.push(act("publish","primary"));
    }
    return `<article class="exchange-lease" data-lease="${esc(item.id)}" data-inbound="${incoming}">
      <div class="exchange-copy"><div><strong>${esc(item.name)}</strong><span class="office-guest">${t("badge")}</span>
        <span class="exchange-pill" data-state="${esc(item.status)}">${t(item.status)}</span></div>
        <small>${esc(item.title)}${incoming ? "" : " · " + esc(deviceFor(item.device_id)?.name || "") + (online ? "" : " · " + t("offline"))}</small>
        ${!incoming && item.recall_at && !item.can_recall && !item.busy && !item.unknown ? `<small>${t("recallAfter")} · ${clock.format(new Date(item.recall_at))}</small>` : ""}
        ${item.assignment ? `<p>${esc(item.assignment.slice(0,130))}</p>` : ""}
      </div><div class="exchange-actions">${buttons.join("")}</div>
    </article>`;
  }
  function roomCard(room) {
    const own = !!room.own_id;
    const lent = state.outgoing.filter(item => item.listing_id === room.id);
    const incoming = state.incoming.filter(item => item.listing_id === room.id && item.status === "joined");
    const active = room.active ? "active" : "idle";
    const canLend = !own && state.available > 0 && room.guests < 12 && (room.mode !== "office" || room.employees < 12);
    return `<article class="exchange-card" data-listing="${esc(room.id)}">
      <div class="exchange-copy">
        <div><strong>${esc(room.title)}</strong>${own ? `<span class="exchange-pill">${t("own")}</span>` : ""}
          <span data-state="${active}">● ${t(active)}</span>${room.visit_id ? `<span class="exchange-pill">${t("visitTag")}</span>` : ""}</div>
        <small>${t(room.mode === "office" ? "officeMode" : "workflow")} · ${t("employees")} ${room.employees} · ${t("badge")} ${room.guests} · #${esc(room.id.slice(0,6))}</small>
        ${lent.length ? `<p>${t("linked")} · ${lent.map(item => esc(item.name) + " (" + t(item.status) + ")").join(" / ")}</p>` : ""}
      </div>
      ${own ? `<div class="exchange-flags">
        <label><input type="checkbox" data-flag="open" ${checked(room.open)}> ${t("open")}</label>
        <label><input type="checkbox" data-flag="allow_visits" ${checked(room.visit_id)} ${disabled(!room.open)}> ${t("allowVisits")}</label></div>` : ""}
      <div class="exchange-actions">${own ? `
        ${room.mode === "default" && incoming.length ? `<button class="secondary" data-room-op="assign">${t("assign")}</button>` : ""}
        <button type="button" class="secondary" data-room-op="enter">${t("enter")}</button>
        <button type="button" class="text-button" data-room-op="remove" title="${t(room.can_delete ? "remove" : "blockedDelete")}" ${disabled(!room.can_delete)}>${t("remove")}</button>` : `
        ${room.visit_id ? `<button type="button" class="secondary" data-room-op="visit">${t("visit")}</button>` : ""}
        <button type="button" class="primary" data-room-op="lend" ${disabled(!canLend)}>${t("lend")}</button>`}</div>
      </article>`;
  }
  function setHTML(selector, html) {
    const node = $(selector);
    if (node.markup !== html) { node.innerHTML = html; node.markup = html; }
  }
  function paintRooms() {
    const q = $("[data-find-office]").value.trim().toLowerCase();
    const rooms = state.rooms.filter(r => (filter === "all" || (filter === "mine" ? r.own_id : r.visit_id)) &&
      (r.title.toLowerCase().includes(q) || r.id.toLowerCase().startsWith(q)));
    setHTML("[data-listings]", rooms.map(roomCard).join("") || `<p class="fine">${t("empty")}</p>`);
  }
  function paint() {
    const { pool, incoming, outgoing } = state;
    paintButton(incoming.filter(i => i.status === "offered").length + outgoing.filter(i => ["requested","review","unknown","failed"].includes(i.status)).length);
    if (!state.enabled) {
      $("[data-exchange-body]").innerHTML = `<div class="exchange-empty"><p>${t("needOffice")}</p><button type="button" class="primary" data-create-office>${t("create")}</button></div>`;
      return;
    }
    if (!$("[data-loan-config]")) {
      $("[data-exchange-body]").innerHTML = `<section class="exchange-settings">
        <div class="exchange-summary"><h3>${t("pool")}</h3><div data-metrics></div></div>
        <form data-loan-config>
          <label>${t("capacity")}<input type="number" name="capacity" min="0" step="1" required></label>
          <label>${t("idleMinutes")}<input type="number" name="idle_minutes" min="1" max="120" step="1" required></label>
          <label class="exchange-auto"><input type="checkbox" name="automatic">${t("automatic")}</label>
          <button type="submit" class="secondary">${office("save")}</button>
        </form><p class="fine">${t("hint")}</p>
      </section>
      <div class="exchange-assignments">
        <section><h3>${t("outgoing")} <span data-sent-count></span></h3><div data-sent></div></section>
        <section><h3>${t("incoming")} <span data-received-count></span></h3><div data-received></div></section>
      </div>
      <section class="exchange-lobby">
        <header><h3>${t("rooms")}</h3><input type="search" data-find-office aria-label="${t("search")}" placeholder="${t("search")}">
        <select data-filter-office aria-label="${t("rooms")}">${options(["all","mine","availableOnly"].map(k=>[k,t(k)]),filter)}</select></header>
        <div data-listings></div>
      </section>`;
    }
    setHTML("[data-metrics]", ["total","online","reserved","available"].map(k=>`<div><b>${state[k]}</b>${t(k)}</div>`).join(""));
    const form = $("[data-loan-config]");
    const e = form.elements;
    if (!editing) {
      e.automatic.checked = pool.automatic;
      e.capacity.value = pool.capacity;
      e.idle_minutes.value = pool.idle_minutes;
    }
    e.capacity.max = state.total;
    e.capacity.disabled = e.automatic.checked;
    $("[data-sent-count]").textContent = outgoing.length;
    $("[data-received-count]").textContent = incoming.length;
    setHTML("[data-sent]", outgoing.map(item=>leaseCard(item,false)).join("") || `<p class="fine">${t("noLoans")}</p>`);
    setHTML("[data-received]", incoming.map(item=>leaseCard(item,true)).join("") || `<p class="fine">${t("noOffers")}</p>`);
    paintRooms();
  }
  async function load() {
    clearTimeout(timer);
    if (!panel.open) return;
    const scope = controllerVersion, seq = ++request;
    try {
      const next = await api(base);
      if (!panel.open || scope !== controllerVersion || seq !== request) return;
      state = next;
      paint();
    } catch (err) {
      if (scope === controllerVersion && seq === request) status(err.message,true);
    } finally {
      if (panel.open && scope === controllerVersion && seq === request) timer = setTimeout(load, 4000);
    }
  }
  async function run(action, message = "") {
    if (saving) return;
    const scope = controllerVersion;
    saving = true;
    const target = modal.open ? modal : panel;
    target.setAttribute("aria-busy","true");
    const errorBox = target.querySelector("[role=alert]");
    if (errorBox) errorBox.textContent = "";
    try {
      await action();
      if (scope !== controllerVersion) return;
      modal.close();
      if (message) status(message);
      editing = false;
      await Promise.all([refresh(), load()]);
    } catch (error) {
      if (scope !== controllerVersion) return;
      if (modal.open && errorBox) errorBox.textContent = error.message;
      else status(error.message,true);
      void load();
    } finally {
      target.removeAttribute("aria-busy");
      if (scope === controllerVersion) saving = false;
    }
  }
  function ask(title, html, submit, onSubmit, danger = false) {
    modal.setAttribute("aria-label",title);
    modal.innerHTML = `<form><div class="dialog-heading"><h2>${esc(title)}</h2>${closeButton}</div>
      ${html}<p class="exchange-error" role="alert"></p>
      <div class="exchange-actions"><button type="button" class="secondary" data-close>${t("cancel")}</button>
        <button type="submit" class="${danger ? "danger":"primary"}">${esc(submit)}</button></div></form>`;
    const form = modal.querySelector("form");
    form.onsubmit = e => { e.preventDefault(); void run(() => onSubmit(form.elements)); };
    if (!modal.open) modal.showModal();
    return form;
  }
  function open() {
    if (panel.open) return;
    panel.innerHTML = `<header class="exchange-head"><h2>${t("title")}</h2>
      <button type="button" class="text-button" data-exchange-refresh>${t("refresh")}</button>${closeButton}</header>
      <div data-exchange-status role="status"></div><div data-exchange-body><p>${office("loading")}</p></div>`;
    panel.showModal();
    void load();
  }

  async function offer(room) {
    const scope = controllerVersion, request_id = requestID();
    const terminals = Object.keys(state.free).filter(id => state.free[id] > 0 && deviceFor(id) && deviceReady(deviceFor(id)));
    if (!terminals.length) return status(t("noDevice"),true);
    const catalog = await api("/api/collaboration/roles");
    if (scope !== controllerVersion || !panel.open) return;
    const roles = Object.values(catalog).filter(p=>p.builtin && p.role!=="coordinator")
      .map(p=>[p.id,p.versions.find(v=>v.version===1)?.name]).filter(([,name])=>name);
    const form = ask(t("lend"),`<strong>${esc(room.title)}</strong>
      <p class="fine">${t("notice")}</p>
      <label>${t("device")}<select name="device">${options(terminals.map(id=>[id,deviceLabel(deviceFor(id))+" · "+state.free[id]]))}</select></label>
      <label>${t("project")}<select name="project"></select></label>
      <label>${t("role")}<select name="employee" required>${options(roles,"writer")}</select></label>`,
      t("lend"), e => api(base+"/offers",{method:"POST",body:{request_id,listing_id:room.id,device_id:e.device.value,project_id:e.project.value,role_id:e.employee.value}}));
    const { device, project } = form.elements;
    device.onchange = () => project.innerHTML = options([["",t("defaultProject")], ...getProjects(deviceFor(device.value)).map(p=>[p.id,p.name || p.path || p.id])]);
    device.onchange();
  }

  async function assign(id, seat = "", task = "") {
    const scope = controllerVersion;
    const room = await api("/api/collaborations/"+encodeURIComponent(id));
    if (controllerVersion !== scope) return;
    const o = room.flow_room;
    const guests = (o?.members || []).filter(x=>o.guests?.[x]);
    const tasks = (room.tasks || []).filter(x=>room.status==="draft" || room.status==="failed" && ["failed","blocked"].includes(x.status));
    if (!tasks.length || !o) return toast(t("assignable"));
    const form = ask(t("assign"),`<strong>${esc(room.title)}</strong>
      <label>${t("task")}<select name="work">${options(tasks.map(x=>[x.id,x.title]),task)}</select></label>
      <label>${t("assignee")}<select name="seat">${options([["",t("local")],...guests.map(x=>[x,o.contractors[x].name])])}</select></label>
      <label>${t("brief")}<textarea name="brief" maxlength="8000" required rows="5"></textarea></label>
      <p class="fine">${t(guests.length ? "scope" : "draft")}</p>`,office("save"),
      async e => {
        const result = await api(base+"/rooms/"+encodeURIComponent(id)+"/tasks/"+encodeURIComponent(e.work.value),
          {method:"PUT",body:{revision:room.revision,seat:e.seat.value,brief:e.seat.value?e.brief.value:""}});
        if (controllerVersion === scope) update(result);
      });
    const e = form.elements;
    e.seat.onchange = () => e.brief.disabled = !e.seat.value;
    e.work.onchange = () => {
      const selected = tasks.find(t=>t.id===e.work.value);
      e.seat.value = seat || (guests.includes(selected.guest_seat) ? selected.guest_seat : guests[0] || "");
      e.brief.value = selected.guest_brief || "";
      e.brief.placeholder = t("writeBrief");
      e.seat.onchange();
    };
    e.work.onchange();
  }

  function contract(item, action) {
    const apply = data => api(base+"/offers/"+encodeURIComponent(item.id),{method:"POST",body:{action,work_id:item.work_id,...data}});
    const title = `<p><strong>${esc(item.name)}</strong> · ${esc(item.title)}</p>`;
    if (action==="show") {
      hide();
      return openThread(item.device_id,item.thread_id);
    }
    if (action==="assign") {
      const room = state.rooms.find(room=>room.id===item.listing_id);
      return room && assign(room.own_id,item.id);
    }
    if (action==="stop" || action==="reconcile") {
      return run(()=>api("/api/collaborations/"+encodeURIComponent(item.private_id)+"/action",
        {method:"POST",body:{action:action==="stop"?"cancel":"reconcile",revision:item.revision,office_session:item.session_id}}));
    }
    if (action==="start") {
      ask(t(action),title+`<p class="fine">${t("acceptHint")}</p><div class="exchange-message">${esc(item.assignment)}</div>`,t(action),()=>apply());
    } else if (action==="publish") {
      const files = (item.files || []).map(file=>`<label class="exchange-auto"><input type="checkbox" name="archive" value="${esc(file.id)}">
        <a href="${esc(file.download_url)}" download>${esc(file.name)}</a></label>`);
      const form = ask(t(action), title+`<p class="fine">${t("publishHint")}</p>
        <label>${t("delivery")}<textarea name="delivery" rows="6" maxlength="32768">${esc(item.preview || "")}</textarea></label>
        ${files.length?`<h3>${t("files")}</h3>${files.join("")}`:""}
        ${item.can_recall ? `<label class="exchange-auto"><input type="checkbox" name="recall">${t("recallTogether")}</label>`:""}`,
        t(action),e=>apply({text:e.delivery.value,files:new FormData(form).getAll("archive"),recall:!!e.recall?.checked}));
    } else if (["reject","recall","release"].includes(action)) {
      const hint = {reject:"confirmReject",recall:"recallHint",release:"releaseConfirm"}[action];
      ask(t(action),title+`<p>${t(hint)}</p>`,t(action),()=>apply(),true);
    } else return run(()=>apply());
  }
  function visibility(room, flag, value) {
    const save = () => api(base+"/rooms/"+encodeURIComponent(room.own_id),{method:"PUT",body:{revision:room.revision,[flag]:value}});
    if (flag==="open" && !value || flag==="allow_visits" && value) {
      const hint = flag==="open" ? "visibilityHint" : room.mode==="office" ? "visitHint" : "flowVisits";
      ask(t(flag==="open" ? "open" : "allowVisits"),`<strong>${esc(room.title)}</strong><p>${t(hint)}</p>`,office("save"),save);
    } else void run(save);
  }
  panel.addEventListener("input", e => {
    if (e.target.matches("[data-find-office]")) return paintRooms();
    if (!e.target.closest("[data-loan-config]")) return;
    editing = true;
    const f = e.target.form.elements;
    f.capacity.disabled = f.automatic.checked;
    if (f.automatic.checked) f.capacity.value = Math.ceil(state.total/2);
  });
  panel.addEventListener("change", e => {
    if (e.target.matches("[data-filter-office]")) { filter = e.target.value; paintRooms(); }
    if (e.target.dataset.flag) {
      const id = e.target.closest("[data-listing]").dataset.listing;
      const room = state.rooms.find(r=>r.id===id);
      const value = e.target.checked;
      e.target.checked = !value;
      if (room) visibility(room,e.target.dataset.flag,value);
    }
  });
  panel.addEventListener("submit", e => {
    e.preventDefault();
    const form = e.target.elements;
    const body = {capacity:form.capacity.valueAsNumber,idle_minutes:form.idle_minutes.valueAsNumber,automatic:form.automatic.checked};
    void run(()=>api(base+"/pool",{method:"PUT",body}),t("saved"));
  });
  modal.addEventListener("click", e => {if (e.target.closest("[data-close]") && !saving) modal.close();});
  panel.addEventListener("click", async e => {
    const btn = e.target.closest("button");
    if (!btn || saving) return;
    const d = btn.dataset;
    try {
      if ("close" in d) return hide();
      if ("exchangeRefresh" in d) return void load();
      if ("createOffice" in d) {hide(); return create();}
      if (d.contract) {
        const el = btn.closest("[data-lease]");
        const item = (el.dataset.inbound==="true"?state.incoming:state.outgoing).find(x=>x.id===el.dataset.lease);
        if (item) await contract(item,d.contract);
      }
      if (d.roomOp) {
        const room = state.rooms.find(r=>r.id===btn.closest("[data-listing]").dataset.listing);
        if (!room) return;
        if (d.roomOp==="lend") return await offer(room);
        if (d.roomOp==="assign") return await assign(room.own_id);
        hide();
        if (d.roomOp==="enter") return await enter(room.own_id);
        if (d.roomOp==="remove") return await remove(room.own_id);
        if (d.roomOp==="visit") return await visit(room.visit_id);
      }
    } catch (err) { if (panel.open) status(err.message,true); else toast(err.message); }
  });
  panel.addEventListener("cancel", e => {e.preventDefault();if (!saving) hide();});
  modal.addEventListener("cancel", e => {if (saving) e.preventDefault();});
  button.addEventListener("click",open);
  return { open, hide, assign, paintButton, watch };
}
