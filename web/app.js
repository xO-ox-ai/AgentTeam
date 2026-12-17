import { requestID, copyText, skillTarget } from "./browser.js";
import { language, tr } from "./i18n.js";
import { createWorkBuddy } from "./workbuddy.js";
import { createClientAdapters, clientConnectionStages } from "./clients.js";
import { posixBackground, posixDiscovery } from "./launcher.js";
const $ = (id) => document.getElementById(id);
const attachmentLimit = 8 * 1024 * 1024;
const attachmentCount = 4;
const state = {
  csrf: "",
  imageDrafts:new Map(),textDrafts:new Map(),preparingImages:new Set(),
  isAdmin:false,adminOpen:false,adminPage:1,adminPages:1,adminVersion:0,
  authMode:"local",accountUsername:"",positionReady:false,restoringPosition:false,adminFlight:null,adminQueued:false,
  pairingCommands:{},
  deletingDevice:null, deletingThread:null, browsingDevice:null, syncing:new Set(), historySynced:new Set(), creatingThread:false,
  generation: 0, authAttempt:0, historyRange:"30", savingHistoryRange:false,
  forgottenDevices:new Set(),
  bodyTimer:null,bodyVersion:0,bodyReadVersion:0,lastBodyAt:0,
  selectionVersion:0,refreshVersion:0,inflight:new Set(), threadReads:new Map(),threadCache:new Map(),messageLimits:new Map(), historyLoading:new Set(), historyFailures:new Map(),historyProgress:new Map(),
  devices: [],
  fileDrafts: new Map(),
  threads: [],
  selected: null,
  approvals: [],
  settingsEntries:new Map(),permissionDrafts:new Map(),
  modelCatalogs:new Map(),modelDrafts:new Map(),modelPickerView:"effort",
  approvalResponses:new Map(),activityPanels:new Map(),
  source: null,
  turns: new Map(),
  pending: new Map(),
  refreshTimer: null,
  webOnline:false, lastEventAt:null, lastHTTPAt:null,
  lastError:null, recoveryDevice:null,
};
const clients=createClientAdapters({api:(...args)=>api(...args),mergeThreadDelta,
 codex:{sendMessage:sendCodexMessage,startThread:startCodexThread,syncThreads:syncCodexThreads,renderApprovals:renderCodexApprovals}});
const clientFor=value=>clients.forClient(value);
const approvalRenderKeys=new WeakMap();
let toastTimer;
let collaboration;
let collaborationLoad;
let openCollaborationAfterLogin = false;
let collaborationLoginHelp = "";
function readCollaborationLink(){
 const link=/^#collaboration$/.exec(window.location?.hash || "");
 if(!link)return false;
 window.history.replaceState(null,"",window.location.pathname+window.location.search);
 openCollaborationAfterLogin=true;
 return true;
}
readCollaborationLink();
window.addEventListener("hashchange",()=>{
 if(!readCollaborationLink())return;
 if(!state.csrf){void restoreSession();return;}
 openCollaborationAfterLogin=false;
 void showCollaboration();
});
function toast(message) {
  $("toast").textContent = message;
  $("toast").hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => ($("toast").hidden = true), 6000);
}
function node(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text !== undefined) n.textContent = text;
  return n;
}
function lockButton(b,label){
 const text=b.textContent,children=[...(b.childNodes || b.children || [])];
 b.dataset.busy="1";b.disabled=true;b.setAttribute?.("aria-busy","true");b.textContent=label;
 return ()=>{delete b.dataset.busy;b.disabled=false;b.removeAttribute?.("aria-busy");if(children.length)b.replaceChildren(...children);else b.textContent=text;};
}
async function withBusyButton(b,label,fn){
 if(b.disabled || b.dataset.busy==="1")return;
 const unlock=lockButton(b,label);
 try{return await fn();}catch(error){toast(error.message);}finally{unlock();}
}
function button(text, cls, fn) {
  const n = node("button", cls, text);
  n.type = "button";
  n.addEventListener("click",async e=>{
    if(n.disabled || n.dataset.busy==="1")return;
    const label=/删除|delete/i.test(text)?tr("app.5e8e7af57a"):/同步|sync/i.test(text)?tr("app.4e2238b74e"):/更新|重试|update|retry/i.test(text)?tr("app.a0bacec44f"):/加载|历史|会话|load|history|session/i.test(text)?tr("app.4927a53bcc"):tr("app.d3d21191f3");
    return withBusyButton(n,label,()=>fn(e));
  });
  return n;
}
async function api(path, options = {}) {
  const generation=state.generation;
  const { body, ...rest } = options;
  const readOnly=!rest.method || rest.method==="GET" ||
    (path.startsWith("/api/collaborations/") && path.endsWith("/office/library") && body?.action==="activity");
  const requestScope=JSON.stringify([rest.method || "GET",path.split("?")[0]]);
  const recordedError=state.lastError;
  const deviceID=/^\/api\/(?:devices|threads)\/([^/?]+)/.exec(path)?.[1];
  let response;
  try {
    const fetchOnce=()=>fetch(path, {
        ...rest,
        signal: AbortSignal.timeout(path.endsWith("/messages") || path.endsWith("/sync") || path.endsWith("/resume") || path.startsWith("/api/threads") || path === "/api/login" ? 50000 : 15000),
        headers: {"Content-Type":"application/json","X-CSRF-Token":state.csrf,...rest.headers},
        body:body===undefined ? undefined : JSON.stringify(body),
      });
    response=await fetchOnce();
    if(readOnly && generation===state.generation && [502,503,504].includes(response.status) &&
       response.headers?.get("Content-Type")?.split(";",1)[0]==="text/html"){
      void response.body?.cancel().catch(()=>{});
      response=await fetchOnce();
    }
    if(generation!==state.generation)throw new Error(tr("app.b8b30accec"));
    state.lastHTTPAt = new Date().toISOString();
  } catch(error) {
    if(generation!==state.generation)throw error;
    state.lastError={device_id:deviceID,requestScope,readOnly,stage:"web",code:error.name === "TimeoutError" ? "WEB_REQUEST_TIMEOUT" : "WEB_FETCH_FAILED",message:readOnly ? tr("app.58d9d53b35") : tr("app.ce6a55ed6a"),at:new Date().toISOString()};
    renderDiagnostics();
    throw new Error(state.lastError.message);
  }
  if(response.status===401 && !path.startsWith("/api/login") && generation===state.generation){
    showLogin();
    throw new Error(tr("app.b5183983ef"));
  }
  let data;
  try {
    data = await response.json();
  } catch {
    if(generation!==state.generation)throw new Error(tr("app.b8b30accec"));
    const type=response.headers?.get("Content-Type")?.split(";",1)[0] || tr("app.fb87617984");
    if(!response.ok && type==="text/html" && response.status<500){
      const message=path==="/api/login" && response.status===401?tr("app.f1c5db89c6"):response.status===429?tr("app.59cbddd3a7"):`${tr("app.5ee756fba9")}HTTP ${response.status}）`;
      throw Object.assign(new Error(message),{code:`HTTP_${response.status}`,http:response.status});
    }
    const requestID=response.headers?.get("X-Request-ID") || "";
    const cfRay=response.headers?.get("CF-Ray") || "";
    const message=`${tr("app.9b3b05415f")}HTTP ${response.status}，${type}）${requestID?`，${tr("app.3230997dd5")} ${requestID}`:cfRay?`，${tr("app.273235c451")} ${cfRay}`:""}`;
    state.lastError={device_id:deviceID,requestScope,readOnly,stage:"http_response",code:"INVALID_JSON_RESPONSE",http:response.status,content_type:type,request_id:requestID,cf_ray:cfRay,message,at:state.lastHTTPAt};
    renderDiagnostics();
    throw new Error(message);
  }
  if(generation!==state.generation)throw new Error(tr("app.b8b30accec"));
  if (!response.ok) {
    state.lastError={device_id:deviceID,requestScope,readOnly,stage:data.stage || "server",code:data.code || `HTTP_${response.status}`,http:response.status,request_id:response.headers?.get("X-Request-ID") || "",cf_ray:response.headers?.get("CF-Ray") || "",message:data.error || tr("app.126fbf59cf"),at:state.lastHTTPAt};
    renderDiagnostics();
    throw Object.assign(new Error(`${state.lastError.message}（${state.lastError.code}，HTTP ${response.status}）`),{
      code:state.lastError.code,http:response.status,issues:Array.isArray(data.issues)?data.issues:undefined,
    });
  }
  if(recordedError?.readOnly && state.lastError===recordedError && recordedError.requestScope===requestScope && readOnly){
    state.lastError=null;
    renderDiagnostics();
  }
  return data;
}
const workBuddy = createWorkBuddy({api, tr, copyText});
function showLogin() {
  workBuddy.reset();
  document.querySelector?.("dialog.chart-dialog[open]")?.close();
  collaboration?.reset();
  $("collaboration-open").removeAttribute?.("aria-current");
  setModelPanel(false);setPermissionPanel(false);
  state.fileDrafts.clear();state.approvalResponses.clear();state.activityPanels.clear();
  $("auth-loading").hidden = true;
  state.imageDrafts.clear();state.textDrafts.clear();state.preparingImages.clear();$("image-previews").replaceChildren();
  pendingCLI.clear();
  document.querySelectorAll("dialog.cli-dialog").forEach(dialog=>dialog.close());
  state.accountUsername="";state.positionReady=false;state.restoringPosition=false;state.adminFlight=null;state.adminQueued=false;
  state.isAdmin=false;leaveAdmin();$("admin-open").hidden=true;$("admin-summary").replaceChildren();$("admin-accounts").replaceChildren();$("admin-daily").replaceChildren();$("admin-events").replaceChildren();$("admin-search").value="";
  state.pairingCommands={};
  state.generation++;
  clearTimeout(state.bodyTimer);state.bodyTimer=null;state.bodyVersion++;state.lastBodyAt=0;
  state.source?.close();
  state.source = null;
  state.csrf = "";
  state.selected = null;
  state.devices = [];state.forgottenDevices.clear();
  state.threads = [];state.browsingDevice=null;state.historySynced.clear();state.syncing.clear();$("device-sessions").hidden=true;
  state.approvals = [];
  state.pending.clear();
  state.turns.clear();
  state.modelCatalogs.clear();state.modelDrafts.clear();state.settingsEntries.clear();state.permissionDrafts.clear();state.inflight.clear();state.threadReads.clear();state.threadCache.clear();state.messageLimits.clear();state.historyLoading.clear();state.historyFailures.clear();state.historyProgress.clear();state.webOnline=false;state.lastEventAt=null;
  $("messages").replaceChildren();
  $("approval-list").replaceChildren();
  approvalRenderKeys.delete($("approval-list"));
  $("input").value = "";
  $("welcome").hidden = false;
  $("chat").hidden = true;
  $("current-title").textContent = tr("app.a33db57305");
  $("workspace").hidden = true;
  $("login-view").hidden = false;
  const loginHelp=$("collaboration-login-help");
  loginHelp.textContent=collaborationLoginHelp;
  loginHelp.hidden=!collaborationLoginHelp;
  for (const d of document.querySelectorAll("dialog[open]")) d.close();
}
async function enter(session) {
  const generation = ++state.generation;
  state.historyRange=["7","30","90","all"].includes(session.history_range)?session.history_range:"30";
  state.savingHistoryRange=false;
  state.lastError=null;state.positionReady=false;state.restoringPosition=true;
  state.accountUsername=String(session.username || "").trim().toLowerCase();
  const collaborationEntry=openCollaborationAfterLogin;
  const position=collaborationEntry?{view:"collaboration"}:readPosition();
  openCollaborationAfterLogin=false;
  collaborationLoginHelp="";
  state.csrf = session.csrf_token;
  updateIdentity(session);
  $("group-label").textContent =
    tr("app.045cae804b");
  $("login-view").hidden = true;
  try {
    await refresh({body:false});
    if(state.generation!==generation)return;
    state.positionReady=true;restorePosition(position);
  } catch(error) {
    if(collaborationEntry && state.generation===generation){
      state.positionReady=true;
      void showCollaboration();
    }
    throw error;
  } finally {
    if (state.generation === generation) {
      state.restoringPosition=false;state.positionReady=true;
      $("auth-loading").hidden=true;$("workspace").hidden=false;
      connectEvents();syncOnlineHistory();
      void workBuddy.enter();
    }
  }
}
function connectEvents() {
 const generation=state.generation;
  state.source?.close();
  const source = new EventSource("/api/events");
  state.source = source;
  source.addEventListener("connected", () => {
    if(state.generation!==generation || state.source!==source)return;
    state.lastEventAt=new Date().toISOString();
    setConnection(true);
    scheduleRefresh();
  });
  source.addEventListener("heartbeat",()=>{if(state.generation!==generation || state.source!==source)return;state.lastEventAt=new Date().toISOString();setConnection(true);});
  source.onmessage = (e) => {
    if(state.generation!==generation || state.source!==source)return;
    state.lastEventAt=new Date().toISOString();setConnection(true);
    try {
      const event = JSON.parse(e.data);
      if (event.method === "turn/started")
        state.turns.set(
          `${event.device_id}/${event.thread_id}`,
          event.params.turn.id,
        );
      if (event.method === "turn/completed" && state.turns.get(`${event.device_id}/${event.thread_id}`)===event.params?.turn?.id)
        state.turns.delete(`${event.device_id}/${event.thread_id}`);
      if (
        state.selected &&
        event.thread_id === state.selected.id &&
        event.device_id === state.selected.device_id
      ) {
        const activity = {
          "turn/started": tr("app.aee375ce28"),
          "turn/completed": "",
          "item/started": tr("app.69d0e8e4fd"),
          "item/agentMessage/delta": tr("app.13f41d1066"),
        };
        if (activity[event.method] !== undefined)
          $("activity").textContent = activity[event.method];
      }
      if(event.type==="settings" && state.selected?.id===event.thread_id && state.selected?.device_id===event.device_id)void loadThreadSettings(state.selected,true);
      scheduleRefresh(event);
    } catch {
      toast(tr("app.ef070ce7e5"));
    }
  };
  source.onerror = () => {if(state.generation===generation && state.source===source)setConnection(false);};
}
function setConnection(online) {
 state.webOnline=online;
 renderDiagnostics();
  $("connection-dot").classList.toggle("online", online);
  $("connection-label").textContent = online
    ? tr("app.c4f8e27593")
    : tr("app.360f969c99");
}
function sameThread(a,b){return !!a && !!b && a.id===b.id && a.device_id===b.device_id;}
function threadStamp(t){return JSON.stringify([t?.updated_at,t?.last_synced_at,t?.status,!!t?.external,t?.active_turn_id]);}
function selectedNeedsRead(){
 const t=state.selected;if(!t)return false;
 if(t.draft)return false;
 const latest=state.threads.find(x=>sameThread(x,t));
 return !state.lastBodyAt || t.history_loading || state.bodyVersion!==state.bodyReadVersion ||
   (latest && threadStamp(latest)!==threadStamp(t)) || Date.now()-state.lastBodyAt>=10000 ||
   (t.history_error && Date.now()-state.lastBodyAt>=30000);
}
async function refreshSelectedThread(){
 const selected=state.selected;if(!selected)return;
 const generation=state.generation,version=state.selectionVersion;
 const data=await readThread(selected);
 if(generation===state.generation && version===state.selectionVersion && sameThread(state.selected,selected)){
  state.selected=data;renderChat();
 }
}
function scheduleSelectedRead(){
 if(!state.selected || document.hidden)return;
 if(!state.bodyTimer)state.bodyTimer=setTimeout(()=>{
  state.bodyTimer=null;
  if(state.csrf && state.selected && !document.hidden)refreshSelectedThread().catch(e=>toast(e.message));
 },750);
}
function scheduleRefresh(event){
 if(event?.type==="approvals")collaboration?.refreshChatApprovals(event);
 if(event?.type==="codex" && event.method?.startsWith("item/")){
  if(state.selected?.id===event.thread_id && state.selected?.device_id===event.device_id){state.bodyVersion++;scheduleSelectedRead();}
  return;
 }
 if(event?.thread_id && state.selected?.id===event.thread_id && state.selected?.device_id===event.device_id)state.bodyVersion++;
 if(!state.refreshTimer)state.refreshTimer=setTimeout(()=>{
  state.refreshTimer=null;
  if(!document.hidden)refresh().catch(e=>toast(e.message));
 },1000);
}
async function refresh({body=true}={}) {
  const generation = state.generation, refreshVersion=++state.refreshVersion, selectionVersion=state.selectionVersion;
  const [devices, threads, approvals, session] = await Promise.all([
    api("/api/devices"),
    api("/api/threads"),
    api("/api/approvals"),
    api("/api/session"),
  ]);
  if (generation !== state.generation || refreshVersion!==state.refreshVersion) return;
  updateIdentity(session);
  for(const d of state.devices)if(!devices.some(next=>next.id===d.id))forgetDeviceCache(d.id,true);
  state.devices = devices;
  state.threads = threads;
  state.approvals = approvals;
  collaboration?.syncSessionActivity();
  if(state.browsingDevice && !devices.some(d=>d.id===state.browsingDevice))showOverview();
  renderDevices();
  renderDiagnostics();
  renderThreads();
  for(const d of state.devices)if(!d.online)state.historySynced.delete(d.id);
  syncOnlineHistory();
  if (state.selected && selectionVersion===state.selectionVersion) {
    const selected = state.selected;
    if(!state.devices.some(d=>d.id===selected.device_id)){
      forgetDeviceCache(selected.device_id,true);
      const replacements=state.threads.filter(t=>t.id===selected.id && state.devices.some(d=>d.id===t.device_id));
      if(replacements.length===1){const target=replacements[0];if($("input").value)state.textDrafts.set(`${target.device_id}/${target.id}`,$("input").value);await selectThread(target);return;}
      $("input").value="";showOverview();return;
    }
    if(!body || !selectedNeedsRead()){renderChat();return;}
    const data = await readThread(selected);
    if (
      generation === state.generation && refreshVersion===state.refreshVersion && selectionVersion===state.selectionVersion &&
      state.selected?.id === selected.id &&
      state.selected?.device_id === selected.device_id
    ) {
      state.selected = data;
      renderChat();
    }
  }
}
const cliLabels={claude:"Claude Code",gemini:"Gemini CLI",muse:"Muse Code",qwen:"Qwen3",deepseek:"DeepSeek-R1",glm:"GLM-4"};
const ollamaModels = {qwen:"qwen3:8b", deepseek:"deepseek-r1:8b", glm:"glm4:9b"};

// Retain the same id if a dialog closes or the response is lost. Only a confirmed
// result (including a known rejection) releases this device for the next prompt.
const pendingCLI = new Map();
function openTerminalCLI(device) {
  const dialog = document.createElement("dialog");
  dialog.className = "cli-dialog";
  const form = document.createElement("form");
  const transcript = node("section", "cli-transcript");
  const status = node("p", "fine");
  status.setAttribute("role", "status");
  const input = document.createElement("textarea");
  input.maxLength = 8000;
  input.required = true;
  input.rows = 4;
  input.setAttribute("aria-label", tr("cli.send"));
  const submit = node("button", "primary", tr("cli.send"));
  submit.type = "submit";
  const refresh = button(tr("cli.refresh"), "secondary", () => read());
  const close = button(tr("cli.close"), "secondary", () => dialog.close());
  refresh.type = close.type = "button";
  const actions = node("div", "cli-actions");
  actions.append(refresh, close, submit);
  form.append(node("h2","",cliLabels[device.assistant_cli]+" · "+device.name), transcript, input, status, actions);
  dialog.append(form);
  document.body.append(dialog);
  const endpoint = "/api/devices/" + encodeURIComponent(device.id) + "/cli";
  let timer, latest = 0, busy = false, running = false;
  input.value = pendingCLI.get(device.id)?.prompt || "";
  function sync() {
    const pending = pendingCLI.has(device.id);
    input.readOnly = pending;
    submit.disabled = busy || running;
    submit.textContent = tr(pending ? "browse.cli.retry" : "cli.send");
  }
  async function read() {
    clearTimeout(timer);
    const ticket = ++latest;
    refresh.disabled = true;
    try {
      const rows = await api(endpoint) || [];
      if (!dialog.open || latest !== ticket) return;
      const atEnd = transcript.scrollHeight - transcript.scrollTop <= transcript.clientHeight + 24;
      const pending = pendingCLI.get(device.id);
      if (pending && rows.some(r => r.id === pending.id)) {
        pendingCLI.delete(device.id);
        input.value = "";
      }
      const fragment = document.createDocumentFragment();
      for (const row of [...rows].reverse()) {
        const card = node("article", "cli-" + row.state);
        card.append(node("strong","",row.prompt),node("p","",row.text || tr("cli."+row.state)));
        fragment.append(card);
      }
      transcript.replaceChildren(fragment);
      if (atEnd) transcript.scrollTop = transcript.scrollHeight;
      running = rows.some(r => r.state === "running");
      status.textContent = pendingCLI.has(device.id) ? tr("browse.cli.unknown") : running ? tr("browse.cli.wait") : "";
      if (running) timer = setTimeout(read, 1500);
    } catch (error) {
      if (!dialog.open || latest !== ticket) return;
      status.textContent = error.message;
      if (running) timer = setTimeout(read, 4000);
    } finally {
      if (latest === ticket) { refresh.disabled = false; sync(); }
    }
  }
  dialog.addEventListener("close", () => { ++latest; clearTimeout(timer); dialog.remove(); }, {once:true});
  form.onsubmit = async event => {
    event.preventDefault();
    const prompt = input.value.trim();
    if (!prompt || busy || running || submit.disabled) return;
    if (new TextEncoder().encode(prompt).length > 8000) { status.textContent = tr("browse.cli.long"); return; }
    const request = pendingCLI.get(device.id) || {id: requestID(), prompt};
    pendingCLI.set(device.id, request);
    ++latest;
    clearTimeout(timer);
    busy = refresh.disabled = true;
    sync();
    let failure = "";
    try {
      await api(endpoint, {method:"POST", body:request});
      if (pendingCLI.get(device.id) === request) pendingCLI.delete(device.id);
      input.value = "";
    } catch (error) {
      if ([400,403,404,409].includes(error.http) && pendingCLI.get(device.id) === request) {
        pendingCLI.delete(device.id);
      }
      failure = error.message;
    } finally {
      if (dialog.open) {
        await read();
        busy = false;
        sync();
        if (failure && input.value) status.textContent = [failure, status.textContent].filter(Boolean).join(" · ");
      }
    }
  };
  dialog.showModal();
  submit.disabled = true;
  void read();
}

function renderDevices() {
  const list = $("device-list");
  list.replaceChildren();
  const grid = $("device-grid");
  grid.replaceChildren();
  $("online-count").textContent = state.devices.filter((d) => d.online).length;
  if (!state.devices.length)
    list.append(
      node("p", "empty-note", tr("app.f9a677a8db")),
    );
  for (const d of state.devices) {
    const client = clientFor(d);
    const row = button("", `device-row ${d.online ? "online" : ""}`, () => openDeviceThreads(d.id));
    row.dataset.deviceId=d.id;
    row.append(
      node("span", "device-icon", "▣"),
      node("span", "device-label", d.name),
      node("i", "status-dot"),
    );
    list.append(row);
    const card = node("article", `device-card ${d.online ? "" : "offline"}`);
    const top = node("div", "card-top");
    top.append(
      node("span", "card-icon", "▣"),
      node(
        "span",
        `status-pill ${d.online ? "" : "offline"}`,
        d.online ? tr("app.c33949d659") : tr("app.d8af62c1c1"),
      ),
    );
    const info = node("div");
    const deviceHeading=node("h3");const deviceName=button(d.name,"device-name",()=>openRenameDevice(d));deviceName.title=tr("app.8447df977e");deviceHeading.append(deviceName);
    info.append(
      deviceHeading,
      node("p", "", d.projects[0]?.path || tr("app.532841af6d")),
    );
    const actions = node("div", "card-actions");
    if (d.assistant_cli) actions.append(button(cliLabels[d.assistant_cli],"primary",()=>openTerminalCLI(d)));
    if (!client.clientManaged) actions.append(node("span", "", `${d.projects.length} ${tr("app.5e7e88508a")}`));
    const start = button(d.online ? tr("app.10663bb415") : tr("app.1c85e906ec"), "", () =>
      openDeviceThreads(d.id),
    );
    start.disabled = false;
    if (client.clientManaged) {
      const check = button(tr("app.802a407c77"), "", () => refresh({body:false}));
      actions.append(start,check,button(tr("app.af5b2e9ccd"), "delete-device",()=>openDeleteDevice(d.id)));
    } else {
      actions.append(start,button(tr("app.75793291b7"), "",()=>openRecovery(d.id)),button(tr("app.dccf9b8e21"), "delete-device",()=>openDeleteDevice(d.id)));
    }
    card.append(top, info, actions);
    grid.append(card);
  }
  const add = button("", "add-card", openDeviceDialog);
  add.append(
    node("span", "", "＋"),
    node("strong", "", tr("app.3bdb123606")),
    node("small", "", tr("app.71dd48ec69")),
  );
  grid.append(add);
  renderDeviceSelection();renderDeviceSessions();renderRecoveryState();
}
function currentDevice(){
 const id=state.selected?.device_id || state.browsingDevice;
 return state.devices.find(d=>d.id===id);
}
function renderDeviceSelection(){
 const selected=currentDevice();
 for(const row of $("device-list").children){
  if(!row.dataset.deviceId)continue;
  const active=row.dataset.deviceId===selected?.id;
  row.classList.toggle("active",active);
  row.dataset.selected=String(active);
  row.setAttribute?.("aria-pressed",String(active));
  const device=state.devices.find(d=>d.id===row.dataset.deviceId);
  row.title=`${device?.name || tr("app.e2a76ef1f1")}${active?tr("app.39d118a4ce"):tr("app.2da3b50b84")}`;
 }
}
function renderThreads() {
  const list = $("thread-list"),device=currentDevice();
  const threads=device?state.threads.filter(t=>t.device_id===device.id):state.threads;
  list.replaceChildren();
  $("thread-count").textContent = threads.length;
  $("thread-scope").textContent=device?`${tr("app.c3e500f7a2")} · ${device.name}`:tr("app.9de20db9d6");
  $("thread-scope").title=device?.name || tr("app.ea266b6f6e");
  list.setAttribute?.("aria-label",device?`${device.name}${tr("app.62d53836f8")}`:tr("app.2d0579f0ee"));
  renderDeviceSelection();
  if (!threads.length)
    list.append(node("p", "empty-note", device?tr("app.f3f8f26f5a"):tr("app.f2d391c8ce")));
  for (const t of threads) {
    const active =
      state.selected?.id === t.id && state.selected?.device_id === t.device_id;
    const b = button("", `thread-button ${active ? "active" : ""}`, () =>
      selectThread(t),
    );
    const title=node("span","thread-title");title.append(threadIndicator(t),node("span","",t.title));
    b.append(
      title,
      node(
        "small",
        "",
        `${state.devices.find((d) => d.id === t.device_id)?.name || tr("app.0b7c494a2d")} · ${statusText(t.status)}`,
      ),
    );
    const row=node("div","thread-entry");row.append(b);
    if(clientFor(t).canDeleteThread)row.append(button("×","thread-delete",()=>openDeleteThread(t)));
    list.append(row);
  }
  renderDeviceSessions();
}
const statusText = (s) =>
  ({
    idle: tr("app.1a474c3207"), history:tr("app.123288d83f"), external_running:tr("app.159464ef92"),
    running: tr("app.5026a63b58"),
    submitting: tr("app.2d88d503d0"),
    approval: tr("app.d2f8459c7b"),
    unknown: tr("app.17642e5aa3"),
    failed: tr("app.9344597efd"),
    interrupted: tr("app.f006455e3b"),
  })[s] || s;
async function selectThread(t) {
  leaveCollaboration();
  saveCurrentDraft();leaveAdmin();
  const generation = state.generation, selectionVersion=++state.selectionVersion;
  clearTimeout(state.bodyTimer);state.bodyTimer=null;state.bodyVersion++;state.lastBodyAt=0;
  setModelPanel(false);setPermissionPanel(false);
 const previous=state.selected,key=`${t.device_id}/${t.id}`,cached=state.threadCache.get(key);
  savePosition(t.draft?{view:"device",device:t.device_id}:{view:"chat",device:t.device_id,thread:t.id});
  state.selected={...cached,...t,messages:t.messages || cached?.messages || (previous?.id===t.id && previous?.device_id===t.device_id ? previous.messages : []) || [],revision:cached?.revision};
  $("input").value=state.textDrafts.get(key) || "";renderImagePreviews();renderChat();
  state.browsingDevice=null;$("device-sessions").hidden=true;$("welcome").hidden=true;$("chat").hidden=false;
  renderThreads();
  void loadModelCatalog(t.device_id);void loadThreadSettings(t);
  if(t.draft){$("sidebar").classList.remove("open");$("input").focus();return;}
  try {
    const thread = await readThread(t,false,"open");
    if (generation !== state.generation || selectionVersion!==state.selectionVersion) return;
    state.selected = thread;state.browsingDevice=null;$("device-sessions").hidden=true;
    $("welcome").hidden = true;
    $("chat").hidden = false;
    $("sidebar").classList.remove("open");
    renderThreads();
    renderChat();
    $("input").focus();
  } catch (e) {
    toast(e.message);
  }
}
function rememberThread(key,thread) {
  if(thread.execution_settings && !state.settingsEntries.get(`${thread.device_id}/${thread.id}`)?.data)observeThreadSettings(thread,thread.execution_settings);
  state.threadCache.delete(key);state.threadCache.set(key,thread);
  let bytes=0;for(const value of state.threadCache.values())bytes+=JSON.stringify(value).length*2;
  while(state.threadCache.size>8 || bytes>12*1024*1024){
    const oldest=state.threadCache.keys().next().value,entry=state.threadCache.get(oldest);
    bytes-=JSON.stringify(entry).length*2;state.threadCache.delete(oldest);
  }
}
function mergeThreadDelta(cached,data) {
 if(!data.delta)return data;
 if(!cached || cached.revision!==data.base_revision)throw new Error(tr("app.02ad327e1a"));
 const items=new Map((cached.messages || []).map(m=>[`${m.turn_id || ""}/${m.id}`,m]));
 for(const key of data.removed || [])items.delete(key);
 for(const m of data.messages || [])items.set(`${m.turn_id || ""}/${m.id}`,m);
 return {...data,delta:false,messages:(data.order || []).map(key=>items.get(key)).filter(Boolean)};
}
async function readThread(t,force=false,intent="sync") {
  if(t.draft || (clientFor(t).clientManaged && !currentDeviceCanRead(t.device_id)))return state.threadCache.get(`${t.device_id}/${t.id}`) || t;
  const key=`${t.device_id}/${t.id}`,generation=state.generation,bodyVersion=state.bodyVersion;
  if(state.threadReads.has(key))return state.threadReads.get(key);
  const previous=state.historyProgress.get(key);
  const progress={phase:"request",intent,checkedAt:previous?.checkedAt,startedAt:previous?.phase==="pc"?previous.startedAt:Date.now()};
  state.historyProgress.delete(key);state.historyProgress.set(key,progress);
  while(state.historyProgress.size>16)state.historyProgress.delete(state.historyProgress.keys().next().value);
  state.historyLoading.add(key);
  const quietRead=intent==="sync" && !!(t.messages?.length || t.revision);
  if(sameThread(state.selected,t)){if(quietRead)renderThreadSync();else renderChat();}
  const promise=(async()=>{
    let readSucceeded=false;
    try {
      const cached=state.threadCache.get(key),limit=state.messageLimits.get(key) || 60;
      const base=`/api/threads/${t.device_id}/${t.id}?limit=${limit}${force?"&refresh=1":""}`;
      const data=await clientFor(t).readThread(t,{base,cached,limit});
      if(generation===state.generation && !state.forgottenDevices.has(t.device_id)){
        rememberThread(key,data);state.historyFailures.delete(key);
        progress.phase=data.history_error?"error":data.history_loading?"pc":"ready";progress.checkedAt=Date.now();
      }
      if(generation===state.generation && sameThread(state.selected,t)){state.lastBodyAt=Date.now();state.bodyReadVersion=bodyVersion;}
      if(generation===state.generation){
        if(data.history_error)state.lastError={...data.history_error,at:data.history_error.at,device_id:t.device_id,thread_key:key};
        else if(state.lastError?.stage==="pc_history" && state.lastError.thread_key===key)state.lastError=null;
      }
      readSucceeded=true;
      return data;
    } catch(e) {
      if(generation===state.generation && !state.forgottenDevices.has(t.device_id)){state.historyFailures.set(key,e.message);progress.phase="error";}
      throw e;
    } finally {
      if(generation===state.generation){state.threadReads.delete(key);state.historyLoading.delete(key);if(quietRead && readSucceeded)renderThreadSync();else renderChat();if(readSucceeded && sameThread(state.selected,t) && state.bodyReadVersion!==state.bodyVersion)scheduleSelectedRead();}
    }
  })();
  state.threadReads.set(key,promise);
  return promise;
}
function threadSyncView(t){
 const key=`${t.device_id}/${t.id}`,progress=state.historyProgress.get(key),request=state.historyLoading.has(key);
 const device=state.devices.find(d=>d.id===t.device_id),count=t.messages?.length || 0;
 const error=state.historyFailures.get(key) || t.history_error?.message;
 const waiting=request || progress?.phase==="pc" || t.history_loading;
 const seconds=waiting && progress?.startedAt?Math.max(0,Math.floor((Date.now()-progress.startedAt)/1000)):0;
  if(request && error && progress?.intent==="sync" && (count || t.revision))return {phase:"error",busy:false,title:tr("app.ee5d3f4c57"),detail:tr("app.3f8cca5c6d")};
 if(request){
  const title=progress?.intent==="earlier"?tr("app.88c4415a4f"):progress?.phase==="pc" || t.history_loading?tr("app.6690c5c056"):count?tr("app.313834548a"):tr("app.b5fd355f13");
  return {phase:"request",busy:true,title,seconds,detail:seconds>=15?tr("app.f6c5b22f57"):count?`${tr("app.326fee0b90")} ${count} ${tr("app.0a23535f0b")}`:tr("app.3cb6d2bfa0")};
 }
 if(error)return {phase:"error",busy:false,title:tr("app.ee5d3f4c57"),detail:count?tr("app.46f3b38382"):tr("app.4a62a65be5")};
 if(device && !device.online)return {phase:"offline",busy:false,title:tr("app.c4b620086e"),detail:count?`${tr("app.774309b6c2")} ${count} ${tr("app.b20426af86")}`:tr("app.0c74a150cc")};
 if(waiting)return {phase:"pc",busy:true,title:tr("app.6690c5c056"),seconds,detail:seconds>=15?tr("app.6db4d475bd"):count?`${tr("app.326fee0b90")} ${count} ${tr("app.adcb4c6049")}`:tr("app.e248c0bfba")};
 const checked=progress?.checkedAt;
 const loaded=count?`${tr("app.326fee0b90")} ${count}${t.message_count>count?` / ${t.message_count}`:""} ${tr("app.3b5110664a")}`:tr("app.9719c95ded");
 if(checked || validTime(t.last_synced_at))return {phase:"ready",busy:false,title:tr("app.b55577c25f"),detail:loaded};
 return {phase:"pending",busy:false,title:tr("app.7dc5d58970"),detail:count?`${tr("app.326fee0b90")} ${count} ${tr("app.c95c7c3926")}`:tr("app.8e2278ce66")};
}
function renderThreadSync(){
 const t=state.selected;if(!t)return;
 const device=state.devices.find(d=>d.id===t.device_id);
 const range=$("thread-history-days");
 range.value=state.historyRange;
 range.hidden=false;
 range.disabled=state.savingHistoryRange || state.syncing.has(t.device_id);
 const view=threadSyncView(t),bar=$("thread-sync"),progress=state.historyProgress.get(`${t.device_id}/${t.id}`);
 const cached=!!(t.messages?.length || t.revision),routine=progress?.intent==="sync" && cached;
 const quiet=view.busy && routine && view.seconds<15;
 const slow=view.busy && cached && view.seconds>=15;
 const phase=quiet?"ready":slow?"waiting":view.phase;
 const label=quiet?(progress?.checkedAt || validTime(t.last_synced_at)?tr("app.04062edb58"):tr("app.6bdcbfd2f6")):
   slow?tr("app.b2630915c5"):({ready:tr("app.04062edb58"),pending:tr("app.e09cbaccf1"),error:tr("app.336e8460fd"),offline:tr("app.9ba052493d"),pc:tr("app.bb429d0227")})[view.phase] ||
   (progress?.intent==="earlier"?tr("app.c3266e411e"):tr("app.d04fcbda73"));
 // Routine checks keep one quiet label. Only longer waits show coarse elapsed
 // time; details and timestamps remain available in the native hover tooltip.
 const elapsed=view.busy && !quiet && view.seconds>=15?`${Math.floor(view.seconds/5)*5} ${tr("app.9dcdc2b289")}`:"";
 const setText=(id,text)=>{const element=$(id);if(element.textContent!==text)element.textContent=text;};
 if(bar.dataset.phase!==phase)bar.dataset.phase=phase;
 const detail=`${view.title}。${view.detail}${elapsed?` ${tr("app.58ec6db769")} ${elapsed}。`:""}`;
 if(bar.title!==detail)bar.title=detail;
 bar.setAttribute?.("aria-live",view.phase==="ready" || quiet?"off":"polite");
 setText("thread-sync-title",label);setText("thread-sync-detail",view.detail);setText("thread-sync-elapsed",elapsed);
 const indicator=$("thread-sync-indicator"),indicatorClass=`sync-indicator${view.busy && !quiet && !cached?" is-spinning":""}`;
 if(indicator.className!==indicatorClass)indicator.className=indicatorClass;
 $("messages").ariaBusy=String(view.busy && !cached);
}
function renderChat() {
  const t = state.selected;
  if (!t) return;

  const d = state.devices.find((d) => d.id === t.device_id);
  const client=clientFor(t),p=deviceProjects(d).find(p=>p.id===t.project_id);
  skillTarget($("input"),client.clientManaged || !d?.online ? "" : t.device_id,t.project_id,t.id);
  $("input").title = client.clientManaged ? "" : tr("skills.hint");
  $("input").placeholder=`${tr("app.74642897fa")} ${client.name} ${tr("app.45d6894bcc")}`;
  const projectName=p?.name || (t.project_id?tr("app.79f326be44"):tr("app.335f6e2bca"));
  $("delete-current-thread").hidden=!client.canDeleteThread;
  $("current-title").textContent = t.title;
  $("chat-title").textContent = t.title;
  $("chat-device").textContent =
    `${d?.name || tr("app.0b7c494a2d")} / ${projectName}`;
  $("execution-target").textContent =
    `▣ ${d?.name || tr("app.e2a76ef1f1")} · ${projectName}`;
  $("chat-status").textContent = statusText(t.status);
  const list = $("messages");
  const nearBottom =
    list.scrollHeight - list.scrollTop - list.clientHeight < 100;
  const existingImages=new Map([...list.querySelectorAll("img[data-image-id]")].map(n=>[n.dataset.imageId,n]));
  const existingAttachments=new Map([...list.querySelectorAll("[data-file-id]")].map(n=>[n.dataset.fileId,n]));
  const expanded=new Set([...list.querySelectorAll("details[open][data-request]")].map(n=>n.dataset.request));
  const openCommands=new Set([...list.querySelectorAll("details.command-group[open]")].map(detail=>detail.dataset.group));
  list.replaceChildren();
  const readKey=`${t.device_id}/${t.id}`,loading=state.historyLoading.has(readKey),historyError=state.historyFailures.get(readKey) || (t.history_error ? `${t.history_error.message}（${t.history_error.code}${t.history_error.rpc_code ? ` / RPC ${t.history_error.rpc_code}` : ""}，${clockTime(t.history_error.at)}）` : "");
  if(t.has_more){const more=button(loading?tr("app.4927a53bcc"):`${tr("app.ae62977ee8")} ${t.messages?.length || 0} / ${t.message_count}）`,"secondary load-earlier",loadEarlierMessages);more.disabled=loading;list.append(more);}
  if((loading || t.history_loading) && !t.messages?.length)list.append(node("p","empty-note",tr("app.c8f7635fd2")));
  if(historyError && !loading){
    const failure=node("div","empty-note");failure.append(node("p","",`${t.messages?.length ? tr("app.1496925674") : tr("app.f7f42c6026")}${historyError}`),button(tr("app.1133d6759e"),"secondary",()=>refreshCurrentHistory()));list.append(failure);
  }
  if (!t.messages?.length && !loading && !t.history_loading && !historyError)
    list.append(
      node(
        "p",
        "empty-note",
        t.external ? (validTime(t.last_synced_at) ? tr("app.99ef51287f") : tr("app.68a4323df6")) : tr("app.fd5fdc5b80"),
      ),
    );
  let commandGroup=null;
  for (const m of t.messages || []) {
    const item = node(m.role==="tool"?"details":"article", `message ${m.role}`);
    if(m.role==="tool"){
      if(!commandGroup){const detail=node("details","command-group");detail.dataset.group=m.id;detail.open=openCommands.has(m.id);const summary=node("summary");detail.append(summary);list.append(detail);commandGroup={detail,summary,count:0};}
      commandGroup.count++;commandGroup.summary.textContent=`${tr("app.83f1ce35a5")} ${commandGroup.count} ${tr("app.4bd4e2f817")}`;
      item.append(node("summary","",m.text.slice(0,120)),node("pre","command-detail",m.text));commandGroup.detail.append(item);continue;
    }
    commandGroup=null;
    const label = node(
      "div",
      "message-label",
      { user: tr("app.a0c7716669"), assistant: client.name, tool: tr("app.17337902d6"), system: tr("app.4f22566788") }[
        m.role
      ] || m.role,
    );
    label.append(node("span", "", m.role === "assistant" ? "ON YOUR PC" : ""));
    item.append(label, node("div", "message-body", m.text));
    if(m.attachments?.length)renderFileAttachments(item,t,m.attachments,existingAttachments,m.role==="assistant");
    if(m.images?.length){const gallery=node("div","message-images");for(const image of m.images){
      if(!/^[a-f0-9]{64}$/.test(image.id || "")){gallery.append(node("p","fine",tr("app.9a8c83655d")));continue;}
      const identity=`${t.device_id}/${t.id}/${image.id}`,url=`/api/threads/${encodeURIComponent(t.device_id)}/${encodeURIComponent(t.id)}/images/${image.id}`;
      const link=node("a");link.href=url;link.target="_blank";link.rel="noopener noreferrer";
      let img=existingImages.get(identity);if(!img){img=node("img");img.dataset.imageId=identity;img.alt=image.name || tr("app.e726494e49");img.loading="lazy";img.decoding="async";img.src=url;img.addEventListener("error",()=>{img.alt=tr("app.13f64f7bba");});}link.append(img);gallery.append(link);
    }item.append(gallery);}

    const timestamp=client.messageTime?.(t,m);
    if(validTime(timestamp)){
      const meta=node("div","message-meta"),time=node("time","",`${tr("app.fe79d1cae1")} ${clockTime(timestamp)}`);
      time.dateTime=new Date(timestamp).toISOString();meta.append(time);item.append(meta);
    }
    const delivery=(t.deliveries || []).find(r=>r.request_id===m.id);
    if(delivery){const detail=node("details","delivery");detail.dataset.request=delivery.request_id;detail.open=expanded.has(delivery.request_id);detail.append(node("summary","",deliverySummary(delivery)));const lines=node("div","delivery-grid");for(const [label,value] of deliveryRows(delivery))lines.append(node("span","",label),node("span","",value));detail.append(lines);item.append(detail);}

    list.append(item);

  }
  if (nearBottom) list.scrollTop = list.scrollHeight;
  const key=`${t.device_id}/${t.id}`;
  if(t.active_turn_id)state.turns.set(key,t.active_turn_id);
  else if(["idle","failed","interrupted"].includes(t.status))state.turns.delete(key);
  const busy = state.preparingImages.has(key) || state.inflight.has(key) || ["submitting","unknown"].includes(t.status);
  $("send").disabled = busy || !canUseDevice(d) || !!state.settingsEntries.get(key)?.pending;
  const retry=attachmentRetry(t,key);
  $("send").textContent=state.preparingImages.has(key)?tr("app.8cda3a4158"):state.inflight.has(key)?tr("app.364970d816"):retry?tr("app.3eeba6b2be"):tr("app.154b503a9b");
  $("send").title=["running","approval","external_running"].includes(t.status)?tr("app.1a8c21157c"):t.external?tr("app.b67ee0ad0b"):tr("app.a6c493a8c6");
  $("input").disabled = retry;
  $("attach-file").disabled = state.inflight.has(key) || retry;
  $("interrupt").hidden =
    !["running", "approval"].includes(t.status) ||
    !state.turns.has(`${t.device_id}/${t.id}`);
  if (!d?.online)
    $("activity").textContent = d ? tr("app.856bd1f6b1") : tr("app.00af4a85ae");
  else if (t.status === "unknown")
    $("activity").textContent =
      tr("app.4ee90a3040");
  else if (["idle","history","external_running"].includes(t.status)) $("activity").textContent = "";
  renderModelControls();
  renderThreadSync();
  renderApprovals();
  renderDiagnostics();
}
function renderApprovals() {
  const list = $("approval-list");
  const t = state.selected;
  return clientFor(t).renderApprovals(t,list);
}
function matchesApproval(t,approval){
  return approval.thread_id===t.id && approval.device_id===t.device_id;
}
async function readCollaborationThread(target){
  const threadTarget={...target,draft:false};
  if(clientFor(target).clientManaged)return readThread(threadTarget);
  const [thread,approvals]=await Promise.all([readThread(threadTarget),api("/api/approvals")]);
  return {...thread,codexApprovals:approvals.filter(approval=>matchesApproval(target,approval))};
}
function renderCollaborationApprovals(thread,list,options){
  if(thread)return clientFor(thread).renderApprovals(thread,list,options);
  if(!approvalRenderKeys.has(list))return;
  approvalRenderKeys.delete(list);
  list.replaceChildren();
}
function renderCodexApprovals(t,list,{canRespond=true,isCurrent=()=>true,onUpdate}={}){
  const approvals=(t.codexApprovals || state.approvals)
    .filter(a=>matchesApproval(t,a) && state.approvalResponses.get(approvalResponseKey(t,a))?.status!=="sent")
    .sort((a,b)=>a.id.localeCompare(b.id));
  const renderKey=JSON.stringify([t.device_id,t.id,canRespond,approvals]);
  if(approvalRenderKeys.get(list)===renderKey)return;
  approvalRenderKeys.set(list,renderKey);
  list.replaceChildren();
  for (const a of approvals) {
    const card = node("section", "approval-card");
    const isQuestion = a.method === "item/tool/requestUserInput";
    card.append(
      node("h3", "", isQuestion ? tr("app.7aa7dadab4") : tr("app.2aaebfe3da")),
    );
    if (isQuestion) {
      const inputs = [];
      for (const q of a.params.questions || []) {
        const label = node("label", "", q.question);
        let input;
        if (q.options?.length) {
          input = node("select");
          for (const option of q.options) {
            const o = node("option", "", option.label);
            o.value = option.label;
            input.append(o);
          }
        } else input = node("input");
        if (q.isSecret) input.type = "password";
        label.append(input);
        card.append(label);
        inputs.push([q.id, input]);
      }
      card.append(
        button(tr("app.0c1762dddc"), "primary", async () => {
          const answers = Object.fromEntries(
            inputs.map(([id, input]) => [id, { answers: [input.value] }]),
          );
          if(!canRespond || !isCurrent())return;
          const missing=inputs.find(([, input])=>!input.value.trim());
          if(missing){toast(tr("app.0b9aa491c2"));missing[1].focus();return;}
          await answer(t, a, { answers }, onUpdate);
        }),
      );
    } else {
      card.append(
        node(
          "pre",
          "",
          a.params.command ||
            a.params.reason ||
            JSON.stringify(a.params, null, 2),
        ),
      );
      card.append(
        button(tr("app.f9881e36e9"), "primary", () => canRespond && isCurrent() && answer(t, a, { decision: "accept" }, onUpdate)),
        button(tr("app.136de7a8c4"), "secondary", () => canRespond && isCurrent() && answer(t, a, { decision: "decline" }, onUpdate)),
      );
    }
    for(const control of card.querySelectorAll?.("button, input, select") || [])control.disabled=!canRespond;
    list.append(card);
  }
}
function approvalResponseKey(t,entry){return `${t.device_id}/${t.id}/${entry.id}`;}
async function answer(t, a, body, onUpdate) {
  const key=approvalResponseKey(t,a),generation=state.generation;
  if(state.approvalResponses.has(key))return;
  state.approvalResponses.set(key,{status:"sending"});
  try {
    await clientFor(t).respondApproval(t,a,body);
    if(generation!==state.generation)return;
    state.approvalResponses.set(key,{status:"sent"});
  } catch (e) {
    if(generation!==state.generation)return;
    if(e.http===404)state.approvalResponses.set(key,{status:"sent"});
    else {state.approvalResponses.delete(key);toast(e.message);}
  }
  if(sameThread(state.selected,t))renderApprovals();
  if(onUpdate)onUpdate(true);
  else await refresh().catch(e=>toast(e.message));
}
const bindingLabels = {
 bind_opened:tr("app.abe5cf19fe"), bind_generated:tr("app.4adcbcb10c"), bind_create_failed:tr("app.9a11dec149"),
 bind_copy_windows:tr("app.10f541e76d"), bind_copy_shell:tr("app.0d2203ea7c"), bind_copy_failed:tr("app.753d8bb0da"),
 bind_cli_missing:tr("binding.cliMissing"), bind_cli_version_failed:tr("binding.cliVersionFailed"),
 bind_ollama_unavailable:tr("binding.ollamaUnavailable"), bind_model_check_failed:tr("binding.modelFailed"), bind_assistant_ready:tr("binding.assistantReady"),
 bind_windows_started:tr("app.10558815c8"), bind_shell_started:tr("app.c809063b0f"), bind_bundle_failed:tr("app.c34735b1dc"),
 bind_setup_started:tr("app.cf60476ebe"), bind_setup_failed:tr("app.6813a95d6d"), bind_codex_found:tr("app.4a3288b314"),
 bind_shell_failed:tr("app.6b6607435d"), bind_registered:tr("app.8ab069fda9"), bind_handshake_failed:tr("app.c32fd6fba8"),
 bind_initialize_failed:tr("app.756784785a"), bind_online:tr("app.49a458e207")
};
function reportBinding(stage) {
  void fetch("/api/binding-stage/"+stage,{method:"POST",headers:{"X-CSRF-Token":state.csrf}}).catch(()=>{});
}
function showHelperExport() {
  const file = "connect-" + $("binding-os").value;
  $("binding-export").textContent = "docker cp agentteam:/opt/connect/" + file + " .\ndocker cp agentteam:/data/connect-root.pem .";
}
$("binding-os").addEventListener("change", showHelperExport);
async function loadBindingMethod() {
  const output = $("binding-method");
  const guide = $("binding-helper");
  output.textContent = tr("binding.loading");
  $("device-submit").disabled = false;
  guide.open = false;
  showHelperExport();
  try {
    const data = await api("/api/device-binding");
    const method = data.method === "loopback" && !["localhost","127.0.0.1","[::1]"].includes(window.location.hostname) ? "remoteLoopback" : data.method;
    output.textContent = tr("binding." + method) + " " + data.endpoint;
    guide.open = method === "helper" || method === "remoteLoopback";
    $("device-submit").disabled = method === "helper";
  } catch {
    output.textContent = tr("binding.unavailable");
  }
}
function updateAssistantHelp() {
  const provider = $("device-form").elements.assistant_cli.value;
  const assistant = cliLabels[provider] || "Codex";
  const model = ollamaModels[provider];
  const help = $("cli-setup-help");
  if (model) {
    help.textContent = tr("cli.ollamaHelp").replace("{assistant}", assistant) + " ";
    help.append(node("code", "", "ollama pull " + model));
  } else {
    help.textContent = provider ? tr("cli.vendorHelp").replace("{assistant}", assistant) : tr("cli.help");
  }
  $("cli-run-help").textContent = tr("page.d87fcf13d2").replace("{assistant}", assistant);
}
$("device-form").addEventListener("change", e => {
  if (e.target.name === "assistant_cli") updateAssistantHelp();
});
function openDeviceDialog() {
  loadBindingMethod();
  reportBinding("bind_opened");
  $("device-form").hidden = false;
  $("pairing").hidden = true;
  $("device-form").reset();
  $("device-advanced").open = false;
  $("device-form-error").hidden = true;
  updateAssistantHelp();
  $("device-dialog").showModal();
}
function shellQuote(value) {
  return `'${value.replaceAll("'", "'\\''")}'`;
}
function psQuote(value) {
  return `'${value.replaceAll("'", "''")}'`;
}
function openThreadDialog(preferred) {
  const online = state.devices.filter(canUseDevice);
  if (!online.length) {
    toast(tr("app.51307eafd3"));
    return;
  }
  const select = $("target-device");
  select.replaceChildren();
  for (const d of online) {
    const option = node("option", "", d.name);
    option.value = d.id;
    select.append(option);
  }
  select.value = online.some(d=>d.id===preferred)?preferred:online[0].id;
  renderProjects();
  $("thread-dialog").showModal();
}
function renderProjects() {
  const d = state.devices.find((d) => d.id === $("target-device").value);
  const select=$("target-project");
  fillProjectSelect(select,d,"");
}
$("login-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const b = e.submitter || $("login-submit");
  if(b.disabled)return;
  const unlock=lockButton(b,tr("app.3f06ed8f8c"));
  try {
    const username=$("username").value.trim().toLowerCase(),password=$("password").value;
    const remember=$("remember-password").checked,autoLogin=$("auto-login").checked;
    const session = await api(b.id==="register-submit"?"/api/register":"/api/login", {
      method: "POST",
      body: {username,password,auto_login:autoLogin},
    });
    saveLoginPreferences(username,remember,autoLogin);
    if(remember)saveBrowserPassword(username,password).catch(()=>toast(tr("app.7d684260af")));
    $("password").value="";
    await enter(session);
  } catch (err) {
    toast(err.message);
  } finally {
    $("password").value="";
    unlock();
  }
});
function saveLoginPreferences(username,remember,autoLogin){
 try{localStorage.setItem("agentteam.login",JSON.stringify({username,remember_password:remember,auto_login:autoLogin}));}catch{}
}
function restoreLoginPreferences(){
 try{const saved=JSON.parse(localStorage.getItem("agentteam.login") || "{}");
  if(typeof saved.username==="string")$("username").value=saved.username;
  $("remember-password").checked=saved.remember_password===true;$("auto-login").checked=saved.auto_login===true;
 }catch{}
}
async function saveBrowserPassword(username,password){
 if(window.PasswordCredential && navigator.credentials?.store){
  await navigator.credentials.store(new window.PasswordCredential({id:username,password,name:username}));
 }else{toast(tr("app.3ba53dba7a"));}
}
restoreLoginPreferences();
$("logout").addEventListener("click",()=>withBusyButton($("logout"),tr("app.4803e2da08"),async()=>{
 await api("/api/logout",{method:"POST",body:{}});clearPosition();showLogin();
}));
for (const id of ["add-device", "welcome-add"])
  $(id).addEventListener("click", openDeviceDialog);
$("new-thread").addEventListener("click", () => state.browsingDevice?createDeviceThread():openThreadDialog());
$("menu").addEventListener("click", () =>
  $("sidebar").classList.toggle("open"),
);
const sidebarPreference = "agentteam.sidebarCollapsed";
const sidebarToggle = $("sidebar-toggle");
function setSidebarCollapsed(collapsed) {
  $("workspace").classList.toggle("sidebar-collapsed", collapsed);
  const label = collapsed ? tr("app.658ff1eade") : tr("app.bb0b6e36b3");
  sidebarToggle.setAttribute?.("aria-expanded", String(!collapsed));
  sidebarToggle.setAttribute?.("aria-label", label);
  sidebarToggle.title = label;
}
try {
  setSidebarCollapsed(localStorage.getItem(sidebarPreference) === "1");
} catch {}
sidebarToggle.addEventListener("click", () => {
  const collapsed = !$("workspace").classList.contains("sidebar-collapsed");
  setSidebarCollapsed(collapsed);
  try {
    localStorage.setItem(sidebarPreference, collapsed ? "1" : "0");
  } catch {}
});
document
  .querySelectorAll(".close-dialog")
  .forEach((b) =>
    b.addEventListener("click", () => b.closest("dialog").close()),
  );
$("pair-done").addEventListener("click", () => $("device-dialog").close());
$("target-device").addEventListener("change", renderProjects);
$("device-dialog").addEventListener("close", () => {
  state.pairingCommands={};
  $("pair-token").value = "";
  $("pair-powershell").textContent = "";
  $("pair-shell").textContent = "";
});
$("device-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const b = e.submitter || $("device-submit");
  if(b.disabled || b.dataset.busy==="1")return;
  const unlock=lockButton(b,tr("app.43d2661b36"));
  const error = $("device-form-error");
  error.hidden = true;
  try {
    const f = new FormData(e.target),
      location=splitCodexLocation(f.get("codex_path") || ""),
      data = await api("/api/devices", {
        method: "POST",
        body: {
          name: f.get("name"), assistant_cli:f.get("assistant_cli") || "",
          codex_path: location.codex_path,
          codex_install_dir:location.codex_install_dir,
          codex_home: f.get("codex_home"),
          projects: f.get("project_path") ? [
            { name: f.get("project_name"), path: f.get("project_path") },
          ] : [],
        },
      });
    showPairing(data,f.get("codex_path"));
    await refresh();
  } catch (err) {
    if ($("device-form").hidden) {
      toast(err.message);
    } else {
      reportBinding("bind_create_failed");
      error.textContent = err.message;
      error.hidden = false;
    }
  } finally {
    unlock();
  }
});
$("thread-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const b = e.submitter || $("thread-submit");
  if(b.disabled || b.dataset.busy==="1")return;
  const unlock=lockButton(b,tr("app.56b63def0e"));
  try {
    const d=state.devices.find(d=>d.id===$("target-device").value);
    const t=await startThread(d,$("target-project").value);
    $("thread-dialog").close();
    await selectThread(t);
  } catch (err) {
    toast(err.message);
  } finally {
    unlock();
  }
});
$("composer").addEventListener("submit", async (e) => {
  e.preventDefault();
  const t = state.selected,
    input = $("input").value;
  const images=t?(state.imageDrafts.get(`${t.device_id}/${t.id}`) || []).map(({data_url,name})=>({data_url,name})):[];
  if(t){try{return await clientFor(t).sendMessage(t,input,images);}catch(error){toast(error.message);}}
});
async function sendCodexMessage(t,input,images){
  const generation=state.generation;
  const key = `${t.device_id}/${t.id}`;
  if(state.settingsEntries.get(key)?.pending)return;
  const files = state.fileDrafts.get(key) || [];
  const previous = state.pending.get(key);
  const modelSelection=previous?previous.model_selection:messageModelSelection(t);
  if (!input.trim() && !images.length && !files.length && !previous?.files?.length) return;
  const request = previous?.files?.length ? previous :
      previous?.input === input && JSON.stringify(previous.images || [])===JSON.stringify(images)
        && files.length === 0
        ? previous
        : { input, ...(images.length?{images}:{}), ...(modelSelection?{model_selection:modelSelection}:{}), files, request_id: requestID(),client_sent_at:new Date().toISOString() };
  if(state.inflight.has(key) || state.preparingImages.has(key))return;
  state.inflight.add(key);renderModelControls();
  state.lastError=null;
  renderDiagnostics();
  $("send").disabled = true;
  try {
    const {files: selectedFiles, ...body}=request;
    if(selectedFiles?.length){
      body.files=[];
      for(const file of selectedFiles)body.files.push({name:file.name,data:await readFileBase64(file)});
    }
    if(generation!==state.generation || state.forgottenDevices.has(t.device_id))return;
    state.pending.set(key, request);
    const result = await api(`/api/threads/${key}/messages`, {
      method: "POST",
      body,
    });
    if(generation!==state.generation)return;
    if (result.status === "unknown")
      toast(tr("app.568cf5be5a"));
    else if (result.status === "rejected"){
      toast(result.error || tr("app.889be6d024"));state.pending.delete(key);await refresh();return;
    }
    state.pending.delete(key);
    if(state.fileDrafts.get(key)===request.files)state.fileDrafts.delete(key);
    if(state.textDrafts.get(key)===input)state.textDrafts.delete(key);
    const currentImages=state.imageDrafts.get(key) || [];if(JSON.stringify(currentImages.map(({data_url,name})=>({data_url,name})))===JSON.stringify(images))state.imageDrafts.delete(key);
    if(sameThread(state.selected,t))renderImagePreviews();
    if (state.selected?.id === t.id && state.selected?.device_id === t.device_id && $("input").value===input)
      $("input").value = "";
    if(result.mode==="steer" && result.status==="accepted")toast(tr("app.696fbe58f6"));
    if (result.turn_id) state.turns.set(key, result.turn_id);
    await refresh();
  } catch (err) {
    if(generation!==state.generation)return;
    if(request.files?.length && [400,413,422].includes(err.http))state.pending.delete(key);
    toast(state.pending.get(key)===request?`${err.message}。${tr("app.0d83445068")} ID`:err.message);
    if (state.selected?.id === t.id && state.selected?.device_id === t.device_id)
      $("send").disabled = false;
  } finally {
    if(generation!==state.generation)return;
    state.inflight.delete(key);
    if(sameThread(state.selected,t)){renderChat();renderImagePreviews();}
  }
}
$("input").addEventListener("keydown", (e) => {
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    if (!$("send").disabled) $("composer").requestSubmit();
  }
});
$("interrupt").addEventListener("click", () => withBusyButton($("interrupt"),tr("app.02099d7931"),async () => {
  const t = state.selected,
    key = `${t.device_id}/${t.id}`;
  try {
    await clientFor(t).interrupt(t,state.turns.get(key));
    if(clientFor(t).clientManaged)await refreshSelectedThread();
  } catch (e) {
    toast(e.message);
  }
}));
async function restoreSession(){
 const attempt=++state.authAttempt,generation=state.generation;
 $("auth-loading").hidden=false;$("login-view").hidden=true;$("workspace").hidden=true;
 $("auth-loading-message").textContent=tr("app.9e10c995ba");$("auth-spinner").hidden=false;$("auth-retry").hidden=true;
 let session, ticketError;
 try{
  const options=await api("/api/options");
  if(attempt!==state.authAttempt || generation!==state.generation)return;
  setAuthMode(options.auth_mode);if(options.version)$("app-version").textContent=`v${options.version}`;
  if(!session)session=await api("/api/session");
 }catch(error){
  if(ticketError)toast(ticketError);
  // A confirmed 401 has already opened login. Transient failures keep the loading view.
  if(attempt!==state.authAttempt || generation!==state.generation)return;
  $("auth-spinner").hidden=true;$("auth-retry").hidden=false;
  $("auth-loading-message").textContent=tr("app.1a593fd041");
  return;
 }
 if(attempt!==state.authAttempt || generation!==state.generation)return;
 try{await enter(session);if(ticketError && state.csrf)toast(ticketError);}catch(error){if(state.csrf && attempt===state.authAttempt)toast(error.message);}
}
$("auth-retry").addEventListener("click",()=>withBusyButton($("auth-retry"),tr("app.ee9ebe523d"),restoreSession));
restoreSession();

function setAuthMode(){state.authMode="local";}
function updateIdentity(session){
 state.isAdmin=session.is_admin===true;$("admin-open").hidden=!state.isAdmin;if(!state.isAdmin && state.adminOpen){leaveAdmin();showOverview();}
 $("account-label").textContent=session.name || session.username || tr("app.e30e9ba009");
}
for(const [id,target] of [["copy-powershell","pair-powershell"],["copy-shell","pair-shell"]]){
 $(id).addEventListener("click",async()=>{
  const command=state.pairingCommands[target];
  if(!command){toast(tr("app.c695a182c1"));return;}
  try{
    await copyText(command);
    reportBinding(target === "pair-shell" ? "bind_copy_shell" : "bind_copy_windows");
    toast(tr("app.a422d6241e"));
  }catch{reportBinding("bind_copy_failed");toast(tr("app.0eee80e6b6"));}
 });
}

function validTime(value){return value && new Date(value).getFullYear()>2000;}
function clockTime(value){return validTime(value) ? new Date(value).toLocaleString(document.documentElement?.lang || "en",{hour12:false}) : tr("app.0c3abdcfbf");}
function elapsed(start,end){if(!validTime(start))return "—";return `${Math.max(0,(new Date(validTime(end)?end:Date.now())-new Date(start))/1000).toFixed(1)} ${tr("app.9dcdc2b289")}`;}
function deliverySummary(r){return `${({submitting:tr("app.9eacfc58bf"),accepted:tr("app.356123e503"),unknown:tr("app.b017ba835b"),rejected:tr("app.7de0dd33bd")})[r.status] || r.status} · ${validTime(r.first_response_at)?`${tr("app.2d94e712c6")} ${elapsed(r.received_at,r.first_response_at)}`:`${tr("app.251bc40e70")} ${elapsed(r.received_at,r.completed_at)}`}${r.error_code?` · ${r.error_code}`:""}`;}
function deliveryRows(r){return [
 [tr("app.12da486580"),r.request_id],[tr("app.9485d51eca"),clockTime(r.client_sent_at)],
 [tr("app.8a3b2df129"),clockTime(r.received_at)],[tr("app.723971e760"),clockTime(r.forwarded_at)],
 [tr("app.244dba09a8"),clockTime(r.accepted_at)],[tr("app.fc4bc4b454"),clockTime(r.first_response_at)],
 [tr("app.c0b3fbff51"),clockTime(r.completed_at)],[tr("app.f6fbd1e98e"),elapsed(r.received_at,r.first_response_at || r.completed_at)],
 [tr("app.5899a70950"),r.error_code ? `${r.error_stage} / ${r.error_code}${r.rpc_code?` / RPC ${r.rpc_code}`:""}`:tr("app.484d556139")],
 ...(r.error?[[tr("app.4e4e753b50"),r.error]]:[])
 ];}
function renderDiagnostics(){
 if(!$("connection-stages") || !state.selected)return;
 const d=state.devices.find(d=>d.id===state.selected.device_id),h=d?.health || {};
 const health=clientFor(d).health(d);
 const list=$("connection-stages");list.replaceChildren();
 const stages=[
  ["Web → AgentTeam",state.webOnline?tr("app.5be0323e8a"):tr("app.61a6c7326c"),state.webOnline],
  ...clientConnectionStages(clientFor(d),d)
 ];
 for(const [name,status,ok] of stages){const n=node("div",`connection-stage ${ok===true?"good":ok===false?"bad":""}`);n.append(node("span","",name),node("strong","",status));list.append(n);}
 $("diagnostic-summary").textContent=!state.webOnline?tr("app.01dc23aea6"):health.state==="online"?tr("app.9ac47fecf1"):tr("app.d143d8d5bd");
 const key=`${state.selected.device_id}/${state.selected.id}`,pending=state.pending.get(key);
 const recent=state.selected.deliveries?.at(-1);
 $("diagnostic-times").textContent=`${tr("app.cdde37d3ed")} ${clockTime(state.lastHTTPAt)} · ${tr("app.9587af3235")} ${clockTime(state.lastEventAt)} · ${tr("app.7168752135")} ${clockTime(h.checked_at)} · ${tr("app.935036bca3")} ${clockTime(h.last_response_at)}${validTime(h.disconnected_at)?` · ${tr("app.f33ac04eec")} ${clockTime(h.disconnected_at)}`:""}${pending?` · ${tr("app.8252ea266c")} ${elapsed(pending.client_sent_at)}`:recent?` · ${deliverySummary(recent)}`:""}`;
 const error=state.lastError?.device_id && state.lastError.device_id!==state.selected.device_id ? null : state.lastError;
 if(error){$("diagnostic-summary").textContent=tr("app.964277b0c7");}
 $("diagnostics").dataset.phase=error || ["degraded","offline","disconnected"].includes(health.state) || ["degraded","offline","unavailable"].includes(health.runtime)?"warning":"ready";
 $("diagnostic-error").hidden=!error && !h.code;
 const detail=error?`${error.stage} / ${error.code}${error.http?` / HTTP ${error.http}`:""} · ${error.message} · ${clockTime(error.at)}`:h.code?`${h.stage} / ${h.code}${h.rpc_code?` / RPC ${h.rpc_code}`:""}`:"";
 const guidance=h.code==="EXEC_DISCONNECTED"?tr("app.a03ea2a276"):!error && h.code?tr("app.71078dc630"):"";
 $("diagnostic-error").textContent=[detail,guidance].filter(Boolean).join(" · ");
 $("probe-device").disabled=!d?.online || $("probe-device").dataset.busy==="1";
 $("recover-device").hidden=!deviceNeedsRecovery(d);
}
function showPairing(data,path){
 $("device-form").hidden=true;$("pairing").hidden=false;$("pair-token").value=data.device_token;
 const location=path===undefined?(data.codex_install_dir || (data.codex_auto ? "" : data.codex_path) || ""):path;
 $("pair-ca-help").hidden=!data.pairing_ca;
 state.pairingCommands={"pair-powershell":powershellPairing(data,location),"pair-shell":shellPairing(data,location)};
 $("pair-powershell").textContent=tr("app.0c5e70ad77");
 $("pair-shell").textContent=tr("app.f843a7b684");
}
function openRecovery(id){state.recoveryDevice=id;renderRecoveryState();$("recovery-dialog").showModal();}
$("recover-device").addEventListener("click",()=>{if(state.selected)openRecovery(state.selected.device_id);});
$("generate-recovery").addEventListener("click",async()=>{
 const b=$("generate-recovery");if(!deviceNeedsRecovery(state.devices.find(d=>d.id===state.recoveryDevice))){toast(tr("app.043dfd7655"));return;}if(b.disabled || b.dataset.busy==="1")return;const unlock=lockButton(b,tr("app.a0bacec44f"));
 try{const data=await api(`/api/devices/${state.recoveryDevice}/recovery`,{method:"POST",body:{}});$("recovery-dialog").close();showPairing({...data,recovery:true});$("device-dialog").showModal();await refresh();}catch(e){toast(e.message);}finally{unlock();}
});
function openDeleteDevice(id){
 const device=state.devices.find(d=>d.id===id);if(!device)return;
 state.deletingDevice=id;$("delete-device-name").textContent=device.name;$("delete-device-dialog").showModal();
}
function forgetDeviceCache(id,keepSelection=false){
 state.modelCatalogs.delete(id);
 for(const cache of [state.fileDrafts,state.approvalResponses,state.activityPanels,state.modelDrafts,state.settingsEntries,state.permissionDrafts])for(const key of cache.keys())if(key.startsWith(id+"/"))cache.delete(key);
 for(const key of state.imageDrafts.keys())if(key.startsWith(`${id}/`))state.imageDrafts.delete(key);
 for(const key of state.textDrafts.keys())if(key.startsWith(`${id}/`))state.textDrafts.delete(key);
 state.forgottenDevices.add(id);
 for(const cache of [state.threadCache,state.messageLimits,state.historyFailures,state.historyProgress,state.pending,state.turns,state.threadReads]){
  for(const key of cache.keys())if(key.startsWith(id+"/"))cache.delete(key);
 }
 state.historySynced.delete(id);
 state.threads=state.threads.filter(t=>t.device_id!==id);
 if(!keepSelection && (state.selected?.device_id===id || state.browsingDevice===id)){$("input").value="";showOverview();}
}
$("confirm-delete-device").addEventListener("click",async()=>{
 const id=state.deletingDevice,b=$("confirm-delete-device");if(!id || b.disabled)return;
 if(b.disabled || b.dataset.busy==="1")return;const unlock=lockButton(b,tr("app.5e8e7af57a"));
 try{const result=await api(`/api/devices/${id}`,{method:"DELETE"});forgetDeviceCache(id);$("delete-device-dialog").close();state.deletingDevice=null;await refresh();toast(result?.cache_cleanup_pending?tr("app.2a2fab5bd2"):tr("app.8cd75081b3"));}
 catch(error){toast(error.message);}finally{unlock();}
});

function cleanCodexLocation(value){
 let path=String(value || "").trim();
 if(path.length>1 && ((path[0]==='"' && path.at(-1)==='"') || (path[0]==="'" && path.at(-1)==="'")))path=path.slice(1,-1).trim();
 if(/[\r\n\0]/.test(path) || path.length>4096)throw new Error(tr("app.9bf3a53413"));
 return path==="codex"?"":path;
}
function deviceNeedsRecovery(d){return !!d && (!d.online || d.health?.code==="SHARED_RUNTIME_UNAVAILABLE" || ["offline","degraded"].includes(d.health?.state) || ["stopped","unresponsive"].includes(d.health?.app_state));}
function renderRecoveryState(){
 const d=state.devices.find(d=>d.id===state.recoveryDevice);if(!d)return;
 const needs=deviceNeedsRecovery(d),h=d.health || {};
 $("recovery-title").textContent=tr("app.75793291b7");
 $("recovery-device").textContent=`${d.name} · ${h.code || (d.online?tr("app.3d1143e2c2"):tr("app.6941e3a9a8"))} · ${tr("app.85c449ce83")} ${clockTime(h.checked_at)}`;
 $("recovery-summary").textContent=needs?tr("app.c233554be6"):tr("app.e6b22e82df");
 const shared=h.code==="SHARED_RUNTIME_UNAVAILABLE";
 $("shared-desktop-help").hidden=!shared;
 if(shared)$("recovery-summary").textContent=tr("app.3a30727bca");
 if(h.code==="EXEC_DISCONNECTED")$("recovery-summary").textContent=tr("app.dc42e96af1");
 $("recovery-reset").hidden=!needs;
}
// A per-tab preference only: authentication and resource ownership still come from the server.
function positionKey(){return state.accountUsername?`agentteam.position.v1:${state.accountUsername}`:null;}
function readPosition(){
 try{const key=positionKey(),raw=key?sessionStorage.getItem(key):null;if(!raw || raw.length>4096)return null;const value=JSON.parse(raw);return value && typeof value==="object"?value:null;}catch{return null;}
}
function savePosition(position){
 if(!state.positionReady || !state.csrf)return;
 try{const key=positionKey();if(key)sessionStorage.setItem(key,JSON.stringify(position));}catch{}
}
function clearPosition(){try{const key=positionKey();if(key)sessionStorage.removeItem(key);}catch{}}
function rememberAdminPosition(){if(state.adminOpen)savePosition({view:"admin",page:state.adminPage,q:$("admin-search").value.trim().slice(0,200),days:$("admin-days").value || "30"});}
async function restorePosition(position){
 if(position?.view==="collaboration"){void showCollaboration();return;}
 if(position?.view==="admin" && state.isAdmin){openAdmin(position).catch(e=>toast(e.message));return;}
 const device=state.devices.find(d=>d.id===position?.device);
 if(device && position.view==="chat"){
  const generation=state.generation,version=state.selectionVersion;
  if(clientFor(device).clientManaged && device.can_control)await syncDeviceThreads(device.id,true);
  if(generation!==state.generation || version!==state.selectionVersion)return;
  const thread=state.threads.find(t=>t.device_id===device.id && t.id===position.thread);
  if(thread){selectThread(thread);return;}
 }
 if(device && position.view==="device"){openDeviceThreads(device.id);return;}
 showOverview();
}

function showOverview(){leaveCollaboration();savePosition({view:"home"});saveCurrentDraft();leaveAdmin();clearTimeout(state.bodyTimer);state.bodyTimer=null;state.selectionVersion++;state.selected=null;state.browsingDevice=null;$("device-sessions").hidden=true;$("chat").hidden=true;$("welcome").hidden=false;$("current-title").textContent=tr("app.a33db57305");$("sidebar").classList.remove("open");renderThreads();}
function openDeviceThreads(id){
 saveCurrentDraft();leaveAdmin();
 const d=state.devices.find(d=>d.id===id);if(!d)return;
 leaveCollaboration();
 savePosition({view:"device",device:id});
 clearTimeout(state.bodyTimer);state.bodyTimer=null;state.selectionVersion++;state.selected=null;state.browsingDevice=id;
 $("welcome").hidden=true;$("chat").hidden=true;$("device-sessions").hidden=false;$("sidebar").classList.remove("open");
 $("current-title").textContent=d.name;$("device-sessions-title").textContent=d.name;
 $("device-project").value="";
 $("history-sync-status").textContent=canUseDevice(d)?tr("app.c06a5c8da6"):tr("app.41bbc71158");
 renderThreads();if(canUseDevice(d))void syncDeviceThreads(id);
}
function canUseDevice(device){
 return clientFor(device).canUse(device);
}
function currentDeviceCanRead(id){return canUseDevice(state.devices.find(d=>d.id===id));}
function deviceProjects(device){
 return clientFor(device).projects(device);
}
function fillProjectSelect(select,device,preferred){
 const none=node("option","",tr("app.335f6e2bca"));none.value="";
 const projects=deviceProjects(device);
 const options=projects.map(p=>{
  const option=node("option","",p.name && p.path?`${p.name} · ${p.path}`:p.name || p.path);
  option.value=p.id;return option;
 });
 select.replaceChildren(none,...options);
 select.value=projects.some(p=>p.id===preferred)?preferred:"";
}
function modelControlsLocked(t){
 const key=`${t.device_id}/${t.id}`;
 return !currentDeviceCanRead(t.device_id) || ["running","approval","external_running","submitting","unknown"].includes(t.status) || state.inflight.has(key) || state.pending.has(key) || !!state.settingsEntries.get(key)?.pending;
}
function orderedReasoning(choices=[]){
 const levels=["none","minimal","low","medium","high","xhigh","max","ultra"];
 return choices.every(choice=>levels.includes(choice.id))?[...choices].sort((a,b)=>levels.indexOf(a.id)-levels.indexOf(b.id)):choices;
}
async function loadModelCatalog(id,force=false){
 if(!currentDeviceCanRead(id) || state.modelCatalogs.get(id)?.loading || !force && state.modelCatalogs.has(id))return;
 const generation=state.generation,entry={loading:true,models:state.modelCatalogs.get(id)?.models || []};
 state.modelCatalogs.set(id,entry);renderModelControls();
 try{
  const data=await api(`/api/devices/${encodeURIComponent(id)}/models`);
  if(generation!==state.generation || state.forgottenDevices.has(id))return;
  entry.models=Array.isArray(data.models)?data.models.map(model=>({...model,reasoning:orderedReasoning(model.reasoning)})):[];entry.currentSelection=data.currentSelection;entry.runtimeMode=data.runtimeMode;
 }catch(error){if(generation===state.generation)entry.error=error.message;}
 finally{if(generation===state.generation){entry.loading=false;renderModelControls();}}
}
function modelControlState(t){
 const entry=state.modelCatalogs.get(t.device_id),draft=state.modelDrafts.get(`${t.device_id}/${t.id}`);
 const current=state.settingsEntries.get(`${t.device_id}/${t.id}`)?.data?.modelSelection || t.execution_settings?.modelSelection || t.model_selection || (t.draft?deviceProjects(state.devices.find(d=>d.id===t.device_id)).find(p=>p.id===t.project_id)?.model:null) || entry?.currentSelection;
 const model=entry?.models.find(m=>draft?.modelId?m.id===draft.modelId:m.selection.model===current?.model && (!current.instanceId || m.selection.instanceId===current.instanceId));
 const pcEffort=current?.effort || current?.options?.find(option=>option.id===(model?.reasoningOptionId || "reasoningEffort"))?.value;
 const candidateEffort=draft?.effort || pcEffort || "";
 const effort=model?.reasoning?.some(choice=>choice.id===candidateEffort)?candidateEffort:"";
 return {entry,draft,current,model,effort};
}
function modelDisplayName(model){
 const name=model?.label?.split(" · ").at(-1) || tr("app.47f70a5257");
 return name.replace(/^gpt[- ]/i,"").replace(/-(sol|astra|terra|luna)\b/gi,(_,family)=>" "+family[0].toUpperCase()+family.slice(1));
}
function reasoningLabel(value,fallback){return ({none:tr("app.3fd47edce4"),minimal:tr("app.8b5f2a61b7"),low:tr("app.aa9e366f68"),medium:tr("app.a567bdaa11"),high:tr("app.b1c27820fe"),xhigh:tr("app.392d0dceb4"),max:tr("app.8672864e90")})[value] || fallback || tr("app.844b8cc8df");}
function positionModelPanel(){
 const panel=$("model-panel"),anchor=$("model-trigger").getBoundingClientRect?.();
 if(panel.hidden || !anchor)return;
 const width=panel.offsetWidth,height=panel.offsetHeight;
 panel.style.left=`${Math.max(12,Math.min(anchor.right-width,window.innerWidth-width-12))}px`;
 panel.style.top=`${Math.max(12,anchor.top-height-10)}px`;
}
function setModelPanel(open){
 const panel=$("model-panel");
 panel.hidden=!open;$("model-trigger").setAttribute?.("aria-expanded",String(open));
 if(open){panel.showPopover?.();positionModelPanel();}else panel.hidePopover?.();
}
function chooseModel(id){
 const t=state.selected;if(!t || modelControlsLocked(t))return;
 const key=`${t.device_id}/${t.id}`,previous=state.modelDrafts.get(key);
 const target=state.modelCatalogs.get(t.device_id)?.models.find(model=>model.id===id);
 const draft={modelId:id,effort:!id || target?.reasoning?.some(choice=>choice.id===previous?.effort)?previous?.effort || "":""};
 if(draft.modelId || draft.effort)state.modelDrafts.set(key,draft);else state.modelDrafts.delete(key);
 state.modelPickerView="effort";renderModelControls();
 if(id)void persistThreadSetting(t,{model_selection:selectionForSettings(t)},()=>{if(previous)state.modelDrafts.set(key,previous);else state.modelDrafts.delete(key);});
}
function setReasoning(index){
 const t=state.selected;if(!t || modelControlsLocked(t))return;
 const {model,draft}=modelControlState(t);if(!model)return;
 const effort=index===0?"":model.reasoning?.[index-1]?.id;if(effort===undefined)return;
 const key=`${t.device_id}/${t.id}`,previous=draft?{...draft}:undefined,next={modelId:draft?.modelId || "",effort};
 if(next.modelId || next.effort)state.modelDrafts.set(key,next);else state.modelDrafts.delete(key);
 renderModelControls();
 if(index!==0)void persistThreadSetting(t,{model_selection:selectionForSettings(t)},()=>{if(previous)state.modelDrafts.set(key,previous);else state.modelDrafts.delete(key);});
}
function selectionForSettings(t){
 const {model,effort,current}=modelControlState(t);if(!model)throw new Error(tr("app.a3b17e498e"));
 const optionId=model.reasoningOptionId || "reasoningEffort",selection={...model.selection};
 if(selection.instanceId){
  const options=(current?.options || []).filter(option=>option.id!==optionId);
  selection.options=[...options,...(effort?[{id:optionId,value:effort}]:[])];
 }else if(effort)selection.effort=effort;
 return selection;
}
function renderModelControls(){
 const t=state.selected;if(!t)return;
 const sendKey=`${t.device_id}/${t.id}`;$("send").disabled=state.preparingImages.has(sendKey) || state.inflight.has(sendKey) || ["submitting","unknown"].includes(t.status) || !currentDeviceCanRead(t.device_id) || !!state.settingsEntries.get(sendKey)?.pending;
 renderPermissionControls();
 const {entry,draft,model,effort}=modelControlState(t),locked=modelControlsLocked(t),models=$("model-list"),slider=$("reasoning-range");
 const name=modelDisplayName(model),choices=model?.reasoning || [],index=choices.findIndex(choice=>choice.id===effort),value=index<0?0:index+1;
 $("model-name").textContent=name;$("model-effort").textContent=reasoningLabel(effort,choices[index]?.label);
 $("model-trigger").title=`${model?.label || tr("app.c3cffa5aed")} · ${$("model-effort").textContent}`;
 const listView=state.modelPickerView==="models";
 models.hidden=!listView;$("picker-header").hidden=!listView;$("reasoning-panel").hidden=listView;$("model-back").hidden=!listView;
 $("picker-heading").textContent=listView?tr("app.1afed6a81a"):tr("app.c8c14507b2");
 const rows=[{id:"",label:tr("app.c3cffa5aed")},...(entry?.models || [])];
 const stamp=JSON.stringify([rows,draft?.modelId,locked,!!entry?.loading]);
 if(models.dataset.stamp!==stamp){
  models.dataset.stamp=stamp;
  models.replaceChildren(...rows.map(m=>{
   const item=button("","model-option",()=>chooseModel(m.id));item.setAttribute?.("role","option");
   const selected=m.id===(draft?.modelId || "");item.setAttribute?.("aria-selected",String(selected));
   item.append(node("span","model-option-name",m.id?modelDisplayName(m):m.label),node("span","model-option-check",selected?"✓":""));
   item.title=m.label;item.disabled=locked || !!entry?.loading;return item;
  }));
 }
 $("reasoning-value").textContent=reasoningLabel(effort,choices[index]?.label);
 $("model-view-models").textContent=`${model?name:tr("app.1afed6a81a")} ›`;
 slider.max=String(choices.length);slider.value=String(value);slider.disabled=locked || choices.length===0;
 slider.setAttribute?.("aria-valuetext",$("reasoning-value").textContent);
 slider.style?.setProperty("--range-fill",`${choices.length?value/choices.length*100:0}%`);
 const ticks=$("reasoning-ticks"),tickStamp=JSON.stringify(choices);
 if(ticks.dataset.stamp!==tickStamp){ticks.dataset.stamp=tickStamp;ticks.replaceChildren(...[tr("app.844b8cc8df"),...choices.map(choice=>reasoningLabel(choice.id,choice.label))].map(label=>node("span","",label)));}
 $("reasoning-reset").disabled=locked || !draft?.effort;
 $("follow-reasoning").disabled=locked;$("follow-reasoning").setAttribute?.("aria-pressed",String(!draft?.effort));
 $("refresh-models").disabled=!currentDeviceCanRead(t.device_id) || !!entry?.loading;
 $("model-status").textContent=state.settingsEntries.get(`${t.device_id}/${t.id}`)?.pending?tr("app.e074c2f602"):state.settingsEntries.get(`${t.device_id}/${t.id}`)?.error?tr("app.b3ab063d88"):entry?.loading?tr("app.afd19944cb"):entry?.error?tr("app.a2a283b1d8"):locked?tr("app.a5a18a2a6c"):draft?.modelId && !model?tr("app.1fd5eec223"):!model?tr("app.42c682971b"):!choices.length?tr("app.18a8f3ae83"):"";
 positionModelPanel();
}
function messageModelSelection(t){
 if(["running","approval","external_running"].includes(t.status))return;
 const draft=state.modelDrafts.get(`${t.device_id}/${t.id}`);if(!draft?.modelId && !draft?.effort)return;
 return selectionForSettings(t);
}
function observeThreadSettings(t,data){
 const key=`${t.device_id}/${t.id}`,entry=state.settingsEntries.get(key) || {};
 const changed=entry.data?.revision!==data.revision;
 if(entry.pending)return;
 entry.data=data;entry.checkedAt=Date.now();state.settingsEntries.set(key,entry);
 const draft=state.modelDrafts.get(key);
 if(changed && draft){
  const catalog=state.modelCatalogs.get(t.device_id)?.models || [],selection=data.modelSelection;
  const model=catalog.find(m=>m.selection.model===selection?.model && (!selection.instanceId || m.selection.instanceId===selection.instanceId));
  if(model && draft.modelId)draft.modelId=model.id;
  if(draft.effort)draft.effort=selection?.effort || selection?.options?.find(option=>option.id===(model?.reasoningOptionId || "reasoningEffort"))?.value || "";
 }
 if(changed && state.permissionDrafts.get(key))state.permissionDrafts.set(key,data.runtimeMode);
}
async function loadThreadSettings(t,force=false){
 if(!t || t.draft || !currentDeviceCanRead(t.device_id))return;
 const key=`${t.device_id}/${t.id}`,entry=state.settingsEntries.get(key) || {},generation=state.generation;
 if(entry.loading && !force || entry.pending || !force && entry.checkedAt && Date.now()-entry.checkedAt<5000)return;
 const token={},sequence=entry.sequence || 0;
 entry.loading=token;state.settingsEntries.set(key,entry);
 try{
  const data=await api(`/api/threads/${encodeURIComponent(t.device_id)}/${encodeURIComponent(t.id)}/settings`);
  if(generation!==state.generation || state.forgottenDevices.has(t.device_id) || entry.loading!==token || sequence!==(entry.sequence || 0))return;
  entry.error=null;observeThreadSettings(t,data);
 }catch(error){if(generation===state.generation && entry.loading===token)entry.error=error.message;}
 finally{if(generation===state.generation && entry.loading===token){entry.loading=false;entry.checkedAt=Date.now();if(sameThread(state.selected,t))renderModelControls();}}
}
async function persistThreadSetting(t,change,rollback=()=>{}){
 if(t.draft)return;
 const key=`${t.device_id}/${t.id}`,entry=state.settingsEntries.get(key) || {},generation=state.generation;
 if(entry.pending)return;
 const command={...change,change_id:requestID(),expected_revision:entry.data?.revision || t.execution_settings?.revision || ""};
 entry.sequence=(entry.sequence || 0)+1;entry.loading=null;entry.pending=command;entry.error=null;state.settingsEntries.set(key,entry);renderModelControls();
 try{
  const data=await api(`/api/threads/${encodeURIComponent(t.device_id)}/${encodeURIComponent(t.id)}/settings`,{method:"PATCH",body:command});
  if(generation!==state.generation)return;
  entry.pending=null;observeThreadSettings(t,data);
 }catch(error){
  if(generation!==state.generation)return;
  entry.pending=null;entry.error=error.message;rollback();toast(tr("app.778281e1ea"));
  await loadThreadSettings(t,true);
 }finally{if(generation===state.generation && sameThread(state.selected,t))renderModelControls();}
}
function renderPermissionControls(){
 const t=state.selected;if(!t)return;
 const key=`${t.device_id}/${t.id}`,entry=state.settingsEntries.get(key),draft=state.permissionDrafts.get(key),mode=(t.draft?draft:null) || entry?.data?.runtimeMode || t.execution_settings?.runtimeMode || (t.draft?state.modelCatalogs.get(t.device_id)?.runtimeMode:null),locked=modelControlsLocked(t);
 const names={"approval-required":tr("app.3f8af391c4"),"full-access":tr("app.e7adfca832"),"read-only":tr("app.3b5ec3533b"),auto:tr("app.7eb336e42c"), "auto-accept-edits":tr("app.ccdff26c5d")};
 $("permission-label").textContent=names[mode] || tr("app.ffe5fe122f");$("permission-trigger").dataset.mode=mode || "";
 const list=$("permission-list"),stamp=JSON.stringify([mode,draft,locked]);
 if(list.dataset.stamp!==stamp){list.dataset.stamp=stamp;list.replaceChildren(...[{id:"",label:tr("app.ac5480897b")},{id:"approval-required",label:tr("app.3f8af391c4")},{id:"full-access",label:tr("app.e7adfca832")}].map(choice=>{
  const b=button("","model-option",()=>{
   if(modelControlsLocked(t))return;
   if(!choice.id){state.permissionDrafts.delete(key);renderPermissionControls();return;}
   const previous=state.permissionDrafts.get(key);state.permissionDrafts.set(key,choice.id);renderPermissionControls();
   void persistThreadSetting(t,{runtime_mode:choice.id},()=>{if(previous)state.permissionDrafts.set(key,previous);else state.permissionDrafts.delete(key);});
  });
  b.append(node("span","",choice.label),node("span","model-option-check",choice.id===(draft || "")?"✓":""));b.setAttribute?.("role","option");b.setAttribute?.("aria-selected",String(choice.id===(draft || "")));b.disabled=locked;return b;
 }));}
 $("permission-status").textContent=entry?.pending?tr("app.e074c2f602"):entry?.error?tr("app.8c775044d7"):locked?tr("app.a5a18a2a6c"):tr("app.410f9a6bbe");
}
function setPermissionPanel(open){
 const panel=$("permission-panel");panel.hidden=!open;$("permission-trigger").setAttribute?.("aria-expanded",String(open));
 if(open){renderPermissionControls();panel.showPopover?.();const rect=$("permission-trigger").getBoundingClientRect?.();if(rect){panel.style.left=`${Math.max(12,Math.min(rect.right-panel.offsetWidth,window.innerWidth-panel.offsetWidth-12))}px`;panel.style.top=`${Math.max(12,rect.top-panel.offsetHeight-10)}px`;}}else panel.hidePopover?.();
}
$("permission-trigger").addEventListener("click",()=>{setModelPanel(false);setPermissionPanel($("permission-panel").hidden);});
$("permission-panel").addEventListener("toggle",event=>{if(event.newState==="closed"){$("permission-panel").hidden=true;$("permission-trigger").setAttribute?.("aria-expanded","false");}});
$("follow-reasoning").addEventListener("click",()=>setReasoning(0));
$("model-trigger").addEventListener("click",()=>{
 const t=state.selected;if(!t)return;
 setPermissionPanel(false);
 const open=$("model-panel").hidden;
 if(open){state.modelPickerView=modelControlState(t).model?"effort":"models";renderModelControls();}
 setModelPanel(open);
});
$("model-view-models").addEventListener("click",()=>{state.modelPickerView="models";renderModelControls();});
$("model-back").addEventListener("click",()=>{state.modelPickerView="effort";renderModelControls();});
$("model-panel").addEventListener("toggle",event=>{if(event.newState==="closed"){$("model-panel").hidden=true;$("model-trigger").setAttribute("aria-expanded","false");}});
$("model-panel").addEventListener("beforetoggle",event=>$("model-trigger").setAttribute?.("aria-expanded",String(event.newState==="open")));
$("model-list").addEventListener("keydown",event=>{
 if(!["ArrowDown","ArrowUp","Home","End"].includes(event.key))return;
 const options=[...$("model-list").querySelectorAll("button:not(:disabled)")];if(!options.length)return;
 const current=options.indexOf(document.activeElement),next=event.key==="Home"?0:event.key==="End"?options.length-1:(current+(event.key==="ArrowDown"?1:-1)+options.length)%options.length;
 event.preventDefault();options[next].focus();
});
$("reasoning-range").addEventListener("input",event=>setReasoning(Number(event.target.value)));
$("reasoning-reset").addEventListener("click",()=>setReasoning(0));
$("refresh-models").addEventListener("click",()=>{if(state.selected)void loadModelCatalog(state.selected.device_id,true);});
window.addEventListener("resize",positionModelPanel);
function renderDeviceSessions(){
 const id=state.browsingDevice;if(!id)return;
 const d=state.devices.find(d=>d.id===id),active=$("active-device-threads"),recent=$("recent-device-threads");active.replaceChildren();recent.replaceChildren();
 $("history-shared-help").hidden=d?.health?.code!=="SHARED_RUNTIME_UNAVAILABLE";
 const select=$("device-project");
 fillProjectSelect(select,d,select.value);
 $("history-days-label").hidden=false;
 $("history-days").value=state.historyRange;
 $("history-days").disabled=state.savingHistoryRange || state.syncing.has(id);
 const busy=t=>["running","submitting","approval","external_running","unknown"].includes(t.status);
 const threads=state.threads.filter(t=>t.device_id===id);
 for(const t of threads){const card=node("article","session-card");const heading=node("h3","session-title");heading.append(threadIndicator(t),node("span","",t.title));card.append(heading,node("p","fine",`${statusText(t.status)} · ${clockTime(t.updated_at)}${t.external?tr("app.d5608c6247"):""}`));const actions=node("div","session-actions");actions.append(button(t.external?tr("app.a5783b941d"):tr("app.a2ba41e9da"),"primary",()=>selectThread(t)));if(clientFor(t).canDeleteThread)actions.append(button(tr("app.2f9daa8289"),"text-button",()=>openDeleteThread(t)));card.append(actions);(busy(t)?active:recent).append(card);}
 if(!threads.some(busy))active.append(node("p","empty-note",tr("app.80ac63eed5")));
 if(!threads.some(t=>!busy(t)))recent.append(node("p","empty-note",tr("app.31a6525129")));
 $("device-new-thread").disabled=!canUseDevice(d) || state.creatingThread;
 $("sync-device-history").disabled=!canUseDevice(d) || state.syncing.has(id);
 $("sync-device-history").textContent=state.syncing.has(id)?tr("app.4e2238b74e"):tr("app.5230119e10");
 $("device-new-thread").textContent=state.creatingThread?tr("app.56b63def0e"):tr("app.4ccef396f2");
 $("new-thread").disabled=state.creatingThread;
}
async function syncDeviceThreads(id,quiet=false,range=state.historyRange){
 const device=state.devices.find(d=>d.id===id);
 if(state.syncing.has(id))return;
 const generation=state.generation;state.syncing.add(id);renderDeviceSessions();renderThreadSync();
 try{
  await clientFor(device).syncThreads(id,quiet,range,generation);
 }catch(e){
  if(generation!==state.generation)return;
  if(!quiet)toast(e.message);
  if(e.code==="SHARED_RUNTIME_UNAVAILABLE"){
   const d=state.devices.find(d=>d.id===id);if(d)d.health={...d.health,code:e.code};
  }
  if(state.browsingDevice===id)$("history-sync-status").textContent=`${tr("app.ff4b164dfa")}${e.message}，${tr("app.9bb16fa230")}`;
 }
 finally{if(generation===state.generation){state.syncing.delete(id);renderDeviceSessions();renderThreadSync();}}
}
async function syncCodexThreads(id,quiet,range,generation){
  const result=await api(`/api/devices/${id}/sync`,{method:"POST",body:range==="all"?{all:true}:{days:Number(range)||30}});
  if(generation!==state.generation)return;
  await refresh({body:false});
  if(generation!==state.generation)return;
  if(state.browsingDevice===id)$("history-sync-status").textContent=`${tr("app.04062edb58")} ${result.synced} ${tr("app.10d5bbb8f5")}${result.has_more?tr("app.69e8a1872d"):""}`;
  if(!quiet && state.selected?.device_id===id)toast(`${tr("app.04062edb58")} ${result.synced} ${tr("app.10d5bbb8f5")}`);
}
function syncOnlineHistory(){if(state.restoringPosition || state.adminOpen || state.selected || document.hidden)return;for(const d of state.devices){if(state.browsingDevice && d.id!==state.browsingDevice)continue;if(canUseDevice(d) && !state.historySynced.has(d.id)){state.historySynced.add(d.id);syncDeviceThreads(d.id,true);}}}
async function startThread(device,project){
 if(!canUseDevice(device))throw new Error(tr("app.e98c3438b3"));
 return clientFor(device).startThread(device,project);
}
async function startCodexThread(device,project){
  const t=await api("/api/threads",{method:"POST",body:{device_id:device.id,project_id:project}});
  state.threads.unshift(t);
  return t;
}
async function createDeviceThread(){
 const d=state.devices.find(d=>d.id===state.browsingDevice);if(!canUseDevice(d) || state.creatingThread)return;
 const generation=state.generation,version=state.selectionVersion;
 state.creatingThread=true;renderDeviceSessions();
 try{
  const t=await startThread(d,$("device-project").value);
  if(generation===state.generation && version===state.selectionVersion)await selectThread(t);
 }catch(e){if(generation===state.generation)toast(e.message);}
 finally{state.creatingThread=false;renderDeviceSessions();}
}
function openDeleteThread(t){state.deletingThread=t;$("delete-thread-name").textContent=t.title;$("delete-thread-dialog").showModal();}
$("confirm-delete-thread").addEventListener("click",async()=>{
 const t=state.deletingThread,b=$("confirm-delete-thread");if(!t || b.disabled)return;if(b.disabled || b.dataset.busy==="1")return;const unlock=lockButton(b,tr("app.5e8e7af57a"));
 try{await api(`/api/threads/${t.device_id}/${t.id}`,{method:"DELETE"});$("delete-thread-dialog").close();state.deletingThread=null;if(state.selected?.id===t.id && state.selected?.device_id===t.device_id)showOverview();await refresh();openDeviceThreads(t.device_id);toast(tr("app.a47656548f"));}catch(e){toast(e.message);}finally{unlock();}
});
$("delete-current-thread").addEventListener("click",()=>{if(state.selected)openDeleteThread(state.selected);});
$("sync-device-history").addEventListener("click",()=>{if(state.browsingDevice)syncDeviceThreads(state.browsingDevice,false,$("history-days").value);});
async function changeHistoryRange(event){
 const range=event.target.value;
 const terminal=state.devices.find(d=>d.id===(event.target===$("history-days")?state.browsingDevice:state.selected?.device_id));
 if(!terminal || state.savingHistoryRange)return;
 const generation=state.generation, previous=state.historyRange;
 state.historyRange=range;
 state.savingHistoryRange=true;
 renderDeviceSessions();renderThreadSync();
 try{
  await api("/api/session/history-range",{method:"PUT",body:{range}});
 }catch(e){
  if(generation===state.generation){state.historyRange=previous;toast(e.message);}
  return;
 }finally{
  if(generation===state.generation){state.savingHistoryRange=false;renderDeviceSessions();renderThreadSync();}
 }
 if(generation===state.generation && state.devices.some(d=>d.id===terminal.id && d.online))await syncDeviceThreads(terminal.id,false,range);
}
$("thread-history-days").addEventListener("change",changeHistoryRange);
$("history-days").addEventListener("change",changeHistoryRange);
$("history-auto-repair").addEventListener("click",()=>{if(state.browsingDevice)openRecovery(state.browsingDevice);});
$("device-new-thread").addEventListener("click",createDeviceThread);
$("show-overview").addEventListener("click",showOverview);
$("home").addEventListener("click",showOverview);
$("collaboration-open").addEventListener("click",showCollaboration);

function leaveCollaboration(){
 $("collaboration-open").removeAttribute?.("aria-current");
 collaboration?.hide();
 $("collaboration").hidden=true;
}

async function showCollaboration(){
 if(!state.csrf)return;
 saveCurrentDraft();
 leaveAdmin();
 clearTimeout(state.bodyTimer);
 state.bodyTimer=null;
 state.selected=null;
 state.browsingDevice=null;
 const generation=state.generation, selectionVersion=++state.selectionVersion;
 for(const id of ["welcome","chat","device-sessions"])$(id).hidden=true;
 $("collaboration-open").setAttribute("aria-current","page");
 $("sidebar").classList.remove("open");
 $("current-title").textContent=tr("app.77cefa4747");
 const root=$("collaboration");
 root.hidden=false;
 if(!collaboration)root.textContent=tr("app.8652aac576");
 savePosition({view:"collaboration"});
 renderThreads();
 try{
  if(!collaboration){
   collaborationLoad ??= import("./collaboration.js").catch(error=>{collaborationLoad=null;throw error;});
   const {mountCollaboration}=await collaborationLoad;
   if(generation!==state.generation || selectionVersion!==state.selectionVersion)return;
   collaboration ??= mountCollaboration({
    root,api,toast,
    isAdmin:()=>state.isAdmin,
    openDevices:showOverview,
    getDevices:()=>state.devices,
    getProjects:deviceProjects,
    getThreads:device=>state.threads.filter(thread=>thread.device_id===device.id),
    loadInventory:device=>syncDeviceThreads(device.id,true),
    readChatThread:readCollaborationThread,
    renderChatApprovals:renderCollaborationApprovals,
    openThread:(deviceID,threadID)=>selectThread(state.threads.find(thread=>thread.id===threadID && thread.device_id===deviceID) || {
     id:threadID,device_id:deviceID,kind:state.devices.find(device=>device.id===deviceID)?.kind,
    }),
   });
  }
  collaboration.show();
 }catch{
  if(generation!==state.generation || selectionVersion!==state.selectionVersion)return;
  root.replaceChildren(
   node("p","fine",tr("app.0715d41b63")),
   button(tr("app.b8784c8dd5"),"secondary",showCollaboration),
  );
 }
}
async function refreshCurrentHistory(){
 const t=state.selected;if(!t)return;const generation=state.generation,version=state.selectionVersion;
 try{const data=await readThread(t,true);if(generation===state.generation && version===state.selectionVersion){state.selected=data;renderChat();}}catch(e){toast(e.message);}
}
async function loadEarlierMessages(){
 const t=state.selected;if(!t)return;const key=`${t.device_id}/${t.id}`;
 if(state.threadReads.has(key))return;
 const list=$("messages"),height=list.scrollHeight,top=list.scrollTop,generation=state.generation,version=state.selectionVersion;
 state.messageLimits.set(key,Math.min(5000,(state.messageLimits.get(key)||60)+60));
 try{const data=await readThread(t,false,"earlier");if(generation===state.generation && version===state.selectionVersion){state.selected=data;renderChat();list.scrollTop=top+Math.max(0,list.scrollHeight-height);}}catch(e){toast(e.message);}
}
function splitCodexLocation(value){
 const path=cleanCodexLocation(value);
 const file=path && (/\.(exe|cmd|bat|ps1)$/i.test(path) || /[/\\]codex$/i.test(path));
 return {codex_path:file?path:"codex",codex_install_dir:file?"":path};
}
// Only the allowlisted stage leaves the PC. Keep CLI output and credentials local.
function assistantPreflight(provider, windows) {
  if (!Object.hasOwn(cliLabels, provider)) return [];
  const model = ollamaModels[provider];
  const cli = model ? "ollama" : provider;
  const checks = [
    ["bind_cli_missing", cli + " · " + tr("binding.cliMissing"), windows
      ? "$tool = Get-Command " + cli + " -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1; if (!$tool)"
      : "command -v " + cli],
  ];
  if (model) {
    checks.push(["bind_ollama_unavailable", tr("binding.ollamaUnavailable"), "list"]);
    checks.push(["bind_model_check_failed", tr("binding.modelFailed") + " · ollama pull " + model, "show " + model]);
  } else {
    checks.push(["bind_cli_version_failed", cli + " · " + tr("binding.cliVersionFailed"), "--version"]);
  }
  const lines = checks.map(([stage, message, command], index) => {
    if (windows) {
      const fail = "$wh.preflightFailed=$true; Send-BindingStage '" + stage + "'; throw " + psQuote(message);
      if (index === 0) return command + " { " + fail + " }";
      const args = command.split(" ").map(psQuote).join(",");
      return "if (!(Invoke-AgentTeamProbe $tool.Source @(" + args + ")).ok) { " + fail + " }";
    }
    const run = index === 0 ? command : cli + " " + command;
    return run + " >/dev/null 2>&1 || { agentteam_report " + stage + "; printf '%s\\n' " + shellQuote(message) + " >&2; return 1; }";
  }).concat(windows ? "Send-BindingStage 'bind_assistant_ready'" : "agentteam_report bind_assistant_ready");
  return windows ? ["$wh.preflight = {", ...lines, "}"] : lines;
}
function powershellPairing(data,location){
 const server=data.server_url.replace(/\/$/,"");
 const config="@{server="+psQuote(server)+";device="+psQuote(data.device_id)+";token="+psQuote(data.device_token)+
   ";location="+psQuote(cleanCodexLocation(location))+";codexHome="+psQuote(data.codex_home || "")+
   ";autoReconnect="+(data.auto_reconnect===false?"$false":"$true")+(data.recovery===true?";recovery=$true":"")+"}";
 const trust = data.pairing_ca ? [
   "  $caDir=Join-Path $env:LOCALAPPDATA 'AgentTeam/trust'",
   "  [IO.Directory]::CreateDirectory($caDir) | Out-Null",
   "  $wh.caFile=Join-Path $caDir "+psQuote(data.device_id+".crt"),
   "  [IO.File]::WriteAllBytes($wh.caFile,[Convert]::FromBase64String("+psQuote(btoa(data.pairing_ca))+"))"
 ] : [];
 const download=data.pairing_ca
   ? "(& { $body = & curl.exe -q --fail --silent --show-error --ssl-revoke-best-effort --max-time 20 --cacert $wh.caFile "+psQuote(server+"/"+language+"/windows-bind.json")+"; if ($LASTEXITCODE) { throw 'TLS download failed / TLS 下载失败' }; $body -join [Environment]::NewLine })"
   : "(Invoke-WebRequest -UseBasicParsing -Uri "+psQuote(server+"/"+language+"/windows-bind.json")+
   " -MaximumRedirection 0 -TimeoutSec 20 -ErrorAction Stop).Content";
 return [
  "& {",
  "  $wh="+config,
  ...trust,
  data.pairing_ca
    ? "  function Send-BindingStage($stage) { try { ('Authorization: Bearer '+$wh.token) | & curl.exe -q --silent --fail --max-time 3 --ssl-revoke-best-effort --cacert $wh.caFile -X POST -H '@-' ($wh.server+'/cloud/environment/'+$wh.device+'/binding-stage/'+$stage) *> $null } catch {} }"
    : "  function Send-BindingStage($stage) { try { $null = Invoke-WebRequest -UseBasicParsing -Method Post -Uri ($wh.server+'/cloud/environment/'+$wh.device+'/binding-stage/'+$stage) -Headers @{Authorization=('Bearer '+$wh.token)} -MaximumRedirection 0 -TimeoutSec 2 -ErrorAction Stop } catch {} }",
  "  Send-BindingStage 'bind_windows_started'",
  ...assistantPreflight(data.assistant_cli, true),
  "  try { $bundle="+download+" | ConvertFrom-Json -ErrorAction Stop }",
  tr("app.0dace6fec8"),
  tr("app.533faecf33"),
  "  Send-BindingStage 'bind_setup_started'",
  "  try { & ([scriptblock]::Create([string]$bundle.bootstrap)) $wh $bundle }",
  "  catch { if (!$wh.preflightFailed) { Send-BindingStage 'bind_setup_failed' }; throw ($_.Exception.Message.Replace($wh.token,'[REDACTED]')) }",
  tr("app.4403a0d667"),
  "}",
 ].join("\n");
}
function shellPairing(data,location){
 const path=cleanCodexLocation(location);
  return `agentteam_connect() (
  ${data.pairing_ca ? `umask 077
  agentteam_cert_dir="$HOME/.local/share/agentteam/trust"
  mkdir -p "$agentteam_cert_dir" || return 1
  AGENTTEAM_CA_FILE="$agentteam_cert_dir"/${shellQuote(data.device_id+".crt")}
  printf '%s' ${shellQuote(data.pairing_ca)} > "$AGENTTEAM_CA_FILE" || return 1
  export AGENTTEAM_CA_FILE CURL_CA_BUNDLE="$AGENTTEAM_CA_FILE"` : ""}
  agentteam_report() {
    printf '%s\\n' ${shellQuote("Authorization: Bearer "+data.device_token)} | curl -q -fsS --max-time 2 -X POST -H @- ${shellQuote(data.server_url.replace(/\/$/,"")+"/cloud/environment/"+data.device_id+"/binding-stage/")}"$1" >/dev/null 2>&1 || :
  }
  agentteam_report bind_shell_started
  ${assistantPreflight(data.assistant_cli, false).join("\n  ")}
  trap 'agentteam_rc=$?; if [ "$agentteam_rc" -ne 0 ]; then agentteam_report bind_shell_failed; fi' EXIT
  agentteam_requested=${shellQuote(path)}
  agentteam_home=${shellQuote(data.codex_home || "")}
  [ -z "$agentteam_home" ] || export CODEX_HOME="$agentteam_home"
  ${posixDiscovery()}
  agentteam_report bind_codex_found
  printf '${tr("app.cdfd0b34e4")} Codex: %s\\n${tr("app.5f76b2bf82")}: %s\\n' "$agentteam_codex" "$agentteam_version"
  cd -- "$agentteam_dir" || return 1
  ${posixBackground(data)}
)
agentteam_connect
agentteam_status=$?
unset -f agentteam_connect
(exit "$agentteam_status")`;
}
$("probe-device").addEventListener("click",async()=>{
 if(!state.selected)return;const b=$("probe-device");if(b.disabled || b.dataset.busy==="1")return;const unlock=lockButton(b,tr("app.3a1abf3422"));
 try{await api(`/api/devices/${state.selected.device_id}/probe`,{method:"POST",body:{}});await refresh();}catch(e){toast(e.message);}finally{unlock();}
});
$("copy-diagnostics").addEventListener("click",async()=>{
 const d=state.devices.find(d=>d.id===state.selected?.device_id);
 const report={device_id:d?.id,thread_id:state.selected?.id,health:d?.health,web_connected:state.webOnline,last_event_at:state.lastEventAt,error:state.lastError,deliveries:state.selected?.deliveries?.map(({payload_hash,error,...r})=>r)};
 try{await copyText(JSON.stringify(report,null,2));toast(tr("app.d7a9e1bf86"));}catch{toast(tr("app.9490052148"));}
});
setInterval(()=>{
 if(state.lastEventAt && Date.now()-new Date(state.lastEventAt)>45000)setConnection(false);
 renderDiagnostics();
 if(state.csrf && state.selected && !document.hidden)renderThreadSync();
},1000);
setInterval(()=>{if(state.csrf && !document.hidden)refresh().catch(()=>{});},30000);
// Native desktop turns can occur without events on this observer's app connection.
function pollSelectedThread(){
 if(state.csrf && state.selected && !document.hidden)void loadThreadSettings(state.selected);
 if(!state.csrf || !state.selected || state.selected.draft || document.hidden || state.threadReads.has(`${state.selected.device_id}/${state.selected.id}`))return;
 if(!state.lastBodyAt || Date.now()-state.lastBodyAt>=10000)refreshSelectedThread().catch(()=>{});
}
setInterval(pollSelectedThread,5000);

document.addEventListener?.("visibilitychange",()=>{
 if(document.hidden){clearTimeout(state.bodyTimer);state.bodyTimer=null;}
 else if(state.csrf){refresh().catch(()=>{});adminAutoRefresh();}
});


function leaveAdmin(){state.adminQueued=false;state.adminOpen=false;state.adminVersion++;$("admin-panel").hidden=true;}
function adminTable(target,headers,rows){
 const root=$(target);root.replaceChildren();
 if(!rows.length){root.append(node("p","fine",tr("app.497c85690c")));return;}
 const table=node("table","admin-table"),head=node("thead"),tr=node("tr");
 for(const header of headers){const th=node("th","",header);th.scope="col";tr.append(th);}head.append(tr);table.append(head);
 const body=node("tbody");for(const row of rows){const tr=node("tr");for(const cell of row)tr.append(node("td","",String(cell)));body.append(tr);}table.append(body);root.append(table);
}
const accountColumns = [
 ["email",tr("app.045cae804b"),210], ["sessions",tr("app.c8e74b949c"),124], ["last_login",tr("app.c85b3a16f0"),165], ["last_seen",tr("app.5de8778457"),165],
 ["devices",tr("app.22dff75076"),150], ["binding",tr("app.a55933513a"),210],
 ["active_threads",tr("app.1bd6d27c4a"),122], ["threads",tr("app.ef3cbace81"),100], ["active_collaborations",tr("app.853607a1c6"),122], ["collaborations",tr("app.e3630e3958"),100],
 ["sends",tr("app.b747b01bc0"),110], ["accepted",tr("app.22f1fe883d"),175], ["logins",tr("app.a2bd7b5251"),145], ["requests",tr("app.1b0cf2dfec"),145], ["bytes",tr("app.ca1c069b2e"),115],
];
let accountSort = "last_seen", accountDirection = "desc";
const accountWidths = new Map();

function accountTable(rows) {
 const root = $("admin-accounts");
 if (!root.firstElementChild && !rows.length) {
   adminTable("admin-accounts", [], []);
   return;
 }
 let table = root.firstElementChild;
 if (table?.tagName !== "TABLE") {
   table = node("table","admin-table account-stats");
   const columns = node("colgroup"), head = node("thead"), header = node("tr");
   function setWidth(index, value) {
     const [key] = accountColumns[index];
     accountWidths.set(key, Math.max(72, Math.min(720, Math.round(value))));
     columns.children[index].style.width = accountWidths.get(key) + "px";
     table.style.width = accountColumns.reduce((sum,[id,,size]) => sum + (accountWidths.get(id) || size),0) + "px";
   }
   accountColumns.forEach(([key,label,size],index) => {
     columns.append(node("col"));
     const th = node("th"), sort = node("button","account-sort"), grip = node("span","account-resize");
     th.scope = "col";
     sort.type = "button";
     sort.textContent = label;
     sort.addEventListener("click", () => {
       accountDirection = accountSort === key && accountDirection === "asc" ? "desc" : "asc";
       accountSort = key;
       state.adminPage = 1;
       void loadAdmin().catch(()=>{});
     });
     grip.tabIndex = 0;
     grip.setAttribute("role","separator");
     grip.setAttribute("aria-orientation","vertical");
     grip.setAttribute("aria-label",tr("app.f65c42a254")+label+tr("app.ed77f8b77d"));
     grip.title = tr("app.1a61d03537");
     grip.addEventListener("pointerdown", e => {
       if (e.button !== 0) return;
       e.preventDefault();
       grip.setPointerCapture(e.pointerId);
       const start = e.clientX, width = th.getBoundingClientRect().width;
       grip.onpointermove = event => setWidth(index,width+event.clientX-start);
       grip.onlostpointercapture = () => {grip.onpointermove = null;};
     });
     grip.addEventListener("keydown", e => {
       if (!["ArrowLeft","ArrowRight"].includes(e.key)) return;
       e.preventDefault();
       setWidth(index,th.getBoundingClientRect().width + (e.key === "ArrowRight" ? 16 : -16));
     });
     th.append(sort,grip);
     header.append(th);
     setWidth(index, accountWidths.get(key) || size);
   });
   head.append(header);
   table.append(columns,head,node("tbody"));
   root.replaceChildren(table);
 }
 accountColumns.forEach(([key],index) => {
   const th = table.tHead.rows[0].cells[index];
   th.setAttribute("aria-sort",key === accountSort ? (accountDirection === "asc" ? "ascending" : "descending") : "none");
 });
 const body = table.tBodies[0];
 body.replaceChildren();
 for (const values of rows) {
   const tr = node("tr");
   for (const value of values) {
     const cell = node("td","",String(value));
     cell.title = cell.textContent;
     tr.append(cell);
   }
   body.append(tr);
 }
 if (!rows.length) {
   const tr=node("tr"), cell=node("td","fine",tr("app.497c85690c"));
   cell.colSpan=accountColumns.length;
   tr.append(cell);body.append(tr);
 }
}

function adminBytes(value){return value>=1048576?`${(value/1048576).toFixed(2)} MiB`:`${((value||0)/1024).toFixed(1)} KiB`;}
async function loadAdminOnce(){
 if(!state.isAdmin || !state.adminOpen)return;
 const generation=state.generation,version=++state.adminVersion;
 rememberAdminPosition();
 $("admin-status").textContent=tr("app.6be270b353");
 const params=new URLSearchParams({page:state.adminPage,sort:accountSort,direction:accountDirection,q:$("admin-search").value.trim(),days:$("admin-days").value || "30"});
 try{
  const data=await api(`/api/admin/stats?${params}`);
  if(generation!==state.generation || version!==state.adminVersion || !state.adminOpen || !state.isAdmin)return;
  state.adminPage=data.page;state.adminPages=data.pages;rememberAdminPosition();
  const summary=$("admin-summary");summary.replaceChildren();
  for(const [label,value] of [[tr("app.bf70bcf75e"),data.summary.accounts],[tr("app.c8e74b949c"),data.summary.sessions],[tr("app.1eb53c05c9"),`${data.summary.online_devices} / ${data.summary.devices}`],[tr("app.afece65ec7"),data.summary.threads],[tr("app.b747b01bc0"),data.summary.sends]]){
   const card=node("div","admin-stat");card.append(node("strong","",String(value)),node("span","fine",label));summary.append(card);
  }
  accountTable(data.accounts.map(a=>[a.email,a.sessions,clockTime(a.last_login),clockTime(a.last_seen),`${a.online_devices} / ${a.devices}`,a.last_binding_stage ? `${bindingLabels[a.last_binding_stage] || a.last_binding_stage} · ${clockTime(a.last_binding_at)}` : tr("app.d324154c86"),a.active_threads,a.threads,a.active_collaborations,a.collaborations,a.sends,`${a.accepted} / ${a.rejected} / ${a.unknown}`,`${a.logins} / ${a.login_failures}`,`${a.api_requests} / ${a.api_errors}`,adminBytes(a.response_bytes)]));
  adminTable("admin-daily",[tr("app.517db2a981"),tr("app.645b934deb"),tr("app.e4343921c9"),tr("app.cab51fb48b"),tr("app.cb311ff0a6"),tr("app.bca900e904"),tr("app.ca1c069b2e"),tr("app.39a4c5c90b")],data.days.map(d=>[d.date,d.logins,d.login_failures,d.api_requests,d.api_errors,d.syncs,adminBytes(d.response_bytes),`${d.api_requests?Math.round(d.duration_ms/d.api_requests):0} ms`]));
  adminTable("admin-events",[tr("app.8b6ff49851"),tr("app.311bb313fd"),tr("app.c560201b33"),tr("app.e1506406a5")],data.events.map(e=>[clockTime(e.at),e.email,({login:tr("app.645b934deb"),logout:tr("app.3ab8cc1593"),login_failed:tr("app.e4343921c9")})[e.kind] || [cliLabels[e.assistant_cli], bindingLabels[e.kind] || e.kind].filter(Boolean).join(" · "),e.device_id || "—"]));
  $("admin-status").textContent=`${tr("app.7153f0918a")} ${clockTime(data.server_time)} · ${tr("app.1e2df9c307")}/API ${tr("app.84b978b595")} ${clockTime(data.since)} · ${tr("app.dc83103f7b")} ${data.total} ${tr("app.f004f1d84c")} · ${tr("app.dece749c08")}`;
  $("admin-page").textContent=`${tr("app.af50a0fe2a")} ${data.page} / ${data.pages} ${tr("app.d24d3c9946")}`;
  $("admin-prev").disabled=data.page<=1;$("admin-next").disabled=data.page>=data.pages;
 }catch(error){
  if(generation!==state.generation || version!==state.adminVersion || !state.adminOpen)return;
  if(error.code==="HTTP_403"){state.isAdmin=false;$("admin-open").hidden=true;leaveAdmin();showOverview();}
  $("admin-status").textContent=`${tr("app.9f2a4477c7")}${error.message}`;throw error;
 }
}
async function openAdmin(position={}){
 if(!state.isAdmin)return;
 showOverview();state.adminOpen=true;state.adminPage=Math.max(1,Number(position.page)||1);
 $("admin-search").value=String(position.q || "").slice(0,200);
 if(["7","30","90"].includes(position.days))$("admin-days").value=position.days;
 $("welcome").hidden=true;$("admin-panel").hidden=false;$("current-title").textContent=tr("app.87354adb1c");$("sidebar").classList.remove("open");
 rememberAdminPosition();await loadAdmin();
}
async function loadAdmin({automatic=false}={}){
 if(!state.csrf || !state.isAdmin || !state.adminOpen)return;
 if(state.adminFlight){
  if(!automatic){state.adminVersion++;state.adminQueued=true;rememberAdminPosition();}
  return state.adminFlight.promise;
 }
 const flight={generation:state.generation,promise:null};state.adminFlight=flight;
 flight.promise=(async()=>{
  do {
   state.adminQueued=false;
   try{await loadAdminOnce();}catch(error){if(!state.adminQueued)throw error;}
  }while(state.adminFlight===flight && flight.generation===state.generation && state.adminQueued && state.csrf && state.isAdmin && state.adminOpen);
 })();
 try{return await flight.promise;}finally{if(state.adminFlight===flight)state.adminFlight=null;}
}
function adminAutoRefresh(){
 if(state.csrf && state.isAdmin && state.adminOpen && !document.hidden && !state.adminFlight)loadAdmin({automatic:true}).catch(()=>{});
}
setInterval(adminAutoRefresh,5000);
$("admin-open").addEventListener("click",()=>withBusyButton($("admin-open"),tr("app.4927a53bcc"),()=>openAdmin()));
$("admin-close").addEventListener("click",showOverview);
$("admin-refresh").addEventListener("click",()=>withBusyButton($("admin-refresh"),tr("app.a0bacec44f"),loadAdmin));
$("admin-search-form").addEventListener("submit",e=>{e.preventDefault();return withBusyButton($("admin-search-submit"),tr("app.d302f90b09"),async()=>{state.adminPage=1;await loadAdmin();});});
$("admin-days").addEventListener("change",()=>loadAdmin().catch(e=>toast(e.message)));
for(const [id,delta] of [["admin-prev",-1],["admin-next",1]])$(id).addEventListener("click",()=>withBusyButton($(id),tr("app.4927a53bcc"),async()=>{state.adminPage=Math.max(1,Math.min(state.adminPages,state.adminPage+delta));await loadAdmin();}));


function threadIndicator(t){
 const online=state.devices.some(d=>d.id===t.device_id && d.online),fresh=!t.external || validTime(t.last_synced_at) && Date.now()-new Date(t.last_synced_at).getTime()<90000;
 const spinning=online && fresh && ["running","submitting","external_running"].includes(t.status);
 const indicator=node("span",`thread-indicator ${spinning?"is-spinning":""}`,spinning?"":t.status==="approval"?"!":t.status==="unknown" || t.status==="external_running"?"?":"·");
 indicator.title=!online?tr("app.2d28d6d3a6"):t.status==="approval"?tr("app.d2f8459c7b"):spinning?tr("app.5a9d406287"):statusText(t.status);indicator.setAttribute?.("aria-label",indicator.title);return indicator;
}
function saveCurrentDraft(){
 if(!state.selected || state.forgottenDevices.has(state.selected.device_id))return;const key=`${state.selected.device_id}/${state.selected.id}`,text=$("input").value;
 state.textDrafts.delete(key);if(text)state.textDrafts.set(key,text);while(state.textDrafts.size>32)state.textDrafts.delete(state.textDrafts.keys().next().value);
}
function attachmentRetry(t,key){
 const pending=state.pending.get(key);
 return !!pending && (clientFor(t).clientManaged || pending.files?.length>0);
}
function renderImagePreviews(){
 const root=$("image-previews");root.replaceChildren();const t=state.selected;if(!t)return;
 const key=`${t.device_id}/${t.id}`,images=state.imageDrafts.get(key) || [];
 const busy=state.inflight.has(key) || state.preparingImages.has(key) || attachmentRetry(t,key);
 for(const image of images){
  const card=node("div","image-preview"),img=node("img");
  img.src=image.data_url;img.alt=image.name;
  const remove=button(tr("app.6135d4159e"),"text-button",()=>{
   state.imageDrafts.set(key,(state.imageDrafts.get(key)||[]).filter(v=>v!==image));renderImagePreviews();
  });
  remove.disabled=busy;
  card.append(img,node("small","",image.name),remove);root.append(card);
 }
 for(const file of state.fileDrafts.get(key) || []){
  const remove=button(tr("app.6135d4159e"),"text-button",()=>{
   state.fileDrafts.set(key,(state.fileDrafts.get(key) || []).filter(entry=>entry!==file));
   renderImagePreviews();
  });
  remove.disabled=busy;
  const card=node("div","image-preview");card.append(node("small","",file.name),remove);root.append(card);
 }
 $("attach-image").disabled=busy;
}
function addFileAttachments(files){
 const t=state.selected;
 if(!t || !files.length)return;
 const key=`${t.device_id}/${t.id}`,candidate=(state.fileDrafts.get(key) || []).concat(files);
 if(state.inflight.has(key) || attachmentRetry(t,key))return;
 if(candidate.length>attachmentCount || candidate.some(f=>!f.size) || candidate.reduce((bytes,f)=>bytes+f.size,0)>attachmentLimit){
  toast(tr("app.5a8305f51d"));return;
 }
 state.fileDrafts.set(key,candidate);renderImagePreviews();
}
$("attach-file").addEventListener("click",()=>$("attachment-files").click());
$("attachment-files").addEventListener("change",event=>{
 const files=[...event.target.files];event.target.value="";
 addFileAttachments(files);
});
async function compressImage(file){
 if(!["image/png","image/jpeg","image/webp","image/gif"].includes(file.type) || file.size>20*1024*1024)throw new Error(tr("app.d8973e3b7c"));
 const bitmap=await createImageBitmap(file);try{
  if(!bitmap.width || !bitmap.height || bitmap.width*bitmap.height>40000000)throw new Error(tr("app.4f20fb38f2"));
  const canvas=document.createElement("canvas"),scale=Math.min(1,1600/Math.max(bitmap.width,bitmap.height));canvas.width=Math.max(1,Math.round(bitmap.width*scale));canvas.height=Math.max(1,Math.round(bitmap.height*scale));
  const ctx=canvas.getContext("2d");if(!ctx)throw new Error(tr("app.c5bc505f5f"));ctx.fillStyle="#ffffff";ctx.fillRect(0,0,canvas.width,canvas.height);ctx.drawImage(bitmap,0,0,canvas.width,canvas.height);
  const encode=(type,quality)=>new Promise((resolve,reject)=>canvas.toBlob(blob=>blob?resolve(blob):reject(new Error(tr("app.07be2aff49"))),type,quality));
  let blob=await encode(file.type==="image/png"?"image/png":"image/jpeg",0.85);
  for(const quality of [0.85,0.65,0.45]){if(blob.size<=1024*1024)break;blob=await encode("image/jpeg",quality);}
  if(blob.size>1024*1024)throw new Error(tr("app.61539badac"));
  const data_url=await new Promise((resolve,reject)=>{const reader=new FileReader();reader.onload=()=>resolve(reader.result);reader.onerror=()=>reject(new Error(tr("app.c72ad3f4aa")));reader.readAsDataURL(blob);});
  return {data_url,name:file.name || tr("app.9c93ffa41a")};
 }finally{bitmap.close();}
}
async function addImageFiles(files){
 const t=state.selected;if(!t){toast(tr("app.e07b8ca5f6"));return;}
 const generation=state.generation,key=`${t.device_id}/${t.id}`;
 if(state.preparingImages.has(key) || state.inflight.has(key) || attachmentRetry(t,key))return;
 const current=state.imageDrafts.get(key) || [],batch=[...files];if(!batch.length)return;
 if(batch.length+current.length>4){toast(tr("app.a04b57812b"));return;}
 state.preparingImages.add(key);renderImagePreviews();renderChat();
 try{
  const ready=[];for(const file of batch)ready.push(await compressImage(file));
  if(generation!==state.generation || state.forgottenDevices.has(t.device_id))return;
  const retained=state.imageDrafts.get(key) || [],total=[...state.imageDrafts.values()].flat().concat(ready).reduce((n,i)=>n+i.data_url.length*2,0);
  if(total>16*1024*1024)throw new Error(tr("app.78216d56e5"));
  state.imageDrafts.set(key,retained.concat(ready));
 }catch(error){if(generation===state.generation)toast(error.message);}
 finally{if(generation===state.generation){state.preparingImages.delete(key);if(sameThread(state.selected,t)){renderImagePreviews();renderChat();}}}
}
$("attach-image").addEventListener("click",()=>$("image-files").click());
$("image-files").addEventListener("change",async()=>{const files=[...($("image-files").files||[])];$("image-files").value="";await addImageFiles(files);});
$("input").addEventListener("input",saveCurrentDraft);
$("input").addEventListener("paste",event=>{const files=[...(event.clipboardData?.items || [])].filter(i=>i.kind==="file" && i.type.startsWith("image/")).map(i=>i.getAsFile()).filter(Boolean);if(files.length){event.preventDefault();addImageFiles(files);}});
$("composer").addEventListener("dragover",event=>{if(event.dataTransfer?.types?.includes("Files"))event.preventDefault();});
$("composer").addEventListener("drop",event=>{
 const files=[...(event.dataTransfer?.files || [])];if(!files.length)return;
 event.preventDefault();
 const isPhoto=file=>/^image\/(png|jpeg|gif|webp)$/.test(file.type);
 addFileAttachments(files.filter(file=>!isPhoto(file)));
 void addImageFiles(files.filter(isPhoto));
});

$("diagnostics").open=false;
function fitVisualViewport(){
 const viewport=window.visualViewport;if(!viewport || !document.documentElement)return;
 document.documentElement.style.setProperty("--app-height",`${Math.round(viewport.height)}px`);
 document.documentElement.classList.toggle("keyboard-open",viewport.height<window.innerHeight-120);
}
window.visualViewport?.addEventListener("resize",fitVisualViewport);fitVisualViewport();

function openRenameDevice(device){
 state.renamingDevice={id:device.id};$("rename-device-input").value=device.name;
 $("rename-device-dialog").showModal();$("rename-device-input").focus();
}
$("rename-device-form").addEventListener("submit",async event=>{
 event.preventDefault();const editing=state.renamingDevice,b=$("rename-device-save");if(!editing || b.disabled)return;
 const name=$("rename-device-input").value.trim();if(!name){toast(tr("app.e14340d65c"));return;}
 const generation=state.generation,unlock=lockButton(b,tr("app.ff509c9ba0"));
 try{
  const saved=await api(`/api/devices/${editing.id}`,{method:"PATCH",body:{name}});
  if(generation!==state.generation)return;
  const device=state.devices.find(d=>d.id===editing.id);if(device)device.name=saved.name;
  renderDevices();renderThreads();if(state.selected)renderChat();
  if(state.renamingDevice===editing){$("rename-device-dialog").close();state.renamingDevice=null;}
  toast(tr("app.ca638d4313"));
 }catch(error){if(generation===state.generation)toast(error.message);}finally{unlock();}
});

function renderFileAttachments(item,thread,files,existing=new Map(),assistant=false){
 const gallery=node("div","attachment-cards");
 for(const file of files){
  const identity=`${thread.device_id}/${thread.id}/${file.id}/${file.output_turn || ""}`;
  if(existing.has(identity)){gallery.append(existing.get(identity));continue;}
  const card=node("div","attachment-card"),name=node("span","attachment-name",file.name || tr("app.c7225dbf10"));
  card.dataset.fileId=identity;
  const fileURL=`/api/threads/${encodeURIComponent(thread.device_id)}/${encodeURIComponent(thread.id)}/files/${encodeURIComponent(file.id)}`;
  const base=file.output_turn ? fileURL+"?turn="+encodeURIComponent(file.output_turn) : fileURL;
  const kind=file.mimeType || "",image=/^image\/(png|jpeg|gif|webp|bmp)$/.test(kind),video=/^video\/(mp4|webm|ogg)$/.test(kind);
  if(image){const link=node("a");link.href=base;link.target="_blank";link.rel="noopener noreferrer";const img=node("img");img.src=base;img.alt=file.name || tr("app.d24c10d37d");img.loading="lazy";link.append(img);card.append(link);}
  else if(video){const player=node("video");player.controls=true;player.preload="none";player.src=base;card.append(player);}
  const actions=node("div","attachment-actions");actions.append(name);
  if(assistant && /\.html$/i.test(file.name || "")){
   const preview=node("button","text-button",tr("chart.preview"));
   preview.type="button";
   preview.dataset.chartHref=base;
   preview.dataset.chartName=file.name;
   preview.setAttribute("aria-haspopup","dialog");
   actions.append(preview);
  }
  if(!image && !video && (/^text\//.test(kind) || /\.(txt|md|json|csv|log|go|py|js|ya?ml)$/i.test(file.name || ""))){
   actions.append(button(tr("app.13d61fea9f"),"text-button",async()=>{
    const preview=node("pre","file-text-preview",tr("app.86b6d0d630"));card.append(preview);
    try{const response=await fetch(base,{credentials:"same-origin",redirect:"error"});if(!response.ok)throw new Error(tr("app.e83d8be0c1"));const text=await response.text();preview.textContent=text.slice(0,120000)+(text.length>120000?tr("app.50211d0a1e"):"");}catch(error){preview.textContent=error.message;}
   }));
  }
  const download=node("a","attachment-download",tr("app.4673a23061"));download.href=base+(file.output_turn ? "&" : "?")+"download=1";download.download=file.name || "attachment";actions.append(download);card.append(actions);gallery.append(card);
 }
 item.append(gallery);
}
function readFileBase64(file){return new Promise((resolve,reject)=>{const r=new FileReader();r.onload=()=>resolve(String(r.result).split(",")[1]);r.onerror=()=>reject(new Error(tr("app.fe832191e3")));r.readAsDataURL(file);});}
