import { tr } from "./i18n.js";

const t = key=>tr("office."+key);
const imageType = mime=>/^image\/(png|jpeg|webp|gif)$/.test(mime);
const maxBytes = 8*1024*1024;
export const uploadButton = `<button type="button" data-attach title="${t("attachHint")}" aria-label="${t("attach")}">
  <svg aria-hidden="true" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
    <path d="m20 11-8.3 8.3a6 6 0 0 1-8.5-8.5l8.4-8.3a4 4 0 0 1 5.6 5.7l-8.3 8.3a2 2 0 0 1-2.8-2.8L14 6"/>
  </svg><span>${t("attachShort")}</span></button>
  <input data-upload type="file" hidden multiple>`;

export const hasUploads = d=>!!(d.uploads?.length || d.source);
export function validBatch(files) {
  return files.length <= 4 && files.every(file=>file.size>0) &&
    files.reduce((n,file)=>n+file.size,0) <= maxBytes;
}

function readFile(file) {
  return new Promise((resolve,reject)=>{
    const reader = new FileReader();
    reader.onload = ()=>resolve({name:file.name,data:reader.result.split(",")[1]});
    reader.onerror = reader.onabort = ()=>reject(new Error(t("fileReadError")));
    reader.readAsDataURL(file);
  });
}

// Resolve file bytes only once, retaining the same request ID and payload
// on uncertain sends. A resumed hiring request reuses the owner's archive.
export async function prepareUploads(d) {
  if (d.source) d.pending.attachment_source = d.source.request_id;
  else if (d.uploads?.length && !d.pending.files) {
    d.pending.files = await Promise.all(d.uploads.map(readFile));
  }
}

export function attachmentMarkup(message,roomID,esc) {
  if (!message.attachments?.length) return "";
  return `<div class="office-sent-files">${message.attachments.map(item=>{
    const path = "/api/collaborations/"+encodeURIComponent(roomID)+"/artifacts/"+encodeURIComponent(item.id);
    const name = esc(item.name);
    const media = imageType(item.mime) ? `<a href="${esc(path)}" target="_blank" rel="noopener" aria-label="${name}">
      <img loading="lazy" src="${esc(path)}" alt="${name}"></a>` : "";
    return `<div>${media}<a href="${esc(path)}?download=1" download="${name}" title="${name}">↓ ${name}</a></div>`;
  }).join("")}</div>`;
}

export function mountUploads({input, draft, repaint, canEdit}) {
  const form = input.form;
  const pick = form.querySelector("[data-attach]"), files = form.querySelector("[data-upload]");
  const row = form.querySelector(".office-uploads");
  let urls = [], current;
  function clear() {
    for (const url of urls) URL.revokeObjectURL(url);
    urls = [];
    current = undefined;
    row.replaceChildren();
    row.hidden = true;
    files.value = "";
  }
  function append(items) {
    if (!canEdit() || !items.length) return;
    const d = draft();
    const batch = [...(d.uploads || []), ...items];
    if (d.source) d.error = t("clearOriginal");
    else if (!validBatch(batch)) d.error = tr("error.office.files") + " " + t("largeProject");
    else {
      d.uploads = batch;
      d.error = "";
    }
    repaint();
  }
  pick.onclick = ()=>{ if (canEdit()) files.click(); };
  files.onchange = ()=>{
    append(Array.from(files.files));
    files.value = "";
  };
  input.addEventListener("paste",event=>{
    if (!canEdit() || !event.clipboardData?.files.length) return;
    event.preventDefault();
    append(Array.from(event.clipboardData.files));
  });
  form.addEventListener("dragover",event=>{
    if (event.dataTransfer?.types.includes("Files")) event.preventDefault();
  });
  form.addEventListener("drop",event=>{
    if (!event.dataTransfer?.files.length) return;
    event.preventDefault();
    append(Array.from(event.dataTransfer.files));
  });
  function paint(d) {
    pick.disabled = !canEdit();
    files.disabled = pick.disabled;
    const selected = d.source?.attachments || d.uploads;
    if (current !== selected) {
      clear();
      current = selected;
      if (!selected?.length) return;
      row.hidden = false;
      const items = d.source ? [{name:t("originalFiles")+" · "+selected.length}] : selected;
      for (const [index,item] of items.entries()) {
        const chip = document.createElement("span");
        if (imageType(item.type)) {
          const thumb = document.createElement("img");
          thumb.alt = "";
          thumb.src = URL.createObjectURL(item);
          urls.push(thumb.src);
          chip.append(thumb);
        }
        const name = document.createElement("span");
        name.textContent = name.title = item.name;
        const remove = document.createElement("button");
        remove.type = "button";
        remove.textContent = "×";
        remove.setAttribute("aria-label",t("removeFile")+" · "+item.name);
        remove.onclick = ()=>{
          if (!canEdit() || draft() !== d) return;
          if (d.source) delete d.source;
          else d.uploads = selected.filter((_,i)=>i!==index);
          d.error = "";
          repaint();
        };
        chip.append(name,remove);
        row.append(chip);
      }
    }
    for (const b of row.querySelectorAll("button")) b.disabled = pick.disabled;
  }
  return { paint, clear };
}
