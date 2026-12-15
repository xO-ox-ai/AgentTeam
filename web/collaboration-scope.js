import { tr } from "./i18n.js";
import { bindTagFilter, matchesTags, chooseMachine, shortName } from "./collaboration-tags.js";

const t = key => tr("office." + key);
export const roomScope = room => ({device_id:room.device_id, project_id:room.project_id || ""});
export const seatScope = (room,id) => room.office.work_scopes?.[id] || roomScope(room);
export const sameScope = (a,b) => a.device_id === b.device_id && (a.project_id || "") === (b.project_id || "");
export const inScope = (room,id,scope) => !scope || id === "coordinator" ||
  (!room.office.guests?.[id] && sameScope(seatScope(room,id),scope));

export function describeScope(scope, deviceFor, getProjects) {
  if (!scope) return t("anyScope");
  const pc = deviceFor(scope.device_id);
  const project = scope.project_id && pc ? getProjects(pc).find(item=>item.id === scope.project_id) : null;
  const projectName = !scope.project_id ? t("roomDefault") : project?.name || project?.path || t("scopeUnavailable");
  return [pc?.name || t("offline"), projectName].join(" / ");
}

// Values are IDs from the signed-in account's collaboration pool. Focus is
// descriptive context, never a second filesystem root or a permission grant.
export function scopeFields(hiring) {
  const quick = ["Read","Open","Run","Check"].map(key =>
    `<button type="button" class="secondary" data-quick="${key}">${t("scope"+key)}</button>`).join("");
  return `<section class="office-location">
    <details class="scope-tags">
      <summary>${tr("tags.filter")} · <span data-tag-summary></span></summary>
      <p class="fine"></p><div class="work-tag-list"></div>
    </details>
    <div class="scope-selectors">
      <label>${t("device")}<select data-scope-pc></select></label>
      <label>${t("project")}<select data-scope-project></select></label>
    </div>
    <p class="fine" data-scope-path></p>
    <p class="fine">${t(hiring ? "scopeHireHint" : "scopeHint")}</p>
    <p class="fine" role="status" data-scope-staff></p>
    ${hiring ? "" : `
      <label>${t("scopeFocus")}<input type="text" maxlength="300" data-scope-focus placeholder="${t("scopeExample")}"></label>
      <p class="fine">${t("scopeFocusHint")}</p>
      <details><summary>${t("scopeQuick")}</summary>
        <p class="fine">${t("scopeQuickInfo")}</p>
        <div class="scope-quick">${quick}</div>
      </details>
      <button type="button" class="text-button" data-clear-scope>${t("scopeClear")}</button>`}
  </section>`;
}

export function bindScope({ form, room, initial, initialTags = [], focus, devices, deviceReady, getProjects, changed }) {
  const pc = form.querySelector("[data-scope-pc]"), project = form.querySelector("[data-scope-project]");
  const path = form.querySelector("[data-scope-path]"), staff = form.querySelector("[data-scope-staff]");
  const hint = form.querySelector("[data-scope-focus]");
  if (hint) hint.value = focus || "";
  const loc = initial || roomScope(room);
  const remembered = new Map([[loc.device_id,loc.project_id]]);
  const machines = devices();
  let chosen;
  const tags = bindTagFilter(form.querySelector(".scope-tags"),machines,initialTags,()=>populateDevices(false));
  const value = () => ({device_id:chosen?.id || "", project_id:project.value});
  const ready = () => !!chosen && !project.disabled && !project.selectedOptions[0]?.disabled;
  const validate = () => {
    if (ready()) return true;
    form.querySelector("[role=alert]").textContent = tr("tags.noMatch");
    return false;
  };
  function paint() {
    const scope = value();
    const item = chosen && getProjects(chosen).find(p=>p.id === scope.project_id);
    path.textContent = chosen ? [tr("tags.picked") + " · " + chosen.name,item?.path].filter(Boolean).join(" / ") : "";
    const names = room.office.members.filter(id=>id !== "coordinator" && inScope(room,id,scope))
      .map(id=>room.role_profiles[id].name);
    staff.textContent = !chosen ? tr("tags.noMatch") : !ready() ? t("scopeBad") : !deviceReady(chosen) ? t("scopeWait") :
      names.length ? t("scopeReady") + " · " + names.join("、") : hint ? t("scopeMissing") : "";
    for (const b of form.querySelectorAll("[data-hire],[type=submit],[data-quick]")) b.disabled = !ready();
    changed?.(scope);
  }
  function populate() {
    const matches = machines.filter(d=>matchesTags(d,tags()));
    chosen = pc.value ? matches.find(d=>d.id === pc.value) : chooseMachine(matches,deviceReady);
    const d = chosen;
    pc.options[0].textContent = !pc.value && d ? tr("tags.auto") + " · " + shortName(d.name,14) : tr("tags.auto");
    project.disabled = true;
    project.replaceChildren();
    paint();
    if (!d) return;
    const projects = getProjects(d);
    project.add(new Option(t("roomDefault"),""));
    for (const p of projects) {
      const duplicate = projects.some(other=>other.id !== p.id && other.name === p.name);
      const label = p.name && duplicate && p.path ? p.name + " · " + p.path : p.name || p.path || p.id;
      project.add(new Option(label,p.id));
    }
    const preferred = remembered.get(d.id) || "";
    if (preferred && !projects.some(p=>p.id === preferred)) {
      const missing = new Option(t("scopeUnavailable"),preferred);
      missing.disabled = true;
      project.add(missing);
    }
    project.value = preferred || "";
    project.disabled = false;
    paint();
  }
  function populateDevices(first) {
    const previous = first ? initial?.device_id || (room.project_id ? room.device_id : "") : pc.value;
    const matches = machines.filter(d=>matchesTags(d,tags()));
    pc.replaceChildren(new Option(tr("tags.auto"),""));
    for (const d of matches) {
      const ambiguous = machines.some(other=>other.id !== d.id && other.name === d.name);
      const text = d.name + (ambiguous ? " · " + d.id.slice(-6) : "") + (!deviceReady(d) ? " · " + t("offline") : "");
      pc.add(new Option(text,d.id));
    }
    if (first && previous && !matches.some(d=>d.id === previous)) {
      const missing = new Option(t("scopeUnavailable"),previous);
      missing.disabled = true;
      pc.add(missing);
    }
    pc.value = previous && (first || matches.some(d=>d.id === previous)) ? previous : "";
    populate();
  }
  pc.onchange = populate;
  project.onchange = () => {
    if (chosen) remembered.set(chosen.id, project.value);
    paint();
  };
  populateDevices(true);
  return { value, tags, validate, ready };
}
