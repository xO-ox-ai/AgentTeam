const {test}=require("node:test");
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
const vm=require("node:vm");

// Only inject the normal browser imports. Exercise the shipped implementations
// without a DOM, storage, or a live account.
function moduleExports(name, names, imports={}) {
  const code=fs.readFileSync(path.join(__dirname,"collaboration-"+name+".js"),"utf8")
    .replace(/^import .*;$/gm,"").replaceAll("export ","");
  return vm.runInNewContext(code+"\n({"+names.join(",")+"})", {
    language:"en",tr:key=>key,...imports,
  });
}
const tags=moduleExports("tags",["shortName","chooseMachine","scopeMachines","matchesTags"]);
const location=moduleExports("scope",["inScope","sameScope","seatScope","roomScope"]);
const review=moduleExports("review",["deliveryFor"]);
const {deskItems,matchesDesk}=moduleExports("desk",["deskItems","matchesDesk"],{...location,...review});

test("a station name preserves its host number on the narrow phone strip",()=>{
  assert.equal(tags.shortName("上海研发中心-构建终端-0198"),"上海…0198");
  assert.equal(tags.shortName("Studio PC"),"Studio PC");
  assert.equal(tags.shortName("worker-database-AB17"),"work…AB17");
  assert.equal(tags.shortName("电脑甲乙丙"),"电脑甲乙丙");
});

test("automatic routing intersects labels, excludes unavailable and protected devices and balances capacity",()=>{
  const devices=["a","b","c","d","e","f","g"].map(id=>({id,online:id!=="f"}));
  const pool=devices.map(d=>({device_id:d.id,capacity:d.id==="b"?4:2,manual_only:d.id==="d",
    tags:d.id==="c"?["preset.build"]:["preset.build","North"]}));
  const runs=[
    {status:"planning",device_id:"b",office:{messages:[{scope:{device_id:"a"}}]}},
    {tasks:[{device_id:"b",status:"running"},{device_id:"e",status:"unknown"}]},
    {visiting:true,tasks:[{device_id:"b",status:"unknown"}]},
  ];
  const all=tags.scopeMachines(devices,pool,runs,d=>d.id!=="g");
  const eligible=all.filter(d=>tags.matchesTags(d,["NORTH","preset.build"]));
  assert.equal(eligible.length,5);
  const ready=d=>d.online;
  assert.equal(tags.chooseMachine(eligible,ready).id,"b");
  const tied=eligible.map(d=>({...d,load:0}));
  assert.equal(tags.chooseMachine(tied,ready,()=>0).id,"a");
  assert.equal(tags.chooseMachine(tied,ready,()=>.99).id,"b");
  assert.equal(tags.chooseMachine(eligible.slice(2),ready),undefined);
  assert.equal(tags.chooseMachine([],ready),undefined);
});

test("a work scope matches both project and device and excludes contractors",()=>{
  const scope={device_id:"build",project_id:"release"};
  const room={device_id:"build",project_id:"other",office:{
    work_scopes:{writer:scope,guest:scope,elsewhere:{device_id:"test",project_id:"release"}},guests:{guest:true},
  }};
  for (const id of ["writer","coordinator"]) assert.ok(location.inScope(room,id,scope));
  for (const id of ["guest","elsewhere","tester"]) assert.equal(location.inScope(room,id,scope),false);
  assert.ok(location.inScope(room,"tester",undefined));
});

test("desk counts only personal deliveries, separates peer answers and uses the server clock",()=>{
  const room={title:"Monthly report",status:"completed",id:"team",office:{members:["writer"],
      server_time:"2026-03-07T09:00:00Z",messages:[
        {request_id:"first",sent_at:"2026-03-06T08:00:00Z",text:"Yesterday"},
        {request_id:"next",sent_at:"2026-03-07T08:00:00Z",text:"新报告",criteria:["List sources"]},
      ]},
    history:[{status:"completed",tasks:[{id:"old",status:"completed",result:"yesterday"}]}],
    tasks:[{id:"w",status:"completed",title:"Writer",result:"check the dates"},
      {id:"a",status:"completed",office_from:"w",result:"peer secret"}],
    deliverables:[{name:"April.csv",task_id:"w",download_url:"/file"},{name:"peer.txt",task_id:"a",download_url:"/peer"}],
  };
  const {shelf,inbox,brief}=deskItems([room,{...room,visiting:true},{...room,loan:{}},{title:"workflow"}]);
  assert.equal(brief.length,1);
  assert.equal(brief[0].delivered,1);
  assert.equal(brief[0].total,1);
  assert.equal(inbox.length,1);
  assert.equal(shelf.length,2);
  assert.equal(inbox[0].request,"next");
  assert.ok(matchesDesk(inbox[0],"Ａｐｒｉｌ dates 报告 sources"));
  assert.equal(matchesDesk(inbox[0],"peer"),false);
  room.office.messages[1].review={status:"accepted"};
  assert.equal(deskItems([room]).inbox.length,0);
});

test("hiring requests stay actionable when a matching profile works elsewhere",()=>{
  const room={id:"test",status:"completed",device_id:"a",role_profiles:{writer:{id:"writer"}},
    office:{members:["writer"],messages:[{scope:{device_id:"b"},suggestions:[{id:"writer",name:"Writer"}]}]}};
  assert.equal(deskItems([room]).inbox[0].action,"hire");
  room.office.work_scopes={writer:{device_id:"b"}};
  assert.equal(deskItems([room]).inbox[0].action,"hired");
});

test("uploads allow files and images within one shared total",()=>{
  const {validBatch,attachmentMarkup}=moduleExports("uploads",["validBatch","attachmentMarkup"]);
  const limit=8*1024*1024;
  assert.equal(validBatch([{size:limit-1},{size:1}]),true);
  assert.equal(validBatch([{size:limit},{size:1}]),false);
  assert.equal(validBatch(Array(5).fill({size:1})),false);
  assert.equal(validBatch([{size:0}]),false);
  const html=attachmentMarkup({attachments:[{name:"pic",mime:"image/png",id:"image"}]},"room",v=>v);
  assert.match(html,/loading="lazy"/);
  assert.match(html,/artifacts\/image\?download=1/);
});

const {tallyMeeting,meetingLabel,handoverOptions}=moduleExports("operations",["tallyMeeting","meetingLabel","handoverOptions"],location);
const {boardRows,boardMarkup,mergeBusy,officeReport}=moduleExports("board",["boardRows","boardMarkup","mergeBusy","officeReport"],review);

test("only one valid second-round vote per invitee counts",()=>{
  const message={meeting:{kind:"vote",participants:["a","b","c"]}};
  const response={office_response:true,status:"completed",profile_id:"a",office_choice:"yes"};
  const tasks=[
    {...response,office_response:false,office_choice:"no"},
    response,{...response,office_choice:"no"},{...response,profile_id:"non-member"},
    {...response,profile_id:"b",office_choice:"abstain"},
    {...response,profile_id:"c",status:"failed"},
    {...response,profile_id:"c",office_choice:"constructor"},
  ];
  assert.deepEqual({...tallyMeeting(message,{tasks})},{yes:1,no:0,abstain:1,unrecorded:1});
  assert.equal(tallyMeeting({meeting:{kind:"discuss"}},{tasks}),null);
  assert(!meetingLabel(message,{...response,office_choice:'"><script>'}).includes("<script>"));
  assert.equal(review.deliveryFor(message,{status:"completed",tasks:[{result:"Proposal",status:"completed"}]}),null);
});

test("the board excludes other offices, locks a queued poll and drops stale volunteers",()=>{
  const members=["coordinator","a","b"];
  const poll={request_id:"poll",meeting:{kind:"claim"},assignment:{card:"p",revision:1}};
  const cards=[{id:"p",revision:1,text:"Check release"}, {id:"q",owner:"departed",text:"Review log"}];
  const room={id:"own",office:{members,cards,messages:[{request_id:"work",text:"In progress"},poll]},status:"running"};
  const rows=()=>boardRows([room,{...room,visiting:true},{...room,loan:{}},{id:"flow"}]);
  assert.equal(rows().length,3);
  assert.equal(rows().find(r=>r.cardID==="q").lane,"stuck");
  assert.equal(rows().find(r=>r.cardID==="p").collecting,true);
  room.history=[{status:"completed",tasks:[]}];
  room.tasks=[{profile_id:"a",office_choice:"volunteer",status:"completed"},
    {profile_id:"gone",office_choice:"volunteer",status:"completed"}];
  room.status="unknown";
  assert.equal(rows().find(r=>r.cardID==="p").collecting,true);
  room.status="completed";
  const ready=rows().find(r=>r.cardID==="p");
  assert.equal(ready.lane,"todo");
  assert.equal(ready.volunteers.length,1);
  cards[0].revision++;
  assert.equal(rows().find(r=>r.cardID==="p").volunteers.length,0);
  const html=boardMarkup([{title:"Release",lane:"review",text:"Draft",who:"Writer"}],String,new Map(),"",20,false);
  assert.match(html,/data-stage="review" class="selected"/);
});

test("a settled job can be handed off once even after dismissal, never while uncertain",()=>{
  const m={request_id:"x",text:"Audit"};
  const task={profile_id:"departed",id:"job",status:"failed"};
  const room={office:{members:["coordinator","a"],messages:[m]},status:"unknown",tasks:[task]};
  assert.equal(handoverOptions(room,"departed").length,0);
  room.status="failed";
  assert.equal(handoverOptions(room,"departed").length,1);
  assert.equal(boardRows([room])[0].transfer.length,1);
  room.history=[{status:"failed",tasks:[task]}];
  room.tasks=[];
  room.status="running";
  room.office.messages.push({request_id:"y",assignment:{from:"departed",to:"a",source:"x"}});
  assert.equal(handoverOptions(room,"departed").length,0);
  assert.equal(boardRows([room]).find(r=>r.request==="x").lane,"done");
  room.office.messages[1].canceled=true;
  assert.equal(handoverOptions(room,"departed").length,1);
});

test("the report measures overlapping PC activity once and distinguishes missing tokens from zero",()=>{
  assert.equal(mergeBusy([[10,25],[2,12],[4,5],[31,32]]),24);
  const at=n=>new Date(Date.UTC(2026,5,10,0,0,n)).toISOString();
  const meter={start:at(2),end:at(10),tokens:34,member:"a",device:"pc"};
  const m={sent_at:at(1),finished_at:at(15),meters:[meter,{...meter,start:at(8),end:at(13),tokens:undefined},
    {...meter,start:at(15),end:at(20),uncertain:true,tokens:undefined}],criteria:["Check"]};
  const accepted={...m,request_id:"b",meters:[],review:{status:"accepted"},rework_revision:0};
  const returned={...m,request_id:"a",review:{status:"returned",next_id:"b"}};
  accepted.mentions=["a"];
  const phase={status:"completed",tasks:[{profile_id:"a",result:"done",status:"completed"}]};
  const room={...phase,id:"x",title:"Work",office:{messages:[returned,accepted,{...m,meters:[],meeting:{kind:"vote"}},{...m,meters:[]}]},
    history:[phase,phase,phase]};
  const report=officeReport([room,{...room,visiting:true},{...room,loan:{}}],1,Date.parse(at(60)));
  assert.equal(report.dispatches,3);
  assert.equal(report.devices[0].ms,11000);
  assert.equal(report.delivered,3);
  assert.equal(report.mean,14000);
  assert.equal(report.measured,1);
  assert.equal(report.tokens,34);
  assert.equal(report.returned,1);
  assert.equal(report.accepted,1);
  assert.equal(report.waiting,1);
  assert.equal(report.rounds,1);
  assert.equal(report.meetings,1);
  assert.equal(report.staff[0].back,1);
  assert.equal(officeReport([room],1,Date.parse(at(90000))).delivered,0);
});

test("desk reminders follow new decisions and deliveries, independently of meetings",()=>{
  const saved=new Map();
  const localStorage={getItem:k=>saved.get(k),setItem:(k,v)=>saved.set(k,v)};
  const {deskNotices}=moduleExports("desk",["deskNotices"],{...location,...review,localStorage});
  const state=deskNotices();
  const decision={room:"a",request:"one",member:"writer",action:"approval",text:"Sensitive text"};
  const view={brief:[{room:"a"},{room:"b"}],inbox:[],shelf:[]};
  assert.equal(state.check(view),"");
  view.inbox=[decision];
  assert.equal(state.check(view),"inbox");
  state.check(view,true);
  assert.equal(state.check(view),"");
  view.inbox=[{...decision,request:"two"}];
  assert.equal(state.check(view),"inbox","replacing one decision must light the dot again");
  state.check(view,true);
  view.shelf=[{room:"b",request:"three",at:3,title:"Private title"}];
  assert.equal(state.check(view),"shelf");
  state.check(view,true);
  assert.equal(deskNotices().check(view),"","an already opened snapshot survives a reload");
  assert.doesNotMatch(JSON.stringify([...saved]),/Sensitive text|Private title/);
  view.shelf=[{room:"c",request:"other-account",at:4}];
  assert.equal(state.check(view),"");
  view.inbox=[];
  view.shelf=[];
  assert.equal(state.check(view),"");
});

test("the archive shortcut ignores late responses for another project and visitors",async()=>{
  const saved=new Map();
  const localStorage={getItem:k=>saved.get(k),setItem:(k,v)=>saved.set(k,v)};
  const {libraryActivity}=moduleExports("operations",["libraryActivity"],{...location,localStorage});
  const room={id:"room",device_id:"pc",office:{messages:[]}};
  const here=location.roomScope(room),there={device_id:"pc",project_id:"other"};
  const pending=[];
  const load=()=>new Promise(resolve=>pending.push(resolve));
  let unread, clock=1;
  const options={load,display:value=>{unread=value;},now:()=>clock};
  const state=libraryActivity(options);
  state.sync(room,here,true);
  state.sync(room,here,true);
  assert.equal(pending.length,1);
  state.sync(room,there,true);
  pending.shift()({folder:"first",latest_ms:99});
  await new Promise(setImmediate);
  assert.equal(unread,false,"previous project's response is ignored");
  pending.shift()({folder:"second",latest_ms:80});
  await new Promise(setImmediate);
  assert.equal(unread,true);
  state.readLibrary(room,there,{folder:"second",latest_ms:80,text:"Secret document"});
  assert.equal(unread,false);
  clock+=46000;
  state.sync(room,there,true);
  pending.shift()({folder:"second",latest_ms:81});
  await new Promise(setImmediate);
  assert.equal(unread,true);
  state.sync({...room,visiting:true},there,true);
  assert.equal(unread,false);
  assert.equal(pending.length,0);
  state.reset();
  libraryActivity(options).sync(room,here,false);
  assert.equal(unread,false);
  assert.doesNotMatch(JSON.stringify([...saved]),/Secret document/);
});

test("an unavailable read marker store still lets the desk be cleared during this session",()=>{
  const localStorage={getItem:()=>JSON.stringify({latest:1,inbox:[]}),setItem:()=>{throw Error("quota");}};
  const {deskNotices}=moduleExports("desk",["deskNotices"],{localStorage});
  const state=deskNotices(),view={brief:[{room:"a"}],inbox:[],shelf:[{room:"a",at:5}]};
  assert.equal(state.check(view),"shelf");
  state.check(view,true);
  assert.equal(state.check(view),"");
  view.shelf[0].at=6;
  assert.equal(state.check(view),"shelf");
  state.clear();
  view.shelf[0].at=5;
  assert.equal(state.check(view),"shelf");
});

test("only the unread sidebar desk animates papers and reduced motion keeps a static pile",()=>{
  const {officeDeskButton}=moduleExports("desk",["officeDeskButton"]);
  assert.match(officeDeskButton,/class="desk-pile"/);
  assert.match(officeDeskButton,/<b hidden aria-hidden="true">/);
  const shell=fs.readFileSync(path.join(__dirname,"collaboration.js"),"utf8");
  assert.doesNotMatch(shell,/deskButton|data-boss-desk|data-office-desk/);
  const css=fs.readFileSync(path.join(__dirname,"collaboration-office.css"),"utf8");
  assert.match(css,/@media \(prefers-reduced-motion: no-preference\)\s*\{\s*\[data-office-desk\]\[data-unread\] \.desk-sheet/);
});

test("the sidebar has the boss desk and archive, the composer keeps meetings and inline mentions",()=>{
  const office=fs.readFileSync(path.join(__dirname,"collaboration-office.js"),"utf8");
  const tools=office.slice(office.indexOf('class="office-room-tools"'),office.indexOf('</aside>'));
  const toolbar=office.slice(office.indexOf('class="office-context-bar"'),office.indexOf('class="office-route"'));
  assert.match(tools,/officeDeskButton/);
  assert.match(tools,/data-library/);
  assert.doesNotMatch(tools,/data-meet/);
  assert.match(toolbar,/data-meet/);
  assert.doesNotMatch(toolbar,/data-library|data-unread|data-at\b|data-everyone/);
  assert.match(office,/aria-autocomplete="list" aria-controls="office-mentions"/);
  assert.match(office,/suggestions\.unshift\("\*"\)/);
});
test("new desk and office commands have both English and Simplified Chinese labels",()=>{
  const locales=["en","zh-CN"].map(k=>JSON.parse(fs.readFileSync(path.join(__dirname,"../internal/l10n",k+".json"),"utf8")));
  for(const catalog of locales) {
    const keys=Object.keys(catalog).filter(k=>/^(ops\.|error\.ops\.)/.test(k));
    for (const k of keys) for(const target of locales) assert.ok(target[k],k);
    for(const name of ["board","operations","desk","office"]) {
      const src=fs.readFileSync(path.join(__dirname,"collaboration-"+name+".js"),"utf8");
      const prefix=name==="desk"?"desk.":name==="office"?"office.":"ops.";
      for (const [,fn,k] of src.matchAll(/\b(tr|t|ops)\("([\w.]+)"\)/g)){
        const key=(fn==="tr"?"":fn==="ops"?"ops.":prefix)+k;
        assert.ok(catalog[key],key);
      }
    }
  }
});
