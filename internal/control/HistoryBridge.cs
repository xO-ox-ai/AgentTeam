using System;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;
using System.Collections.Generic;
using System.Collections;
using System.Security.Cryptography;
using System.Threading.Tasks;
using System.Web.Script.Serialization;

// Runs only as the existing executor's child; no installed agent or listener.
public static class AgentTeamSocketBridge {
 const int Max = 64 * 1024 * 1024;
 static readonly object gate = new object();
 static readonly Dictionary<string,Dictionary<string,object>> reads = new Dictionary<string,Dictionary<string,object>>();
 static JavaScriptSerializer Json() { return new JavaScriptSerializer { MaxJsonLength=Max, RecursionLimit=256 }; }
 static string Str(object x) { return x==null ? "" : Convert.ToString(x,System.Globalization.CultureInfo.InvariantCulture); }
 static object Get(Dictionary<string,object> d,string k) { object v;return d.TryGetValue(k,out v)?v:null; }
 static Dictionary<string,object> Dict(object o) { return o as Dictionary<string,object>; }
 static Dictionary<string,object> Pick(Dictionary<string,object> d,params string[] keys) {var r=new Dictionary<string,object>();foreach(var k in keys)if(d.ContainsKey(k))r[k]=d[k];return r;}
 public static string Clean(string value) {
  var text=value.Trim();
  if(text.StartsWith("# Files mentioned by the user:",StringComparison.Ordinal)) {
   var at=text.IndexOf("## My request:",StringComparison.Ordinal);
   var prefix=at>=0?text.Substring(0,at):text;
   var names=new List<string>();
   foreach(Match m in Regex.Matches(prefix,@"(?m)^## ([^\r\n:]+):"))names.Add(m.Groups[1].Value);
   text=at>=0?text.Substring(at+"## My request:".Length).Trim():"";
   if(names.Count>0)text+=(text.Length>0?"\n\n":"")+"附件："+String.Join("、",names.ToArray());
  }
  if(text.StartsWith("<send_user_message_question_reply>",StringComparison.Ordinal)) {
   try {var a=Json().DeserializeObject(Regex.Replace(text,@"</?send_user_message_question_reply>","")) as object[];var parts=new List<string>();foreach(var x in a){var d=Dict(x);if(d!=null)parts.Add(Str(Get(d,"answer")));}return String.Join("\n",parts.ToArray()).Trim();}catch{return text;}
  }
  string[] hidden={"<environment_context>","<permissions instructions>","<skills_instructions>","<app-context>","<collaboration_mode>","<multi_agent_role>","<multi_agent_mode>","<turn_aborted>","# AGENTS.md instructions"};
  foreach(var tag in hidden)if(text.StartsWith(tag,StringComparison.Ordinal))return "";
  return text;
 }
 static string Hash(string text) {using(var sha=SHA256.Create())return BitConverter.ToString(sha.ComputeHash(Encoding.UTF8.GetBytes(text))).Replace("-","").ToLowerInvariant();}
 static object[] Content(Dictionary<string,object> item) {
  var result=new List<object>();var chunks=new List<string>();var images=new List<object>();var content=Get(item,"content") as object[];
  if(content!=null)foreach(var value in content){var c=Dict(value);if(c==null)continue;var type=Str(Get(c,"type"));if(type=="text")chunks.Add(Str(Get(c,"text")));
   else if((type=="image" || type=="localImage") && images.Count<4){var url=Str(Get(c,"url"));var filePath=Str(Get(c,"path"));images.Add(new Dictionary<string,object>{{"type","image"},{"agentteamFilePath",filePath},{"agentteamImageId",url.StartsWith("data:image/",StringComparison.Ordinal)?Hash(url):""},{"agentteamImageName","PC 图片"}});}}
  var original=String.Join("\n",chunks.ToArray());
  if(original.TrimStart().StartsWith("# Files mentioned by the user:",StringComparison.Ordinal)) {
   var prefix=original.Split(new string[]{"## My request:"},StringSplitOptions.None)[0];
   foreach(Match m in Regex.Matches(prefix,@"(?m)^## ([^\r\n:]+): ([^\r\n]+)")) {
    if(images.Count>=8)break;
    images.Add(new Dictionary<string,object>{{"type","file"},{"agentteamFilePath",m.Groups[2].Value},{"agentteamImageName",m.Groups[1].Value}});
   }
  }
  if(original.Contains("AgentTeam 文件附件（目标电脑上的本地文件，按用户请求作为参考资料读取）")) {
   foreach(Match m in Regex.Matches(original,@"(?m)^- ([^\r\n]+?) · ([^\r\n]+)")) {
    if(images.Count>=8)break;
    images.Add(new Dictionary<string,object>{{"type","file"},{"agentteamFilePath",m.Groups[2].Value},{"agentteamImageName",m.Groups[1].Value}});
   }
  }
  var text=Clean(original);if(text.Length>0)result.Add(new Dictionary<string,object>{{"type","text"},{"text",text}});result.AddRange(images);return result.ToArray();
 }
 // Keep paths and change types for downloads without sending patch contents.
 static object[] Changes(Dictionary<string,object> item) {
  var result=new List<object>();
  foreach(var entry in Get(item,"changes") as object[] ?? new object[0]) {
   var change=Dict(entry);if(change==null)continue;
   var kind=Dict(Get(change,"kind"));if(kind==null)continue;
   result.Add(new Dictionary<string,object>{{"path",Get(change,"path")},{"kind",Pick(kind,"type")}});
  }
  return result.ToArray();
 }
 public static string Transform(string json,bool outgoing) {
  Dictionary<string,object> msg;try{msg=Dict(Json().DeserializeObject(json));}catch{return json;}if(msg==null)return json;
  var id=Str(Get(msg,"id"));
  if(outgoing) {
   var method=Str(Get(msg,"method"));var p=Dict(Get(msg,"params"));
   if(method=="thread/read" && p!=null && p.ContainsKey("agentteamKnown")) {
    var known=Dict(p["agentteamKnown"]) ?? new Dictionary<string,object>();p.Remove("agentteamKnown");
    lock(gate){reads[id]=known;}return Json().Serialize(msg);
   }
   if(method=="thread/resume")lock(gate){reads[id]=new Dictionary<string,object>();}
   return json;
  }
  var eventMethod=Str(Get(msg,"method"));
  if(eventMethod=="item/commandExecution/outputDelta" || eventMethod=="item/commandExecution/terminalInteraction" || eventMethod.StartsWith("item/reasoning/",StringComparison.Ordinal))return null;
  if(eventMethod=="turn/started" || eventMethod=="turn/completed") {
   var ep=Dict(Get(msg,"params"));var turn=ep==null?null:Dict(Get(ep,"turn"));
   if(turn!=null){turn.Remove("items");return Json().Serialize(msg);}
  }
  if(eventMethod=="item/completed" || eventMethod=="item/started") {
   var ep=Dict(Get(msg,"params"));var item=ep==null?null:Dict(Get(ep,"item"));
   if(item!=null && Str(Get(item,"type"))=="userMessage") {
    var content=Content(item);if(content.Length==0)return null;item["content"]=content;return Json().Serialize(msg);
   }
   if(item!=null && Str(Get(item,"type"))=="fileChange") {
    if(eventMethod!="item/completed" || Str(Get(item,"status"))!="completed")return null;
    var changed=Pick(item,"id","type","status");changed["changes"]=Changes(item);ep["item"]=changed;return Json().Serialize(msg);
   }
   if(item!=null && Str(Get(item,"type"))!="commandExecution" && Str(Get(item,"type"))!="agentMessage")return null;
   if(item!=null && Str(Get(item,"type"))=="commandExecution") {
    item.Remove("aggregatedOutput");var command=Str(Get(item,"command"));if(command.Length>400)item["command"]=command.Substring(0,400)+"…";return Json().Serialize(msg);
   }
  }
  Dictionary<string,object> before;lock(gate){if(!reads.TryGetValue(id,out before))return json;reads.Remove(id);}
  var result=Dict(Get(msg,"result"));var thread=result==null?null:Dict(Get(result,"thread"));
  if(thread==null)return json;
  var output=Pick(thread,"id","name","preview","cwd","updatedAt","createdAt","status");
  var keys=new List<string>();var turns=new List<object>();
  var all=Get(thread,"turns") as object[];
  if(all!=null)foreach(var obj in all) {
   var turn=Dict(obj);if(turn==null)continue;var changed=new List<object>();var items=Get(turn,"items") as object[];
   if(items!=null)foreach(var raw in items) {
    var item=Dict(raw);if(item==null)continue;var type=Str(Get(item,"type"));string text="";
    if(type=="userMessage") {
     text=Json().Serialize(Content(item));
    } else if(type=="agentMessage") { text=Str(Get(item,"text")); }
    else if(type=="commandExecution") {text=Str(Get(item,"command"));if(text.Length>400)text=text.Substring(0,400)+"…";}
    else if(type=="fileChange" && Str(Get(item,"status"))=="completed"){text=Json().Serialize(Changes(item));}
    else continue;
    if(text.Trim().Length==0 || type=="userMessage" && text=="[]")continue;
    var normalized=Pick(item,"id","type","startedAtMs","completedAtMs");
    if(type=="fileChange"){normalized["status"]="completed";normalized["changes"]=Json().DeserializeObject(text);}
    else if(type=="userMessage")normalized["content"]=Json().DeserializeObject(text);
    else normalized[type=="commandExecution"?"command":"text"]=text;
    var key=Str(Get(turn,"id"))+"/"+Str(Get(item,"id"));
    // The PC generates and returns the digest; Go stores it unchanged.
    var hash=Hash(Json().Serialize(normalized)+"|"+Str(Get(turn,"status"))+"|"+Str(Get(turn,"completedAt")));
    keys.Add(key);object prior;
    if(before.TryGetValue(key,out prior) && Str(prior)==hash)continue;
    normalized["agentteamHash"]=hash;changed.Add(normalized);
   }
   if(changed.Count>0){var entry=Pick(turn,"id","status","startedAt","completedAt");entry["items"]=changed;turns.Add(entry);}
  }
  output["turns"]=turns;output["agentteamDelta"]=true;output["agentteamKeys"]=keys;result["thread"]=output;
  return Json().Serialize(msg);
 }
 static byte[] ReadExact(Stream s,int n) {var b=new byte[n];int o=0;while(o<n){int k=s.Read(b,o,n-o);if(k==0)throw new EndOfStreamException();o+=k;}return b;}
 static void Header(Stream input,Stream output) {
  var data=new MemoryStream();int match=0;byte[] end={13,10,13,10};
  while(data.Length<32768){int c=input.ReadByte();if(c<0)throw new EndOfStreamException();data.WriteByte((byte)c);match=c==end[match]?match+1:(c==13?1:0);if(match==4){data.WriteTo(output);output.Flush();return;}}
  throw new IOException("HTTP_HEADER_LIMIT");
 }
 static void Frame(Stream output,int opcode,byte[] data,bool mask) {
  var h=new MemoryStream();h.WriteByte((byte)(128|opcode));byte bit=(byte)(mask?128:0);
  if(data.Length<126)h.WriteByte((byte)(bit|data.Length));
  else if(data.Length<=65535){h.WriteByte((byte)(bit|126));h.WriteByte((byte)(data.Length>>8));h.WriteByte((byte)data.Length);}
  else{h.WriteByte((byte)(bit|127));for(int i=7;i>=0;i--)h.WriteByte((byte)((ulong)data.Length>>(i*8)));}
  if(mask){byte[] key=new byte[4];using(var rng=RandomNumberGenerator.Create())rng.GetBytes(key);h.Write(key,0,4);for(int i=0;i<data.Length;i++)data[i]^=key[i%4];}
  h.WriteTo(output);output.Write(data,0,data.Length);output.Flush();
 }
 static void Pump(Stream input,Stream output,bool outgoing) {
  Header(input,output);MemoryStream message=null;int messageOp=0;
  while(true){var header=ReadExact(input,2);bool fin=(header[0]&128)!=0,masked=(header[1]&128)!=0;int op=header[0]&15;ulong n=(ulong)(header[1]&127);
   if((header[0]&112)!=0)throw new IOException("WEBSOCKET_EXTENSION_UNSUPPORTED");
   if(n==126){var b=ReadExact(input,2);n=(ulong)(b[0]*256+b[1]);}else if(n==127){var b=ReadExact(input,8);n=0;foreach(var x in b)n=(n<<8)|x;}
   if(n>Max)throw new IOException("WEBSOCKET_MESSAGE_LIMIT");var mask=masked?ReadExact(input,4):null;var bytes=ReadExact(input,(int)n);
   if(masked)for(int i=0;i<bytes.Length;i++)bytes[i]^=mask[i%4];
   if(op>=8){Frame(output,op,bytes,outgoing);if(op==8)return;continue;}
   if(op!=0){if(message!=null)throw new IOException("WEBSOCKET_FRAGMENT_ORDER");message=new MemoryStream();messageOp=op;}
   if(message==null || message.Length+bytes.Length>Max)throw new IOException("WEBSOCKET_FRAGMENT_LIMIT");message.Write(bytes,0,bytes.Length);
   if(fin){var data=message.ToArray();message.Dispose();message=null;if(messageOp==1){var text=Transform(Encoding.UTF8.GetString(data),outgoing);if(text==null)continue;data=Encoding.UTF8.GetBytes(text);}Frame(output,messageOp,data,outgoing);}
  }
 }
 public static void Run(Stream stream) {
  var send=Task.Run(()=>Pump(Console.OpenStandardInput(),stream,true));
  var receive=Task.Run(()=>Pump(stream,Console.OpenStandardOutput(),false));
  var ended=Task.WaitAny(send,receive);if(ended==0)send.GetAwaiter().GetResult();else receive.GetAwaiter().GetResult();
 }
}
