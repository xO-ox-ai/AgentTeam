import { tr } from "./i18n.js";

const pcMessageTime = message => [message.created_at,message.updated_at].find(value=>value && new Date(value).getFullYear()>2000);

// Protocol adapters expose capabilities and observed health to the common UI.
export function createClientAdapters({api, mergeThreadDelta, codex:codexOperations={}}) {
 const codex = {
  ...codexOperations, name:"Codex", messageTime:(t,m)=>m.historical?pcMessageTime(m):undefined, clientManaged:false, canDeleteThread:true,
  canUse:device=>!!device?.online,
  projects:(device)=>device?.projects || [],
  async readThread(t,{base,cached}) {
   let data=await api(base+(cached?.revision?`&since=${cached.revision}`:""));
   if(data.delta && data.base_revision!==cached?.revision)data=await api(base);
   return mergeThreadDelta(cached,data);
  },
  interrupt:(t,turn)=>api(`/api/threads/${t.device_id}/${t.id}/interrupt`,{method:"POST",body:{turn_id:turn}}),
  respondApproval:(t,entry,body)=>api(`/api/approvals/${entry.id}`,{method:"POST",body}),
  health(device) {
   const h=device?.health || {};
   return {state:h.state || "not_connected",runtime:({running:"ready",unresponsive:"degraded",stopped:"offline",not_started:"not_started",not_connected:"unavailable"})[h.app_state] || "unknown"};
  },
 };
 const unsupported = {
  name:tr("clients.477581b84e"), clientManaged:false, canDeleteThread:false,
  canUse:()=>false, projects:()=>[], health:()=>({state:"not_connected",runtime:"unsupported"}),
  readThread:async()=>{throw new Error(tr("clients.9ac49053c1"));},
  interrupt:async()=>{throw new Error(tr("clients.9ac49053c1"));},
 };
 for(const operation of ["sendMessage","startThread","syncThreads","renderApprovals","respondApproval"])unsupported[operation]=async()=>{throw new Error(tr("clients.9ac49053c1"));};
 const adapters=new Map([["codex",codex]]);
 return {
  register(kind,adapter){if(!kind || adapters.has(kind))throw new Error(tr("clients.29de89ce5d"));adapters.set(kind,adapter);},
  forClient(value){return adapters.get(value?.kind || "codex") || unsupported;},
 };
}

export function clientConnectionStages(adapter,device) {
 const health=adapter.health(device),h=device?.health || {};
 const transportOK=health.state==="online" || h.stage==="app_server" && device?.online;
 const transport=transportOK?tr("app.5be0323e8a"):({degraded:tr("clients.8f297129f1"),offline:tr("clients.1f0ac6953e"),disconnected:tr("clients.1f0ac6953e"),registering:tr("clients.a898478be1"),not_connected:tr("clients.93ae902da0")})[health.state] || tr("clients.a8b0bd9c65");
 const runtime=({ready:tr("clients.4d99c976be"),connected:tr("clients.c6ebfa0456"),degraded:tr("clients.8f297129f1"),offline:tr("clients.dd69b0aea5"),not_started:tr("clients.93ae902da0"),unavailable:tr("clients.e0139ac6a2"),unsupported:tr("clients.c94acb3a65"),unknown:tr("clients.d80109d7de")})[health.runtime];
 return [[tr("clients.d2d98dbf5d"),transport,!!transportOK],[tr("clients.948cad80ce"),runtime,["ready","connected"].includes(health.runtime)]];
}
