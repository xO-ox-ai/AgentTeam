import { tr } from "./i18n.js";
const WIDTH = 128;
const HEIGHT = 80;
const FRAME_MS = 140;
const INK = "#1c2530";
const SCREEN = "#172f33";
const SKIN = "#dda17c";
const BRASS = "#d2ac70";
const GLASS = "#435e68";
const PAPER = "#d7decd";

const hairstyles = [
  { shape: "ponytail", shadow: "#392834", hair: "#754653", highlight: "#bc7f87", accessory: "#f1c77d" },
  { shape: "bob", shadow: "#242b3f", hair: "#46506b", highlight: "#8591aa", accessory: "#d6bce8" },
  { shape: "bun", shadow: "#3c2c30", hair: "#805547", highlight: "#c3876c", accessory: "#edc29d" },
];
const shortHairstyles = [
  { short: true, shape: "side-part", hair: "#282f42", highlight: "#62728a", skin: "#dda17c" },
  { short: true, shape: "crop", hair: "#483134", highlight: "#8f6156", skin: "#c38a69" },
  { short: true, shape: "brush-up", hair: "#373740", highlight: "#747180", skin: "#e5ac87" },
];
const stationFinishes = [
  { matte: "#84675f", trim: "#c39a7f", paper: "#bb9390", lamp: "#e5bc86", glow: "#ecd1a32b", planter: ["#99736e", "#c68e84"] },
  { matte: "#566c6a", trim: "#8aa79f", paper: "#78958e", lamp: "#bbd4cb", glow: "#b7ddd025", planter: ["#5f7e78", "#83a697"] },
];

const palettes = {
  coordinator: { wall: "#353e4e", floor: "#43504f", shirt: "#b595d3", light: "#d7bbf4" },
  writer: { wall: "#494143", floor: "#544a43", shirt: "#be8c7d", light: "#e8bd9c" },
  implementer: { wall: "#2f4946", floor: "#3b514b", shirt: "#65a991", light: "#9ddfbd" },
  reviewer: { wall: "#35495b", floor: "#3d4e5a", shirt: "#7d9fc0", light: "#accde8" },
  tester: { wall: "#454a45", floor: "#4c5149", shirt: "#b6a069", light: "#f1d38f" },
  analyst: { wall: "#3d4a41", floor: "#45534a", shirt: "#8ba68c", light: "#c2d4a7" },
  collaborator: { wall: "#47414a", floor: "#534d51", shirt: "#cd9871", light: "#f3cc9d" },
};

// Room layout and wall sign follow the profile ID across template versions.
const specialistStations = new Map([
  ["frontend", ["implementer", ["1111111","1000001","1111111","1010001","1011101","1111111"]]],
  ["backend", ["implementer", ["1111111","1100001","1111111","0000000","1111111","1100001","1111111"]]],
  ["music", ["writer", ["0011111","0010001","0010001","0010001","1110111","1110111"]]],
  ["art", ["writer", ["0000111","0001110","0011100","0111000","0110000","1100000"]]],
  ["planning", ["analyst", ["1100011","0100010","0111110","0001000","0011100","0011100"]]],
  ["product", ["analyst", ["1111100","1000100","1011111","1010001","1110101","0011111"]]],
  ["accounting", ["tester", ["1111111","1000001","1111111","1010101","1111111","1010101","1111111"]]],
  ["hr", ["reviewer", ["0110011","0110011","0000000","1110111","1110111"]]],
  ["admin", ["writer", ["0100010","1111111","1000001","1010101","1000001","1111111"]]],
  ["it", ["implementer", ["1111111","1000001","1010101","1111111","0001000","0011100"]]],
  ["legal", ["reviewer", ["0001000","1111111","0101010","1011101","1111111","0001000","0011100"]]],
]);

const roleAliases = new Map([
  ["coordinator", "coordinator"], ["coordination", "coordinator"], ["planner", "coordinator"], ["lead", "coordinator"], [tr("collaboration-pixels.5e41d1d344"), "coordinator"], [tr("collaboration-pixels.72d2dd5f4a"), "coordinator"], [tr("collaboration-pixels.29d38fc5d4"), "coordinator"],
  ["writer", "writer"], ["writing", "writer"], ["author", "writer"], ["documentation", "writer"], [tr("collaboration-pixels.030fdb9a62"), "writer"], [tr("collaboration-pixels.d8d6ae97e9"), "writer"], [tr("collaboration-pixels.08474360ee"), "writer"], [tr("collaboration-pixels.2687ccdbb1"), "writer"],
  ["implementer", "implementer"], ["implementation", "implementer"], ["developer", "implementer"], ["coding", "implementer"], [tr("collaboration-pixels.11dd7ef8a8"), "implementer"], [tr("collaboration-pixels.9ec428625f"), "implementer"],
  ["reviewer", "reviewer"], ["review", "reviewer"], [tr("collaboration-pixels.66faf426cb"), "reviewer"], [tr("collaboration-pixels.948c5c16d8"), "reviewer"],
  ["tester", "tester"], ["test", "tester"], ["qa", "tester"], [tr("collaboration-pixels.6aa8f49cc9"), "tester"],
  ["analyst", "analyst"], ["analysis", "analyst"], ["research", "analyst"], [tr("collaboration-pixels.2af437d328"), "analyst"], [tr("collaboration-pixels.2dbc8f1d73"), "analyst"],
  ["collaborator", "collaborator"], [tr("collaboration-pixels.19bf536853"), "collaborator"],
]);

const stateAliases = new Map([
  ["running", "working"], ["working", "working"], ["planning", "working"], ["collecting", "working"], ["summarizing", "working"], ["assembling", "working"], ["monitoring", "working"], ["dispatching", "working"], ["active", "working"],
  ["queued", "waiting"], ["blocked", "waiting"], ["waiting", "waiting"], ["pending", "waiting"], ["ready", "waiting"], ["approval", "waiting"], ["needs_input", "waiting"],
  ["completed", "done"], ["succeeded", "done"], ["success", "done"], ["finished", "done"], ["done", "done"],
  ["failed", "failed"], ["rejected", "failed"], ["unknown", "failed"], ["interrupted", "failed"],
  ["canceled", "idle"], ["cancelled", "idle"], ["stopped", "idle"], ["draft", "idle"], ["idle", "idle"], ["offline", "idle"],
]);

function rectangle(context, color, x, y, width, height) {
  context.fillStyle = color;
  context.fillRect(x, y, width, height);
}

function block(context, outline, color, x, y, width, height) {
  rectangle(context, outline, x, y, width, height);
  rectangle(context, color, x + 1, y + 1, width - 2, height - 2);
}

function plants(r, x, y, tall = false, planter = ["#9f705d", "#c48b70"]) {
  r("#242b36", x + 1, y - 1, 9, 7);
  r(planter[0], x + 2, y, 7, 5);
  r(planter[1], x + 2, y, 7, 1);
  r("#5b9b76", x + 5, y - (tall ? 15 : 9), 2, tall ? 15 : 9);
  r("#88ae83", x + 2, y - 8, 4, 3);
  r("#6a9c77", x + 7, y - 11, 4, 3);
  r("#659875", x, y - 5, 3, 2);
  if (tall) {
    r("#98b693", x + 3, y - 14, 3, 2);
    r("#75a278", x + 7, y - 16, 3, 2);
  }
}

function officeWall(r, wall, floor) {
  r(wall, 0, 0, WIDTH, 43);
  r("#a4b8af14", 0, 0, WIDTH, 4);
  r("#26363d", 0, 41, WIDTH, 4);
  r("#587069", 0, 41, WIDTH, 1);
  r(floor, 0, 45, WIDTH, HEIGHT - 45);
  r("#121c2290", 0, 45, WIDTH, 2);
  for (let y = 50; y < HEIGHT; y += 7) {
    r("#293c3b", 0, y, WIDTH, 1);
    for (let x = (y % 2) * 14; x < WIDTH; x += 28) r("#324443", x, y + 1, 1, 6);
  }
  r("#21302e85", 15, 65, 97, 5);
}

function windowWall(r, panel, x, width) {
  panel(INK, GLASS, x, 8, width, 23);
  r("#627d87", x + 2, 10, width - 4, 8);
  r("#4a6c77", x + 2, 18, width - 4, 10);
  r("#344f5a", x + width - 14, 20, 8, 8);
  r("#395660", x + width - 22, 23, 7, 5);
  r("#b1c1b8", x + 2, 21, width - 4, 1);
  r("#aabbb6", x + Math.floor(width / 2), 10, 1, 18);
  r("#5b676b", x - 2, 29, width + 4, 2);
}

function writerRoom(r, panel) {
  // Frosted door and built-in shelves enclose the writer's desk.
  r("#79644e", 0, 37, WIDTH, 1);
  panel("#3a363a", "#71614f", 55, 6, 21, 13);
  r("#ad8d66", 58, 8, 15, 8);
  r("#607667", 60, 10, 11, 4);
  r("#d0b789", 63, 11, 6, 2);
  panel("#213036", "#475859", 4, 4, 23, 40);
  panel("#5b716e", "#627d7c", 7, 7, 17, 22);
  r("#809697", 8, 9, 15, 5);
  r("#536a67", 8, 21, 15, 2);
  r(BRASS, 19, 31, 4, 1);
  panel(INK, "#443d3e", 8, 34, 15, 8);

  panel("#202a31", "#66554b", 100, 7, 26, 39);
  r("#96806a", 102, 9, 22, 2);
  for (let shelf = 16; shelf <= 38; shelf += 11) {
    r("#292d34", 102, shelf - 5, 22, 7);
    for (let book = 0; book < 5; book++) {
      const height = 4 + (book % 3);
      r(["#708b81", "#c2a575", "#8a9ba4", "#997e7a", "#698478"][book], 103 + 4 * book, shelf + 2 - height, 3, height);
    }
    r("#9f7c61", 102, shelf + 2, 22, 2);
  }
  r("#556768", 24, 54, 72, 19);
  r("#739089", 26, 56, 68, 1);
  r("#739089", 26, 70, 68, 1);
  r("#263336", 29, 46, 68, 7);
  r(BRASS, 31, 46, 64, 1);
  r("#ac7b5e", 31, 47, 64, 3);
  r("#6a4e49", 33, 50, 60, 13);
  panel("#4c3e40", "#926753", 36, 51, 14, 10);
  panel("#4c3e40", "#926753", 76, 51, 14, 10);
  r(BRASS, 40, 54, 6, 1);
  r(BRASS, 80, 54, 6, 1);
  r(BRASS, 33, 62, 59, 1);
}

function implementationRoom(r, panel) {
  windowWall(r, panel, 7, 29);
  panel("#24343a", "#47605d", 89, 8, 31, 23);
  for (let y = 12; y <= 26; y += 4) {
    for (let x = 93; x <= 115; x += 4) r("#67817b", x, y, 1, 1);
  }
  r("#8caa9e", 95, 16, 8, 2);
  r("#8caa9e", 103, 16, 2, 7);
  r("#73968a", 111, 20, 5, 2);
  r("#263437", 21, 46, 100, 7);
  r("#79a49a", 22, 46, 98, 2);
  r("#567b74", 22, 48, 98, 2);
  r("#273940", 25, 52, 4, 13);
  r("#273940", 114, 52, 4, 13);
  panel("#243139", "#445b60", 99, 51, 14, 12);
  r("#79a49a", 102, 54, 7, 1);
  r("#79a49a", 102, 58, 7, 1);
}

function reviewerRoom(r, panel) {
  windowWall(r, panel, 7, 34);
  panel("#25343c", "#c2ccb9", 87, 7, 26, 23);
  r("#648782", 90, 10, 20, 2);
  for (let y = 15; y <= 24; y += 4) {
    r("#6f9d83", 91, y, 3, 2);
    r("#8ea1a0", 96, y, 11, 1);
  }
  r("#2b3840", 26, 46, 84, 8);
  r("#b2b7a0", 27, 46, 82, 2);
  r("#7c8e87", 27, 48, 82, 3);
  r("#647674", 96, 52, 13, 8);
  r("#273e47", 28, 54, 4, 10);
  r("#273e47", 104, 58, 4, 7);
  r("#50645f", 84, 44, 13, 1);
  r(PAPER, 86, 42, 10, 2);
  r("#8f9e94", 88, 42, 6, 1);
}

function coordinationRoom(r, panel, frame, working) {
  panel("#1d2b31", "#253941", 41, 5, 75, 25);
  r("#415e63", 57, 16, 40, 1);
  r("#415e63", 78, 14, 1, 8);
  for (let index = 0; index < 3; index++) {
    panel("#51666c", working && frame % 3 === index ? "#b595d3" : "#566979", 51 + index * 22, 12, 11, 8);
  }
  panel("#526966", "#78a394", 73, 21, 11, 5);
  r("#263437", 26, 46, 82, 8);
  r("#798692", 27, 46, 80, 2);
  r("#5e6d78", 27, 48, 80, 3);
  r("#293a43", 30, 53, 4, 12);
  r("#293a43", 101, 53, 4, 12);
  plants(r, 9, 59, true);
}

function generalRoom(r, panel, role) {
  windowWall(r, panel, 7, 33);
  if (role === "collaborator") {
    // A handoff board with a card moving between two columns.
    panel(INK, "#a89983", 86, 8, 31, 22);
    r("#716d68", 101, 10, 1, 18);
    for (const [x, y, color] of [[89, 12, PAPER], [89, 20, "#d1b180"], [104, 16, "#a1c7bb"]]) {
      r(color, x, y, 9, 6);
      r("#787669", x + 2, y + 2, 5, 1);
    }
  } else if (role === "tester") {
    panel("#27343a", "#4f635d", 87, 9, 29, 21);
    for (let x = 91; x <= 108; x += 6) {
      blockMarker(r, x, 14);
      blockMarker(r, x, 22);
    }
  } else {
    panel("#293840", "#7b8980", 86, 8, 31, 22);
    r("#b1c2ab", 89, 12, 9, 7);
    r("#a9babc", 103, 14, 10, 8);
    r("#ccad79", 93, 21, 7, 5);
  }
  r("#263437", 25, 46, 88, 8);
  r("#a7aa8e", 26, 46, 86, 2);
  r("#718480", 26, 48, 86, 3);
  r("#293a43", 29, 53, 4, 12);
  r("#293a43", 106, 53, 4, 12);
}

function blockMarker(r, x, y) {
  r("#263a36", x, y, 5, 4);
  r("#9da983", x + 1, y + 1, 3, 1);
}

function furnishStation(r, panel, role, finish) {
  const { matte, trim, paper, lamp, glow, planter } = finish;
  const frameX = role === "writer" ? 31 : role === "coordinator" ? 10 : 45;
  panel("#2c353b", matte, frameX, 7, 15, 10);
  r(trim, frameX + 3, 10, 9, 1);
  r(paper, frameX + 4, 12, 6, 2);

  const lampX = role === "writer" ? 85 : role === "implementer" ? 106 : 94;
  const lampY = role === "writer" ? 31 : 33;
  r(glow, lampX - 2, lampY + 4, 14, 9);
  r("#33413f", lampX + 1, lampY, 9, 3);
  r(lamp, lampX, lampY + 3, 11, 1);
  r(trim, lampX + 8, lampY + 4, 1, 8);
  r(trim, lampX + 5, lampY + 12, 7, 1);

  r(matte, 52, 47, 32, 3);
  r(trim, 54, 47, 28, 1);
  r("#314140", 72, 44, 12, 3);
  r(paper, 73, 44, 10, 2);
  r(PAPER, 79, 45, 3, 1);
  plants(r, 115, 59, true, planter);
}

function checkmark(r, color, x, y) {
  r(color, x, y + 3, 3, 2);
  r(color, x + 2, y + 5, 3, 2);
  r(color, x + 4, y + 3, 3, 2);
  r(color, x + 6, y + 1, 3, 2);
  r(color, x + 8, y - 1, 3, 2);
}

function drawClock(r, panel, x, y, frame) {
  r("#dda56935", x - 2, y - 2, 15, 15);
  panel("#413d39", "#6c624a", x, y, 11, 11);
  r("#e4ba77", x + 3, y + 2, 5, 1);
  r("#e4ba77", x + 3, y + 8, 5, 1);
  r("#e4ba77", x + 5, y + 3, 1, 3);
  const [handX, handY, handWidth, handHeight] = [[5, 4, 3, 2], [5, 5, 2, 3], [3, 5, 3, 2]][Math.floor(frame / 6) % 3];
  r("#f7d699", x + handX, y + handY, handWidth, handHeight);
}

function monitor(r, panel, x, y, width, height, role, state, frame, color) {
  panel("#223138", "#697981", x, y, width, height);
  r(state === "idle" ? "#263234" : SCREEN, x + 2, y + 2, width - 4, height - 4);
  const center = x + Math.floor(width / 2);
  r("#2c4348", center - 1, y + height, 3, 4);
  r("#405659", center - 5, y + height + 4, 11, 1);
  r(color, x + width - 3, y + height - 2, 1, 1);
  if (state === "working") {
    paintWork(r, x, y, width, height, role, frame, color);
  } else if (state === "waiting") {
    const dots = (Math.floor(frame / 3) % 3) + 1;
    for (let dot = 0; dot < dots; dot++) r("#edc486", center - 6 + dot * 5, y + 7, 2, 2);
  } else if (state === "done") {
    checkmark(r, "#b9df9c", center - 5, y + 5);
  } else if (state === "failed") {
    r("#e7a898", center - 1, y + 4, 2, 5);
    r("#e7a898", center - 1, y + 11, 2, 2);
  } else {
    r("#455954", center - 3, y + 8, 7, 1);
  }
}

function paintWork(r, x, y, width, height, role, frame, color) {
  if (role === "reviewer") {
    r("#becdc2", x + 4, y + 4, 7, height - 8);
    r("#94a7a5", x + 14, y + 5, width - 18, 1);
    r("#94a7a5", x + 14, y + 8, width - 22, 1);
    r(color, x + 14, y + 11, width - 20, 1);
    r(color, x + 6, y + 5 + frame % 3 * 2, 3, 1);
    return;
  }
  if (role === "tester") {
    for (let row = 0; row < 3; row++) {
      r(color, x + 4, y + 4 + row * 3, frame % 3 === row ? 5 : 2, 1);
      r("#869b92", x + 11, y + 4 + row * 3, width - 16 - 2 * row, 1);
    }
    return;
  }
  r(color, x + 4, y + 4, Math.min(width - 8, 8 + frame % 5 * 2), 1);
  r("#8da6a0", x + 7, y + 7, width - 15, 1);
  r(color, x + 4, y + 10, width - 15, 1);
  if (frame % 4 < 2) r(color, x + width - 7, y + 10, 2, 2);
}

function drawWorkstation(r, panel, role, state, frame, color) {
  const dim = state === "idle";
  if (role === "implementer") {
    monitor(r, panel, 47, 25, 30, 15, role, state, frame, color);
    monitor(r, panel, 79, 24, 27, 16, role, state, frame + 2, color);
  } else if (role === "writer") {
    monitor(r, panel, 50, 26, 28, 15, role, state, frame, color);
    r("#574846", 60, 43, 21, 3);
    r("#dbc9a5", 61, 42, 19, 3);
    r("#b7a18a", 65, 43, 11, 1);
  } else {
    monitor(r, panel, 54, 23, 33, 18, role, state, frame, color);
  }
  r("#264048", 47, 44, 12, 2);
  r(dim ? "#374d4b" : "#879d95", 49, 44, 8, 1);
  r("#263c41", 96, 43, 7, 3);
  r(state === "working" && frame % 2 === 0 ? color : "#66827b", 97, 43, 3, 1);
}

function clothing(r, role, shirt, x, y, height, hairstyle) {
  if (!hairstyle.short) {
    r("#293441", x, y + 1, 13, height - 1);
    r(shirt, x + 1, y, 12, 5);
    r(shirt, x + 2, y + 5, 10, height - 8);
    r(shirt, x, y + height - 3, 14, 3);
    r("#ffffff35", x + 3, y + 4, 2, height - 6);
  } else {
    r("#29343e", x - 1, y + 2, 15, height - 2);
    r(shirt, x, y + 1, 14, 4);
    r(shirt, x + 1, y + 5, 12, height - 5);
    r("#ffffff33", x + 1, y + 1, 5, 1);
    r("#1c253042", x + 11, y + 5, 2, height - 6);
  }
  switch (role) {
    case "coordinator":
      r("#73588d", x + 4, y, 2, Math.min(6, height));
      r("#dbc1e8", x + 7, y + 2, 4, 2);
      break;
    case "writer":
      r("#614650", x, y, 4, height);
      r("#e7bb9d", x + 5, y + 1, 2, 4);
      r(BRASS, x + 8, y + 6, 1, 2);
      break;
    case "implementer":
      r("#507c70", x, y - 1, 7, 4);
      r("#95c6ac", x + 5, y + 2, 2, 2);
      break;
    case "reviewer":
      r("#c1d6db", x + 9, y, 3, 2);
      r("#526c82", x + 10, y + 2, 2, 6);
      break;
    case "tester":
      r("#6b6655", x + 9, y, 1, 6);
      r("#e4cf93", x + 8, y + 5, 4, 3);
      break;
    case "analyst":
      r("#66745e", x + 7, y + 3, 5, height - 3);
      break;
  }
  if (!hairstyle.short) {
    r("#e5d6c8", x + 6, y, 5, 1);
    r("#e5d6c8", x + 7, y + 1, 3, 1);
    r("#e5d6c8", x + 8, y + 2, 1, 1);
    r("#36353e", x + 8, y + height - 3, 4, 1);
    r(hairstyle.accessory, x + 8, y + 6, 2, 1);
  } else {
    r("#d4c6b7", x + 6, y + 1, 3, 1);
    r("#d4c6b7", x + 9, y + 1, 2, 1);
    r("#30343e", x + 8, y + 2, 1, 5);
    r("#252c40", x + 9, y + height - 3, 3, 1);
  }
}

function drawChair(r, role) {
  r("#26313d", 19, 43, 12, 17);
  r(role === "writer" ? "#80635a" : "#57737a", 20, 43, 3, 15);
  r("#222c37", 22, 58, 16, 3);
  r("#253039", 27, 60, 3, 7);
  r("#253039", 23, 66, 12, 2);
}

function drawFeminineHead(r, x, y, hairstyle, closed) {
  const { shape, hair, shadow, highlight, accessory } = hairstyle;
  if (shape === "ponytail") {
    r(shadow, x - 4, y + 5, 7, 15);
    r(hair, x - 3, y + 5, 7, 13);
    r(highlight, x - 3, y + 9, 2, 7);
    r(hair, x - 5, y + 17, 5, 5);
    r(accessory, x + 1, y + 5, 3, 3);
  } else if (shape === "bob") {
    r(shadow, x - 1, y + 3, 8, 16);
    r(hair, x, y + 5, 7, 13);
    r(highlight, x + 1, y + 8, 2, 8);
    r(hair, x - 2, y + 15, 6, 3);
    r(shadow, x + 12, y + 10, 4, 7);
  } else {
    r(shadow, x - 2, y - 3, 9, 8);
    r(hair, x - 1, y - 4, 7, 7);
    r(highlight, x, y - 3, 4, 2);
    r(accessory, x + 3, y + 1, 4, 2);
    r(hair, x, y + 7, 5, 8);
  }

  r(shadow, x + 1, y + 2, 15, 11);
  r(hair, x + 3, y, 11, 6);
  r(hair, x + 2, y + 3, 14, 6);
  r(highlight, x + 4, y + 2, 8, 2);
  r(highlight, x + 12, y + 4, 3, 2);
  r("#c38b71", x + 8, y + 12, 5, 5);
  r(SKIN, x + 6, y + 6, 10, 7);
  r(SKIN, x + 8, y + 13, 6, 2);
  r("#f3bda0", x + 12, y + 7, 4, 5);
  r(hair, x + 4, y + 4, 7, 3);
  r(hair, x + 4, y + 7, 4, 3);
  r(hair, x + 4, y + 10, 2, 3);
  r(accessory, x + 5, y + 6, 4, 1);
  r("#312633", x + 12, y + (closed ? 10 : 9), 4, 1);
  if (!closed) r("#47333a", x + 14, y + 9, 1, 2);
  r("#cc8176", x + 8, y + 11, 4, 1);
  r("#a45461", x + 12, y + 13, 3, 1);
  r(accessory, x + 7, y + 12, 2, 2);
  r("#f3dabc", x + 7, y + 13, 1, 2);
}

function drawMasculineHead(r, x, y, role, hairstyle, closed) {
  const { shape, hair, highlight, skin } = hairstyle;
  r("#1c262f", x + 2, y + 4, 15, 11);
  r(skin, x + 8, y + 12, 6, 5);
  r(hair, x + 1, y + 3, 15, 9);
  if (shape === "side-part") {
    r(hair, x + 3, y + 1, 12, 4);
    r(highlight, x + 7, y + 2, 6, 2);
    r(highlight, x + 3, y + 4, 4, 1);
  } else if (shape === "crop") {
    r(hair, x + 4, y + 2, 10, 3);
    r(highlight, x + 4, y + 3, 7, 1);
    r(highlight, x + 2, y + 5, 3, 2);
  } else {
    r(hair, x + 4, y, 10, 4);
    r(hair, x + 10, y - 1, 4, 2);
    r(highlight, x + 8, y + 1, 6, 2);
    r(highlight, x + 4, y + 3, 4, 1);
  }
  r(skin, x + 6, y + 7, 11, 7);
  r(skin, x + 8, y + 13, 8, 2);
  r("#ffffff25", x + 12, y + 7, 4, 4);
  r(skin, x + 16, y + 10, 2, 2);
  r("#915f56", x + 9, y + 14, 4, 1);
  r(hair, x + 4, y + 7, 3, 5);
  r(hair, x + 12, y + (closed ? 10 : 9), closed ? 4 : 3, 1);
  if (shape === "crop") {
    r("#6f4c47", x + 8, y + 12, 3, 2);
    r("#6f4c47", x + 10, y + 13, 6, 2);
    r("#81554b", x + 15, y + 12, 2, 1);
  } else {
    r("#a96659", x + 13, y + 13, 3, 1);
  }
  if (shape === "side-part" && role !== "reviewer") {
    r("#38495c", x + 9, y + 8, 9, 1);
    r("#38495c", x + 13, y + 10, 5, 1);
    r("#90aab5", x + 16, y + 9, 2, 1);
  }
}

function drawHead(r, x, y, role, hairstyle, closed = false) {
  if (hairstyle.short) drawMasculineHead(r, x, y, role, hairstyle, closed);
  else drawFeminineHead(r, x, y, hairstyle, closed);
  if (role === "coordinator") {
    r("#222f3e", x + 3, y + 5, 2, 8);
    r("#a994b6", x + 4, y + 10, 4, 4);
    r("#a994b6", x + 7, y + 13, 5, 1);
  }
  if (role === "reviewer") {
    r("#40515b", x + 11, y + 7, 7, 1);
    r("#8bafbd", x + 14, y + 8, 3, 1);
  }
}

function drawPages(r, x, y, color) {
  r("#2b3b42", x, y + 2, 13, 10);
  r("#b7c7ba", x + 2, y + 1, 12, 9);
  r(PAPER, x, y, 12, 9);
  r(color, x + 2, y + 2, 7, 1);
  r("#758f88", x + 2, y + 4, 6, 1);
  r("#8d9e91", x + 2, y + 6, 8, 1);
}

function seated(r, role, state, frame, shirt, hairstyle, variant) {
  const skin = hairstyle.skin || SKIN;
  const relaxed = state === "idle";
  const waiting = state === "waiting";
  const facepalm = state === "failed" && variant === 1;
  const lean = relaxed || facepalm || (waiting && variant === 1);
  const x = lean ? 23 : 27;
  const lowered = relaxed || facepalm || (waiting && variant === 0);
  const bob = lowered ? Math.floor(frame / 9) % 2 : 0;
  const headY = (lowered ? 33 : 29) + bob;
  drawChair(r, role);
  r("#222a36", x + 4, 55, 18, 5);
  if (hairstyle?.shape === "bob") r(shirt, x + 5, 55, 13, 3);
  r("#28333d", x + 15, 58, 4, 7);
  const tap = waiting && variant === 2 ? Math.floor(frame / 3) % 2 : 0;
  r("#1e2831", x + 16, 64 - tap, 7, 2);
  clothing(r, role, shirt, x, 44 + bob, 13 - bob, hairstyle);
  drawHead(r, x, headY, role, hairstyle, relaxed || facepalm);
  r(shirt, x + 9, 48, 8, 4);
  if (state === "working" && variant === 1) {
    const turn = Math.floor(frame / 6) % 3;
    drawPages(r, x + 20, 43 - turn, "#bb7a63");
    r(skin, x + 16, 47, 7, 3);
    r("#755b56", x + 24 + turn * 2, 41 - turn, 1, 7);
  } else if (state === "working") {
    const reach = (frame % 4) * 2;
    r(skin, x + 16, 47 - frame % 2, 9 + reach, 3);
    r(skin, x + 21, 44 + frame % 2, 5, 2);
    r("#b9d4b4", x + 24 + reach, 51, 3, 1);
  } else if (state === "waiting" && variant === 0) {
    r(skin, x + 16, 44, 3, 7);
    r(skin, x + 14, 42, 4, 3);
  } else if (state === "waiting" && variant === 2) {
    const lift = Math.floor(frame / 6) % 2;
    r(skin, x + 15, 43 - lift, 5, 6);
    r("#26343d", x + 19, 39 - lift, 5, 8);
    r("#92a59e", x + 20, 40 - lift, 3, 4);
  } else if (facepalm) {
    r(shirt, x + 9, 50, 11, 4);
    r(skin, x + 17, 42 + bob, 4, 10 - bob);
    r(skin, x + 12, 39 + bob, 7, 6);
  } else if (state === "failed") {
    r(skin, x + 15, 42, 3, 8);
    r(skin, x + 13, 37 + Math.floor(frame / 7) % 2, 5, 5);
    r(shirt, x - 3, 43, 5, 5);
    r(skin, x - 2, 35, 4, 8);
    r("#e7a592", x - 5, 29 + Math.floor(frame / 5) % 3, 2, 4);
  } else {
    r(skin, x + 15, 49 + bob, 8, 3);
  }
}

function standing(r, role, state, frame, shirt, hairstyle, variant) {
  const skin = hairstyle.skin || SKIN;
  const walking = state === "idle" && variant === 0;
  const stride = Math.abs(6 - Math.floor(frame / 3)) * 4;
  const x = state === "working" ? 40 : state === "failed" ? 76 : walking ? 62 + stride : 89;
  const y = walking ? frame % 4 < 2 ? 0 : 2 : 0;
  drawChair(r, role);
  r("#1d2d35a0", x - 4, 70, 19, 3);
  clothing(r, role, shirt, x, 49 + y, 14 - y, hairstyle);
  drawHead(r, x, 34 + y, role, hairstyle);
  const skirt = hairstyle?.shape === "bob";
  r(skirt ? shirt : "#36424a", x + 1, 62, 11, 3);
  const leftFoot = x - y;
  const rightFoot = x + 8 + y;
  r("#283741", leftFoot, 65, 5, 6);
  r("#283741", rightFoot, 65, 5, 6);
  if (skirt) r(shirt, x - 1, 65, 15, 2);
  r("#1d2a34", leftFoot, 69, 6, 2);
  r("#1d2a34", rightFoot, 69, 7, 2);
  r(skin, x + 10, 53 + y, 3, 8);

  if (state === "working") {
    const at = 31 + Math.floor(frame / 6) % 3 * 3;
    r(shirt, x + 10, 48, 6, 6);
    r(skin, x + 14, at + 3, 4, 14 - (at - 31));
    r(BRASS, x + 17, at, 9, 1);
    r("#e1d6a7", x + 25, at - 1, 2, 3);
  } else if (state === "done" && variant === 0) {
    const raise = Math.floor(frame / 5) % 2 * 3;
    r(shirt, x - 4, 47, 6, 7);
    r(shirt, x + 11, 47, 6, 7);
    r(skin, x - 4, 38 - raise, 4, 12);
    r(skin, x + 16, 38 - raise, 4, 12);
    for (let piece = 0; piece < 6; piece++) {
      r(["#d6c08d", "#9fcea4", "#c2a3cb"][piece % 3], x - 7 + 6 * piece, 22 + (frame + piece * 3) % 10, 2, 3);
    }
  } else if (state === "done" && variant === 1) {
    const cupY = 47 - (Math.floor(frame / 6) % 2) * 5;
    r(shirt, x + 9, 48, 9, 6);
    r(skin, x + 15, cupY + 3, 4, 10);
    r("#294143", x + 16, cupY, 9, 7);
    r("#c0d4bd", x + 17, cupY, 6, 6);
    r("#6b8b80", x + 18, cupY + 1, 4, 1);
    r("#c6d9c5", x + 20, cupY - 3 - frame % 4, 1, 2);
  } else if (state === "done") {
    const lift = Math.floor(frame / 6) % 3 * 2;
    r(shirt, x + 12, 49, 7, 6);
    r(skin, x + 17, 49 - lift, 5, 5 + lift);
    drawPages(r, x + 13, 40 - lift, "#6c9274");
    checkmark(r, "#badc9c", x + 21, 30 - lift);
  } else if (state === "failed") {
    const cardY = 27 + Math.floor(frame / 6) % 2 * 4;
    r(shirt, x + 10, 46, 7, 6);
    r(skin, x + 15, cardY + 10, 4, 39 - cardY);
    r("#f1b49c", x + 12, cardY, 11, 11);
    r("#684549", x + 17, cardY + 2, 2, 5);
    r("#684549", x + 17, cardY + 8, 2, 1);
  } else if (variant === 2) {
    const tilt = Math.floor(frame / 5) % 2;
    r(shirt, x + 11, 47, 7, 5);
    r(skin, x + 16, 45 + tilt, 5, 5);
    r("#699f96", x + 20, 46 + tilt, 7, 6);
    r("#9eb7a6", x + 26, 43 + tilt, 4, 2);
    const drop = frame % 4;
    r("#94c4bc", x + 29, 46 + drop, 1, 2);
    r("#94c4bc", x + 30, 51 + drop, 1, 2);
  }
}

function stateDetail(r, panel, state, frame, variant) {
  if (state === "waiting") {
    if (variant === 0) {
      drawClock(r, panel, 33, 15, frame);
    } else if (variant === 1) {
      const sand = Math.floor(frame / 6) % 3;
      r("#30373d", 35, 16, 9, 13);
      r("#e3b773", 35, 16, 9, 2);
      r("#e3b773", 35, 27, 9, 2);
      r("#c3aa81", 37, 18, 5, 3 - sand);
      r("#e7ba79", 39, 21 + sand, 1, 2);
      r("#c3aa81", 37, 26 - sand, 5, sand + 1);
    } else {
      panel("#383546", "#c7af83", 31, 15 - Math.floor(frame / 5) % 2, 13, 9);
      r("#72644f", 34, 18, 6, 1);
      r("#72644f", 36, 19, 3, 1);
    }
  } else if (state === "failed" && variant !== 2) {
    r("#623d43", 32, 14, 15, 12);
    r("#edab96", 38, 16, 3, 5);
    r("#edab96", 38, 22, 3, 2);
    if (variant === 1) {
      for (let i = 0; i < 3; i++) {
        r(i === Math.floor(frame / 4) % 3 ? "#eead9a" : "#875457", 34 + i * 4, 26, 2, 2);
      }
    }
  } else if (state === "idle" && variant === 1) {
    const drift = Math.floor(frame / 6) % 3;
    const x = 39 + drift * 2;
    const y = 20 - drift * 2;
    r("#a4b6b9", x, y, 7, 1);
    r("#a4b6b9", x + 3, y + 1, 2, 1);
    r("#a4b6b9", x + 2, y + 2, 2, 1);
    r("#a4b6b9", x, y + 3, 7, 1);
  }
}

function drawScene(context, role, state, frame, feminine, variant = 0, hairstyleIndex = 0) {
  const station = specialistStations.get(role);
  if (station) role = station[0];
  const r = (color, x, y, width, height) => rectangle(context, color, x, y, width, height);
  const panel = (outline, color, x, y, width, height) => block(context, outline, color, x, y, width, height);
  const { shirt, light, wall, floor } = palettes[role];
  officeWall(r, wall, floor);
  switch (role) {
    case "writer": writerRoom(r, panel); break;
    case "implementer": implementationRoom(r, panel); break;
    case "reviewer": reviewerRoom(r, panel); break;
    case "coordinator": coordinationRoom(r, panel, frame, state === "working"); break;
    default: generalRoom(r, panel, role);
  }
  const finish = stationFinishes[feminine ? 0 : 1];
  furnishStation(r, panel, role, finish);
  if (station) {
    panel(INK, SCREEN, 4, 5, 11, 11);
    station[1].forEach((row, y) => {
      for (let x = 0; x < row.length; x++) {
        if (row[x] === "1") r(light, 6 + x, 7 + y, 1, 1);
      }
    });
  }
  drawWorkstation(r, panel, role, state, frame, light);
  const hairstyle = (feminine ? hairstyles : shortHairstyles)[hairstyleIndex];
  const stand = state === "done" || (state === "idle" && variant !== 1) ||
    ((state === "working" || state === "failed") && variant === 2);
  if (stand) {
    standing(r, role, state, frame, shirt, hairstyle, variant);
  } else {
    seated(r, role, state, frame, shirt, hairstyle, variant);
  }
  stateDetail(r, panel, state, frame, variant);
}

function avatarRank(key) {
  let hash = 2166136261;
  for (const character of key) hash = Math.imul(hash ^ character.codePointAt(0), 16777619);
  hash = Math.imul(hash ^ (hash >>> 16), 0x85ebca6b);
  hash = Math.imul(hash ^ (hash >>> 13), 0xc2b2ae35);
  return (hash ^ (hash >>> 16)) >>> 0;
}

// Keep existing custom profiles in their original seeded rooms.
const roomStyles = ["coordinator", "writer", "implementer", "reviewer", "tester", "analyst"];
export function collaborationRoomStyle(profileID) {
  if (profileID === "collaborator" || specialistStations.has(profileID)) return profileID;
  return roomStyles[avatarRank(profileID + "/room") % roomStyles.length];
}

const givenNames = ["Alex", "Avery", "Blair", "Casey", "Drew", "Ellis", "Frankie", "Harper", "Jamie", "Jordan",
  "Jules", "Kai", "Lane", "Leslie", "Morgan", "Parker", "Quinn", "Reese", "Remy", "Riley", "Robin", "Rowan", "Sam", "Taylor"];
const familyNames = ["Adams", "Bell", "Brooks", "Chen", "Clark", "Diaz", "Evans", "Flores", "Gray", "Hall",
  "Hart", "Jones", "Kim", "Lee", "Lin", "Miles", "Ng", "Page", "Patel", "Reed", "Ross", "Shaw", "Singh", "Young"];

export function collaborationPersonName(key) {
  const rank = avatarRank(key + "/name");
  return givenNames[rank % givenNames.length] + " " + familyNames[Math.floor(rank / givenNames.length) % familyNames.length];
}

// Use the same palette, hairstyle and accessories as the employee's desk.
export function paintOfficeAvatar(canvas, role, key) {
  const context = canvas.getContext("2d");
  if (!context) return;
  const r = (color, x, y, w, h) => rectangle(context, color, x, y, w, h);
  const base = specialistStations.get(role)?.[0] || roleAliases.get(role) || "analyst";
  const { wall, shirt, floor } = palettes[base];
  const hair = (avatarRank(key + "/appearance") & 1) === 1 ? hairstyles : shortHairstyles;
  const hairstyle = hair[avatarRank(key) % hair.length];
  r(wall, 0, 0, 28, 28);
  r(floor, 0, 20, 28, 8);
  clothing(r, base, shirt, 6, 18, 12, hairstyle);
  drawHead(r, 6, 6, base, hairstyle);
}

export function paintCollaborationPortrait(canvas, role, key, sourceCanvas) {
  const context = canvas.getContext("2d");
  if (!context) return;
  const rank = avatarRank(key);
  const appearance = sourceCanvas?.dataset.avatarAppearance;
  const feminine = appearance ? appearance === "feminine" : (avatarRank(key + "/appearance") & 1) === 1;
  drawScene(context, specialistStations.has(role) ? role : roleAliases.get(role) || "analyst", "idle", 0, feminine, 0, rank % hairstyles.length);
}

function assignAvatars(offices) {
  for (const stations of offices.values()) {
    // A seeded order gives a mixed cast and keeps character assignments stable
    // when cards are reordered or the same office is opened again.
    stations.sort((a, b) => a.rank - b.rank || a.key.localeCompare(b.key));
    const firstIsFeminine = (avatarRank(stations[0].key + "/appearance") & 1) === 1;
    for (const [index, station] of stations.entries()) {
      station.feminine = (index % 2 === 0) === firstIsFeminine;
    }
  }
}

function chooseAnimation(previous) {
  const variants = 3;
  if (previous === undefined) return Math.floor(Math.random() * variants);
  const choice = Math.floor(Math.random() * (variants - 1));
  return choice >= previous ? choice + 1 : choice;
}

export function attachCollaborationPixels(root) {
  const doc = root.ownerDocument;
  const view = doc.defaultView;
  const motion = view.matchMedia("(prefers-reduced-motion: reduce)");
  const selector = "canvas[data-role][data-state]";
  const playback = new Map();
  let scene = [];
  let paused = false;
  let allowReducedMotion = false;
  let disposed = false;
  let lastTick;
  let handle = null;

  const currentTick = () => Math.floor(view.performance.now() / FRAME_MS);

  function draw(tick) {
    if (lastTick === tick) return;
    lastTick = tick;
    for (const { context, role, state, feminine, rank, animation } of scene) {
      const frame = tick === undefined ? 0 : Math.max(0, tick - animation.enteredAt) % 36;
      drawScene(context, role, state, frame, feminine, animation.variant, rank % hairstyles.length);
    }
  }

  function canAnimate() {
    return scene.length > 0 && !paused && !disposed && (allowReducedMotion || !motion.matches) && !doc.hidden &&
      root.getClientRects().length > 0;
  }

  function advance(now) {
    handle = null;
    if (!canAnimate()) return;
    draw(Math.floor(now / FRAME_MS));
    handle = view.requestAnimationFrame(advance);
  }

  function updateAnimation() {
    if (canAnimate()) {
      if (handle === null) handle = view.requestAnimationFrame(advance);
      return;
    }
    if (handle !== null) view.cancelAnimationFrame(handle);
    handle = null;
    if (motion.matches && !allowReducedMotion) draw(undefined);
  }

  function refresh() {
    if (disposed) return;
    const tick = currentTick();
    const offices = new Map();
    scene = [];
    for (const [index, canvas] of [...root.querySelectorAll(selector)].entries()) {
      if (canvas.width !== WIDTH) canvas.width = WIDTH;
      if (canvas.height !== HEIGHT) canvas.height = HEIGHT;
      const context = canvas.getContext("2d");
      if (!context) continue;
      const roleKey = (canvas.dataset.role || "").trim().toLowerCase();
      const status = (canvas.dataset.state || "").trim().toLowerCase();
      const role = specialistStations.has(roleKey) ? roleKey : roleAliases.get(roleKey) || "analyst";
      const state = stateAliases.get(status) || "idle";
      const key = canvas.dataset.avatarKey || role + "/" + index;
      let animation = playback.get(key);
      if (!animation || animation.status !== status) {
        const variants = animation?.variants || {};
        const variant = chooseAnimation(variants[state]);
        variants[state] = variant;
        animation = { status, variant, variants, enteredAt: tick };
        playback.set(key, animation);
      }
      const station = { canvas, context, key, rank: avatarRank(key), role, state, animation };
      scene.push(station);
      const office = canvas.closest("[data-office]") || role;
      if (!offices.has(office)) offices.set(office, []);
      offices.get(office).push(station);
    }
    assignAvatars(offices);
    for (const { canvas, feminine } of scene) {
      canvas.dataset.avatarAppearance = feminine ? "feminine" : "masculine";
    }
    // Replacement canvases need their current frame even when the tick matches.
    lastTick = null;
    draw(canAnimate() ? tick : undefined);
    updateAnimation();
  }

  const observer = new view.MutationObserver(refresh);
  observer.observe(root, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ["data-role", "data-state", "data-avatar-key", "hidden"],
  });
  doc.addEventListener("visibilitychange", updateAnimation);
  motion.addEventListener("change", updateAnimation);
  refresh();

  return {
    refresh,
    setPaused(value, options) {
      paused = Boolean(value);
      if (options) allowReducedMotion = Boolean(options.allowReducedMotion);
      updateAnimation();
    },
    destroy() {
      disposed = true;
      observer.disconnect();
      doc.removeEventListener("visibilitychange", updateAnimation);
      motion.removeEventListener("change", updateAnimation);
      updateAnimation();
      scene = [];
      playback.clear();
    },
  };
}
