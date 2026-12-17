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
      focus() { this.focused = true; },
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

test("one app list link follows the instructions, separate from wizard navigation", () => {
  const {el} = setup();
  assert.equal(el("platform").href, apps);
  assert.equal(html.split(apps).length, 2);
  assert.doesNotMatch(html, /href="https:\/\/open\.workbuddy\.cn\/?"/);
  const guide = html.slice(html.indexOf('id="wb-guide"'),html.indexOf('id="wb-site"'));
  assert.ok(guide.includes('id="wb-platform"'));
  for (const item of ["read-code","invoke-code","callback","save-hint"]) {
    assert.ok(guide.includes('id="wb-'+item+'"'));
    assert.ok(guide.indexOf('id="wb-'+item+'"') < guide.indexOf('id="wb-platform"'));
  }
  assert.doesNotMatch(guide, /<input/);
  assert.ok(!el("platform").handlers.click);
  for (const [,key] of html.matchAll(/@@(wb\.[a-zA-Z]+)@@/g)) assert.ok(zh[key] && en[key], key);
  for (const mode of ["create","existing"]) {
    for (const part of ["Title","Tip","Save"]) assert.ok(zh["wb."+mode+part] && en["wb."+mode+part]);
  }
});

test("existing and new app instructions share step one, with no automatic advance", async () => {
  const {el, fire, step, state, requests, copied, visits} = setup();
  await fire("open");
  for (const mode of ["existing","create","existing"]) {
    await fire(mode);
    step("welcome", 1, 3);
    assert.equal(el(mode)["aria-pressed"],"true");
    assert.equal(el("direction-text").textContent,zh["wb."+mode+"Tip"]);
    assert.equal(el("save-hint").textContent,zh["wb."+mode+"Save"]);
    assert.ok(el("personal").hidden && el("client").disabled && el("secret").disabled);
    assert.ok(!el("instructions").hidden && el("authorize").hidden);
    assert.equal(el("next").textContent,zh["wb.next"]);
  }
  assert.equal(el("read-code").textContent, "user.localassistant.readable");
  assert.equal(el("invoke-code").textContent, "user.localassistant.invokable");
  await fire("copy");
  assert.deepEqual(copied, [state.callback]);
  step("welcome", 1, 3);
  assert.equal(requests.length, 1);
  assert.deepEqual(visits, []);
  await fire("next");
  step("access", 2, 3);
  assert.ok(!el("personal").hidden && !el("client").disabled && !el("secret").disabled);
  assert.ok(el("guide").hidden && el("next").hidden);
});

test("both fields are validated in place and cannot trigger a partial authorization", async () => {
  const {el, fire, step, requests, visits} = setup();
  await fire("open");
  await fire("next");
  el("client").value = "  ";
  await fire("auth-form", "submit");
  assert.ok(el("client").focused);
  assert.equal(el("client-error").textContent,zh["wb.clientRequired"]);
  assert.equal(el("secret-error").textContent,zh["wb.secretRequired"]);
  el("client").value = "example";
  await fire("client", "input");
  assert.ok(el("client-error").hidden);
  el("secret").value = "bad value";
  await fire("auth-form", "submit");
  assert.equal(el("secret-error").textContent,zh["wb.checkValue"]);
  assert.equal(el("secret").ariaInvalid,"true");
  step("access", 2, 3);
  assert.equal(requests.length,1);
  assert.deepEqual(visits, []);
});

test("going back keeps the chosen instructions, and approval skips directly to the connection check", async () => {
  const {el, fire, step, state, requests, storage, visits, returned} = setup();
  await fire("open");
  await fire("create");
  await fire("next");
  step("access", 2, 3);
  el("client").value = "example";
  el("secret").value = "temporary";
  await fire("back");
  step("welcome", 1, 3);
  assert.equal(el("create")["aria-pressed"],"true");
  assert.equal(el("secret").value, "");
  await fire("next");
  el("secret").value = "temporary";
  await fire("auth-form", "submit");
  assert.equal(requests.at(-1).body.client_id, "example");
  assert.equal(requests.at(-1).body.client_secret, "temporary");
  assert.equal(el("secret").value + el("client").value, "");
  assert.equal(storage.size,0);
  assert.deepEqual(visits, [consent]);
  Object.assign(state,{linked:true, configured:true, revision:"r", request_id:"one"});
  await returned("linked");
  step("test", 3, 3);
  assert.equal(requests.at(-1).url,"/api/workbuddy/probe");
  assert.equal(el("result-icon").dataset.mode,"ready");
  assert.ok(el("guide").hidden && el("personal").hidden);
});

test("cancelled authorization stays on step two, while app corrections show the exact configuration", async () => {
  const {el, fire, step, returned, visits} = setup();
  await returned("denied");
  step("access", 2, 3);
  assert.equal(el("alert").textContent,zh["wb.personalDenied"]);
  assert.ok(!el("personal").hidden && !el("secret").value);
  await returned("missingScope");
  step("welcome", 1, 3);
  assert.equal(el("alert").textContent,zh["wb.missingScope"]);
  assert.ok(!el("instructions").hidden);
  assert.deepEqual(visits, []);
});

test("admin instructions and a site recheck stay in step one until the site is ready", async () => {
  const {el, fire, step, state, requests, copied} = setup();
  await fire("open");
  await fire("ask");
  step("welcome", 1, 3);
  assert.ok(el("instructions").hidden && !el("team").hidden);
  await fire("copy-note");
  for (const item of [apps,state.callback,state.scopes,"AGENTTEAM_WORKBUDDY_CLIENT_ID"]) {
    assert.ok(copied[0].includes(item));
  }
  assert.doesNotMatch(copied[0], /\{\w+\}/);
  await fire("next");
  step("welcome", 1, 3);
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
  assert.ok(el("guide").hidden && !el("site").hidden);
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
