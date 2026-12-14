<script setup lang="ts">
import {ref,computed,onMounted,watch} from 'vue'
import {ChevronRight,Terminal,Network} from 'lucide-vue-next'
import {ElButton,ElDialog,ElInput,ElTable,ElTableColumn,ElMessage,ElMessageBox,ElSelect,ElOption} from 'element-plus'
import {Settings,RefreshCw,Search,Store,Power,Copy,KeyRound,Monitor,Play,Square,Activity} from 'lucide-vue-next'
const api=(window as any).go.main.App
const status=ref<any>({}), rows=ref<any[]>([]), selected=ref<any[]>([]), query=ref(''), filter=ref(''), platform=ref('')
const dialog=ref(false), busy=ref(false), pending=ref(new Set<string>()), error=ref(''), logs=ref<string[]>([]), history=ref(false)
const auth=ref({Company:'',Username:'',Password:'',Client:''})
const tag=ref('')
const platforms=computed(()=>[...new Set<string>(rows.value.map(r=>r.Platform).filter(Boolean))])
const tags=computed(()=>[
 {value:'any',label:'有标签'}, {value:'none',label:'无标签'},
 ...[...new Set<string>(rows.value.flatMap(r=>r.Tags))].sort().map(label=>({value:'#'+label,label}))
])
const results=computed(()=>{
 const keyword=query.value.trim().toLowerCase()
 const platforms=new Map<string,number>(), tags=new Map<string,number>(), states=new Map<string,number>()
 function count(group:Map<string,number>,key:string){
  group.set(key,(group.get(key)??0)+1)
 }
 const matches=rows.value.filter(r=>{
  if(keyword&&![r.Name,r.ID,r.browserIp,r.store_username].join(' ').toLowerCase().includes(keyword))return false
  const platformMatch=!platform.value||r.Platform===platform.value
  const stateMatch=!filter.value||r.State===filter.value
  const tagGroup=r.Tags.length?'any':'none'
  const tagMatch=!tag.value||tag.value===tagGroup||(tag.value.startsWith('#')&&r.Tags.includes(tag.value.slice(1)))
  // 每组数量只受搜索词和另外两组筛选影响。
  if(tagMatch&&stateMatch)count(platforms,r.Platform)
  if(platformMatch&&tagMatch)count(states,r.State)
  if(platformMatch&&stateMatch){
   count(tags,tagGroup)
   for(const t of r.Tags)count(tags,'#'+t)
  }
  return platformMatch&&tagMatch&&stateMatch
 }).sort((a,b)=>a.Name.localeCompare(b.Name,'zh'))
 return {matches,platforms,tags,states}
})
const filtered=computed(()=>results.value.matches)
const group=ref('ziniao'), entries=ref<any[]>([]), expanded=ref(0), detail=ref<any>({})
const tabs=[{id:'ziniao',label:'紫鸟请求',icon:Terminal},{id:'cdp',label:'CDP 请求',icon:Network},{id:'events',label:'操作记录',icon:Activity}]
watch([history,group],([open,key],_,cleanup)=>{
 entries.value=[];expanded.value=0
 if(!open||key==='events')return
 let active=true,timer:number
 const update=async()=>{
  try{
   const rows=await api.Requests(key)
   if(!active)return
   const id=expanded.value
   const pending=entries.value.find(r=>r.ID===id)?.Pending
   entries.value=rows
   if(pending && rows.find(r=>r.ID===id)?.Pending===false)await loadDetail(id)
  }catch(e){if(active)ElMessage.error(String(e))}
  finally{if(active)timer=window.setTimeout(update,1000)}
 }
 cleanup(()=>{active=false;clearTimeout(timer)})
 update()
})
async function loadDetail(id:number){
 const data=await api.RequestBody(id)
 if(expanded.value===id)detail.value=data
}
function expand(id:number){
 expanded.value=expanded.value===id?0:id
 detail.value={}
 if(expanded.value)loadDetail(id).catch(e=>ElMessage.error(String(e)))
}
async function copyText(value:string){
 try{await (window as any).runtime.ClipboardSetText(value);ElMessage.success('已复制')}
 catch(e){ElMessage.error(String(e))}
}
function record(msg:string){logs.value=[new Date().toLocaleTimeString()+'  '+msg,...logs.value.slice(0,99)]}
async function poll(){status.value=await api.Status();rows.value=await api.Rows()}
function settings(){auth.value={Company:status.value.company,Username:status.value.username,Password:'',Client:status.value.client};dialog.value=true}
async function refresh(start=false){
 busy.value=true;error.value=''
 try{
 if(start)await api.Start()
 await poll()
 if(!status.value.username){settings();return}
 if(status.value.online){await api.Refresh();await poll();record(await api.Summary())}
 }catch(e){error.value=String(e);record(String(e))}finally{busy.value=false}
}
async function save(){
 try{await api.Save(auth.value);dialog.value=false;await refresh()}catch(e){ElMessage.error(String(e))}
}
const exiting=ref(false)
async function exitClient(){
 try{await ElMessageBox.confirm('将关闭紫鸟客户端和全部店铺窗口，正在执行的自动化任务也会中断。请先保存工作。','退出紫鸟浏览器？',{type:'warning',confirmButtonText:'退出紫鸟',cancelButtonText:'取消',confirmButtonClass:'el-button--danger',autofocus:false})}catch{return}
 if(busy.value||pending.value.size)return
 exiting.value=true
 busy.value=true
 error.value=''
 try{
  await api.ExitZiniao()
  selected.value=[]
  record('紫鸟已退出')
  ElMessage.success('紫鸟已退出')
 }catch(e){error.value=String(e);record(String(e))}
 finally{exiting.value=false;busy.value=false;await poll()}
}
async function act(list:any[],op:string){
 if(exiting.value||!status.value.online)return
 if(op=='close')try{await ElMessageBox.confirm('将退出 '+list.length+' 个店铺的整个浏览器，包括其中的所有窗口和标签页。请先保存工作。','关闭店铺浏览器',{confirmButtonText:'关闭浏览器',cancelButtonText:'取消'})}catch{return}
 for(const r of list){
 if(pending.value.has(r.ID))continue
 pending.value.add(r.ID)
 try{await api.Action(r.ID,op);record(r.Name+' · '+({open:'打开',close:'关闭浏览器',focus:'切换'} as any)[op])}
 catch(e){record(r.Name+' · '+String(e));ElMessage.error(String(e))}
 finally{pending.value.delete(r.ID);await poll()}
 }
}
onMounted(async()=>{await refresh();let polling=false;setInterval(async()=>{if(!polling&&!busy.value){polling=true;try{await poll()}finally{polling=false}}},5000)})
</script>
<template>
<header><b><Store/>紫鸟店铺管理器</b><span class="service" :class="{ok:status.online}">{{status.online?'服务在线':'服务离线'}} · 16851</span><div/>
<el-button v-if="!status.online" type="primary" :loading="busy" @click="refresh(true)"><Power/>启动紫鸟</el-button>
<el-button v-else plain type="danger" :loading="exiting" :disabled="busy||pending.size>0" @click="exitClient"><Power/>退出紫鸟</el-button>
<el-button title="运行记录" @click="history=true"><Activity/>运行记录</el-button>
<el-button title="账号设置" @click="settings"><Settings/>设置</el-button></header>
<main>
<section><h2>店铺列表</h2><span class="totals">共 {{rows.length}} 家　·　已打开 {{rows.filter(r=>r.debuggingPort).length}} 家</span><div/>
<el-button :disabled="!selected.length" @click="act([...selected],'open')"><Play/>批量打开</el-button>
<el-button :disabled="!selected.length" @click="act([...selected],'close')"><Square/>批量关闭</el-button></section>
<section><el-input v-model="query" placeholder="搜索店铺名称、账号、ID 或 IP" clearable><template #prefix><Search/></template></el-input>
<el-select v-model="platform" clearable placeholder="全部平台">
<el-option v-for="p in platforms" :key="p" :value="p">{{p}}<span class="option-count">{{results.platforms.get(p)??0}} 家</span></el-option>
</el-select>
<el-select v-model="tag" clearable placeholder="全部标签">
<el-option v-for="t in tags" :key="t.value" :label="t.label" :value="t.value">{{t.label}}<span class="option-count">{{results.tags.get(t.value)??0}} 家</span></el-option>
</el-select>
<el-select v-model="filter" clearable placeholder="全部状态">
<el-option v-for="s in ['未打开','处理中','已打开','连接失效','检测未通过']" :key="s" :value="s">{{s}}<span class="option-count">{{results.states.get(s)??0}} 家</span></el-option>
</el-select>
<div/><el-button type="primary" :loading="busy" @click="refresh()"><RefreshCw v-if="!busy"/>刷新列表</el-button></section>
<aside v-if="error">{{error}}</aside>
<el-table :data="filtered" height="100%" row-key="ID" @selection-change="selected=$event" @row-dblclick="r=>act([r],r.debuggingPort?'focus':'open')" :empty-text="busy?'正在连接…':!status.username?'请先设置紫鸟账号':!status.online?'紫鸟服务未启动':'没有匹配的店铺'">
<el-table-column type="selection" reserve-selection width="48" align="center"/>
<el-table-column label="店铺名称" min-width="210"><template #default="{row}"><strong class="shop-name" :title="row.Name">{{row.Name}}</strong><small class="shop-id" :title="row.ID">{{row.ID}}</small></template></el-table-column>
<el-table-column label="平台" width="210"><template #default="{row}">
<div class="platform-line" :title="[row.platform_id,row.Platform].filter(Boolean).join(' | ')"><span v-if="row.platform_id" class="platform-id">{{row.platform_id}}</span>{{row.platform_id && row.Platform ? ' | ' : ''}}{{row.Platform || (row.platform_id ? '' : '—')}}</div>
<small v-if="row.store_username" class="platform-line" :title="row.store_username">{{row.store_username}}</small>
</template></el-table-column>
<el-table-column label="账号标签" width="120"><template #default="{row}">
<span class="account-tag" v-for="t in row.Tags" :key="t">{{t}}</span><small v-if="!row.Tags.length">—</small>
</template></el-table-column>
<el-table-column label="状态 / IP" width="185"><template #default="{row}">
<div class="shop-status"><span class="state" :data-state="row.State" :class="{ok:row.debuggingPort}">{{row.State}}</span><span v-if="row.isDynamic" class="dynamic-ip">动态</span></div>
<div v-if="row.browserIp" class="ip-line" :class="{expired:row.isExpired}">
<button type="button" :title="'复制 IP ' + row.browserIp" @click.stop="copyText(row.browserIp)" @dblclick.stop>{{row.browserIp}}</button>
<span v-if="row.isExpired">已过期</span>
</div><small v-else>—</small>
</template></el-table-column>
<el-table-column label="CDP 端口" width="155" align="center" class-name="port"><template #default="{row}"><el-button v-if="row.debuggingPort" text title="复制 CDP 端口" @dblclick.stop @click="api.CopyPort(row.ID).then(()=>ElMessage.success('已复制端口')).catch(e=>ElMessage.error(String(e)))">{{row.debuggingPort}} <Copy/></el-button><span v-else>—</span></template></el-table-column>
<el-table-column label="操作" width="250" fixed="right" align="center"><template #default="{row}"><div class="actions" @dblclick.stop><el-button type="primary" plain :loading="pending.has(row.ID)" :disabled="exiting" :title="row.debuggingPort?'将此店铺浏览器切到前台':'打开店铺'" @click="act([row],row.debuggingPort?'focus':'open')"><Monitor v-if="row.debuggingPort"/><Play v-else/>{{row.debuggingPort?'切换':'打开'}}</el-button>
<el-button v-if="row.debuggingPort||row.State=='检测未通过'" text :disabled="exiting||pending.has(row.ID)" @click="act([row],'close')"><Square/>关闭</el-button></div></template></el-table-column>
</el-table>
<footer>显示 {{filtered.length}} 家　已选 {{selected.length}} 家<div/>局域网 API / CDP　0.0.0.0:16852<el-button text @click="api.CopyToken().then(()=>ElMessage.success('已复制 API 令牌'))"><KeyRound/>复制令牌</el-button></footer>
</main>
<el-dialog v-model="dialog" title="紫鸟账号设置" width="430" @closed="auth.Password=''">
<label>企业名称<el-input v-model="auth.Company"/></label>
<label>用户名<el-input v-model="auth.Username"/></label>
<label>密码<el-input v-model="auth.Password" :placeholder="status.username?'同一账号留空保留原密码':''" show-password type="password" @keyup.enter="save"/></label>
<label>紫鸟客户端路径<el-input v-model="auth.Client" clearable placeholder="E:\SuperBrowser\starter.exe"/></label>
<template #footer><el-button @click="dialog=false">取消</el-button><el-button type="primary" @click="save">保存设置</el-button></template>
</el-dialog>
<el-dialog v-model="history" title="本次运行记录" width="min(900px, 94vw)" top="6vh">
<nav class="trace-tabs">
 <button v-for="t in tabs" :key="t.id" :aria-pressed="group===t.id" @click="group=t.id"><component :is="t.icon"/>{{t.label}}</button>
</nav>
<div class="trace-list" :key="group">
 <template v-if="group==='events'"><p v-if="!logs.length">暂无操作记录</p><p v-for="l in logs">{{l}}</p></template>
 <template v-else>
  <p v-if="!entries.length">本次运行暂无此类请求</p>
  <article v-for="r in entries" :key="r.ID">
   <button class="trace-row" :aria-expanded="expanded===r.ID" @click="expand(r.ID)">
    <ChevronRight/><time>{{r.Time}}</time><strong>{{r.Action}}</strong>
    <span :class="r.Pending?'':r.Error||r.Status>=400?'bad':'ok'">{{r.Pending?'请求中':r.Status?'HTTP '+r.Status+(r.Error?' · 异常':''):'连接失败'}}</span>
    <time>{{r.Pending?'':r.Millis+' ms'}}</time>
   </button>
   <section v-if="expanded===r.ID" class="trace-body">
    <p class="bad" v-if="r.Error">{{r.Error}}</p>
    <div>cURL · PowerShell<el-button text :disabled="!detail.Curl" @click="api.CopyRequest(r.ID).then(()=>ElMessage.success('已复制完整请求')).catch(e=>ElMessage.error(String(e)))"><Copy/>{{group==='ziniao'?'复制完整请求（含密码）':'复制完整请求'}}</el-button></div>
    <pre>{{detail.Curl}}</pre>
    <div>响应内容<el-button text :disabled="!detail.Response" @click="copyText(detail.Response)"><Copy/>复制响应</el-button></div>
    <pre>{{detail.Response||(r.Pending?'等待响应…':'无响应正文')}}</pre>
   </section>
  </article>
 </template>
</div>
</el-dialog>
</template>
<style>
.shop-status,.ip-line{display:flex;align-items:center;gap:7px;white-space:nowrap}
.dynamic-ip,.ip-line span{font-size:12px}
.dynamic-ip{color:#286593}
.ip-line{color:#727c8d;font-size:13px;font-variant-numeric:tabular-nums}
.ip-line.expired{color:#bc3529}
.ip-line button{background:none;border:0;padding:0;color:inherit;font:inherit;cursor:pointer;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.ip-line button:hover{text-decoration:underline}
.platform-line{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.platform-id{color:#606b7b;font-variant-numeric:tabular-nums}
.trace-tabs{display:flex;border-bottom:1px solid #dce0e8;gap:14px}
.trace-tabs button,.trace-row{border:0;background:none;color:#505969;cursor:pointer;font:inherit;text-align:left;display:flex;align-items:center;padding:12px}
.trace-tabs button[aria-pressed=true]{color:var(--el-color-primary);box-shadow:inset 0 -2px currentColor}
.trace-list{height:calc(84vh - 108px);overflow:auto;overflow-wrap:anywhere}
.trace-list article{border-bottom:1px solid #e6e9ef}
.trace-row{display:grid;width:100%;grid-template-columns:18px 112px 1fr 135px 80px;gap:8px}
.trace-row time{font:13px Consolas,monospace;color:#606b7b}
.trace-row time:last-child{text-align:right}
.trace-row:hover,.trace-row[aria-expanded=true]{background:#f5f6fa}
.trace-row[aria-expanded=true] svg{transform:rotate(90deg)}
.trace-body{display:block;margin:0;padding:6px 14px 14px}
.trace-body>div{display:flex;align-items:center;justify-content:space-between}
.trace-body pre{margin:4px 0 8px;padding:10px;font:13px/1.55 Consolas,monospace;background:#f5f7fa;white-space:pre-wrap;overflow-wrap:anywhere;max-height:32vh;overflow:auto;color:#23374a}
.trace-list .bad{color:#b53523}
.actions{display:flex;align-items:center;justify-content:center;gap:8px}
.actions .el-button+.el-button{margin:0}
.actions .el-button,.port .el-button{white-space:nowrap;flex:none;padding:8px 12px}
.port .el-button{font-variant-numeric:tabular-nums}
.port svg{margin:0 0 0 8px}
:root {
  --el-color-primary:#087c76;
  --el-color-primary-dark-2:#065f5b;
  --el-color-primary-light-3:#23958d;
  --el-color-primary-light-5:#86c8c1;
  --el-color-primary-light-7:#b4e1db;
  --el-color-primary-light-8:#d0ede8;
  --el-color-primary-light-9:#ecf9f6;
  --el-border-color:#d5dfe5;
  --el-border-color-light:#e3e9ee;
  --el-text-color-primary:#182f3c;
  --el-text-color-regular:#374e5e;
  --el-text-color-placeholder:#758797;
  --el-border-radius-base:6px;
  --el-component-size:35px;
  font:14px 'Segoe UI','Microsoft YaHei UI',sans-serif;
  color:var(--el-text-color-primary);
  background:#f4f7f9;
}
body,h2{margin:0}
header,main>section,footer,header b{display:flex;align-items:center;gap:12px}
header{height:64px;padding:0 24px;border-bottom:1px solid #dfe7ec;background:white}
header b{font-size:17px;gap:10px}
svg{width:15px;height:15px}
button svg{margin-right:6px}
header b svg{width:21px;height:21px;color:white;background:#087c76;padding:6px;border-radius:8px}
header>div:empty,main>section>div:empty,footer>div{flex:1}
header>.el-button+.el-button,main>section>.el-button+.el-button{margin:0}
header .el-button--danger.is-plain{--el-button-text-color:#b33f42;--el-button-border-color:#efd3d5;--el-button-bg-color:#fffafa;--el-button-hover-bg-color:#be4145;--el-button-hover-border-color:#be4145}
main{display:flex;flex-direction:column;height:calc(100vh - 65px);padding:0 22px;box-sizing:border-box}
main>section{margin:18px 0 14px}
main>section+section{margin:0 0 16px}
h2{font-size:20px}
.totals,.service,footer,small{color:#627787;font-size:13px}
.service,.state{display:inline-flex;align-items:center;gap:8px;color:#657786}
.service{border-left:1px solid #dfe6ed;padding-left:18px;margin-left:6px}
.service:before,.state:before{content:'';width:7px;height:7px;border-radius:50%;background:currentColor}
.ok{color:#087b50}
.ok:before{background:#0ba36a;box-shadow:0 0 0 3px #def6eb}
.state[data-state="处理中"]{color:#a5600a}
.state[data-state="检测未通过"],.state[data-state="连接失效"]{color:#b5373e}
main>section .el-input{max-width:325px}
.el-select{max-width:146px}
.option-count{float:right;margin-left:16px;color:var(--el-text-color-secondary);font-size:12px;font-variant-numeric:tabular-nums}
.el-table{
  --el-table-header-bg-color:#eaf0f4;
  --el-table-header-text-color:#405969;
  --el-table-row-hover-bg-color:#effaf8;
  --el-table-border-color:#e5ebef;
  --el-table-text-color:#314857;
  outline:1px solid #dfe7ec;border-radius:8px;
  flex:1;min-height:0;
}
.el-table th.el-table__cell{font-size:13px;height:41px}
.el-table td.el-table__cell{padding:9px 0}
.el-table tr:has(.el-checkbox.is-checked)>td.el-table__cell{background:#e6f6f3}
.shop-name,.shop-id{display:block;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
strong{color:#1c3444;font-weight:600}
small{display:block}
.shop-id,.ip-line{font:13px/21px Consolas,monospace;color:#657888}
.account-tag{display:inline-block;overflow-wrap:anywhere;background:#edf2ff;color:#39569a;font-size:12px;padding:0 8px;border-radius:4px;margin:2px 4px 2px 0;max-width:100%;box-sizing:border-box}
.actions .el-button,.port .el-button{height:31px}
.actions .el-button.is-text:hover{color:#b5373e;background:#fff0ef}
.port .el-button{font:14px Consolas,monospace;color:#116865}
footer{padding:8px 0}
aside{color:#a13432;background:#fff0ee;padding:10px 12px;margin-bottom:12px;border-radius:6px}
.el-dialog,.el-message-box{border-radius:8px;padding:22px}
.el-dialog__title{font-weight:600}
label{display:block;margin:12px 0}
label .el-input{margin-top:6px}
@media(max-width:1030px){
  header,main{padding:0 14px}
  header,main>section{gap:8px}
  .el-select{max-width:118px}
  main>section .el-input{max-width:240px}
  .service{padding-left:10px;margin:0}
}
</style>
