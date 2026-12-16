import { tr, language } from "./i18n.js";

const t = key => tr("office." + key);
const timestamp = new Intl.DateTimeFormat(language, { dateStyle:"medium", timeStyle:"short" });

// One receipt per original request, including all primary workers' deliveries.
// Peer answers remain in chat. They are not additional items to approve.
export function deliveryFor(message, phase) {
  if (!message || message.meeting || message.canceled || phase?.status !== "completed") return null;
  const jobs = (phase.tasks || []).filter(task => !task.office_from && task.status === "completed");
  const files = (phase.deliverables || []).filter(file => file.download_url && jobs.some(job => job.id === file.task_id));
  if (!jobs.some(job => job.result) && !files.length) return null;
  return { jobs, files, status:message.review?.status || "pending", revision:message.review?.revision || 0 };
}

export function criteriaMarkup(criteria, esc) {
  if (!criteria?.length) return "";
  return `<details class="office-checks"><summary>☑ ${t("criteria")} · ${criteria.length}</summary><ul>${criteria.map(c => `<li>${esc(c)}</li>`).join("")}</ul></details>`;
}

export function receiptMarkup(message, delivery, esc) {
  const status = delivery.status;
  const label = status === "accepted" ? t("checked") : status === "returned" ? t("returned") : message.criteria?.length ? tr("desk.review") : t("reviewNow");
  const icon = status === "accepted" ? "✓" : status === "returned" ? "↶" : "☐";
  const summary = delivery.files.length ? ` · ${tr("desk.files")} ${delivery.files.length}` : "";
  return `<div class="office-receipt"><button type="button" data-review="${esc(message.request_id)}" data-state="${esc(status)}" title="${t("reviewTitle")}">
    ${icon} ${label}${summary}</button></div>`;
}

export function editCriteria({ dialog, criteria, apply, esc }) {
  const form = dialog(t("criteria"), `
    <p class="fine">${t("criteriaIntro")}</p>
    <textarea rows="6" name="criteria" aria-label="${t("criteria")}" placeholder="${t("criteriaSample")}" maxlength="2500">${esc((criteria || []).join("\n"))}</textarea>
    <p class="fine">${t("criteriaLimit")}</p>
    ${criteria?.length ? `<button type="button" class="text-button" data-clear-checks>${t("clearCriteria")}</button>` : ""}`, t("applyCriteria"));
  const field = form.elements.criteria;
  form.querySelector("[data-clear-checks]")?.addEventListener("click", () => apply([]));
  form.onsubmit = event => {
    event.preventDefault();
    const checks = field.value.split(/\r?\n/).map(s => s.trim()).filter(Boolean);
    if (checks.length > 5 || new Set(checks).size !== checks.length || checks.some(c => [...c].length > 240)) {
      form.querySelector("[role=alert]").textContent = tr("error.office.criteria");
      return;
    }
    apply(checks);
  };
  field.focus();
}

export function openReview({ run, request, dialog, save, returnDraft, jump, renderDeliverable, esc, toast }) {
  if (!run?.office || run.visiting) return;
  const index = run.office.messages.findIndex(m => m.request_id === request);
  const message = run.office.messages[index];
  const phase = run.history?.[index] || run;
  const delivery = deliveryFor(message, phase);
  if (!delivery) return toast(t("reviewOld"));
  const { jobs, files, status, revision } = delivery;
  const accepted = status === "accepted", pending = status === "pending";
  const checks = message.criteria || [];
  const checkRows = checks.map((item, i) => `<label class="review-check"><input type="checkbox" value="${i}" ${accepted ? "checked" : ""} ${pending ? "" : "disabled"}><span>${esc(item)}</span></label>`).join("");
  const outputs = jobs.map(job => `<article><strong>${esc(job.title)}</strong>
    ${job.result ? `<p>${esc(job.result)}</p>` : ""}
    ${files.filter(file => file.task_id === job.id).map(file=>`<div class="collaboration-deliverable">${renderDeliverable(file)}</div>`).join("")}</article>`).join("");
  const targets = jobs.filter(job => !job.office_guest && run.office.members.includes(job.profile_id) && !run.office.guests?.[job.profile_id] && job.result);
  const selector = `<label>${t("chooseWorker")}<select name="target">${targets.map(job => `<option value="${esc(job.id)}">${esc(run.role_profiles[job.profile_id].name)}</option>`).join("")}</select></label>`;
  const returnBox = !pending ? "" : !targets.length ? `<p class="fine">${t("noFixTarget")}</p>` : `
    <details class="review-fix"><summary>↶ ${t("reviewRequest")}</summary>
      ${selector}<p class="fine">${t("returnHelp")}</p>
      <button type="button" class="secondary" data-review-return>${t("draftRevision")}</button>
    </details>`;
  const state = pending ? "" : `<div class="review-state">${accepted ? t("checked") : t("returned")} · ${timestamp.format(new Date(message.review.at))}
    ${message.review.next_id ? `<button type="button" class="text-button" data-follow-up>${t("showRevision")}</button>` : ""}</div>`;
  const form = dialog(t("reviewTitle"), `
    <section class="office-review">
      <h3>${t("byOwner")} · ${esc(run.title)}</h3><p>${esc(message.text)}</p>
      <h3>${t("reviewResults")}</h3><div class="review-outputs">${outputs}</div>
      ${state}
      ${checks.length ? `<h3>${t("criteria")} <span data-checked-count></span></h3>${checkRows}` : ""}
      ${returnBox}
      <p class="fine">${t("acceptHint")}</p>
    </section>`, pending ? t("accept") : t("reopen"));
  const boxes = [...form.querySelectorAll(".review-check input")];
  const submit = form.querySelector("[type=submit]");
  const update = () => {
    const n = boxes.filter(box => box.checked).length;
    if (boxes.length) form.querySelector("[data-checked-count]").textContent = n + "/" + boxes.length;
    submit.disabled = pending && n < checks.length;
    submit.title = submit.disabled ? t("checkAll") : "";
  };
  form.onchange = update;
  update();
  form.querySelector("[data-follow-up]")?.addEventListener("click", () => jump(message.review.next_id));
  form.querySelector("[data-review-return]")?.addEventListener("click", () => {
    if (form.dataset.saving) return;
    const worker = targets.find(job => job.id === form.elements.target.value);
    const remaining = checks.filter((_, i) => !boxes[i].checked);
    returnDraft(index, worker, revision, remaining, form.querySelector("[role=alert]"));
  });
  form.onsubmit = event => {
    event.preventDefault();
    if (submit.disabled) return;
    void save(form, "PUT", "/office/review", {
      message_id: request, revision, status:pending ? "accepted" : "pending", checked:pending ? checks : [],
    });
  };
}
