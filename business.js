import {Plus,RefreshCw,Activity,Network,Clock3,Pencil,Trash2,X,ArrowRight,MessagesSquare} from '@lucide/vue'
import './business.css'
const copy=x=>JSON.parse(JSON.stringify(x))
const types={HTTP:'HTTP / HTTPS',WS:'WebSocket',DNS:'DNS',TCP:'TCP',TLS:'TLS 证书',K8S:'Kubernetes',DOCKER:'Docker',LOGIN:'模拟登录',IM:'在线投递',OFFLINE:'离线补发'}
const placeholders={HTTP:'https://api.example.com/health',WS:'wss://im.example.com/ws',DNS:'example.com',TCP:'host:443',TLS:'example.com:443',K8S:'default/forrest-demo',DOCKER:'forrest-demo-1'}
export default {
 components:{Plus,RefreshCw,Activity,Network,Clock3,Pencil,Trash2,X,ArrowRight,MessagesSquare},
 props:['api','ask'],
 data:()=>({types,placeholders,biz:[],stats:{},items:[],stamp:'',current:'',tab:0,days:'1',expanded:'',draft:null,svc:null,targets:'',error:'',busy:false,webhook:false}),
 computed:{
 b(){return this.biz.find(b=>b.ID===this.current)},
 rows(){return (this.b?.Services||[]).map(c=>{
 const stat=this.stats[this.current+'/'+c.ID]||{Last:{},History:[]}
 const state=c.Paused?'paused':stat.Last.State||'unknown'
 const valid=stat.Total-stat.Missing
 return {...c,...stat,state,rate:valid?100*stat.Passed/valid:null}
 })},
 counts(){const n=this.rows.filter(s=>s.state==='ok').length,f=this.rows.filter(s=>s.state==='fail').length
 return [n,f,this.rows.length-n-f,this.rows.filter(s=>s.rate!==null&&s.rate<this.b.Goal).length]},
 history(){return this.rows.flatMap(c=>(c.History||[]).filter(x=>x.State!=='ok').map(x=>({...x,Name:c.Name}))).sort((a,b)=>b.At-a.At)}
 },
 mounted(){this.load();this.timer=setInterval(()=>{if(!this.busy&&!this.draft)this.load()},10000)},
 beforeUnmount(){clearInterval(this.timer)},
 methods:{
 async load(){
 try{const d=await this.api('business?range='+this.days)
 this.biz=d.list;this.stats=d.stats;this.items=d.discovered;this.stamp=d.at;this.webhook=d.webhook
 if(!this.b)this.current=this.biz[0]?.ID||''
 }catch(e){this.error=e.message}
 },
 async run(ai=false){
 this.error='';this.busy=true
 try{await this.api('business/'+this.current+'/run',{});await this.load()
 if(ai)this.ask('业务巡检 #'+this.current+' 请分析 '+this.b.Name+' 的探测结果，区分失败、未知与正常，给出排查建议。')
 }catch(e){this.error=e.message}finally{this.busy=false}
 },
 date(n){return n?new Date(n).toLocaleString('zh-CN',{hour12:false}):'尚未采样'},
 status(x){return {ok:'通过',fail:'异常',unknown:'未知',paused:'已暂停'}[x]||'未知'},
 edit(create=false){
 this.svc=null;this.draft=create?{Name:'',Env:'test',Owner:'',Goal:99.9,Services:[]}:copy(this.b)
 this.error='';this.$refs.edit.showModal()
 },
 service(id,resource){
 this.draft=copy(this.b)
 this.svc=copy(this.draft.Services.find(s=>s.ID===id)||{ID:crypto.randomUUID(),Name:resource?.Target||'',Kind:resource?.Kind||'HTTP',Interval:30,Timeout:5,Failures:3,Recoveries:3,Code:200,CertDays:14,Channel:'local',Slow:0,Targets:resource?[resource.Target]:[],Depends:[]})
 this.svc.Depends??=[];this.targets=this.svc.Targets.join('\n');this.error='';this.$refs.edit.showModal()
 },
 async save(){
 const b=copy(this.draft)
 if(this.svc){
 const c=copy(this.svc)
 c.Targets=['IM','OFFLINE','LOGIN'].includes(c.Kind)?['im-lab']:this.targets.split('\n').map(x=>x.trim()).filter(Boolean)
 const i=b.Services.findIndex(x=>x.ID===c.ID)
 if(i===-1)b.Services.push(c);else b.Services[i]=c
 }
 await this.commit(b)
 },
 async commit(b){
 this.busy=true;this.error=''
 try{const v=await this.api('business',b);this.current=v.ID;this.tab=0;this.$refs.edit.close();await this.load()}
 catch(e){this.error=e.message}finally{this.busy=false}
 },
 async remove(id){
 if(!confirm(id?'删除此监控服务及其实例配置？':'删除整个业务及其监控配置？'))return
 if(id){const b=copy(this.b);b.Services=b.Services.filter(s=>s.ID!==id);await this.commit(b);return}
 try{await this.api('business/'+this.current,null,'DELETE');await this.load()}catch(e){this.error=e.message}
 }
 },
 template:`
<section class="business">
<div class="heading"><select aria-label="业务系统" v-if="b" v-model="current"><option v-for="v in biz" :value="v.ID">{{v.Name}} · {{v.Env}}</option></select><strong v-else>业务系统</strong>
<button @click="edit(true)"><Plus/>新建业务</button></div>
<p class="fail" v-if="error&&!draft">{{error}}</p>
<template v-if="b">
<div class="filters"><span>负责人 {{b.Owner||'未分配'}}　 SLA 目标 {{b.Goal}}%</span>
<button @click="edit()" title="编辑业务"><Pencil/></button><button title="删除业务" @click="remove()"><Trash2/></button>
<em></em><button @click="run()" :disabled="busy"><RefreshCw/>立即检查</button><button class="green" @click="run(true)" :disabled="busy||!rows.length"><MessagesSquare/>AI 巡检</button></div>
<div class="bmetrics"><div v-for="(n,i) in counts"><small>{{['检查通过','检查失败','未知 / 暂停','低于目标'][i]}}</small><strong :class="{fail:n&&(i===1||i===3)}">{{n}}</strong></div></div>
<div class="filters btabs"><button v-for="(t,i) in ['服务与实例','依赖拓扑','资源发现','异常记录']" :class="{chosen:tab===i}" @click="tab=i">{{t}}</button><em></em>
<select aria-label="统计时段" v-model="days" @change="load"><option v-for="n in [1,7,30]" :value="String(n)">近 {{n}} 天</option></select>
<button @click="service()" class="green"><Plus/>添加服务</button></div>
<template v-if="tab===0">
<p>按有效样本计算可用率。单项下任何实例失败即为失败，未知样本单列。点击服务查看实例和最近 20 轮记录。</p>
<div v-for="r in rows" class="row" :key="r.ID">
<button class="bs" @click="expanded=expanded===r.ID?'':r.ID">
<span><strong>{{r.Name}}</strong><small>{{types[r.Kind]}} · {{r.Targets.length}} 实例</small></span>
<span :class="r.state">{{status(r.state)}}</span>
<span>{{r.Last.At?r.Last.MS+' ms':'—'}}<small>{{date(r.Last.At)}}</small></span>
<span :class="{fail:r.rate!==null&&r.rate<b.Goal}">{{r.rate===null?'—':r.rate.toFixed(2)+'%'}}<small>通过 {{r.Passed}} / {{r.Total-r.Missing}} · 未知 {{r.Missing}}</small></span>
<span>{{r.Last.Detail}}</span>
</button>
<div class="bdetail" v-if="expanded===r.ID">
<div class="filters">每 {{r.Interval}} 秒 · 超时 {{r.Timeout}} 秒 · 连续 {{r.Failures}} 次失败告警 / {{r.Recoveries}} 次正常恢复<em></em><button @click="service(r.ID)"><Pencil/>编辑</button><button @click="remove(r.ID)"><Trash2/>删除服务</button></div>
<p v-for="t in r.Targets">{{t}}</p>
<div v-for="v in r.Last.Instances" :class="v.State">{{v.Target}} · {{v.MS}} ms · {{v.Detail}}</div>
<details><summary>采样记录</summary><p v-for="h in r.History">{{date(h.At)}} · {{status(h.State)}} · {{h.MS}} ms · {{h.Detail}}</p></details></div></div>
</template>
<template v-else-if="tab===1">
<p>从左向右读取依赖关系，颜色表示最近一次检查结果。</p>
<div v-for="r in rows" class="links"><strong :class="r.state">{{r.Name}}</strong><ArrowRight/><span v-if="!r.Depends?.length">无登记依赖</span>
<span v-for="dep in rows.filter(x=>r.Depends?.includes(x.ID))" :class="dep.state">{{dep.Name}} · {{status(dep.state)}}</span></div>
</template>
<template v-else-if="tab===2">
<p>来自定时巡检的 Kubernetes Deployment 与 Docker 容器 · {{date(stamp)}}。选中后按资源状态检查，不代表消息投递可用。</p>
<div class="links" v-for="v in items"><strong>{{v.Kind}} · {{v.Target}}</strong><span>{{v.State}}</span><em></em><button @click="service(null,v)">纳入监控</button></div>
</template>
<template v-else><p>每项最近 20 轮中的异常。持续告警和处理记录见事件中心。</p><p v-if="!history.length">没有异常样本</p>
<div class="links" v-for="h in history"><strong>{{h.Name}}</strong><span>{{date(h.At)}}</span><span>{{h.Detail}}</span></div></template>
</template>
<div class="empty" v-else><Activity/><h3>先创建业务系统</h3><p>再按服务添加实例，或从已发现的资源中选取。</p></div>
<dialog ref="edit" @close="draft=null;svc=null;error=''">
<form v-if="draft" @submit.prevent="save">
<div class="heading"><h3>{{svc?'服务监控配置':'业务系统配置'}}</h3><button type="button" @click="$refs.edit.close()"><X/></button></div>
<fieldset v-if="!svc">
<label>业务名称<input required v-model.trim="draft.Name"></label><label>环境<input required v-model.trim="draft.Env"></label>
<label>负责人<input v-model="draft.Owner"></label><label>SLA 目标 %<input type="number" min="0.001" max="100" step="0.001" v-model.number="draft.Goal" required></label>
</fieldset>
<template v-else>
<fieldset>
<label>服务名称<input required v-model.trim="svc.Name"></label>
<label>检查类型<select v-model="svc.Kind" @change="targets='';svc.Path='';svc.Expect=''"><option v-for="(label,k) in types" :value="k">{{label}}</option></select></label>
</fieldset>
<template v-if="placeholders[svc.Kind]"><label>实例目标 · 每行一个<textarea :placeholder="placeholders[svc.Kind]" required v-model="targets"></textarea></label>
<p>仅探测已授权目标。外部地址需在 data/monitor-hosts.txt 逐行登记主机和端口，DNS 填域名。HTTP 使用 GET，不跟随跳转。</p></template>
<p v-else>仅使用实验 IM 临时账号，不发送到生产系统。</p>
<fieldset>
<label v-if="svc.Kind==='HTTP'">HTTP 状态码<input type="number" v-model.number="svc.Code" required></label>
<label v-if="svc.Kind==='HTTP'">JSON 字段路径<input v-model="svc.Path" placeholder="例如 data.status"></label>
<label v-if="['HTTP','DNS'].includes(svc.Kind)">{{svc.Kind==='DNS'?'期望 IP':svc.Path?'字段值等于':'正文包含'}}<input v-model="svc.Expect"></label>
<label v-if="svc.Kind==='TLS'">证书提前提醒天数<input type="number" v-model.number="svc.CertDays"></label>
<label v-for="(label,k) in {Interval:'间隔（秒，至少 10）',Timeout:'超时（秒，至多 30）',Failures:'连续失败次数',Recoveries:'连续恢复次数',Slow:'最大延迟（毫秒，0 不限）'}">{{label}}<input required type="number" v-model.number="svc[k]"></label>
<label>通知渠道<select v-model="svc.Channel"><option value="local">事件中心</option><option value="webhook" :disabled="!webhook">事件中心 + Webhook{{webhook?'':'（未配置）'}}</option></select></label>
</fieldset>
<label>依赖服务</label><div class="filters"><label v-for="d in draft.Services.filter(x=>x.ID!==svc.ID)"><input type="checkbox" v-model="svc.Depends" :value="d.ID">{{d.Name}}</label></div>
<label><input type="checkbox" v-model="svc.Paused">暂停检查</label>
</template>
<p class="fail" v-if="error">{{error}}</p><button class="green" :disabled="busy">保存</button>
</form></dialog>
</section>`
}
