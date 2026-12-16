import {tr, language} from "./i18n.js";
import "./skill-picker.js";

const t = key => tr("chart." + key);
const limit = 2 * 1024 * 1024;
const pathPattern = /^\/api\/(?:threads\/[\w-]+\/[\w-]+\/files\/[\w-]+|collaborations\/[\w-]+\/artifacts\/[a-f0-9]{64})$/;
let current;

function element(tag, text) {
  const el = document.createElement(tag);
  if (text !== undefined) el.textContent = text;
  return el;
}

function chartURL(href) {
  const url = new URL(href, location.origin);
  if (!href.startsWith("/api/") || url.origin !== location.origin || !pathPattern.test(url.pathname)) return "";
  const query = new URLSearchParams({download:"1"});
  for (const key of ["turn","v"]) {
    if (url.searchParams.has(key)) query.set(key, url.searchParams.get(key));
  }
  return url.pathname + "?" + query;
}

// The attachment reader remains authoritative. Bound the decoded stream even
// for endpoints without a Content-Length, and never treat an error page as a chart.
async function readChart(url, signal) {
  const response = await fetch(url, {credentials:"same-origin", redirect:"error", cache:"no-store", signal});
  if (response.status === 401 || response.status === 403) throw Error(t("denied"));
  if (response.status === 413 || Number(response.headers.get("Content-Length")) > limit) {
    await response.body?.cancel();
    throw Error(t("size"));
  }
  if (!response.ok || !response.body) throw Error(t("failed"));
  const kind = (response.headers.get("Content-Type") || "").split(";")[0].toLowerCase();
  if (!["application/octet-stream","text/html","text/plain"].includes(kind) ||
      !/^attachment\b/i.test(response.headers.get("Content-Disposition") || "")) throw Error(t("invalid"));
  const reader = response.body.getReader();
  const decoder = new TextDecoder("utf-8", {fatal:true});
  let size = 0, html = "";
  try {
    for (;;) {
      const {value, done} = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > limit) {
        await reader.cancel();
        throw Error(t("size"));
      }
      html += decoder.decode(value, {stream:true});
    }
    html += decoder.decode();
  } finally { reader.releaseLock(); }
  if (!html.trim() || html.includes("\0") || !/<[a-z]/i.test(html)) throw Error(t("invalid"));
  return html;
}

function showChart(button) {
  if (current) return;
  const name = button.dataset.chartName || "";
  const url = chartURL(button.dataset.chartHref || "");
  if (!url || !/\.html$/i.test(name)) return;
  const dialog = element("dialog");
  dialog.className = "chart-dialog";
  dialog.setAttribute("aria-label", t("preview") + " · " + name);
  const header = element("header");
  const title = element("strong", name);
  title.title = name;
  const download = element("a", tr("app.4673a23061"));
  download.href = url;
  download.download = name;
  const expand = element("button", t("expand"));
  const close = element("button", t("close"));
  expand.type = close.type = "button";
  expand.setAttribute("aria-pressed","false");
  expand.onclick = () => {
    const full = dialog.classList.toggle("expanded");
    expand.setAttribute("aria-pressed", String(full));
    expand.textContent = t(full ? "restore" : "expand");
  };
  close.onclick = () => dialog.close();
  header.append(title, download, expand, close);
  const note = element("p", t("loading"));
  note.setAttribute("role", "status");
  const frame = element("iframe");
  frame.title = name;
  frame.sandbox = "allow-scripts";
  frame.referrerPolicy = "no-referrer";
  dialog.append(header, note, frame);
  document.body.append(dialog);
  current = dialog;
  const controller = new AbortController();
  const {signal} = controller;
  let port, sent = false, timer;
  const warn = message => {
    if (signal.aborted) return;
    note.textContent = message;
    note.hidden = false;
    note.classList.add("chart-warning");
  };
  function dispose() {
    clearTimeout(timer);
    controller.abort();
    port?.close();
    frame.remove();
    dialog.remove();
    current = undefined;
  }
  dialog.addEventListener("close", dispose, {once:true});
  window.addEventListener("pagehide", () => dialog.close(), {once:true, signal});
  dialog.showModal();
  close.focus();
  timer = setTimeout(() => {
    warn(t(sent ? "incomplete" : "timeout"));
    if (!sent) controller.abort();
  }, 30000);
  window.addEventListener("message", async event => {
    if (port || event.source !== frame.contentWindow || event.origin !== "null" ||
        event.data !== "chart-ready" || event.ports.length !== 1) return;
    port = event.ports[0];
    port.onmessage = ({data}) => {
      if (data === "chart-error") warn(t("incomplete"));
      if (data === "chart-loaded") {
        clearTimeout(timer);
        if (!note.classList.contains("chart-warning")) note.hidden = true;
      }
    };
    try {
      const html = await readChart(url,signal);
      if (signal.aborted || !dialog.open) return;
      sent = true;
      port.postMessage({html, title:name, lang:language});
    } catch (error) {
      clearTimeout(timer);
      if (!signal.aborted) {
        const known = ["size","failed","invalid","denied"].map(t);
        warn(known.includes(error.message) ? error.message : t("failed"));
        frame.remove();
      }
    }
  }, {signal});
  frame.src = "/chart-frame.html";
}

document.addEventListener("click",event => {
  const button = event.target.closest?.("button[data-chart-href]");
  if (button && !button.disabled) {
    event.preventDefault();
    showChart(button);
  }
});
