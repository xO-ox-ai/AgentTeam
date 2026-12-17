// WorkBuddy provides a single PC assistant for the authorized account.
export function createWorkBuddy({api, tr, copyText}) {
  const el = name => document.getElementById("wb-" + name);
  const label = key => tr("wb." + key);
  const dialog = document.getElementById("workbuddy-dialog");
  const endpoint = "/api/workbuddy";
  const problems = new Set(["invalid","unavailable","busy","reauthorize","invalidGrant","missingScope",
    "differentAccount","expired","changed","storage","uncertain","denied","setup","https","origin","offlineHelp"]);
  let epoch = 0, timer, link, busy = false, online = false, waiting = 0;
  const post = (action, body = {}) => api(endpoint + "/" + action, {
    method:"POST", body:{revision:link?.revision || "", ...body}
  });
  function notice(key) {
    el("alert").hidden = !key;
    el("alert").textContent = key ? label(problems.has(key) ? key : "unavailable") : "";
  }
  function status(key) {
    el("status").textContent = label(key);
  }
  function controls() {
    for (const name of ["probe","refresh","relink","unlink","retry"]) el(name).disabled = busy;
    el("authorize").disabled = el("relink").disabled = busy || !link?.secure;
    el("send").disabled = busy || !online || !link?.request_id || !el("text").value.trim();
  }
  function clear() {
    epoch++;
    clearTimeout(timer);
    waiting = 0;
    link = null;
    busy = online = false;
    el("text").readOnly = false;
    for (const field of ["text","client","secret","callback"]) el(field).value = "";
    el("history").replaceChildren();
    el("copy").textContent = label("copy");
    el("setup").hidden = el("connected").hidden = el("retry").hidden = true;
    notice("");
    status("loading");
  }
  function reset() {
    if (dialog.open) dialog.close();
    clear();
    el("device").hidden = true;
    delete el("device").dataset.online;
  }
  function renderMessages(messages) {
    const list = el("history");
    const atEnd = list.scrollHeight - list.scrollTop - list.clientHeight < 36;
    const entries = messages.map(message => {
      const item = document.createElement("article");
      const by = document.createElement("small");
      const user = message.role === "user";
      if (user) item.dataset.user = "";
      const when = new Date(message.created_at);
      by.textContent = (user ? label("user") : "WorkBuddy") +
        (Number.isNaN(when.getTime()) ? "" : " · " + when.toLocaleString());
      item.append(by, message.msg_type === "text" && message.content?.length
        ? message.content.join("\n") : label("client"));
      return item;
    });
    list.replaceChildren(...entries);
    if (!entries.length) list.textContent = label("empty");
    if (atEnd) list.scrollTop = list.scrollHeight;
  }
  async function loadMessages(version) {
    const result = await post("history");
    if (version !== epoch) return;
    if (result.problem) {
      if (["changed","reauthorize"].includes(result.problem)) {
        online = false;
        delete el("device").dataset.online;
        el("history").replaceChildren();
        status("unknown");
      }
      waiting = 0;
      notice(result.problem);
      return;
    }
    renderMessages(result.messages);
    if (waiting && result.messages.at(-1)?.role === "assistant" &&
        result.messages.some(message => message.message_id === waiting.id)) {
      waiting = 0;
      status("ready");
    }
  }
  // Poll only after an explicit task, for a bounded period while visible.
  function schedule(version) {
    clearTimeout(timer);
    if (!waiting || Date.now() > waiting.until || !dialog.open || document.hidden) return;
    timer = setTimeout(() => {
      if (version === epoch && dialog.open && !document.hidden) void run(loadMessages);
    }, 5000);
  }
  async function probe(version) {
    status("checking");
    online = false;
    delete el("device").dataset.online;
    const result = await post("probe");
    if (version !== epoch) return;
    if (result.problem) {
      status("unknown");
      notice(result.problem);
      return;
    }
    online = result.online === true;
    status(online ? "ready" : "offline");
    if (online) el("device").dataset.online = "";
    else notice("offlineHelp");
    await loadMessages(version);
  }
  async function run(operation) {
    if (busy || !dialog.open) return;
    const version = epoch;
    busy = true;
    clearTimeout(timer);
    controls();
    notice("");
    try {
      await operation(version);
    } catch {
      if (version !== epoch) return;
      waiting = 0;
      notice("unavailable");
      if (!link) el("retry").hidden = false;
      status("unknown");
    } finally {
      if (version === epoch) {
        busy = false;
        controls();
        schedule(version);
      }
    }
  }
  async function open(outcome = "") {
    clear();
    if (!dialog.open) dialog.showModal();
    dialog.scrollTop = 0;
    await run(async version => {
      const info = await api(endpoint);
      if (version !== epoch) return;
      if (info.problem) {
        status("unknown");
        notice(info.problem);
        el("retry").hidden = false;
        return;
      }
      link = info;
      if (new URL(link.callback).origin !== location.origin || !window.isSecureContext) {
        link.secure = false;
        status("unknown");
        return notice(window.isSecureContext ? "origin" : "https");
      }
      el("device").hidden = !link.linked;
      el("setup").hidden = !!link.linked;
      el("connected").hidden = !link.linked;
      el("personal").hidden = !!link.configured;
      el("callback").value = link.callback;
      el("scopes").textContent = link.scopes.split(" ").join("\n");
      for (const key of ["client","secret"]) {
        el(key).required = !link.configured;
        el(key).disabled = !link.secure || link.configured;
      }
      status(link.linked ? "bound" : link.configured ? "unbound" : "setup");
      if (!link.secure) return notice("https");
      if (outcome && outcome !== "linked") return notice(outcome);
      if (link.linked) await probe(version);
    });
  }
  async function authorize(version) {
    if (!link?.secure) return notice("https");
    const app = link.configured ? {} : {
      client_id:el("client").value.trim(), client_secret:el("secret").value.trim()
    };
    el("secret").value = "";
    const result = await post("start", app);
    if (version !== epoch) return;
    if (result.problem) return notice(result.problem);
    const target = new URL(result.url);
    if (target.origin !== "https://www.workbuddy.cn" || target.pathname !== "/openapi/v2/authorize" ||
        target.username || target.password) return notice("invalid");
    location.assign(target.href);
  }
  async function send(version) {
    const text = el("text").value.trim();
    if (!online || !link?.request_id || !text) return;
    el("text").readOnly = true;
    let result;
    try {
      result = await post("send", {text, request_id:link.request_id});
    } catch {
      result = {problem:"uncertain"};
    }
    if (version !== epoch) return;
    el("text").readOnly = false;
    if (!result.message_id || !result.request_id) {
      waiting = 0;
      if (!result.problem || ["uncertain","changed"].includes(result.problem)) link.request_id = "";
      return notice(result.problem || "uncertain");
    }
    link.request_id = result.request_id;
    el("text").value = "";
    status("sent");
    waiting = {id:result.message_id, until:Date.now() + 120000};
    await loadMessages(version);
  }
  async function enter() {
    reset();
    if (!globalThis.location) return;
    const hash = /^#workbuddy=([A-Za-z]+)$/.exec(location.hash);
    if (hash) {
      history.replaceState(null, "", location.pathname + location.search);
      return open(hash[1]);
    }
    const version = epoch;
    try {
      const info = await api(endpoint);
      if (version === epoch) el("device").hidden = !info.linked;
    } catch { /* The pairing dialog offers an explicit retry. */ }
  }

  el("open").addEventListener("click", () => {
    document.getElementById("device-dialog").close();
    void open();
  });
  el("device").addEventListener("click", () => void open());
  el("retry").addEventListener("click", () => void open());
  el("close").addEventListener("click", () => dialog.close());
  dialog.addEventListener("close", () => { if (!dialog.open) clear(); });
  el("setup").addEventListener("submit", event => { event.preventDefault(); void run(authorize); });
  el("copy").addEventListener("click", async () => {
    const version = epoch;
    try {
      await copyText(el("callback").value);
      if (version === epoch) el("copy").textContent = label("copied");
    } catch { if (version === epoch) el("callback").select(); }
  });
  el("relink").addEventListener("click", () => void run(authorize));
  el("probe").addEventListener("click", () => void run(probe));
  el("refresh").addEventListener("click", () => void run(loadMessages));
  el("text").addEventListener("input", controls);
  el("compose").addEventListener("submit", event => { event.preventDefault(); void run(send); });
  el("unlink").addEventListener("click", () => {
    if (!confirm(label("unlinkConfirm"))) return;
    void run(async version => {
      const result = await post("unlink");
      if (version !== epoch) return;
      if (result.problem) return notice(result.problem);
      reset();
    });
  });
  document.addEventListener("visibilitychange", () => { if (!busy) schedule(epoch); });
  return {enter, reset};
}
