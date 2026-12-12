import { tr } from "./i18n.js";
export const gateKinds = new Map([
  ["decision", tr("collaboration-json.0f99a34905")],
  ["condition", tr("collaboration-workflow.c6de23d6f8")],
  ["loop", tr("collaboration-workflow.d74142532a")],
]);
export const gateOutcomes = new Map([["pass", tr("collaboration-workflow.1e9f2561b7")], ["fail", tr("collaboration-workflow.2caa51eaf3")]]);
export const gateStates = new Map([
  ["waiting", tr("collaboration-workflow.33037aadf0")],
  ["awaiting_decision", tr("collaboration-workflow.5a88a70d52")],
  ["repairing", tr("collaboration-workflow.51999da281")],
  ["rechecking", tr("collaboration-workflow.42cd7e4dbf")],
  ["resolved", tr("collaboration-workflow.858774a032")],
  ["skipped", tr("collaboration-workflow.71e95b289a")],
]);

export function layoutWorkflow(tasks, gates) {
  const taskKey = (id) => `task/${id}`;
  const gateKey = (id) => `gate/${id}`;
  const nodes = [
    ...tasks.map((task) => ({ item: task, key: taskKey(task.id), gate: false })),
    ...gates.map((gate) => ({ item: gate, key: gateKey(gate.id), gate: true })),
  ];
  const keys = new Set(nodes.map(({ key }) => key));
  const automaticChecks = new Map(gates.filter(({ kind }) => kind !== "decision")
    .map((gate) => [gate.source_task_id, gate]));
  const edges = [];
  function edge(from, to, kind = "dependency", via) {
    if (keys.has(from) && keys.has(to)) edges.push({ from, to, kind, ...(via ? { via } : {}) });
  }
  for (const task of tasks) {
    const explicit = task.gate_dependencies || [];
    for (const id of task.dependencies || []) {
      const check = automaticChecks.get(id);
      if (check?.repair_task_id === task.id) continue;
      if (check && !explicit.some((entry) => entry.gate_id === check.id))
        edge(gateKey(check.id), taskKey(task.id), "pass");
      else edge(taskKey(id), taskKey(task.id));
    }
    for (const entry of explicit)
      edge(gateKey(entry.gate_id), taskKey(task.id), entry.outcome);
  }
  for (const gate of gates) {
    const check = gate.kind === "decision" && automaticChecks.get(gate.source_task_id);
    if (check) edge(gateKey(check.id), gateKey(gate.id), "pass");
    else edge(taskKey(gate.source_task_id), gateKey(gate.id));
    if (gate.kind === "loop") {
      edge(gateKey(gate.id), taskKey(gate.repair_task_id), "repair", gateKey(gate.id));
      edge(taskKey(gate.repair_task_id), taskKey(gate.source_task_id), "recheck", gateKey(gate.id));
    }
  }
  // Place the continuation beside the full loop, in the next layer after
  // its repair card. The visible branch still connects to the gate itself.
  const gateRepairs = new Map(gates.filter(({ kind }) => kind === "loop")
    .map((gate) => [gateKey(gate.id), taskKey(gate.repair_task_id)]));
  const placement = [...edges];
  for (const { from, to, kind } of edges) {
    const repair = gateRepairs.get(from);
    if (repair && keys.has(repair) && (kind === "pass" || kind === "fail")) {
      placement.push({ from: repair, to, kind: "dependency" });
    }
  }
  const columns = orderNodes(nodes, placement);
  // A loop releases its outgoing branches only after its repair finishes.
  // Draw the repair trigger forward, but validate downstream dependencies against completion.
  const dependencies = edges.map((edge) => edge.kind === "repair"
    ? { ...edge, from: edge.to, to: edge.from } : edge);
  for (const gate of gates) {
    if (gate.kind === "loop" && keys.has(taskKey(gate.repair_task_id)) && keys.has(taskKey(gate.source_task_id))) {
      dependencies.push({ from: taskKey(gate.source_task_id), to: taskKey(gate.repair_task_id), kind: "dependency" });
    }
  }
  const rows = new Map();
  const levels = new Map();
  for (const node of nodes) {
    const column = columns.get(node.key) || 1;
    if (!levels.has(column)) levels.set(column, []);
    levels.get(column).push(node);
  }
  const placed = [];
  const predecessors = new Map(nodes.map(({ key }) => [key, []]));
  for (const { from, to, kind } of edges) if (kind !== "recheck") predecessors.get(to).push(from);
  const averageRow = (key) => {
    const known = predecessors.get(key).map((id) => rows.get(id)).filter(Number.isInteger);
    return known.length ? known.reduce((sum, row) => sum + row, 0) / known.length : Infinity;
  };
  for (const [column, level] of [...levels.entries()].sort(([a], [b]) => a - b)) {
    level.sort((a, b) => averageRow(a.key) - averageRow(b.key));
    for (const [index, node] of level.entries()) {
      rows.set(node.key, index + 1);
      placed.push({ ...node, column, row: index + 1 });
    }
  }
  return {
    edges,
    cyclic: orderNodes(nodes, dependencies).size !== nodes.length,
    nodes: placed,
  };
}

function orderNodes(nodes, edges) {
  const columns = new Map();
  const pending = new Map(nodes.map(({ key }) => [key, []]));
  for (const { from, to, kind } of edges) {
    if (kind !== "recheck") pending.get(to).push(from);
  }
  while (pending.size) {
    const ready = [...pending].filter(([, parents]) => parents.every((key) => columns.has(key)));
    if (!ready.length) break;
    for (const [key, parents] of ready) {
      columns.set(key, 1 + Math.max(0, ...parents.map((parent) => columns.get(parent))));
      pending.delete(key);
    }
  }
  return columns;
}

const edgeStyles = {
  dependency: ["#70877c", ""],
  pass: ["#a4d887", tr("collaboration-workflow.1e9f2561b7")],
  fail: ["#e1a699", tr("collaboration-workflow.2caa51eaf3")],
  repair: ["#ecb77c", tr("collaboration-json.895e131740")],
  recheck: ["#a3b7e8", tr("collaboration-workflow.2ad71a0e7e")],
};

const activeStatuses = new Set(["running", "repairing", "rechecking"]);

function routeActive(edge, source, target, gate) {
  switch (edge.kind) {
    case "repair": return gate?.status === "repairing";
    case "recheck": return gate?.status === "rechecking";
    case "pass":
    case "fail": return source.outcome === edge.kind && activeStatuses.has(target.status);
    default: return activeStatuses.has(target.status) && ["completed", "resolved"].includes(source.status);
  }
}

function sizeCanvas(canvas, width, height, ratio) {
  canvas.width = Math.ceil(width * ratio);
  canvas.height = Math.ceil(height * ratio);
  const context = canvas.getContext("2d");
  context?.scale(ratio, ratio);
  return context;
}

function trackPath(points, color) {
  let length = 0;
  const segments = points.slice(1).map((to, index) => {
    const from = points[index];
    const distance = Math.hypot(to[0] - from[0], to[1] - from[1]);
    length += distance;
    return { from, to, distance, end: length };
  });
  return { segments, length, color };
}

export function drawWorkflowEdges(stage, edges) {
  const nodes = [...stage.querySelectorAll("[data-workflow-node]")];
  // HTML style attributes are blocked by the page CSP. External script may set
  // individual CSS properties on elements without relaxing that policy.
  for (const node of nodes) {
    node.style.setProperty("--flow-depth", node.dataset.workflowColumn);
    node.style.setProperty("--flow-track", node.dataset.workflowRow);
  }
  const returnCount = edges.filter(({ kind }) => kind === "recheck").length;
  stage.style.setProperty("--flow-loop-inset", `${Math.ceil(returnCount / 2) * 12}px`);
  const canvas = stage.querySelector("[data-workflow-lines]");
  const activity = stage.querySelector("[data-workflow-activity]");
  const { width, height, top, left } = stage.getBoundingClientRect();
  if (!width || !height) return;
  const ratio = Math.min(window.devicePixelRatio || 1, 2);
  const context = sizeCanvas(canvas, width, height, ratio);
  const overlay = sizeCanvas(activity, width, height, ratio);
  if (!context || !overlay) return;
  const statuses = new Map(nodes.map((node) => [node.dataset.workflowNode, node.dataset]));
  const points = new Map(nodes.map((node) => [
    node.dataset.workflowNode, node.getBoundingClientRect(),
  ]));
  const vertical = getComputedStyle(stage).getPropertyValue("--flow-direction").trim() === "vertical";
  const point = (edge, center) => vertical
    ? [center - left, edge - top] : [edge - left, center - top];
  const returnPort = (box, farSide) => vertical
    ? [(farSide ? box.right : box.left) - left, box.y + box.height / 2 - top]
    : [box.x + box.width / 2 - left, (farSide ? box.bottom : box.top) - top];
  const tracks = new Map();
  for (const node of nodes) {
    const box = points.get(node.dataset.workflowNode);
    tracks.set(Number(node.dataset.workflowRow),
      vertical ? [box.left - left, box.right - left] : [box.top - top, box.bottom - top]);
  }
  const extents = [...tracks.entries()].sort(([first], [second]) => first - second).map(([, box]) => box);
  const lanes = [extents[0]?.[0] / 2];
  for (let i = 1; i < extents.length; i++) lanes.push((extents[i - 1][1] + extents[i][0]) / 2);
  lanes.push((extents.at(-1)?.[1] + (vertical ? width : height)) / 2);
  function longBranch(start, end) {
    const primary = vertical ? 1 : 0;
    const cross = 1 - primary;
    const center = (start[cross] + end[cross]) / 2;
    const lane = lanes.reduce((best, current) =>
      Math.abs(current - center) < Math.abs(best - center) ? current : best);
    const exit = start[primary] + 14;
    const entry = end[primary] - 12;
    const axis = (along, across) => vertical ? [across, along] : [along, across];
    return {
      points: [axis(exit, start[cross]), axis(exit, lane), axis(entry, lane), axis(entry, end[cross])],
      label: axis(exit + (vertical ? 0 : 5), (start[cross] + lane) / 2),
    };
  }
  context.lineWidth = 1.4;
  context.font = "11px system-ui";
  context.textAlign = "center";
  context.textBaseline = "middle";
  const moving = [];
  let returnIndex = 0;
  for (const edge of edges) {
    const { from, to, kind, via } = edge;
    const source = points.get(from);
    const target = points.get(to);
    if (!source || !target) continue;
    const [color, label] = edgeStyles[kind];
    const returning = kind === "recheck";
    const running = routeActive(edge, statuses.get(from), statuses.get(to), statuses.get(via));
    const inactiveBranch = ["pass", "fail"].includes(kind) &&
      statuses.get(from).outcome && statuses.get(from).outcome !== kind;
    const farSide = returning && returnIndex % 2 === 1;
    const gutter = returning ? 10 + Math.floor(returnIndex++ / 2) * 12 : 0;
    const rail = farSide ? (vertical ? width : height) - gutter : gutter;
    const start = returning ? returnPort(source, farSide) : vertical
      ? point(source.bottom, source.x + source.width / 2)
      : point(source.right, source.y + source.height / 2);
    const end = returning ? returnPort(target, farSide) : vertical
      ? point(target.top, target.x + target.width / 2)
      : point(target.left, target.y + target.height / 2);
    const bend = vertical ? (start[1] + end[1]) / 2 : (start[0] + end[0]) / 2;
    const distance = Number(statuses.get(to).workflowColumn) - Number(statuses.get(from).workflowColumn);
    const detour = !returning && distance > 1 ? longBranch(start, end) : null;
    const middle = returning
      ? vertical
        ? [[rail, start[1]], [rail, end[1]]]
        : [[start[0], rail], [end[0], rail]]
      : detour?.points || (vertical ? [[start[0], bend], [end[0], bend]] : [[bend, start[1]], [bend, end[1]]]);
    if (running) moving.push(trackPath([start, ...middle, end], color));
    context.globalAlpha = inactiveBranch ? 0.35 : 1;
    context.lineWidth = running ? 2.3 : 1.4;
    context.strokeStyle = color;
    context.setLineDash(returning ? [4, 4] : []);
    context.beginPath();
    context.moveTo(...start);
    for (const leg of middle) context.lineTo(...leg);
    context.lineTo(...end);
    context.stroke();
    const angle = Math.atan2(end[1] - middle.at(-1)[1], end[0] - middle.at(-1)[0]);
    const arrow = (offset) => [end[0] - 7 * Math.cos(angle + offset), end[1] - 7 * Math.sin(angle + offset)];
    context.setLineDash([]);
    context.beginPath();
    context.moveTo(...arrow(-0.45));
    context.lineTo(...end);
    context.lineTo(...arrow(0.45));
    context.stroke();
    if (label) {
      const size = context.measureText(label).width + 8;
      const x = detour?.label[0] ?? (vertical ? (returning ? Math.max(size / 2, Math.min(width - size / 2, rail)) : (start[0] + end[0]) / 2) : (returning ? (start[0] + end[0]) / 2 : bend));
      const y = detour?.label[1] ?? (vertical ? (returning ? (start[1] + end[1]) / 2 : bend) : (returning ? rail : (start[1] + end[1]) / 2));
      context.fillStyle = "#18211d";
      context.fillRect(x - size / 2, y - 8, size, 16);
      context.fillStyle = color;
      context.fillText(label, x, y);
    }
  }
  activity.hidden = !moving.length;
  if (!moving.length) return;
  return (time) => {
    overlay.clearRect(0, 0, width, height);
    if (time === undefined) return;
    for (const { segments, length, color } of moving) {
      const distance = time * 0.075 % length;
      const part = segments.find(({ end }) => end > distance);
      if (!part) continue;
      const progress = 1 - (part.end - distance) / part.distance;
      const x = part.from[0] + progress * (part.to[0] - part.from[0]);
      const y = part.from[1] + progress * (part.to[1] - part.from[1]);
      overlay.fillStyle = color;
      overlay.beginPath();
      overlay.arc(x, y, 3.5, 0, Math.PI * 2);
      overlay.fill();
    }
  };
}
