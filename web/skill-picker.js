import {tr} from "./i18n.js";

const label = name => tr("skills." + name);
let picker;
let inserting;

// Use only the registered IDs already selected in the UI. The server resolves
// them to a directory on the executor. Never send the draft or search string.
function targetOf(input) {
  if (input.hasAttribute("data-skill-goal")) {
    const fields = input.form?.elements;
    const device = fields?.device_id?.value;
    return device ? [device,fields.project_id?.value || "",fields.thread_id?.value || ""] : null;
  }
  const target = input.dataset.skillTarget;
  return target ? JSON.parse(target) : null;
}

function token(input) {
  if (!(input instanceof HTMLTextAreaElement) || input.disabled || input.readOnly ||
      input.selectionStart !== input.selectionEnd || input !== document.activeElement) return;
  const prefix = input.value.slice(0,input.selectionStart);
  const start = prefix.lastIndexOf("$");
  if (start < 0 || /[a-z0-9_\\$]/i.test(prefix[start-1] || "")) return;
  const term = prefix.slice(start+1);
  if (!/^(?:[\p{L}][\p{L}\p{N}_.:-]{0,95})?$/u.test(term)) return;
  const target = targetOf(input);
  if (target?.[0]) return {start,term:term.toLowerCase(),key:JSON.stringify(target),target};
}

function close() {
  if (!picker) return;
  const {input,list,abort,observer,controls,autocomplete} = picker;
  picker = null;
  observer.disconnect();
  abort.abort();
  list.remove();
  if (input.getAttribute("aria-controls") === list.id) {
    if (controls) input.setAttribute("aria-controls",controls);
    else input.removeAttribute("aria-controls");
    if (autocomplete) input.setAttribute("aria-autocomplete",autocomplete);
    else input.removeAttribute("aria-autocomplete");
    if (input.getAttribute("aria-activedescendant")?.startsWith("skill-option-")) input.removeAttribute("aria-activedescendant");
  }
}

function place() {
  if (!picker) return;
  const {list,input} = picker;
  const rect = input.getBoundingClientRect();
  if (!rect.width || !rect.height || !input.isConnected) return close();
  const viewport = window.visualViewport;
  const width = viewport?.width || innerWidth, height = viewport?.height || innerHeight;
  const top = viewport?.offsetTop || 0, left = viewport?.offsetLeft || 0;
  const before = rect.top-top, after = top+height-rect.bottom;
  const above = before >= after;
  const available = Math.max(48, Math.max(before,after)-14);
  list.style.width = Math.min(400,width-16) + "px";
  list.style.maxHeight = Math.min(300,available) + "px";
  list.style.left = Math.max(left+8,Math.min(rect.left,left+width-list.offsetWidth-8))+"px";
  list.style.top = Math.max(top+6,above ? rect.top-list.offsetHeight-6 : rect.bottom+6)+"px";
}

function highlight() {
  const {input,list,index} = picker;
  const current = list.children[index];
  for (const option of list.children) option.setAttribute("aria-selected",String(option===current));
  if (!current) return;
  input.setAttribute("aria-activedescendant",current.id);
  if (current.offsetTop < list.scrollTop) list.scrollTop=current.offsetTop;
  if (current.offsetTop+current.offsetHeight > list.scrollTop+list.clientHeight) {
    list.scrollTop=current.offsetTop+current.offsetHeight-list.clientHeight;
  }
}

function choose(index) {
  if (!picker) return;
  const {input,key,start,matches} = picker;
  const query = token(input), item = matches[index];
  if (!item || query?.key !== key || query.start !== start) return close();
  const insert = "$" + item.name + (/\s/.test(input.value[input.selectionEnd] || "") ? "" : " ");
  if (input.maxLength > 0 && input.value.length - (input.selectionEnd-start) + insert.length > input.maxLength) {
    return message(label("tooLong"));
  }
  close();
  input.setRangeText(insert,start,input.selectionEnd,"end");
  inserting = input;
  try { input.dispatchEvent(new Event("input",{bubbles:true})); }
  finally { inserting = undefined; }
}

function message(text) {
  const {input,list}=picker;
  picker.matches=[];
  input.removeAttribute("aria-activedescendant");
  const hint=document.createElement("div");
  hint.setAttribute("role","status");
  hint.textContent=text;
  list.replaceChildren(hint);
  place();
}

function render() {
  const {input,key,start,list,skills} = picker;
  const query=token(input);
  if (query?.key !== key || query.start !== start) return close();
  if (!skills) return message(label("loading"));
  if (!skills.length) return message(label("empty"));
  const term=query.term;
  const items=skills.filter(item=>item.name.toLowerCase().includes(term) ||
    item.description?.toLowerCase().includes(term));
  if (!items.length) return close();
  items.sort((a,b)=>Number(b.name.toLowerCase().startsWith(term))-Number(a.name.toLowerCase().startsWith(term)));
  picker.index=0;
  picker.matches=items;
  list.replaceChildren(...items.map((item,index)=>{
    const option=document.createElement("button");
    option.type="button";
    option.tabIndex=-1;
    option.setAttribute("role","option");
    option.id="skill-option-"+index;
    const name=document.createElement("strong");
    name.textContent="$"+item.name;
    option.append(name);
    if(item.description){
      const description=document.createElement("span");
      description.textContent=item.description;
      option.append(description);
    }
    option.addEventListener("click",()=>choose(index));
    return option;
  }));
  place();
  if (picker) highlight();
}

async function start(input,query) {
  const list=document.createElement("div");
  list.id="skill-options";
  list.className="skill-options";
  list.setAttribute("role","listbox");
  list.setAttribute("aria-label",label("choose"));
  list.addEventListener("mousedown",event=>event.preventDefault());
  const abort=new AbortController(), {signal}=abort;
  const observer=new MutationObserver(()=>{
    if (picker?.input===input && token(input)?.key!==query.key) close();
  });
  const state={...query,input,list,abort,observer,matches:[],index:0,
    controls:input.getAttribute("aria-controls"),autocomplete:input.getAttribute("aria-autocomplete")};
  picker=state;
  observer.observe(input,{attributes:true,attributeFilter:["data-skill-target","disabled","readonly"]});
  input.setAttribute("aria-controls",list.id);
  input.setAttribute("aria-autocomplete","list");
  if (list.showPopover) list.popover="manual";
  (input.closest("dialog[open]") || document.body).append(list);
  list.showPopover?.();
  window.visualViewport?.addEventListener("resize",place,{signal});
  window.addEventListener("resize",place,{signal});
  window.addEventListener("scroll",event=>{if(list!==event.target)place();},{capture:true,signal});
  message(label("loading"));
  const [device,project,thread]=query.target;
  const params=new URLSearchParams();
  if (project) params.set("project",project);
  if (thread) params.set("thread",thread);
  try {
    const res=await fetch("/api/devices/"+encodeURIComponent(device)+"/skills?"+params,{cache:"no-store",credentials:"same-origin",redirect:"error",signal});
    if (!res.ok) throw Error();
    const {skills}=await res.json();
    if (picker!==state) return;
    state.skills=skills;
    render();
  } catch {
    if (picker===state) message(label("unavailable"));
  }
}

function update(input) {
  const query=token(input);
  if (!query) return close();
  if (picker?.input===input && picker.start===query.start && picker.key===query.key) return render();
  close();
  void start(input,query);
}

document.addEventListener("input",event=>{
  if (event.target !== inserting && !event.isComposing) update(event.target);
});
document.addEventListener("compositionend",event=>update(event.target));
document.addEventListener("pointerdown",event=>{
  if (picker && !picker.list.contains(event.target)) close();
},true);
document.addEventListener("focusout",event=>{
  if (picker?.input===event.target && !picker.list.contains(event.relatedTarget)) close();
});
document.addEventListener("keydown",event=>{
  if (!picker || picker.input!==event.target || event.isComposing || event.keyCode===229) return;
  const {key,matches,input}=picker;
  if (token(input)?.key!==key) return close();
  if (["ArrowLeft","ArrowRight","Home","End"].includes(event.key) || event.shiftKey) return close();
  if (!["ArrowUp","ArrowDown","Tab","Enter","Escape"].includes(event.key)) return;
  if (event.key==="Tab" && !matches.length) return close();
  event.preventDefault();
  event.stopImmediatePropagation();
  if (event.key==="Escape") return close();
  if (!matches.length) { if (event.key==="Enter") close(); return; }
  if (event.key==="Tab" || event.key==="Enter") return choose(picker.index);
  picker.index=(picker.index+(event.key==="ArrowDown"?1:-1)+matches.length)%matches.length;
  highlight();
},true);
