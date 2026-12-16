import { tr } from "./i18n.js";
import { skillTarget, threadCharts } from "./browser.js";
const blockedStatuses = new Set(["submitting", "unknown"]);
const workingStatuses = new Set(["running", "external_running", "submitting"]);

export function sessionActivity(status) {
  if (status === "approval") return "approval";
  if (status === "unknown") return "waiting";
  if (workingStatuses.has(status)) return "working";
  return status ? "" : undefined;
}

function continuationInput(thread, finishedAt) {
  const boundary = Date.parse(finishedAt);
  if (!Number.isFinite(boundary)) return null;
  const messages = thread?.messages || [];
  const lastUser = messages.findLastIndex((message) =>
    message.role === "user" && message.text?.trim() && Date.parse(message.created_at) > boundary);
  if (lastUser < 0) return null;
  const answer = messages.slice(lastUser + 1).findLast((message) => message.role === "assistant" && message.text?.trim());
  return { goal: messages[lastUser].text.trim(), context: answer?.text.trim() || "" };
}

export function mountCollaborationChat({ root, readThread, renderApprovals, sendMessage, newRequestID, onAction, onActivity }) {
  root.innerHTML = `
    <section class="collaboration-plan-overview" data-chat-plan aria-label="${tr("collaboration-chat.2be34927d4")}" hidden>
      <div class="collaboration-plan-head">
        <h3>${tr("collaboration-chat.2be34927d4")}</h3>
        <button class="secondary" type="button" data-action="edit" data-chat-plan-edit>${tr("collaboration-chat.eae22a4671")}</button>
      </div>
      <div class="collaboration-plan-body" data-chat-plan-body></div>
    </section>
    <div class="collaboration-chat-head">
      <h3>${tr("collaboration-chat.a63280253f")}</h3>
      <span data-chat-target class="fine"></span>
    </div>
    <div data-chat-log class="collaboration-chat-log" role="log" aria-label="${tr("collaboration-chat.64efe6a350")}" aria-live="polite"></div>
    <div data-chat-approvals class="collaboration-chat-approvals" role="region" aria-label="${tr("collaboration-chat.88d1e8f6db")}" hidden></div>
    <form data-chat-form class="collaboration-chat-form">
      <textarea data-chat-input rows="2" maxlength="8000" aria-label="${tr("collaboration-chat.a64f833d2d")}" placeholder="${tr("collaboration-chat.d5eabaa745")}"></textarea>
      <div class="collaboration-chat-buttons">
        <button class="secondary" type="button" data-action="close" data-chat-plan-cancel hidden>${tr("collaboration-chat.2cd0f3be87")}</button>
        <button class="secondary" type="submit" form="collaboration-draft-editor" data-chat-plan-confirm hidden>${tr("collaboration-chat.ccd81dfc02")}</button>
        <button class="primary" type="submit" data-chat-send>${tr("collaboration-chat.edecf0ae6e")}</button>
      </div>
    </form>
    <div class="collaboration-chat-footer" data-chat-footer hidden>
      <button class="secondary" type="button" data-chat-action></button>
    </div>
    <p data-chat-status class="fine" role="status"></p>`;
  const log = root.querySelector("[data-chat-log]");
  const approvals = root.querySelector("[data-chat-approvals]");
  const heading = root.querySelector(".collaboration-chat-head h3");
  const planner = root.querySelector("[data-chat-plan]");
  const planBody = root.querySelector("[data-chat-plan-body]");
  const planEdit = root.querySelector("[data-chat-plan-edit]");
  const form = root.querySelector("[data-chat-form]");
  const input = root.querySelector("[data-chat-input]");
  const send = root.querySelector("[data-chat-send]");
  const planCancel = root.querySelector("[data-chat-plan-cancel]");
  const planConfirm = root.querySelector("[data-chat-plan-confirm]");
  const footer = root.querySelector("[data-chat-footer]");
  const actionButton = root.querySelector("[data-chat-action]");
  const caption = root.querySelector("[data-chat-target]");
  const status = root.querySelector("[data-chat-status]");
  const drafts = new Map();
  const pending = new Map();
  const sending = new Map();
  const actionRequests = new Map();
  let target;
  let key = "";
  let thread;
  let timer;
  let version = 0;
  let readRevision = 0;
  let messageStamp = "";
  let planMarkup = "";
  let readError = "";
  let sendError = "";
  let actionError = "";

  const actionKey = (action) => `${action.kind}/${action.runID}`;
  const continuationPrefix = (runID) => `${runID}/continue/`;
  const phaseKey = (continuation) => continuation?.requestID || "initial";

  function actionInput(action) {
    return action.kind === "start" ? {} : continuationInput(thread, action.finishedAt);
  }

  function showLog(messages, placeholder, continuation) {
    // A role tab can point at the same physical session as several peers.
    // Attribute each reply to the role active for that turn, even when the
    // desktop history has no turn IDs. A marker is only a display hint.
    let speaker = tr("connections.shared");
    const tagged = target.sharedProfiles ? (messages || []).map(message => {
      if (message.role === "user") {
        const role = /^\[Single agent · ([a-zA-Z0-9_-]+) · (?:plan|task|summary|scheduled)\]\n/.exec(message.text || "")?.[1];
        speaker = role ? target.sharedProfiles[role]?.name || role : tr("connections.shared");
      }
      return {...message, speaker};
    }) : messages;
    const visible = (tagged || [])
      .filter((message) => ["user", "assistant"].includes(message.role) &&
        (message.text || message.role === "assistant" && message.attachments?.some(f=>/\.html$/i.test(f.name || ""))))
      .slice(-20);
    const stamp = JSON.stringify([visible.length ? visible.map(({ id, role, text, attachments, speaker }) => [id, role, text, attachments, speaker]) : placeholder, continuation?.context]);
    if (stamp === messageStamp) return;
    const stickToBottom = !messageStamp || log.scrollHeight - log.scrollTop - log.clientHeight < 36;
    messageStamp = stamp;
    const doc = root.ownerDocument;
    if (!visible.length) {
      const hint = doc.createElement("p");
      hint.className = "fine";
      hint.textContent = placeholder;
      log.replaceChildren(hint);
      return;
    }
    log.replaceChildren(...visible.map((message) => {
      const entry = doc.createElement("div");
      entry.className = `collaboration-chat-message ${message.role}`;
      const label = doc.createElement("strong");
      label.textContent = message.role === "user" ? tr("app.a0c7716669") : message.speaker || target.title;
      const text = doc.createElement("p");
      text.textContent = message.text;
      entry.append(label, text);
      const charts = threadCharts(message, target, tr);
      if (charts) entry.append(charts);
      if (message.role === "assistant" && message.text?.trim() && message.text.trim() === continuation?.context) {
        let plan;
        try {
          plan = JSON.parse(continuation.context.replace(/^\x60{3}(?:json)?\s*([\s\S]*?)\s*\x60{3}$/i, "$1"));
        } catch {
          return entry;
        }
        if (Array.isArray(plan?.tasks)) {
          text.textContent = `${tr("collaboration-chat.626dc986b2")} · ${plan.tasks.length} ${tr("collaboration-chat.0c17f654fd")}`;
        }
      }
      return entry;
    }));
    if (stickToBottom) log.scrollTop = log.scrollHeight;
  }

  function paint() {
    if (!target) return;
    const draft = target.draft;
    const display = draft || thread;
    const request = pending.get(key);
    const inFlight = sending.has(key);
    const action = target.action;
    const continuing = target.continuation?.enabled;
    const actionRequest = action && actionRequests.get(actionKey(action));
    const busy = inFlight || !!request || !!actionRequest;
    if (renderApprovals) {
      const scope = version;
      renderApprovals(thread, approvals, {
        canRespond: target.online && !readError,
        isCurrent: () => version === scope,
        onUpdate: (reload) => {
          if (version !== scope) return;
          paint();
          if (reload) void refresh();
        },
      });
    }
    const needsApproval = approvals.childElementCount > 0;
    const approvalBlocked = needsApproval || thread?.status === "approval" || display?.status === "approval";
    planner.hidden = !draft?.planMarkup;
    planEdit.disabled = !draft?.canEdit || busy || approvalBlocked;
    const nextPlan = draft?.planMarkup || "";
    if (planMarkup !== nextPlan) {
      planMarkup = nextPlan;
      planBody.innerHTML = planMarkup;
    }
    approvals.hidden = !needsApproval;
    heading.textContent = draft ? tr("collaboration-chat.633c0b86e6") : continuing ? tr("collaboration-chat.c8dfcd2b72") : target.completed ? tr("collaboration-chat.5d44af892c") : tr("collaboration-chat.a63280253f");
    caption.textContent = draft ? tr("collaboration-chat.09f7ea9dfd") : target.title;
    input.placeholder = draft?.inEditor ? tr("collaboration-chat.a648fd0971") : draft ? tr("collaboration-chat.7bb092e4b5") : continuing ? tr("collaboration-chat.24d189af6e") :
      target.completed ? tr("collaboration-chat.8d751d9a16") : tr("collaboration-chat.d5eabaa745");
    input.setAttribute("aria-label", draft ? tr("collaboration-chat.ecf72a7057") : tr("collaboration-chat.a64f833d2d"));
    form.hidden = !draft && !target.id;
    planCancel.hidden = planConfirm.hidden = !draft?.inEditor;
    planConfirm.disabled = busy || target.locked || !!draft?.awaitingRevision;
    input.disabled = busy || !target.online || !display || target.locked || approvalBlocked;
    skillTarget(input, target.device_id, target.project_id, target.id);
    input.title = input.dataset.skillTarget ? tr("skills.hint") : "";
    send.disabled = !target.online || !display || inFlight || !!actionRequest || target.locked || approvalBlocked ||
      (!request && (blockedStatuses.has(display.status) || !input.value.trim() ||
        (continuing && (thread?.status !== "idle" || !!readError))));
    send.textContent = inFlight ? continuing ? tr("collaboration-chat.26ef00b7d0") : tr("app.364970d816") : request ? tr("collaboration-chat.6820f44987") :
      continuing ? tr("collaboration-chat.0817e622bf") : tr("collaboration-chat.edecf0ae6e");
    const emptyLog = target.online ? display ? tr("collaboration-chat.f5464b757d") : tr("collaboration-chat.c4de4ad42c") : tr("collaboration-chat.b9237adc22");
    const actionData = action && actionInput(action);
    showLog(display?.messages, target.id ? readError || emptyLog : target.placeholder || tr("collaboration-chat.4226c5c21c"),
      continuing ? actionData : null);
    const guidance = needsApproval ? tr("collaboration-chat.d9357e83c0") : draft?.guidance ?? (!target.id
      ? ""
      : !target.online
        ? tr("collaboration-chat.89ff7e7333")
        : thread?.status === "approval"
          ? tr("collaboration-chat.427e340c86")
          : target.locked
            ? tr("collaboration-chat.ef75b6d623")
            : blockedStatuses.has(thread?.status)
              ? tr("collaboration-chat.843e286707")
              : workingStatuses.has(thread?.status)
                ? tr("collaboration-chat.06b3e1c290")
                : target.completed && thread ? tr("collaboration-chat.be22852b41") : "");
    const delivery = request && !inFlight ? tr("collaboration-chat.5acf389769") : "";
    footer.hidden = !action || (continuing && !actionData && !actionRequest);
    actionButton.disabled = !action || !!actionRequest?.inFlight || approvalBlocked ||
      (!actionRequest && (!action.enabled || !target.online || target.locked || inFlight || !!request || input.value.trim() ||
        (continuing && (thread?.status !== "idle" || !!readError || !actionData))));
    actionButton.className = action?.kind === "start" ? "primary collaboration-start" : "secondary";
    const actionLabel = continuing ? tr("collaboration-chat.a2f0669759") : tr("collaboration-chat.be3cab435c");
    actionButton.textContent = actionRequest?.inFlight ? (continuing ? tr("collaboration-chat.26ef00b7d0") : tr("collaboration-chat.a47ec80e50")) :
      actionRequest ? tr("collaboration-chat.78e0849f4c") : actionLabel;
    const actionHint = continuing && action.enabled && !target.locked && thread?.status === "idle"
      ? actionData ? tr("collaboration-chat.b7b3fb0ac7") : tr("collaboration-chat.8e22070943")
      : "";
    status.textContent = actionError || sendError || readError || delivery || actionHint || guidance;
    onActivity?.(target, inFlight || actionRequest?.inFlight ? continuing ? "planning" : "sending" : approvalBlocked ? "approval" :
      request && !workingStatuses.has(display?.status) ? "waiting" : sessionActivity(display?.status));
  }

  async function refresh() {
    clearTimeout(timer);
    if (!target?.id || !readThread || !target.online || document.hidden) return;
    const revision = version;
    const readID = ++readRevision;
    try {
      const result = await readThread(target);
      if (revision !== version || readID !== readRevision) return;
      thread = result;
      readError = "";
      const request = pending.get(key);
      if (!target.draft && !target.continuation?.enabled && request && !sending.has(key) && !blockedStatuses.has(result?.status) &&
          result?.messages?.some((message) => message.id === request.id && message.role === "user")) {
        pending.delete(key);
        drafts.delete(key);
        input.value = "";
        sendError = "";
      }
    } catch (error) {
      if (revision !== version || readID !== readRevision) return;
      readError = `${tr("collaboration-chat.bb4dbbe3d7")} ${error.message}`;
    }
    if (revision !== version) return;
    paint();
    const delay = pending.has(key) || thread?.status === "approval" || workingStatuses.has(thread?.status) ? 1800 : 4500;
    timer = setTimeout(() => void refresh(), delay);
  }

  input.addEventListener("input", () => {
    drafts.set(key, input.value);
    paint();
  });

  actionButton.addEventListener("click", async () => {
    if (!target?.action || actionButton.disabled || !onAction) return;
    const destination = target;
    const action = destination.action;
    const actionID = actionKey(action);
    const data = actionRequests.get(actionID)?.data || { ...actionInput(action), request_id: newRequestID() };
    const attempt = { data, inFlight: true };
    const scope = version;
    actionRequests.set(actionID, attempt);
    actionError = "";
    paint();
    try {
      await onAction(destination, data);
      if (actionRequests.get(actionID) === attempt) actionRequests.delete(actionID);
    } catch (error) {
      if (actionRequests.get(actionID) !== attempt) return;
      const uncertain = !error.http || error.http >= 500 || error.http === 408;
      if (uncertain) attempt.inFlight = false;
      else actionRequests.delete(actionID);
      if (version === scope) actionError = uncertain ? `${error.message} ${tr("collaboration-chat.eca4bb2c52")}` : error.message;
    } finally {
      if (version === scope) paint();
    }
  });

  input.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && !event.shiftKey && !event.isComposing && !send.disabled) {
      event.preventDefault();
      form.requestSubmit(send);
    }
  });

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (!target || send.disabled || (!target.id && !target.draft) || target.locked) return;
    const destination = target;
    const threadKey = key;
    const request = pending.get(threadKey) || {
      id: newRequestID(), text: input.value.trim(), sentAt: new Date().toISOString(),
      profileText: target.profile ? `${tr("collaboration-chat.06990affc8")}${target.profile.prompt}\n\n${input.value.trim()}` : undefined,
      revision: target.draft?.revision,
    };
    if (!request.text) return;
    const isDisplayed = () => !!target && key === threadKey;
    pending.set(threadKey, request);
    sending.set(threadKey, request);
    sendError = "";
    paint();
    try {
      const result = await sendMessage(destination, request);
      if (sending.get(threadKey) !== request) return;
      if (result?.status === "unknown") {
        if (isDisplayed()) sendError = tr("collaboration-chat.1958ec5d8c");
        return;
      }
      pending.delete(threadKey);
      if (result?.status === "rejected") {
        if (isDisplayed()) sendError = result.error || tr("collaboration-chat.b0180e96bf");
      } else {
        drafts.delete(threadKey);
        if (isDisplayed()) input.value = "";
      }
    } catch (error) {
      if (sending.get(threadKey) !== request) return;
      if (destination.draft && !pending.has(threadKey)) return;
      const coordinatorAction = destination.draft || destination.continuation?.enabled;
      const rejected = coordinatorAction ? error.http >= 400 && error.http < 500 && error.http !== 408
        : [400, 404, 413, 422].includes(error.http) || error.http === 409;
      if (rejected) pending.delete(threadKey);
      if (isDisplayed()) {
        if (coordinatorAction && error.http === 409) {
          sendError = `${error.message} ${tr("collaboration-chat.44e69dad01")}`;
        } else {
          sendError = rejected ? error.message : `${error.message} ${tr("collaboration-chat.f7156c3df8")}`;
        }
      }
    } finally {
      if (sending.get(threadKey) === request) {
        sending.delete(threadKey);
        if (isDisplayed()) {
          paint();
          void refresh();
        }
      }
    }
  });

  function show(next) {
    root.hidden = !next;
    if (next?.continuation?.requestID) {
      const continuation = actionKey({ kind: "continue", runID: next.continuation.runID });
      if (actionRequests.get(continuation)?.data.request_id === next.continuation.requestID) {
        actionRequests.delete(continuation);
        actionError = "";
      }
      const prefix = continuationPrefix(next.continuation.runID);
      for (const [requestKey, request] of pending) {
        if (!requestKey.startsWith(prefix) || request.id !== next.continuation.requestID) continue;
        pending.delete(requestKey);
        drafts.delete(requestKey);
        break;
      }
    }
    const nextKey = next?.continuation?.enabled
      ? continuationPrefix(next.continuation.runID) + phaseKey(next.continuation)
      : next?.draft ? `${next.taskKey}/${phaseKey(next.continuation)}`
        : next?.id ? `${next.device_id}/${next.id}` : next?.taskKey || "";
    const request = pending.get(nextKey);
    if (next?.draft && request && next.draft.requestID === request.id) {
      pending.delete(nextKey);
      drafts.delete(nextKey);
      if (key === nextKey) {
        input.value = "";
        sendError = "";
      }
    }
    if (nextKey === key && next?.online === target?.online && next?.id === target?.id && next?.device_id === target?.device_id) {
      target = next;
      paint();
      return;
    }
    clearTimeout(timer);
    version++;
    target = next;
    key = nextKey;
    thread = undefined;
    messageStamp = "";
    readError = "";
    sendError = "";
    actionError = "";
    input.value = drafts.get(key) || "";
    paint();
    void refresh();
  }

  function hide() {
    if (target) onActivity?.();
    show();
    renderApprovals?.(null, approvals);
    approvals.hidden = true;
  }

  function reset() {
    hide();
    drafts.clear();
    pending.clear();
    sending.clear();
    actionRequests.clear();
    log.replaceChildren();
    planMarkup = "";
    planner.hidden = true;
    planBody.replaceChildren();
    input.value = "";
  }

  function refreshApprovals(event) {
    if (target?.id === event.thread_id && target?.device_id === event.device_id) void refresh();
  }

  document.addEventListener("visibilitychange", () => void refresh());
  return { show, hide, reset, refreshApprovals };
}
