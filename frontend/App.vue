<script setup lang="ts">
import {ref,computed,onMounted} from 'vue'
import {ElButton,ElDialog,ElInput,ElTable,ElTableColumn,ElMessage,ElMessageBox,ElSelect,ElOption} from 'element-plus'
import {Settings,RefreshCw,Search,Store,Power,Copy,KeyRound,Monitor,Play,Square,Activity} from 'lucide-vue-next'
const api=(window as any).go.main.App
const status=ref<any>({}), rows=ref<any[]>([]), selected=ref<any[]>([]), query=ref(''), filter=ref(''), platform=ref('')
const dialog=ref(false), busy=ref(false), pending=ref(new Set<string>()), error=ref(''), logs=ref<string[]>([]), history=ref(false)
const auth=ref({Company:'',Username:'',Password:'',Client:''})
const tag=ref('')
const tags=computed(()=>[...new Set<string>(rows.value.flatMap(r=>r.Tags))].sort())
const filtered=computed(()=>rows.value.filter(r=>
 (!tag.value||(tag.value==='none'? !r.Tags.length : tag.value==='any'?r.Tags.length:r.Tags.includes(tag.value.slice(1)))) &&
 (!filter.value||r.State==filter.value)&&(!platform.value||r.Platform==platform.value)&&
 (r.Name+' '+r.ID).toLowerCase().includes(query.value.trim().toLowerCase())
).sort((a,b)=>a.Name.localeCompare(b.Name,'zh')))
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
<header><b><Store/>紫鸟店铺管理器</b><span :class="{ok:status.online}">●　{{status.online?'服务在线':'服务离线'}} · 16851</span><div/>
<el-button v-if="!status.online" type="primary" :loading="busy" @click="refresh(true)"><Power/>启动紫鸟</el-button>
<el-button v-else plain type="danger" :loading="exiting" :disabled="busy||pending.size>0" @click="exitClient"><Power/>退出紫鸟</el-button>
<el-button title="运行记录" @click="history=true"><Activity/>运行记录</el-button>
<el-button title="账号设置" @click="settings"><Settings/>设置</el-button></header>
<main>
<section><h2>店铺列表</h2><span>共 {{rows.length}} 家　·　已打开 {{rows.filter(r=>r.debuggingPort).length}} 家</span><div/>
<el-button :disabled="!selected.length" @click="act([...selected],'open')">批量打开</el-button>
<el-button :disabled="!selected.length" @click="act([...selected],'close')">批量关闭</el-button></section>
<section><el-input v-model="query" placeholder="搜索店铺名称或 ID" clearable><template #prefix><Search/></template></el-input>
<el-select v-model="platform" clearable placeholder="全部平台"><el-option v-for="p in new Set(rows.map(r=>r.Platform).filter(Boolean))" :key="p" :value="p"/></el-select>
<el-select v-model="tag" clearable placeholder="全部标签">
<el-option value="any" label="有标签"/><el-option value="none" label="无标签"/>
<el-option v-for="t in tags" :key="t" :label="t" :value="'#'+t"/>
</el-select>
<el-select v-model="filter" clearable placeholder="全部状态"><el-option v-for="s in ['未打开','处理中','已打开','连接失效','检测未通过']" :key="s" :value="s"/></el-select>
<div/><el-button :loading="busy" @click="refresh()"><RefreshCw/>刷新列表</el-button></section>
<aside v-if="error">{{error}}</aside>
<el-table :data="filtered" height="100%" row-key="ID" @selection-change="selected=$event" @row-dblclick="r=>act([r],r.debuggingPort?'focus':'open')" :empty-text="busy?'正在连接…':!status.username?'请先设置紫鸟账号':!status.online?'紫鸟服务未启动':'没有匹配的店铺'">
<el-table-column type="selection" reserve-selection width="45"/>
<el-table-column label="店铺名称" min-width="210"><template #default="{row}"><strong>{{row.Name}}</strong><small>{{row.ID}}</small></template></el-table-column>
<el-table-column label="平台" width="145" show-overflow-tooltip><template #default="{row}">{{row.Platform||'—'}}</template></el-table-column>
<el-table-column label="账号标签" width="120"><template #default="{row}">
<span class="account-tag" v-for="t in row.Tags" :key="t">{{t}}</span><small v-if="!row.Tags.length">—</small>
</template></el-table-column>
<el-table-column label="状态" width="120"><template #default="{row}"><span :class="{ok:row.debuggingPort}">●　{{row.State}}</span></template></el-table-column>
<el-table-column label="CDP 端口" width="155" align="center" class-name="port"><template #default="{row}"><el-button v-if="row.debuggingPort" text title="复制 CDP 端口" @dblclick.stop @click="api.CopyPort(row.ID).then(()=>ElMessage.success('已复制端口')).catch(e=>ElMessage.error(String(e)))">{{row.debuggingPort}} <Copy/></el-button><span v-else>—</span></template></el-table-column>
<el-table-column label="操作" width="250" fixed="right" align="center"><template #default="{row}"><div class="actions" @dblclick.stop><el-button type="primary" plain :loading="pending.has(row.ID)" :disabled="exiting" :title="row.debuggingPort?'将此店铺浏览器切到前台':'打开店铺'" @click="act([row],row.debuggingPort?'focus':'open')"><Monitor v-if="row.debuggingPort"/><Play v-else/>{{row.debuggingPort?'切换':'打开'}}</el-button>
<el-button v-if="row.debuggingPort||row.State=='检测未通过'" text :disabled="exiting||pending.has(row.ID)" @click="act([row],'close')"><Square/>关闭</el-button></div></template></el-table-column>
</el-table>
<footer>显示 {{filtered.length}} 家　已选 {{selected.length}} 家<div/>本地 API　127.0.0.1:16852<el-button text @click="api.CopyToken().then(()=>ElMessage.success('已复制 API 令牌'))"><KeyRound/>复制令牌</el-button></footer>
</main>
<el-dialog v-model="dialog" title="紫鸟账号设置" width="430" @closed="auth.Password=''">
<label>企业名称<el-input v-model="auth.Company"/></label>
<label>用户名<el-input v-model="auth.Username"/></label>
<label>密码<el-input v-model="auth.Password" :placeholder="status.username?'同一账号留空保留原密码':''" show-password type="password" @keyup.enter="save"/></label>
<label>紫鸟客户端路径<el-input v-model="auth.Client" clearable placeholder="E:\SuperBrowser\starter.exe"/></label>
<template #footer><el-button @click="dialog=false">取消</el-button><el-button type="primary" @click="save">保存设置</el-button></template>
</el-dialog>
<el-dialog v-model="history" title="本次运行记录"><p v-if="!logs.length">暂无记录</p><p v-for="l in logs">{{l}}</p></el-dialog>
</template>
<style>
.actions{display:flex;align-items:center;justify-content:center;gap:8px}
.actions .el-button+.el-button{margin:0}
.actions .el-button,.port .el-button{white-space:nowrap;flex:none;padding:8px 12px}
.port .el-button{font-variant-numeric:tabular-nums}
.port svg{margin:0 0 0 8px}
.account-tag{display:inline-block;max-width:100%;box-sizing:border-box;overflow-wrap:anywhere;color:#514099;background:#f1edff;padding:0 7px;border-radius:4px;font-size:13px;margin:2px 4px 2px 0}
:root{--el-color-primary:#6049cb;--el-color-primary-light-9:#f3f1ff;--el-color-primary-light-5:#c8c0ee;--el-border-radius-base:6px;font:14px 'Microsoft YaHei UI',sans-serif;color:#222936}
body{margin:0}header,section,footer,b{display:flex;align-items:center;gap:12px}header{padding:0 24px;height:66px;border-bottom:1px solid #e7e9ee;background:#fafbfc}b{font-size:17px;margin-right:18px}b svg{color:#6049cb;width:25px;height:25px}svg{width:15px;height:15px}button svg{margin-right:5px}header>div:empty,section>div:empty,footer>div{flex:1}
main{display:flex;flex-direction:column;height:calc(100vh - 67px);padding:0 24px;box-sizing:border-box}section{margin:18px 0}section+section{margin:0 0 18px}h2{font-size:19px;margin:0}section>span,header>span,footer,small{color:#727c8d;font-size:13px}.ok{color:#088566}section .el-input{max-width:310px}.el-select{max-width:140px}section .el-button+.el-button,header .el-button+.el-button{margin:0}
.el-table{--el-table-header-bg-color:#f5f6fa;--el-table-header-text-color:#596476;--el-table-row-hover-bg-color:#f8f8fc}strong{color:#24293a}small{display:block;overflow-wrap:anywhere}footer{padding:10px 0}aside{color:#ad4829;margin-bottom:12px}label{display:block;margin:12px 0}label .el-input{margin-top:6px}
</style>
