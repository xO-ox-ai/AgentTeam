import { tr } from "./i18n.js";

const endpoint = "/api/connections";
const kinds = { ssh: ["SSH / SFTP", 22], postgres: ["PostgreSQL", 5432], mysql: ["MySQL", 3306], webdav: ["WebDAV / Nextcloud", 443] };
const t = key => tr("connections." + key);
const esc = value => String(value ?? "").replace(/[&<>"']/g, c => ({ "&":"&amp;", "<":"&lt;", ">":"&gt;", '"':"&quot;", "'":"&#39;" })[c]);
const label = item => kinds[item.kind]?.[0] || item.kind;
const access = item => item.read_only !== false ? t("readOnly") : t("canPublish");
const url = item => endpoint + "/" + encodeURIComponent(item.id);
const size = text => new TextEncoder().encode(text).length;
const policy = () => `<details class="connection-policy"><summary>${t("policy")}</summary>
  <ul>${["limits","permissions","destinations","sensitive","network"].map(key=>`<li>${t(key)}</li>`).join("")}</ul></details>`;

function grantList(items, ids) {
  return items.map(item=>`<label class="connection-grant">
    <input type="checkbox" data-grant="${esc(item.id)}" ${ids.includes(item.id) ? "checked" : ""}>
    <span><strong>${esc(item.name)}</strong><small>${esc(label(item))} · ${esc(item.scope)}</small></span>
    <span class="connection-access" data-writable="${item.read_only === false}">${access(item)}</span>
  </label>`).join("") || `<p class="fine">${t("none")}</p>`;
}

export function selectedConnections(form) {
  const box = form.querySelector("[data-connection-chooser]");
  return box?.selectedIDs || [];
}

function selected(box) {
  return [...box.querySelectorAll("[data-grant]:checked")].map(el=>el.dataset.grant);
}

export function createConnectionChooser(form, api, initial = []) {
  const box = form.querySelector("[data-connection-chooser]");
  if (!box) return;
  box.selectedIDs = [...initial];
  const count = () => box.querySelector("summary").textContent = t("choose") + " · " + box.selectedIDs.length;
  count();
  let generation=0;
  async function load() {
    if (!box.isConnected) return;
    const request=++generation;
    const area = box.querySelector("[data-grants]");
    area.textContent = t("loading");
    try {
      const items = await api(endpoint);
      if (!box.isConnected || generation!==request) return;
      area.innerHTML = grantList(items, box.selectedIDs);
      box.selectedIDs = selected(area);
      count();
    } catch (error) {
      if (generation===request) area.textContent = error.message;
    }
  }
  box.addEventListener("toggle", () => { if (box.open) void load(); });
  box.addEventListener("change", e=>{
    if (!e.target.matches("[data-grant]")) return;
    if (selected(box).length>6) e.target.checked=false;
    box.selectedIDs=selected(box);
    count();
  });
  box.querySelector("[data-library]").onclick = () => openConnectionLibrary(api, null, null, load);
}

// This dialog lives outside the create form. Secrets never enter a draft,
// retry fingerprint, browser storage, URL, preview or run configuration.
export function openConnectionLibrary(api, current, updateRun, onClose) {
  const dialog = document.createElement("dialog");
  dialog.className = "collaboration-dialog connection-library";
  dialog.setAttribute("aria-labelledby","library-title");
  document.body.append(dialog);
  const $ = query=>dialog.querySelector(query);
  let items=[], busy=false, run=current?.();
  if (run?.visiting) run=null;
  function close() { if (!busy) dialog.close(); }
  dialog.addEventListener("cancel",event=>{ if (busy) event.preventDefault(); });
  dialog.addEventListener("close",()=>{
    dialog.replaceChildren();
    dialog.remove();
    onClose?.();
  },{once:true});
  function page(title,content) {
    dialog.innerHTML = `<div class="dialog-heading"><h2 id="library-title">${esc(title)}</h2>
       <button type="button" class="icon-button" data-close aria-label="${t("close")}">×</button></div>
       <div class="connection-body">${content}</div><p role="status" class="connection-status"></p>`;
    $("[data-close]").onclick=close;
    dialog.scrollTop=0;
  }
  function report(text, bad=false) {
    const note=$(".connection-status");
    if (!note) return;
    note.textContent=text;
    note.classList.toggle("connection-error",bad);
  }
  async function act(work) {
    if (busy) return;
    busy=true;
    const controls = [...dialog.querySelectorAll("button:not(:disabled), input:not(:disabled), textarea:not(:disabled), select:not(:disabled)")];
    controls.forEach(control=>control.disabled=true);
    report(t("working"));
    try { await work(); }
    catch(error) { report(error.message || t("unavailable"),true); }
    finally {
      busy=false;
      controls.forEach(control=>control.disabled=false);
    }
  }
  function footer(action) {
    return `<div class="collaboration-actions"><button type="button" class="secondary" data-back>${t("back")}</button>
      ${action ? `<button type="submit" class="primary">${t(action)}</button>` : ""}</div>`;
  }
  async function refresh(message="") {
    items=await api(endpoint);
    if (dialog.open) list(message);
  }
  function list(message="") {
    run=current?.();
    if (run?.visiting) run=null;
    const canBind=run && !["running","planning","summarizing","canceling","unknown"].includes(run.status);
    const ids=run?.connection_ids || [];
    const missing=ids.some(id=>!items.some(row=>row.id===id));
    const publishable=items.filter(item=>ids.includes(item.id) && item.read_only===false);
    page(t("title"),`<header class="connection-intro"><p>${t("intro")}</p>
      <button class="primary" type="button" data-new>＋ ${t("add")}</button></header>
      ${policy()}
      <div class="connection-cards">${items.map((item,i)=>`<article class="connection-card">
        <div><strong>${esc(item.name)}</strong> <span class="connection-access" data-writable="${item.read_only === false}">${access(item)}</span></div>
        <small>${esc(label(item))} · ${esc(item.username)}@${esc(item.host)}:${item.port} · ${esc([item.database,item.scope].filter(Boolean).join(" / "))}</small>
        <div class="collaboration-actions"><button type="button" class="text-button" data-check="${i}">${t("inspect")}</button>
        <button type="button" class="text-button" data-edit="${i}">${t("edit")}</button>
        <button type="button" class="text-button connection-danger" data-remove="${i}">${t("remove")}</button></div>
        <pre data-result="${i}" hidden></pre></article>`).join("") || `<div class="connection-empty">${t("none")}</div>`}</div>
      ${run && (items.length||missing) ? `<fieldset class="connection-grants" ${canBind?"":"disabled"}>
        <legend>${t("grants")} · ${esc(run.title)}</legend>
        <p class="fine">${canBind?t("grantHint"):t("wait")}</p>
        ${missing?`<p class="connection-error">${t("revoked")}</p>`:""}
        ${grantList(items,ids)}
        <button class="secondary" type="button" data-bind>${t("bind")}</button>
      </fieldset>` : ""}
      <div class="collaboration-actions">${run?.status==="completed" && publishable.length?`<button type="button" class="secondary" data-publish>${t("publish")}</button>`:""}
      <button type="button" class="secondary" data-done>${t("close")}</button></div>`);
    $("[data-new]").onclick=()=>edit();
    $("[data-done]").onclick=close;
    if ($("[data-publish]")) $("[data-publish]").onclick=()=>publish(publishable);
    if ($("[data-bind]")) {
      $(".connection-grants").onchange=e=>{
        if (selected(dialog).length>6) { e.target.checked=false; report(t("grantHint"),true); }
      };
      $("[data-bind]").onclick=()=>act(async()=>{
        const next=await api("/api/collaborations/"+encodeURIComponent(run.id)+"/connections",
          {method:"PUT",body:{revision:run.revision,connection_ids:selected(dialog)}});
        updateRun(next);
        list(t("saved"));
      });
    }
    items.forEach((item,i)=>{
      $(`[data-edit="${i}"]`).onclick=()=>edit(item);
      $(`[data-remove="${i}"]`).onclick=()=>{
        if (!window.confirm(t("removeConfirm")+" "+item.name)) return;
        void act(async()=>{await api(url(item),{method:"DELETE"});await refresh(t("removed"));});
      };
      $(`[data-check="${i}"]`).onclick=()=>act(async()=>{
        const pre=$(`[data-result="${i}"]`);
        pre.hidden=true;
        const data=await api(url(item)+"/inspect",{method:"POST",body:{version:item.version}});
        pre.textContent=data.items?.join("\n")||t("emptyResult");
        pre.hidden=false;
        report(t("checked"));
      });
    });
    report(message);
  }
  function edit(item) {
    const fixed=item?"disabled":"";
    const input=(name,title,placeholder="",type="text",extra="")=>`<label>${t(title)}
      <input name="${name}" type="${type}" placeholder="${esc(placeholder)}" value="${esc(item?.[name])}" required ${name==="name"?"":fixed} ${extra}></label>`;
    page(t(item?"edit":"add"),`<form autocomplete="off" data-connection-form>
      <div class="connection-grid">
        ${input("name","name",t("nameExample"),"text",'maxlength="60"')}
        <label>${t("kind")}<select name="kind" ${fixed}>${Object.entries(kinds).map(([id,[name]])=>`<option value="${id}" ${id===item?.kind?"selected":""}>${name}</option>`).join("")}</select></label>
        ${input("host","host","host.example.com")}
        ${input("port","port","","number",'min="1" max="65535"')}
        ${input("username","user","", "text",'autocomplete="off"')}
        <label>${t("auth")}<select name="auth" ${fixed}><option value="password">${t("password")}</option>
          <option value="key" ${item?.auth==="key"?"selected":""}>${t("key")}</option></select></label>
        ${input("database","database","reports")}
        ${input("scope","scope","/reports")}
      </div>
      ${input("fingerprint","fingerprint","SHA256:…")}
      <p class="fine" data-probe></p>
      <label>${t("password")}<input type="password" name="password" autocomplete="new-password" maxlength="2048"></label>
      <label>${t("key")}<textarea name="key" rows="4" maxlength="32768" spellcheck="false" autocapitalize="off" autocomplete="off" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"></textarea></label>
      <label>${t("passphrase")}<input name="passphrase" type="password" autocomplete="new-password" maxlength="512"></label>
      <p class="fine">${t(item?"rotate":"credentials")}</p>
      <div class="connection-readonly"><label class="template-owner-filter"><input type="checkbox" name="read_only" ${item?.read_only!==false?"checked":""}>${t("readOnly")}</label>
        <p class="fine" data-write-note></p></div>
      ${policy()}${footer("save")}</form>`);
    const form=$("form"), e=form.elements;
    function field(name,show,required=show) {
      const el=e[name];
      el.closest("label").hidden=!show;
      el.required=show&&required;
    }
    function configure(reset=false){
      const kind=e.kind.value, ssh=kind==="ssh", mysql=kind==="mysql";
      if (!ssh) e.auth.value="password";
      e.auth.disabled=!!item||!ssh;
      if(reset&&!item){
        e.port.value=kinds[kind][1];
        e.scope.value=kind==="postgres"?"public":"";
        e.password.value=e.key.value=e.passphrase.value="";
      }
      field("database",mysql||kind==="postgres");
      field("scope",!mysql);
      e.scope.placeholder=kind==="postgres"?"public":kind==="webdav"?"/remote.php/dav/files/user/reports":"/srv/reports";
      field("fingerprint",ssh);
      field("password",e.auth.value==="password",!item);
      field("key",e.auth.value==="key",!item);
      field("passphrase",e.auth.value==="key",false);
      $("[data-probe]").textContent=t(kind+"Hint");
      $("[data-write-note]").textContent=e.read_only.checked?t("readHint"):t("writeHint");
      $(".connection-readonly").classList.toggle("writable",!e.read_only.checked);
    }
    e.kind.onchange=()=>configure(true);
    e.auth.onchange=()=>{e.password.value=e.key.value=e.passphrase.value="";configure();};
    e.read_only.onchange=()=>configure();
    configure(true);
    $("[data-back]").onclick=()=>list();
    form.onsubmit=event=>{
      event.preventDefault();
      if (busy) return;
      const body={};
      for(const key of ["name","kind","host","username","auth"]) body[key]=e[key].value.trim();
      body.port=Number(e.port.value);
      body.read_only=e.read_only.checked;
      if (item) body.version=item.version;
      if (body.kind==="ssh") body.fingerprint=e.fingerprint.value.trim();
      if (["mysql","postgres"].includes(body.kind)) body.database=e.database.value.trim();
      body.scope=body.kind==="mysql"?body.database:e.scope.value.trim();
      body.secret=e[body.auth].value;
      if (body.auth==="key") body.passphrase=e.passphrase.value;
      if (!body.read_only && item?.read_only!==false && !window.confirm(t("writeConfirm"))) return;
      void act(async()=>{
        try {
          await api(item?url(item):endpoint,{method:item?"PUT":"POST",body});
          await refresh(t("saved"));
        } finally {
          body.secret=body.passphrase="";
          e.password.value=e.key.value=e.passphrase.value="";
        }
      });
    };
  }
  function publish(targets) {
    const sources=[{id:"",title:t("summary"),text:run.summary},...(run.tasks||[]).filter(task=>task.status==="completed"&&!task.office_guest&&!task.office_from)
      .map(task=>({id:task.id,title:task.title,text:task.result}))].filter(row=>row.text?.trim()&&size(row.text)<=8192);
    if (!sources.length) return report(t("noDelivery"),true);
    const options=(list,show)=>list.map((row,i)=>`<option value="${i}">${esc(show(row))}</option>`).join("");
    page(t("publish"),`<form><label>${t("destination")}<select name="destination">${options(targets,item=>item.name+" · "+label(item))}</select></label>
      <p class="fine connection-destination" data-target></p>
      <label>${t("source")}<select name="source">${options(sources,row=>row.title)}</select></label><p class="fine" data-delivery-key></p><pre data-preview></pre>
      <p class="fine">${t("writeHint")}</p><label class="template-owner-filter"><input type="checkbox" name="confirm" required>${t("confirm")}</label>
      ${footer("publish")}</form>`);
    const form=$("form"),e=form.elements;
    const endpointFor=target=>"/api/collaborations/"+encodeURIComponent(run.id)+"/connections/"+encodeURIComponent(target.id);
    const submit=form.querySelector('[type="submit"]');
    let approval;
    function preview() {
      approval=null;
      e.confirm.checked=false;
      e.confirm.disabled=submit.disabled=true;
      $("[data-delivery-key]").textContent=$("[data-preview]").textContent="";
      const target=targets[e.destination.value], source=sources[e.source.value];
      const host=target.host.includes(":")?"["+target.host+"]":target.host;
      const address=target.username+"@"+host+":"+target.port;
      const destination=target.database ? target.database+" / "+target.scope+".collaboration_deliveries" : target.scope;
      $("[data-target]").textContent=address+" · "+destination;
      const body={task_id:source.id,version:target.version,revision:run.revision};
      void act(async()=>{
        const result=await api(endpointFor(target)+"/preview",{method:"POST",body});
        if (!result.key || !result.text) throw new Error(t("unavailable"));
        approval={...body,key:result.key};
        $("[data-delivery-key]").textContent=t("deliveryID")+" · "+result.key;
        $("[data-preview]").textContent=result.text;
        e.confirm.disabled=submit.disabled=false;
        report("");
      });
    }
    e.source.onchange=e.destination.onchange=preview;
    preview();
    $("[data-back]").onclick=()=>list();
    form.onsubmit=event=>{
      event.preventDefault();
      const target=targets[e.destination.value];
      if (!approval || !e.confirm.checked || busy) return;
      const body={...approval,confirm:true};
      e.confirm.checked=false;
      void act(async()=>{
        const result=await api(endpointFor(target)+"/publish",{method:"POST",body});
        list(t("published")+" · "+result.key);
      });
    };
  }
  page(t("title"),`<p class="fine">${t("loading")}</p>`);
  dialog.showModal();
  void act(()=>refresh());
}
