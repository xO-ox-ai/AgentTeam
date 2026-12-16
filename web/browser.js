// Keep the browser's target to account-scoped IDs, never a client-supplied cwd.
export function skillTarget(input, device, project="", thread="") {
  if (!input?.dataset) return;
  const key = device ? JSON.stringify([device, project || "", thread || ""]) : "";
  if (input.dataset.skillTarget !== key) input.dataset.skillTarget = key;
}

export function threadCharts(message, thread, tr) {
  if (message.role !== "assistant" || !thread?.device_id || !thread.id) return null;
  const charts = message.attachments?.filter(file => file.id && /\.html$/i.test(file.name || ""));
  if (!charts?.length) return null;
  const links = document.createElement("div");
  links.className = "chart-links";
  for (const file of charts) {
    const url = "/api/threads/" + [thread.device_id, thread.id, "files", file.id].map(encodeURIComponent).join("/") +
      "?download=1" + (file.output_turn ? "&turn=" + encodeURIComponent(file.output_turn) : "");
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.chartHref = url;
    button.dataset.chartName = file.name;
    button.setAttribute("aria-haspopup","dialog");
    button.textContent = tr("chart.preview") + " · " + file.name;
    const download = document.createElement("a");
    download.href = url;
    download.download = file.name;
    download.textContent = tr("app.4673a23061");
    links.append(button,download);
  }
  return links;
}

export function requestID() {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const random = crypto.getRandomValues(new Uint8Array(16));
  random[6] = (random[6] & 15) | 64;
  random[8] = (random[8] & 63) | 128;
  const hex = Array.from(random, (byte) => byte.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

export async function copyText(value) {
  if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(value);
  const field = document.createElement("textarea");
  field.value = value;
  field.readOnly = true;
  const previous = document.activeElement;
  (document.querySelector("dialog[open]") || document.body).append(field);
  try {
    field.select();
    if (!document.execCommand("copy")) throw new Error("Copy failed");
  } finally {
    field.remove();
    previous?.focus();
  }
}
