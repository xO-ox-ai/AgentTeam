import { requestID } from "./browser.js";
import { tr } from "./i18n.js";
export const roleFormat = "agentteam.role.v1";
export const teamFormat = "agentteam.team.v1";

export function roleDocument(profile) {
  return {format:roleFormat,role:profile.role,name:profile.name,prompt:profile.prompt};
}

const writer = {id:"writer",version:1,role:"writer",name:tr("collaboration-json.2aeda8629c"),prompt:tr("collaboration-json.99cd41c96e")};
export const teamExample = {
  format:teamFormat, name:tr("collaboration-json.cb374dd52b"), allow_additional_roles:false, failure_retries:1, task_timeout_minutes:30,
  members:[{profile:writer,count:1,execution_mode:"response"}],
  workflow:{tasks:[{id:"draft",title:tr("collaboration-json.155f2d1119"),role:"writer",dependencies:[],execution_mode:"response"}],gates:[]},
};
export const teamGuide = tr("collaboration-json.e7a01d4efd");

export function teamDocument(team) {
  const name = team.base_name || team.name.replace(/ · [^·]+ · \d{4}-\d\d-\d\dT[^ ]+$/, "");
  const result = {format:teamFormat,name,allow_additional_roles:!!team.allow_additional_roles,members:team.members.map(m => {
    const {id,version,role,name,prompt} = m.profile;
    return {...m,profile:{id,version,role,name,prompt}};
  }),failure_retries:team.failure_retries || 0,task_timeout_minutes:team.task_timeout_minutes || 0};
  if (team.workflow) {
    result.workflow = {tasks:team.workflow.tasks.map(t => {
      const {id,title,role,profile_id,execution_mode,dependencies,dependency_mode,gate_dependencies}=t;
      return {required_files:t.required_files,required_fields:t.required_fields,reviewers:t.reviewers,child_team:t.child_team,sign_mode:t.sign_mode,criteria:t.criteria || undefined,id,title,role,profile_id,execution_mode,dependencies:dependencies || [],dependency_mode,gate_dependencies};
    }),gates:team.workflow.gates || []};
  }
  return result;
}

// Rebuild the graph from reusable fields. Task and gate IDs and labels can
// contain case details too, so remap both ends of every edge.
export function teamFromRun(run, catalogs) {
  const taskIDs = new Map(run.tasks.map((task,i)=>[task.id,"step-"+(i+1)]));
  const gates = run.gates || [];
  const gateIDs = new Map(gates.map((gate,i)=>[gate.id,"gate-"+(i+1)]));
  const groups = new Map();
  const used = new Set();
  let serial = 0;
  function memberFor(task) {
    const ref = task.profile_id || task.role;
    const override = run.task_profiles?.[task.id];
    const profile = (override?.role===task.role && override) || run.role_profiles?.[ref] || catalogs[ref]?.versions.at(-1);
    if (!profile) throw new Error(tr("collaboration-json.44d043138b")+ref);
    const {id,version,role,name,prompt} = profile;
    const model = task.model_selection;
    const selection = model && {model:model.model,effort:model.effort,instanceId:model.instanceId};
    const mode = task.execution_mode || "";
    const key = JSON.stringify([id,version,role,name,prompt,mode,selection,task.assistant_cli || ""]);
    let member = groups.get(key);
    if (!member) {
      let profileID = id;
      while (used.has(profileID)) profileID = "team-role-"+(++serial);
      used.add(profileID);
      member = {assistant_cli:task.assistant_cli || undefined,profile:{id:profileID,version,role,name,prompt},execution_mode:mode,model_selection:selection,count:0};
      groups.set(key,member);
    }
    member.count++;
    return member;
  }
  memberFor({id:"",role:"coordinator",model_selection:run.model_selection});
  const tasks = run.tasks.map((task,i)=>{
    const {profile} = memberFor(task);
    return {required_files:task.required_files,required_fields:task.required_fields,reviewers:task.reviewers,child_team:task.child_team,sign_mode:task.sign_mode,criteria:task.criteria || undefined,id:taskIDs.get(task.id),title:profile.name+" · "+(i+1),role:profile.role,profile_id:profile.id,
      execution_mode:task.execution_mode,dependency_mode:task.dependency_mode,
      dependencies:(task.dependencies || []).map(id=>taskIDs.get(id)),
      gate_dependencies:(task.gate_dependencies || []).map(d=>({gate_id:gateIDs.get(d.gate_id),outcome:d.outcome}))};
  });
  const workflow = {tasks,gates:gates.map((g,i)=>({id:gateIDs.get(g.id),title:({loop:tr("collaboration-json.895e131740"),condition:tr("collaboration-json.ae62ebcdee"),decision:tr("collaboration-json.0f99a34905")})[g.kind]+" · "+(i+1),
    kind:g.kind,source_task_id:taskIDs.get(g.source_task_id),repair_task_id:taskIDs.get(g.repair_task_id),max_attempts:g.max_attempts}))};
  return {format:teamFormat,name:tr("collaboration-json.a7e85e4161"),members:[...groups.values()],workflow,
    allow_additional_roles:!!run.fixed_team?.allow_additional_roles,
    failure_retries:run.fixed_team?.failure_retries || 0,task_timeout_minutes:run.fixed_team?.task_timeout_minutes || 0};
}

export function parseDocument(text,format) {
  const fenced = text.trim().match(/^\x60{3}(?:json)?\s*\n([\s\S]*?)\n\x60{3}$/i);
  const doc = JSON.parse(fenced ? fenced[1] : text.replace(/^\uFEFF/,""));
  if (doc?.format!==format) throw new Error(tr("collaboration-json.4bf862f9d0")+format);
  return doc;
}

export function downloadDocument(doc) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(doc,null,2)+"\n"],{type:"application/json"}));
  const link = document.createElement("a");
  link.href = url;
  link.download = (doc.name.replace(/[\\/:*?"<>|]/g,"_").slice(0,100) || "agentteam")+".json";
  link.click();
  setTimeout(()=>URL.revokeObjectURL(url),1000);
}

// A fresh thread has one generation request. An uncertain send is observed
// through that original request ID and thread, never submitted a second time.
export async function startTeamGeneration(api,job,device,goal,isCurrent,context) {
  const text = tr("collaboration-json.62122ab8ad")+teamGuide+tr("collaboration-json.26d0ad8870")+JSON.stringify(teamExample)+tr("collaboration-json.1dc3cc6f5e")+JSON.stringify(context)+tr("collaboration-json.99bd53e6ef")+goal;
  job.device = device.id;
  job.message = requestID();
    const thread = await api("/api/threads",{method:"POST",body:{device_id:job.device,project_id:""}});
    job.thread = thread.id;
    if (!isCurrent()) return;
    await api("/api/threads/"+encodeURIComponent(job.device)+"/"+encodeURIComponent(job.thread)+"/messages",{method:"POST",body:{input:text,request_id:job.message}});
}

export async function generationResult(api,job) {
  let status,message;
    const thread = await api("/api/threads/"+encodeURIComponent(job.device)+"/"+encodeURIComponent(job.thread));
    const receipt = (thread.deliveries || []).find(r=>r.request_id===job.message);
    status=receipt?.status==="rejected" ? "rejected" : receipt?.turn_status;
    message=(thread.messages || []).findLast(m=>receipt?.turn_id && m.turn_id===receipt.turn_id && m.role==="assistant");
  if (["failed","interrupted","rejected","canceled","cancelled"].includes(status)) throw Object.assign(new Error(tr("collaboration-json.51166fc51d")+status),{terminal:true});
  return status==="completed" && message?.text ? message.text : null;
}
