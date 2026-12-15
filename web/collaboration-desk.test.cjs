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
const location=moduleExports("scope",["inScope","sameScope","seatScope"]);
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
