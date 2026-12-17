// WorkBuddy provides a single PC assistant for the authorized account.
export function createWorkBuddy({api, tr, copyText}) {
  const el = name => document.getElementById("wb-" + name);
  const label = key => tr("wb." + key);
  const dialog = document.getElementById("workbuddy-dialog");
  const endpoint = "/api/workbuddy";
  const problems = new Set(["invalid","unavailable","busy","reauthorize","invalidGrant","missingScope",
    "teamPending","siteHelp","manualCopy","differentAccount","expired","changed","storage","uncertain","denied","setup","https","origin","offlineHelp"]);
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
    for (const name of ["probe","refresh","relink","unlink","retry","next","back"]) el(name).disabled = busy;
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
    page = result = "";
    el("status").hidden = false;
    el("title").textContent = label("title");
    el("progress").hidden = el("count").hidden = true;
    el("copy").textContent = label("copy");
    el("technical").open = false;
    el("copy-note").textContent = label("copyNote");
    el("note").value = "";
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
  // Only the step count survives the OAuth round trip. Never cache app credentials in the browser.
  const flowKey = "workbuddy.flow";
  const shortFlow = ["welcome","access","test"];
  const fullFlow = ["welcome","portal","settings","access","test"];
  let flow = fullFlow, page = "", result = "";
  function showStep(name) {
    page = name;
    if (name === "welcome") flow = link.configured ? shortFlow : fullFlow;
    const index = flow.indexOf(name);
    const progress = el("progress");
    el("setup").hidden = false;
    el("connected").hidden = true;
    el("status").hidden = true;
    el("retry").hidden = true;
    el("title").textContent = label("wizard");
    el("count").hidden = progress.hidden = index < 0;
    el("count").textContent = (index + 1) + " / " + flow.length;
    progress.replaceChildren(...flow.map((key, n) => {
      const step = document.createElement("li");
      const point = document.createElement("span");
      point.textContent = n < index ? "✓" : String(n+1);
      if (n < index) step.dataset.done = "";
      if (n === index) step.setAttribute("aria-current", "step");
      step.append(point, label(key+"Step"));
      return step;
    }));
    for (const section of [...fullFlow,"team"]) el(section).hidden = section !== name;
    const personal = !link.configured;
    el("alternatives").hidden = el("site-hint").hidden = el("personal").hidden = !personal;
    el("grants").hidden = personal;
    for (const field of ["client","secret"]) {
      el(field).disabled = !personal || name !== "access";
    }
    if (name !== "access") el("secret").value = "";
    el("authorize").hidden = name !== "access";
    el("platform").hidden = name !== "portal";
    el("back").textContent = label("back");
    el("back").hidden = name === "welcome" || name === "test";
    el("next").hidden = name === "access" || name === "portal" || name === "test";
    el("next").textContent = label(({welcome:"proceed",team:"checkSite",settings:"hasKeys"})[name] || "next");
    if (name === "settings") el("copy").textContent = label("copy");
    if (name === "team") {
      el("copy-note").textContent = label("copyNote");
      el("note").value = label("teamNote")
        .replace("{portal}", el("platform").href)
        .replace("{callback}", link.callback)
        .replace("{scopes}", link.scopes)
        .replaceAll("{prefix}", "AGENTTEAM");
    }
    notice("");
    controls();
    el(name).querySelector("h3").focus({preventScroll:true});
    el("pages").scrollTop = dialog.scrollTop = 0;
  }
  function goTo(name) {
    if (!busy && dialog.open && link && !link.linked) showStep(name);
  }
  function inbox() {
    page = "";
    el("title").textContent = label("title");
    el("setup").hidden = el("count").hidden = el("progress").hidden = true;
    el("connected").hidden = el("status").hidden = false;
    el("secret").value = "";
    el("client").value = "";
    el("note").value = "";
    status(online ? "ready" : "checking");
    dialog.scrollTop = 0;
  }
  function renderCheck(mode) {
    result = mode;
    el("result-icon").dataset.mode = mode;
    el("result-title").textContent = label(({checking:"testTitle",ready:"success",offline:"paused",error:"checkFailed"})[mode]);
    el("result-description").textContent = label(({checking:"testing",ready:"successHint",offline:"offlineHelp",error:"retryCheck"})[mode]);
    el("back").hidden = mode === "ready" || mode === "checking";
    el("back").textContent = label("showInbox");
    el("next").hidden = mode === "checking";
    el("next").textContent = label(mode === "ready" ? "openInbox" : "recheck");
  }
  async function probe(version) {
    const testing = page === "test";
    if (testing) renderCheck("checking");
    else status("checking");
    online = false;
    delete el("device").dataset.online;
    let reply;
    try {
      reply = await post("probe");
    } catch {
      reply = {problem:"unavailable"};
    }
    if (version !== epoch) return;
    if (reply.problem) {
      if (testing) renderCheck("error");
      else status("unknown");
      notice(reply.problem);
      return;
    }
    online = reply.online === true;
    if (online) el("device").dataset.online = "";
    if (testing) return renderCheck(online ? "ready" : "offline");
    status(online ? "ready" : "offline");
    if (!online) notice("offlineHelp");
    await loadMessages(version);
  }
  function openMessages() {
    if (busy || page !== "test" || !link?.linked) return;
    inbox();
    status(online ? "ready" : result === "offline" ? "offline" : "unknown");
    void run(loadMessages);
  }
  function nextPage() {
    if (page === "test") {
      if (result === "ready") openMessages();
      else void run(probe);
    } else if (page === "team") {
      void run(version => loadSetup(version, "", true));
    } else if (page === "welcome" || page === "settings") {
      goTo(flow[flow.indexOf(page)+1]);
    }
  }
  function copyField(field, button) {
    el(button).addEventListener("click", async () => {
      const version = epoch, active = page;
      try {
        await copyText(el(field).value);
        if (version === epoch && active === page) {
          el(button).textContent = label("copied");
          notice("");
        }
      } catch {
        if (version === epoch && active === page) {
          el(field).select();
          notice("manualCopy");
        }
      }
    });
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
  async function loadSetup(version, outcome = "", recheck = false) {
    const info = await api(endpoint);
    if (version !== epoch) return;
    if (info.problem) {
      status("unknown");
      notice(info.problem);
      el("retry").hidden = recheck;
      return;
    }
    if (recheck && !info.configured && !info.linked) return notice("teamPending");
    link = info;
    if (!window.isSecureContext || !link.secure || new URL(link.callback).origin !== location.origin) {
      const problem = window.isSecureContext && link.secure ? "origin" : "https";
      link.secure = false;
      el("setup").hidden = el("progress").hidden = el("count").hidden = true;
      el("status").hidden = false;
      status("unknown");
      return notice(problem);
    }
    el("device").hidden = !link.linked;
    el("callback").value = link.callback;
    el("scopes").textContent = link.scopes.split(" ").join("\n");
    flow = link.configured ? shortFlow : fullFlow;
    if (outcome) {
      try {
        const saved = sessionStorage.getItem(flowKey);
        if (saved === "full" || saved === "short") flow = saved === "full" ? fullFlow : shortFlow;
        sessionStorage.removeItem(flowKey);
      } catch { /* Private browsing may disable session storage. */ }
    }
    if (link.linked) {
      if (outcome === "linked") showStep("test");
      else inbox();
      await probe(version);
      if (version === epoch && outcome && outcome !== "linked") notice(outcome);
      return;
    }
    if (!link.configured && outcome === "missingScope") {
      flow = fullFlow;
      showStep("settings");
    } else {
      showStep(outcome || recheck ? "access" : "welcome");
    }
    if (link.configured && ["missingScope","invalidGrant"].includes(outcome)) notice("siteHelp");
    else if (outcome) notice(outcome === "linked" ? "expired" : outcome);
  }
  async function open(outcome = "") {
    clear();
    if (!dialog.open) dialog.showModal();
    dialog.scrollTop = 0;
    await run(version => loadSetup(version, outcome));
  }
  async function authorize(version) {
    if (!link?.secure) return notice("https");
    const app = link.configured ? {} : {
      client_id:el("client").value.trim(), client_secret:el("secret").value.trim()
    };
    if (!link.configured && (!app.client_id || !app.client_secret)) return notice("invalid");
    el("secret").value = "";
    const result = await post("start", app);
    if (version !== epoch) return;
    if (result.problem) return notice(result.problem);
    const target = new URL(result.url);
    if (target.origin !== "https://www.workbuddy.cn" || target.pathname !== "/openapi/v2/authorize" ||
        target.username || target.password) return notice("invalid");
    try { sessionStorage.setItem(flowKey, flow === fullFlow && !link.configured ? "full" : "short"); } catch {}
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
  el("auth-form").addEventListener("submit", event => {
    event.preventDefault();
    if (page === "access" && !link?.linked) void run(authorize);
  });
  el("next").addEventListener("click", nextPage);
  el("back").addEventListener("click", () => {
    if (page === "test") openMessages();
    else if (page === "team") goTo("welcome");
    else if (flow.indexOf(page) > 0) goTo(flow[flow.indexOf(page)-1]);
  });
  el("ask").addEventListener("click", () => goTo("team"));
  el("existing").addEventListener("click", () => {
    if (!busy && page === "welcome") {
      flow = shortFlow;
      goTo("access");
    }
  });
  for (const key of ["platform","tile","skip-portal"]) {
    el(key).addEventListener("click", () => goTo("settings"));
  }
  copyField("callback","copy");
  copyField("note","copy-note");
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
