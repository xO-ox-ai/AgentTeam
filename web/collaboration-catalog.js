import { tr } from "./i18n.js";

const categories = {
  engineering: {
    team: "bugfix web-delivery feature performance accessibility",
    role: "program frontend backend game-client performance tester implementer"
  },
  product: {
    team: "product-review prototype economy level-design event experiment feedback",
    role: "product interaction research gameplay system-design economy level live-ops planning"
  },
  content: {
    team: "character audio trailer narrative localization license",
    role: "art-director art character-art animation tech-art audio-director music audio-design audio-tech producer director video narrative translator language-qa writer"
  },
  analysis: {
    team: "evidence-brief data-quality",
    role: "analyst data-analysis data-engineer fact-checker reviewer"
  },
  operations: {
    team: "release incident helpdesk",
    role: "release-manager incident-lead support service-ops helpdesk it"
  },
  business: {
    team: "onboarding offboarding hiring procurement month-end",
    role: "hr admin accounting finance-lead payables business-finance legal procurement manager"
  },
  general: { team: "", role: "coordinator collaborator custom" }
};

export function categoryOf(entry, kind) {
  if (!entry.builtin) return "custom";
  const id = kind === "team" ? entry.id.replace(/^builtin-/, "") : entry.id;
  return Object.keys(categories).find(key => categories[key][kind].split(" ").includes(id)) || "general";
}

const normalized = value => String(value || "").normalize("NFKC").toLowerCase().trim();
// Plain text only. Rendering sites use the same escaping as task results.
export function planNote(task, tasks = []) {
  const change = task.plan_change;
  if (!change || task.status !== "completed") return "";
  const title = id => tasks.find(t => t.id === id)?.title || id;
  const parts = [tr("roles.adjusted") + " " + change.sequence];
  if (change.reason && change.reason !== "next_task") parts.push(change.reason);
  if (change.order?.length) parts.push(tr("roles.priority") + " " + change.order.map(title).join(" → "));
  if (change.verify_task) parts.push(tr("roles.check") + " " + title(change.verify_task) + " · " + change.verify);
  return parts.join(" · ");
}

export function commonRole(entry) {
  return !entry.on_demand || entry.preference === "favorite" || entry.my_versions?.length > 0;
}

export function matchesCatalog(entry, kind, query, scope = "") {
  if (scope === "common" && kind === "role") {
    if (!query.trim() && !commonRole(entry)) return false;
    scope = "";
  }
  if (scope === "hidden") {
    if (entry.preference !== "hidden") return false;
  } else if (entry.preference === "hidden") return false;
  else if (scope === "favorite") {
    if (entry.preference !== "favorite") return false;
  } else if (scope && scope !== categoryOf(entry, kind)) return false;
  if (!query.trim()) return true;
  const fields = [entry.id, entry.name, entry.author, entry.github_author, entry.creator];
  if (kind === "team") {
    for (const m of entry.members) fields.push(m.profile.name, m.profile.id, m.assistant_cli);
    for (const n of entry.workflow?.tasks || []) fields.push(n.title, n.criteria);
    for (const g of entry.workflow?.gates || []) fields.push(g.title);
  } else {
    for (const p of entry.versions) fields.push(p.name, p.prompt, p.author, p.github_author);
  }
  const text = normalized(fields.join(" "));
  return normalized(query).split(/\s+/).every(word => text.includes(word));
}

export function favoritesFirst(a, b) {
  return Number(b.preference === "favorite") - Number(a.preference === "favorite");
}

export function catalogBar(kind) {
  const options = [...(kind === "role" ? ["common"] : []), "all", "favorite", "hidden", ...Object.keys(categories), "custom"]
    .filter(key => key !== "general" || kind === "role")
    .map(key => `<option value="${key === "all" ? "" : key}">${tr("browse." + key)}</option>`).join("");
  const hint = tr("browse.search." + kind);
  return `<div class="catalog-bar" data-catalog-bar>
    <input type="search" autocomplete="off" data-query placeholder="${hint}" aria-label="${hint}">
    <select data-scope aria-label="${tr("browse.category")}">${options}</select>
    <span class="catalog-count" role="status" data-match-count></span>
    <button type="button" class="text-button" data-reset-filter hidden>${tr("browse.reset")}</button>
  </div>`;
}

export function bindCatalog(form, kind, apply) {
  const bar = form.querySelector("[data-catalog-bar]");
  const query = bar.querySelector("[data-query]");
  const scope = bar.querySelector("[data-scope]");
  const reset = bar.querySelector("[data-reset-filter]");
  const count = bar.querySelector("[data-match-count]");
  function refresh() {
    const n = apply(t => matchesCatalog(t, kind, query.value, scope.value));
    reset.hidden = scope.selectedIndex === 0 && !query.value;
    count.textContent = n ? tr(n === 1 ? "browse.single" : "browse.matches").replace("{n}", n) : tr("browse.none");
  }
  query.oninput = scope.onchange = refresh;
  query.onkeydown = e => { if (e.key === "Enter") e.preventDefault(); };
  reset.onclick = () => { query.value = ""; scope.selectedIndex = 0; refresh(); query.focus(); };
  refresh();
  return refresh;
}

export function preferenceActions(entry) {
  const favorite = entry.preference === "favorite", hidden = entry.preference === "hidden";
  return `<div class="catalog-preferences">
    <button type="button" data-preference="favorite" aria-pressed="${favorite}" class="catalog-star">
      <span aria-hidden="true">${favorite ? "★" : "☆"}</span> ${tr(favorite ? "browse.starred" : "browse.star")}
    </button>
    <button type="button" data-preference="hidden" class="text-button" title="${tr("browse.hint")}">${tr(hidden ? "browse.restore" : "browse.hide")}</button>
  </div>`;
}

export function bindPreferences(form, kind, lookup, api, refresh, report) {
  form.addEventListener("click", async e => {
    const button = e.target.closest("button[data-preference]");
    if (!button) return;
    const group = button.closest(".catalog-preferences");
    const entry = lookup(button);
    if (!entry || button.disabled) return;
    const id = entry.id;
    const preference = entry.preference === button.dataset.preference ? "" : button.dataset.preference;
    for (const b of group.querySelectorAll("button")) b.disabled = true;
    try {
      await api("/api/collaboration/catalog/preference", { method: "PUT", body: {kind, id, preference} });
      if (!form.isConnected) return;
      entry.preference = preference;
      const sameEntry = lookup(button)?.id === id;
      if (sameEntry && group.isConnected) group.outerHTML = preferenceActions(entry);
      refresh();
      const active = [...form.querySelectorAll("[data-preference]")].find(b =>
        b.dataset.preference === button.dataset.preference && b.getClientRects().length && lookup(b)?.id === id);
      if (sameEntry) (active || form.querySelector("[data-query]"))?.focus({preventScroll:true});
    } catch (error) {
      if (form.isConnected) report(error.message);
    } finally {
      for (const b of group.querySelectorAll("button")) b.disabled = false;
    }
  });
}

function element(tag, text, className = "") {
  const el = document.createElement(tag);
  if (text != null) el.textContent = text;
  if (className) el.className = className;
  return el;
}

// Local and community templates are only displayed as text. Nothing is dispatched here.
export function previewSteps(team, expanded = false) {
  const tasks = team.workflow?.tasks || [], gates = team.workflow?.gates || [];
  const names = new Map(team.members.map(m => [m.profile.id, m.profile.name]));
  const indices = new Map(tasks.map((n,i) => [n.id, i + 1]));
  const details = element("details", null, "catalog-steps");
  details.open = expanded;
  const summary = element("summary", tr("browse.roles").replace("{r}", names.size) + " · " + tr("browse.steps").replace("{n}", tasks.length));
  if (gates.length) summary.append(element("span",tr("browse.gates").replace("{n}",gates.length)));
  details.append(summary);
  const list = element("ol");
  tasks.forEach((task,i) => {
    const li = element("li");
    const caption = element("div");
    caption.append(element("b", names.get(task.profile_id || task.role) || task.role));
    const deps = (task.dependencies || []).map(id => indices.get(id) || "?").sort((a,b) => a-b);
    if (deps.length) caption.append(element("small",tr(task.dependency_mode === "any" ? "browse.any" : "browse.after") + " " + deps.join(", ")));
    for (const dep of task.gate_dependencies || []) {
      const gate = gates.find(g => g.id === dep.gate_id);
      caption.append(element("small", "◇ " + (indices.get(gate?.source_task_id) || "?") + " " + tr(dep.outcome === "pass" ? "browse.pass" : "browse.fail")));
    }
    const repair = gates.find(g => g.repair_task_id === task.id);
    if (repair) caption.append(element("small",tr("browse.repair").replace("{n}",repair.max_attempts)));
    const content = element("div");
    content.append(caption,element("p",task.title));
    if (task.criteria) content.append(element("small",task.criteria,"catalog-criteria"));
    for (const gate of gates.filter(g => g.source_task_id === task.id)) {
      content.append(element("p","◇ " + tr("browse."+gate.kind) + " · " + gate.title,"catalog-checkpoint"));
    }
    li.append(element("span",i+1),content);
    list.append(li);
  });
  details.append(list);
  if (!tasks.length) details.append(element("p",tr("flow.planned"),"fine"));
  return details;
}
