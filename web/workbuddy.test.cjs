const {test} = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const zh = require("../internal/l10n/zh-CN.json");
const en = require("../internal/l10n/en.json");
const html = fs.readFileSync(path.join(__dirname,"index.html"),"utf8");
const source = fs.readFileSync(path.join(__dirname,"workbuddy.js"),"utf8");
const apps = "https://open.workbuddy.cn/buddy-app/all";
const consent = "https://www.workbuddy.cn/openapi/v2/authorize?state=example";

function setup(settings = {}) {
  const origin = "https://site.example";
  const state = {secure:true, configured:false, linked:false, callback:origin+"/api/workbuddy/callback",
    scopes:"user.localassistant.readable user.localassistant.invokable", ...settings};
  const requests = [], copied = [], visits = [], storage = new Map(), elements = new Map();
  const routes = {probe:() => ({online:true}), history:() => ({messages:[]}), start:() => ({url:consent})};
  function element() {
    return {value:"", dataset:{}, handlers:{}, children:[],
      addEventListener(event, handler) { this.handlers[event] = handler; },
      append(...items) { this.children.push(...items); },
      replaceChildren(...items) { this.children = items; },
      setAttribute(name, value) { this[name] = value; },
      select() { this.selected = true; },
      querySelector() { return {focus(){}}; },
      showModal() { this.open = true; },
      close() { this.open = false; this.handlers.close?.(); }
    };
  }
  for (const [,tag,id] of html.matchAll(/(<[^>]*\bid="([^"]+)"[^>]*>)/g)) {
    elements.set(id, {...element(), href:tag.match(/href="([^"]+)"/)?.[1]});
  }
  function get(id) {
    assert.ok(elements.has(id), "Missing element " + id);
    return elements.get(id);
  }
  const location = {origin, pathname:"/", search:"", hash:"", assign:url=>visits.push(url)};
  const context = vm.createContext({location, window:{isSecureContext:true}, URL, setTimeout, clearTimeout,
    history:{replaceState() { location.hash = ""; }},
    sessionStorage:{getItem:k=>storage.get(k), setItem:(k,v)=>storage.set(k,v), removeItem:k=>storage.delete(k)},
    document:{getElementById:get, createElement:element, addEventListener(){}}});
  vm.runInContext(source.replace("export function", "function"), context);
  const widget = context.createWorkBuddy({
    api:async (url, options) => {
      requests.push({url, body:options?.body});
      return url === "/api/workbuddy" ? {...state} : routes[url.split("/").pop()]();
    },
    tr:key=>zh[key], copyText:async value=>copied.push(value)
  });
  const el = id => get("wb-"+id);
  async function fire(id, type = "click") {
    assert.ok(!el(id).disabled && !el(id).hidden, "Unavailable control " + id);
    el(id).handlers[type]({preventDefault(){}});
    await new Promise(resolve=>setImmediate(resolve));
  }
  async function returned(outcome) {
    location.hash = "#workbuddy="+outcome;
    await widget.enter();
    assert.equal(location.hash, "");
  }
  function step(id, index, count) {
    assert.equal(el(id).hidden, false);
    assert.equal(el("count").textContent, index+" / "+count);
    assert.equal(el("progress").children[index-1]["aria-current"], "step");
  }
  return {el, fire, step, returned, state, requests, routes, storage, visits, copied, widget};
}

test("launch links lead to the Buddy app list, with guidance in both languages", () => {
  const {el} = setup();
  for (const id of ["tile","platform"]) assert.equal(el(id).href, apps);
  assert.doesNotMatch(html, /href="https:\/\/open\.workbuddy\.cn\/?"/);
  assert.match(html, /docs\/buddy-app#/);
  for (const [,key] of html.matchAll(/@@(wb\.[a-zA-Z]+)@@/g)) assert.ok(zh[key] && en[key], key);
});

test("personal setup shows one step at a time and clears the secret on back and redirect", async () => {
  const {el, fire, step, state, requests, storage, visits, copied, returned} = setup();
  await fire("open");
  step("welcome", 1, 5);
  assert.ok(el("secret").disabled && el("access").hidden);
  await fire("next");
  step("portal", 2, 5);
  await fire("platform");
  step("settings", 3, 5);
  await fire("copy");
  assert.deepEqual(copied, [state.callback]);
  assert.equal(el("scopes").textContent, state.scopes.replace(" ", "\n"));
  assert.equal(requests.length, 1);
  await fire("next");
  step("access", 4, 5);
  el("client").value = "example";
  el("secret").value = "temporary";
  await fire("back");
  assert.equal(el("secret").value, "");
  await fire("next");
  el("secret").value = "temporary";
  await fire("auth-form", "submit");
  assert.equal(requests.at(-1).body.client_secret, "temporary");
  assert.equal(el("secret").value, "");
  assert.deepEqual([...storage.values()], ["full"]);
  assert.deepEqual(visits, [consent]);
  await returned("denied");
  step("access", 4, 5);
  assert.equal(el("alert").textContent, zh["wb.denied"]);
  assert.equal(el("client").value + el("secret").value, "");
  assert.equal(storage.size, 0);
});

test("existing app skips creation and a missing permission returns to the right instructions", async () => {
  const {el, fire, step, returned} = setup();
  await fire("open");
  await fire("existing");
  step("access", 2, 3);
  await fire("back");
  step("welcome", 1, 5);
  await fire("existing");
  el("client").value = "example";
  el("secret").value = "temporary";
  await fire("auth-form", "submit");
  await returned("missingScope");
  step("settings", 3, 5);
  assert.equal(el("alert").textContent, zh["wb.missingScope"]);
});

test("admin instructions can be copied and rechecked without entering site credentials", async () => {
  const {el, fire, step, state, requests, copied} = setup();
  await fire("open");
  await fire("ask");
  await fire("copy-note");
  for (const item of [apps,state.callback,state.scopes,"AGENTTEAM_WORKBUDDY_CLIENT_ID"]) {
    assert.ok(copied[0].includes(item));
  }
  assert.doesNotMatch(copied[0], /\{\w+\}/);
  await fire("next");
  assert.equal(el("alert").textContent, zh["wb.teamPending"]);
  state.configured = true;
  await fire("next");
  step("access", 2, 3);
  assert.ok(el("personal").hidden && el("client").disabled && el("secret").disabled);
  await fire("auth-form", "submit");
  assert.deepEqual(Object.keys(requests.at(-1).body), ["revision"]);
});

test("preconfigured sites check the PC after consent, allow retry and only load messages on demand", async () => {
  const {el, fire, step, state, returned, routes, requests} = setup({configured:true});
  await fire("open");
  step("welcome", 1, 3);
  assert.ok(el("alternatives").hidden);
  await fire("next");
  step("access", 2, 3);
  await fire("auth-form", "submit");
  Object.assign(state,{linked:true, revision:"r", request_id:"one"});
  routes.probe = () => ({online:false});
  await returned("linked");
  step("test", 3, 3);
  assert.equal(el("result-icon").dataset.mode, "offline");
  assert.ok(el("send").disabled);
  routes.probe = () => ({online:true});
  await fire("next");
  assert.equal(el("result-icon").dataset.mode, "ready");
  assert.equal(requests.at(-1).url, "/api/workbuddy/probe");
  await fire("next");
  assert.equal(el("connected").hidden, false);
  assert.equal(requests.at(-1).url, "/api/workbuddy/history");
});

test("a delayed response cannot open consent after closing the dialog", async () => {
  const {fire, routes, visits, storage, widget} = setup({configured:true});
  let finish;
  routes.start = () => new Promise(resolve => { finish = resolve; });
  await fire("open");
  await fire("next");
  await fire("auth-form", "submit");
  widget.reset();
  finish({url:consent});
  await new Promise(resolve=>setImmediate(resolve));
  assert.deepEqual(visits, []);
  assert.equal(storage.size, 0);
});
