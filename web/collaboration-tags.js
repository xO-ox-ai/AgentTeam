import { tr } from "./i18n.js";

const t = key => tr("tags." + key);
const groups = {"role":["preset.development","preset.build","preset.test","preset.ci","preset.deploy","preset.database","preset.services","preset.gateway","preset.cache","preset.storage","preset.backup","preset.monitor"],"stack":["preset.frontend","preset.backend","preset.mobile","preset.game","preset.data","preset.ml","preset.inference","preset.design","preset.render","preset.media","preset.docs","preset.office"],"env":["preset.sandbox","preset.dev-env","preset.qa","preset.staging","preset.production","preset.intranet","preset.internet","preset.offline"],"os":["preset.win","preset.linux","preset.mac","preset.wsl","preset.docker","preset.k8s","preset.android","preset.ios"],"hardware":["preset.gpu","preset.cuda","preset.highcpu","preset.memory","preset.disk","preset.x64","preset.arm","preset.desktop"]};
const presets = Object.values(groups).flat();
const norm = value => value.normalize("NFKC").toLowerCase().trim();
export const tagLabel = key => presets.includes(key) ? t(key) : key;
const dedup = tags => [...new Map(tags.map(value=>[norm(value),value])).values()];

function chip(tag, chosen) {
  const b = document.createElement("button");
  b.type = "button";
  b.className = "work-tag";
  b.dataset.tag = tag;
  b.setAttribute("aria-pressed",String(chosen));
  b.textContent = tagLabel(tag);
  return b;
}

// Render custom labels via textContent. The canonical preset IDs, not the
// translation visible on this client, are saved in the account's pool.
export function mountDeviceTags(form,pool) {
  const custom = new Set(pool.flatMap(d=>d.tags || []).filter(key=>!presets.includes(key)));
  const editors = [];
  for (const row of form.querySelectorAll("[data-pool-device]")) {
    const item = pool.find(d=>d.device_id === row.dataset.poolDevice);
    const selected = new Set(item?.tags || []);
    const panel = document.createElement("section");
    panel.className = "device-tags";
    panel.innerHTML = `<details>
      <summary><span>${t("title")}</span><span class="tag-values"></span></summary>
      <label class="manual-label"><input type="checkbox" data-manual-only> ${t("protected")}</label>
      <p class="fine">${t("protectedHint")}</p>
      <div class="custom-label"><input type="text" autocomplete="off" aria-label="${t("custom")}" maxlength="32" placeholder="${t("type")}">
        <button class="secondary" type="button" data-new-tag>＋ ${t("add")}</button></div>
      <div role="status" class="tag-error"></div><div class="tag-groups"></div>
    </details>`;
    row.append(panel);
    const box = panel.querySelector("details"), text = panel.querySelector('[type="text"]');
    const manual = panel.querySelector("[data-manual-only]"), problem = panel.querySelector(".tag-error");
    manual.checked = !!item?.manual_only;
    const enabled = row.querySelector("[data-pool-enabled]");
    panel.hidden = !enabled.checked;
    enabled.addEventListener("change",()=>panel.hidden = !enabled.checked);

    function repaint() {
      const values = panel.querySelector(".tag-values");
      values.textContent = [...selected].map(tagLabel).concat(manual.checked ? [t("protected")] : []).join(" · ") || t("more");
      for (const b of panel.querySelectorAll("[data-tag]")) b.setAttribute("aria-pressed",String(selected.has(b.dataset.tag)));
    }
    function render() {
      if (!box.open) return;
      const items = panel.querySelector(".tag-groups");
      items.replaceChildren();
      for (const [section,values] of Object.entries({custom:[...custom],...groups})) {
        if (!values.length) continue;
        const label = document.createElement("h4");
        label.textContent = t(section);
        const choices = document.createElement("div");
        choices.className = "work-tag-list";
        choices.append(...values.map(v=>chip(v,selected.has(v))));
        items.append(label,choices);
      }
    }
    function toggle(tag,add) {
      problem.textContent = "";
      if (add && selected.size >= 48 && !selected.has(tag)) {
        problem.textContent = tr("error.tags.invalid");
        return false;
      }
      if (add) selected.add(tag);
      else selected.delete(tag);
      repaint();
      return true;
    }
    function addCustom(focus = true) {
      const value = text.value.trim().normalize("NFKC");
      if (!value) return;
      if ([...value].length > 32 || /[\u0000-\u001f\u007f]/.test(value)) {
        problem.textContent = tr("error.tags.invalid");
        return;
      }
      const tag = [...presets,...custom].find(key=>norm(tagLabel(key)) === norm(value) || norm(key) === norm(value)) || value;
      if (!toggle(tag,true)) return;
      if (!presets.includes(tag) && !custom.has(tag)) {
        custom.add(tag);
        for (const edit of editors) edit();
      }
      text.value = "";
      if (focus) text.focus();
    }
    text.addEventListener("keydown",e=>{
      if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); addCustom(); }
    });
    panel.querySelector("[data-new-tag]").onclick = ()=>addCustom();
    panel.onclick = event=>{
      const b = event.target.closest("[data-tag]");
      if (b) toggle(b.dataset.tag,!selected.has(b.dataset.tag));
    };
    manual.onchange = repaint;
    box.ontoggle = render;
    editors.push(render);
    row.readTags = () => {
      if (text.value.trim()) {
        addCustom(false);
        if (text.value.trim()) {
          box.open = true;
          text.focus();
          return null;
        }
      }
      return { tags:[...selected], manual_only:manual.checked };
    };
    repaint();
  }
}

export function bindTagFilter(panel,devices,initial,change) {
  const keys = dedup([...devices.flatMap(d=>d.tags || []),...initial]);
  const required = new Set(initial);
  const summary = panel.querySelector("[data-tag-summary]");
  const list = panel.querySelector(".work-tag-list");
  const update = () => {
    summary.textContent = required.size ? [...required].map(tagLabel).join(" · ") : t("any");
    for (const b of list.querySelectorAll("[data-tag]")) b.setAttribute("aria-pressed",String(required.has(b.dataset.tag)));
  };
  list.append(...keys.map(v=>chip(v,required.has(v))));
  panel.querySelector(".fine").textContent = t(keys.length ? "require" : "none");
  list.onclick = event => {
    const b = event.target.closest("[data-tag]");
    if (!b) return;
    const key = b.dataset.tag;
    if (required.has(key)) required.delete(key);
    else required.add(key);
    update();
    change();
  };
  update();
  return () => [...required];
}

export const matchesTags = (device,tags) => tags.every(tag=>(device.tags || []).some(name=>norm(name)===norm(tag)));

// Compute a per-device utilization estimate from the already visible office
// snapshots. Do not move a live employee or a pending send to a new device.
export function scopeMachines(devices,pool,runs,canUse) {
  const used = new Map(), uncertain = new Set();
  function count(id,status) {
    if (status === "unknown") uncertain.add(id);
    if (["running","planning","summarizing","canceling","approval","queued"].includes(status)) used.set(id,(used.get(id)||0)+1);
  }
  for (const r of runs) {
    if (r.visiting || r.loan) continue;
    const message = r.office?.messages?.[r.history?.length || 0];
    if (["planning","summarizing","unknown"].includes(r.status)) count(message?.scope?.device_id || r.device_id,r.status);
    for (const j of r.tasks || []) {
      count(j.device_id,j.status);
      count(j.device_id,j.schedule_status);
    }
  }
  return devices.filter(canUse).map(d=>{
    const config = pool.find(item=>item.device_id===d.id);
    return { ...d, tags:config?.tags || [], manual:!!config?.manual_only, uncertain:uncertain.has(d.id),
      load:(used.get(d.id)||0)/(config?.capacity || 1) };
  });
}

export function chooseMachine(devices,deviceReady,random = Math.random) {
  const available = devices.filter(d=>deviceReady(d) && !d.manual && !d.uncertain);
  const min = Math.min(...available.map(d=>d.load));
  const best = available.filter(d=>d.load === min);
  return best[Math.floor(random()*best.length)];
}

// Budget for the narrowest station plaque, in monospace columns. Preserve
// the machine suffix (often a rack/host number) and keep graphemes intact.
const segmenter = typeof Intl.Segmenter === "function" ? new Intl.Segmenter() : null;
export function shortName(value, limit = 10) {
  const chars = segmenter ? Array.from(segmenter.segment(value), part=>part.segment) : Array.from(value);
  const width = ch => ch.codePointAt(0) < 0x1100 ? 1 : 2;
  if (chars.reduce((n,ch)=>n+width(ch),0) <= limit) return value;
  const fit = (parts, budget) => {
    const out = [];
    for (const ch of parts) {
      budget -= width(ch);
      if (budget < 0) break;
      out.push(ch);
    }
    return out;
  };
  const columns = limit-2;
  const prefix = fit(chars,Math.ceil(columns/2));
  const suffix = fit(chars.reverse(),Math.floor(columns/2)).reverse();
  return prefix.join("") + "…" + suffix.join("");
}
