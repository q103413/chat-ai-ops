import Landscape from './landscape.js'
import BusinessPanel from './business.js'
import EdgePanel from './edge.js'
import MarkdownIt from 'markdown-it'
const md=new MarkdownIt({html:false,breaks:true,linkify:false}).disable(['image','link','autolink'])
import {createApp} from 'vue/dist/vue.esm-bundler.js'
import {Trees,Globe,Database,SlidersHorizontal,Square,Menu,BookOpen,Pencil,Trash2,X,MessagesSquare,Activity,Plus,ArrowUp,ArrowRight,FlaskConical,Radio,Server,ScanSearch,ShieldCheck,PanelRight,ChevronRight,RefreshCw} from '@lucide/vue'
import './style.css'
createApp({
 components:{Landscape,BusinessPanel,EdgePanel,Trees,Globe,Database,SlidersHorizontal,Square,Menu,BookOpen,Pencil,Trash2,X,MessagesSquare,Activity,Plus,ArrowUp,ArrowRight,FlaskConical,Radio,Server,ScanSearch,ShieldCheck,PanelRight,ChevronRight,RefreshCw},
 data:()=>({agentMode:false,ops:{inventory:{Sections:{}},jobs:[],books:[]},lastAction:"",savingOps:false,book:{},searchOps:"",models:[],sessions:[],session:{Title:'新对话',Memory:''},model:'',kind:'',form:{},formError:'',saving:false,drawer:false,controller:null,keyword:'',assets:{rows:[],envs:[],total:0},filters:{q:'',env:'',status:''},page:1,ticket:0,timer:null,trend:[],node:'',state:{rows:[]},messages:[],loading:false,busy:false,error:'',view:0,selected:'',text:'',panel:innerWidth>1050,online:false,
 actions:[['Radio','查看活跃告警','当前有哪些活跃告警？'],['ScanSearch','诊断最近事件','分析最近一条事件'],['Server','检查运行环境','查看后端进程运行状态']]}),
 computed:{
 recent(){return this.sessions.filter(s=>s.Title.toLowerCase().includes(this.keyword.toLowerCase()))},
 selectedModel(){return this.models.find(x=>x.ID===this.model)},
 active(){return this.state.rows.filter(x=>x.Status=='firing')},
 demo(){return this.active.some(x=>x.Demo)},
 current(){return this.state.rows.find(x=>x.ID==this.selected)}
 },
 mounted(){this.refresh().then(()=>this.init());setInterval(()=>{this.refresh();if(this.view>=4&&this.view<9)this.getOps()},15000)},
 methods:{
 renderAnswer(text){return md.render(text)},
 async api(path,data,method){
 const r=await fetch('/api/'+path,{method:method||(data?'POST':'GET'),headers:{'Content-Type':'application/json'},body:data?JSON.stringify(data):undefined})
 if(!r.ok)throw Error((await r.text()).trim()||r.status);return r.json()
 },
 async rememberModel(){
 localStorage.setItem('model',this.model)
 if(this.session.ID){
 try{await this.api('sessions',{...this.session,Model:this.model})}catch(e){this.error=e.message}
 }
 },
 async control(action){
 const label=action==='demo-restart'?'重启二号机 forrest-demo-1，服务会短暂中断':'将 default/forrest-demo 调整到 '+action.slice(-1)+' 个副本'
 if(!confirm(label+'，确认执行？'))return
 this.savingOps=true;this.lastAction='执行中…'
 try{
 const r=await fetch('/api/control',{method:'POST',headers:{'Content-Type':'application/json','X-Forrest-Confirm':'demo-only'},body:JSON.stringify({Action:action})})
 if(!r.ok)throw Error(await r.text())
 this.lastAction=label+' · '+await r.json()+'。请稍后核对采集结果。'
 }catch(e){this.lastAction=e.message}finally{this.savingOps=false}
 },
 async getOps(action,data={}){
 if(this.savingOps)return
 this.savingOps=true
 try{
 if(action)await this.api('ops',{...data,Action:action})
 this.ops=await this.api('ops')
 if(action==='save'||action==='delete')this.book={}
 }catch(e){this.error=e.message}finally{this.savingOps=false}
 },
 deleteBook(b){if(confirm('删除这篇手册？'))this.getOps('delete',b)},
 async init(){
 try{
 this.models=await this.api('models')
 await this.history()
 const id=localStorage.getItem('session')
 if(this.sessions.some(x=>x.ID===id))await this.openSession(id)
 else this.model=localStorage.getItem('model')??(this.models.find(x=>x.Endpoint==="http://127.0.0.1:17891/v1/chat/completions")?.ID??(this.state.envModel?"env":""))
 if(!this.models.some(x=>x.ID===this.model))this.model=''
 }catch(e){this.error=e.message}
 },
 async history(){this.sessions=await this.api('sessions')},
 async openSession(id){
 if(this.loading)return
 this.loading=true
 try{
 const {session,turns}=await this.api('sessions/'+id)
 this.session=session;localStorage.setItem('session',id)
 this.model=this.models.some(x=>x.ID===session.Model)?session.Model:''
 this.messages=turns.flatMap(x=>[{user:true,Answer:x.Question},x])
 this.go(0);this.text='';this.bottom()
 }catch(e){this.error=e.message}finally{this.loading=false}
 },
 go(n){this.view=n;this.error='';this.drawer=false;if(innerWidth<=1050)this.panel=false;if(n===2)this.find();if(n>=4&&n<9){this.searchOps="";this.getOps()};if(n===0)this.bottom()},
 reset(){if(this.loading)return;localStorage.removeItem('session');this.session={Title:'新对话',Memory:''};this.selected='';this.messages=[];this.text='';this.go(0)},
 edit(kind,v){
 this.kind=kind;this.form={...v};this.formError='';this.$refs.editor.showModal()
 },
 async save(){
 if(this.saving)return
 this.saving=true
 try{
 const v=this.form
 const result=await this.api(this.kind,v)
 if(this.kind==='sessions'){
 this.session={...v,ID:result.ID};localStorage.setItem('session',result.ID);await this.history()
 }else if(this.kind==='models'){
 this.models=await this.api('models')
 if(!v.ID){this.model=result.ID;localStorage.setItem('model',this.model)}
 }else await this.find()
 this.$refs.editor.close()
 }catch(e){this.formError=e.message}
 finally{this.saving=false}
 },
 async remove(kind,x){
 if(!confirm('确认删除「'+(x.Title||x.Name)+'」？'+(kind==='sessions'?'此会话的记录和记忆会一并删除。':'')))return
 try{
 await this.api(kind+'/'+x.ID,null,'DELETE')
 if(kind==='sessions'){if(this.session.ID===x.ID)this.reset();await this.history()}
 else if(kind==='models'){this.models=await this.api('models');if(this.model===x.ID){this.model='';localStorage.removeItem('model')}}
 else await this.find(this.page)
 }catch(e){this.error=e.message}
 },
 async closeCase(x){
 const Resolution=prompt('确认业务已恢复后，记录处理措施和验证依据')
 if(!Resolution)return
 try{await this.api('incidents/'+x.ID+'/close',{Resolution});this.error='';await this.refresh()}catch(e){this.error=e.message}
 },
 async viewTrend(x){
 try{this.node=x.Name;this.trend=await this.api('trend?node='+encodeURIComponent(x.Name));this.$refs.trend.showModal()}catch(e){this.error=e.message}
 },
 async find(page=1){
 const ticket=++this.ticket
 try{
 const data=await this.api('assets?'+new URLSearchParams({...this.filters,page}))
 if(ticket!==this.ticket)return
 if(!data.rows.length&&page>1)return this.find(page-1)
 this.assets=data;this.page=page
 }catch(e){this.error=e.message}
 },
 schedule(){clearTimeout(this.timer);this.timer=setTimeout(()=>this.find(),200)},
 async ask(t,id=''){
 if(this.loading||!t.trim())return
 this.go(0);this.loading=true;this.text=''
 const controller=new AbortController();this.controller=controller
 const start=this.messages.length
 this.messages.push({user:true,Answer:t},{Mode:'正在连接',Answer:''})
 const reply=this.messages.at(-1)
 this.bottom()
 let done=false
 try{
 if(!this.session.ID){
 const session={Title:[...t.trim()].slice(0,30).join(''),Memory:'',Model:this.model}
 const {ID}=await this.api('sessions',session)
 this.session={...session,ID};localStorage.setItem('session',ID)
 }
 const res=await fetch('/api/stream',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({Agent:this.agentMode,Session:this.session.ID,Text:t,ID:id,Model:this.model}),signal:controller.signal})
 if(!res.ok)throw Error((await res.text()).trim())
 const reader=res.body.pipeThrough(new TextDecoderStream()).getReader()
 let buffer=''
 for(;;){
 const next=await reader.read()
 if(next.done)break
 const lines=(buffer+next.value).split('\n');buffer=lines.pop()
 for(const line of lines){
 const {type,data}=JSON.parse(line)
 if(type==='error')throw Error(data)
 if(type==='mode')reply.Mode=data
 if(type==='delta')reply.Answer+=data
 if(type==='done'){Object.assign(reply,data);done=true}
 }
 this.bottom()
 }
 if(!done)throw Error('回复中断，请重试')
 }catch(e){
 if(!done){this.messages.splice(start);this.text=t;this.error=controller.signal.aborted?'已停止生成，可编辑后重发。':e.message}
 }finally{
 this.controller=null
 try{await this.history()}catch{this.error='会话列表刷新失败'}
 this.loading=false;this.bottom()
 }
 },
 async refresh(){try{this.state=await this.api('state');this.online=true}catch{this.online=false}},
 async sample(){this.busy=true;this.error='';try{let rows=await this.api('demo',{});this.state.rows=rows;this.selected=rows.find(x=>x.Demo)?.ID;this.go(1)}catch{this.error='无法更新演示，请检查本地服务。'}finally{this.busy=false}},
 bottom(){this.$nextTick(()=>{let el=this.$refs.log;if(el)el.scrollTop=el.scrollHeight})},
 show(id){this.selected=id;this.go(1)},
 date(v){return new Date(v).toLocaleString('zh-CN',{hour12:false})}
 },
 template:`
<div v-if="drawer" class="shade" @click="drawer=false"></div>
<nav :class="{drawer}">
 <div class="logo"><Trees/> Forrest <small>AIOps</small></div>
 <button class="new" :disabled="loading" @click="reset"><Plus/>新建对话</button>
 <button :class="{on:!view}" @click="go(0)"><MessagesSquare/>运维对话</button>
 <button :class="{on:view===10}" @click="go(10)"><Activity/>业务监控</button>
 <button :class="{on:view===1}" @click="go(1)"><Radio/>事件中心<b>{{active.length}}</b></button>
 <button :class="{on:view===2}" @click="go(2)"><Server/>服务器资产</button>
 <button :class="{on:view===3}" @click="go(3)"><SlidersHorizontal/>模型配置</button>
 <button v-for="(title,i) in ['可观测中心','Kubernetes','Docker','网络拓扑','Agent 工具','域名与 CDN']" :class="{on:view===4+i}" @click="go(i+4)"><component :is="['Activity','Server','Database','Radio','BookOpen','Globe'][i]"/>{{title}}</button>
 <label>历史会话</label>
 <input class="search" v-model="keyword" placeholder="搜索会话标题">
 <div class="sessions">
 <p v-if="!recent.length">{{keyword?'没有匹配的会话':'发送消息后自动保存'}}</p>
 <button v-for="x in recent" :key="x.ID" :disabled="loading" :class="{on:session.ID===x.ID&&!view}" @click="openSession(x.ID)" :title="x.Title"><span>{{x.Title}}</span><small>{{new Date(x.Updated).toLocaleDateString('zh-CN',{month:'numeric',day:'numeric'})}}</small></button></div>
 <footer><ShieldCheck/> 本地工作区 · 只读助手</footer>
</nav>
<main>
<header><button class="mobile" @click="drawer=true" title="导航"><Menu/></button>
 <strong>{{['运维对话','事件中心','服务器资产','模型配置','可观测中心','Kubernetes','Docker','网络拓扑','Agent 工具','域名与 CDN','业务监控'][view]}}</strong>
 <button v-if="!view" class="pill" :disabled="loading" @click="edit('sessions',{...session,Model:model})" title="会话设置"><BookOpen/>{{session.Memory?'已设记忆':'会话记忆'}}</button>
 <button v-if="!view&&session.ID" title="删除会话" :disabled="loading" @click="remove('sessions',session)"><Trash2/></button>
 <em></em>
 <span class="connection" :class="{fail:!online}">{{online?'服务在线':'连接中断'}}</span>
 <button v-if="view<2" title="工作区概览" @click="panel=!panel"><PanelRight/></button>
</header>
<div v-if="error" class="warning">{{error}}</div>
<section v-if="!view" ref="log">
<article v-if="!messages.length" class="welcome">
 <Landscape/>
 <h1>今天想排查什么？</h1>
 <p>查看告警、分析事件，或输入「资产 关键词」查找服务器。</p>
 <div class="actions"><button v-for="a in actions" @click="ask(a[2])"><component :is="a[0]"/>{{a[1]}}<ArrowRight/></button></div>
</article>
<article v-else>
 <div v-for="m in messages" :class="m.user?'user':'reply'">
 <strong v-if="!m.user"><Trees/> Forrest <small>{{m.Mode}}</small></strong>
 <div v-if="m.user" class="answer">{{m.Answer}}</div><div v-else class="formatted" v-html="renderAnswer(m.Answer)"></div>
 <div v-if="m.Tool && m.Tool!='chat'" class="facts"><code>✓ {{m.Tool}}</code><div v-for="f in m.Facts">{{f}}</div>
 <button v-if="m.ID" @click="show(m.ID)">查看事件 {{m.ID}} <ChevronRight/></button></div>
 </div>
 <p v-if="loading">正在分析…</p>
</article>
</section>
<div v-if="!view" class="dock"><article>
 <form @submit.prevent="ask(text)"><textarea v-model="text" maxlength="1800" placeholder="询问告警，或输入事件编号进行诊断…" @keydown.enter.exact="if(!$event.isComposing){$event.preventDefault();ask(text)}"></textarea>
 <div class="controls">
 <select aria-label="选择模型" v-model="model" :disabled="loading" @change="rememberModel"><option value="">本地规则</option><option v-for="m in models" :value="m.ID">{{m.Name}}</option></select>
 <button type="button" title="配置模型" @click="go(3)"><SlidersHorizontal/></button>
 <button v-if="model" class="agent" type="button" :aria-pressed="agentMode" :disabled="loading" @click="agentMode=!agentMode" title="让模型选择最多 3 个只读工具">Agent</button>
 <small>{{model?'将发送本轮、记忆和最近 6 轮对话至所选接口':'本机处理 · 不调用外部模型'}}</small>
 <button v-if="loading" type="button" title="停止生成" @click="controller?.abort()"><Square/></button>
 <button v-else :disabled="!text.trim()" title="发送"><ArrowUp/></button></div></form>
</article></div>
<section v-else-if="view===1"><article>
 <div class="heading"><h2>全部事件 · {{state.rows.length}}</h2><button class="green" :disabled="busy" @click="sample"><FlaskConical/>{{demo?'解除演示告警':'载入演示告警'}}</button></div>
 <p v-if="!state.rows.length">暂无事件。载入一条模拟告警，体验诊断流程。</p>
 <div class="row" v-for="x in state.rows" :key="x.ID">
 <button @click="selected=selected==x.ID?'':x.ID"><i :class="{red:x.Status=='firing'}"></i>{{x.ID}} · {{x.Service}} <small>{{x.Demo?'演示':x.Key.startsWith('false/biz:')?'业务探测':'接入'}} / {{x.Status=='firing'?'告警中':x.Status=='closed'?'已关闭':'待验证'}}</small><ChevronRight/></button>
 <div class="detail" v-if="current==x"><h3>{{x.Summary||x.Name}}</h3>{{x.Name}} · {{x.Env}} · {{x.Severity}}
 <p>开始于 {{date(x.Start)}}<br><span v-if="x.Status=='pending'">解除于 {{date(x.End)}}，尚未验证业务恢复</span></p>
 <div v-for="f in x.Evidence">{{f}}</div><p v-if="!x.Demo&&!x.Evidence?.length">仅收到告警通知，未接入额外指标。</p>
 <p v-if="x.Status==='closed'">关闭于 {{date(x.Closed)}} · {{x.Resolution}}</p><button v-if="x.Status==='pending'" @click="closeCase(x)">确认恢复并关闭</button>
 <button class="green" :disabled="loading" @click="ask('诊断事件 '+x.ID,x.ID)">在对话中诊断 <ArrowRight/></button></div></div>
</article></section>
<section v-else-if="view===2">
<div class="heading"><h2>资产清单 <small>{{assets.total}} 台</small></h2><button class="green" @click="edit('assets',{Port:22,Env:'test',Status:'在用'})"><Plus/>新增服务器</button></div>
<div v-if="state.lab?.length" class="nodes">
<button v-for="n in state.lab" @click="viewTrend(n)" :disabled="loading"><strong><i :class="{red:!n.OK}"></i>{{n.Name}}</strong>
<small>{{n.Host}} · {{new Date(n.Checked).toLocaleTimeString()}}</small>
<template v-if="n.OK"><div>内存 {{n.RAM}}% · 磁盘 {{n.Disk}}%</div><small>1 分钟负载 {{n.Load.toFixed(2)}}</small><small v-if="n.HTTP" :class="{fail:n.HTTP!=='healthy'}">示例 HTTP · {{n.HTTP}}</small><small>查看历史 ↗</small></template>
<span v-else class="fail">本轮采集失败</span></button></div>
<p>登记状态由人工维护。对话中输入「资产 关键词」可查询本机清单。</p>
<div class="filters"><input placeholder="搜索名称、地址、标签或负责人" type="search" v-model="filters.q" @input="schedule">
<select v-model="filters.env" @change="find()"><option value="">全部环境</option><option v-for="x in assets.envs">{{x}}</option></select>
<select v-model="filters.status" @change="find()"><option value="">登记状态</option><option>在用</option><option>维护</option><option>下线</option></select></div>
<div class="tablewrap"><table><thead><tr><th>服务器 / 系统</th><th>地址 / 端口</th><th>环境 / 分组</th><th>负责人 / 标签</th><th>登记状态</th><th>管理</th></tr></thead>
<tbody><tr v-for="x in assets.rows" :key="x.ID"><td><strong>{{x.Name}}</strong><small>{{x.OS}}</small></td><td>{{x.Host}}<small>{{x.Port}}</small></td><td>{{x.Env}}<small>{{x.Group}}</small></td><td>{{x.Owner||'—'}}<small>{{x.Tags}}</small></td><td><span :class="x.Status==='在用'?'pill':''">{{x.Status}}</span></td><td><button title="编辑资产" @click="edit('assets',x)"><Pencil/></button><button title="删除资产" @click="remove('assets',x)"><Trash2/></button></td></tr></tbody></table>
<div class="empty" v-if="!assets.rows.length"><Server/><h3>{{filters.q||filters.env||filters.status?'未找到匹配的服务器':'还没有登记服务器'}}</h3><p>可填写 IP 地址或主机名，无需登录凭据。</p></div></div>
<div class="pages" v-if="assets.total>20"><button @click="find(page-1)" :disabled="page===1">上一页</button>{{page}} / {{Math.ceil(assets.total/20)}}<button @click="find(page+1)" :disabled="page*20>=assets.total">下一页</button></div>
</section>
<section v-else-if="view===3"><article>
<div class="heading"><h2>模型接口</h2><button class="green" @click="edit('models',{})"><Plus/>添加模型</button></div>
<p>使用兼容 Chat Completions 的接口。在对话输入框下方切换模型，历史记录按会话保留。</p>
<div class="model row"><div><strong>本地规则</strong><p>内置只读工具 · 无需密钥</p></div><small>始终可用</small></div>
<div v-for="x in models" class="model row"><div><strong>{{x.Name}}</strong><p>{{x.Model}} · {{x.HasKey?'已配置密钥':'无密钥'}}</p><small>{{x.Endpoint||'由环境变量管理'}}</small></div>
<template v-if="x.ID!=='env'"><button title="编辑模型" @click="edit('models',x)"><Pencil/></button><button title="删除模型" @click="remove('models',x)"><Trash2/></button></template></div>
<div class="lab"><ShieldCheck/><h3>数据边界</h3>密钥由 Windows 当前账户加密保存。切换模型后，新的接口会收到本会话记忆、最多六轮近期对话和必要的工具摘要。切换服务商时可新建对话以隔离上下文。</div>
</article></section>
<BusinessPanel v-else-if="view===10" :api="api" :ask="ask"/>
<EdgePanel v-else-if="view===9" :api="api"/>
<section v-else class="platform">
<div class="heading"><strong>{{ops.jobs?.length?'上次巡检 '+date(ops.jobs[0][0]):'等待首次巡检'}}</strong><button class="green" :disabled="savingOps" @click="getOps('run')"><RefreshCw/>{{savingOps?'采集中…':'立即巡检'}}</button></div>
<p class="fail" v-if="ops.inventory.Errors?.length">{{ops.inventory.Errors.join(' · ')}}</p>
<div v-if="view===4" class="lab"><h3>Prometheus · Grafana · Loki</h3><p>Linux 资源、服务可用性、Docker 和 K3s 运行日志</p><a href="http://127.0.0.1:17892/d/forrest/forrest-lab" target="_blank" rel="noopener">打开 Grafana 仪表盘 ↗</a></div>
<div v-if="view===7" class="lab"><strong>VMnet8 · 192.168.15.0/24</strong><div class="tree"><span v-for="n in state.lab">{{n.Name}}<br>{{n.Host}}<br>{{n.OK?'SSH 正常':'未确认'}}</span></div><p>连通性来自各节点对三台登记主机的 ICMP 探测，下方列出网卡、路由和往返时间。</p></div>
<div class="lab" v-if="view===5||view===6"><strong>{{view===5?'default / forrest-demo · 调整副本数':'forrest-demo-1 · 实验容器'}}</strong>
 <div class="filters" v-if="view===5"><button v-for="n in [1,2,3]" :disabled="savingOps" @click="control('scale-'+n)">{{n}} 个副本</button></div>
 <button v-else :disabled="savingOps" @click="control('demo-restart')">重启实验容器</button>
 <p v-if="lastAction">{{lastAction}}</p></div>
 <template v-if="view<8"><input type="search" placeholder="筛选采集结果" v-model="searchOps">
<div class="row snapshot" v-for="k in ({4:['targets','logs'],5:['nodes','pods','deployments','services'],6:['containers','images','resources','logs'],7:['forrest-01','forrest-02','forrest-03']})[view]">
<strong>{{k}}</strong><pre>{{(ops.inventory.Sections?.[k]||[]).filter(x=>x.toLowerCase().includes(searchOps.toLowerCase())).join(String.fromCharCode(10))||'暂无匹配记录'}}</pre></div></template>
<article v-else>
<h3>自动巡检</h3><select :value="ops.seconds" @change="getOps('schedule',{Seconds:Number($event.target.value)})"><option value="0">暂停资源巡检</option><option v-for="n in [60,300,900]" :value="n">每 {{n/60}} 分钟</option></select>
<p v-for="j in ops.jobs.slice(0,3)">{{date(j[0])}} · {{j[1]}}</p>
<h3>本地知识库</h3>
<p>在聊天里输入「知识库 关键词」。启用模型时会发送匹配段落，勿填写敏感信息。</p>
<input placeholder="手册标题" v-model="book.Title"><textarea placeholder="操作步骤和恢复依据" v-model="book.Body"></textarea>
<button class="green" :disabled="savingOps" @click="getOps('save',book)">{{book.ID?'更新手册':'添加手册'}}</button>
<input type="search" placeholder="搜索手册" v-model="searchOps">
<div class="row snapshot" v-for="b in (ops.books||[]).filter(x=>(x.Title+x.Body).includes(searchOps))"><strong>KB-{{b.ID}} · {{b.Title}}</strong><p>{{b.Body}}</p><div class="heading"><button @click="book={...b}">编辑</button><button @click="deleteBook(b)">删除</button></div></div>
<h3>MCP · 只读工具</h3><p>使用项目内的 python mcp_server.py 通过标准输入输出连接。支持巡检摘要、资源清单与手册检索。</p>
</article></section>
</main>
<aside v-if="panel&&view<2"><div class="heading"><strong>工作区概览</strong><button title="刷新" @click="refresh"><RefreshCw/></button></div>
<div class="counts"><div>告警中<h2>{{active.length}}</h2></div><div>待验证<h2>{{state.rows.filter(x=>x.Status==="pending").length}}</h2></div></div>
<h4>接入状态</h4><p v-if="state.lab?.length">SSH 巡检 <small>{{state.lab.filter(x=>x.OK).length}} / {{state.lab.length}} 台成功</small></p><p>Alertmanager <small>{{state.webhook?'已启用':'未启用'}}</small></p><p>模型接口 <small>{{models.length}} 个配置</small></p>
<h4>只读工具</h4><button @click="ask('检查 IM 全部业务')"><Activity/>检查 IM 业务<ChevronRight/></button><button v-for="a in actions" @click="ask(a[2])"><component :is="a[0]"/>{{a[1]}}<ChevronRight/></button>
<button v-if="state.lab?.length" @click="ask('巡检节点')"><Activity/>巡检实验节点<ChevronRight/></button><div class="lab"><FlaskConical/><h3>故障演示</h3><p>使用连接池饱和样本演练诊断，不影响真实服务。</p><button @click="sample" :disabled="busy">{{demo?'解除演示告警':'载入演示告警'}} <ArrowRight/></button></div></aside>
<dialog ref="trend" class="trend"><div class="heading"><h3>{{node}} · 最近巡检</h3><button @click="$refs.trend.close()"><X/></button></div>
 <p>最近 {{trend.length}} 轮 · 绿柱为内存使用率，蓝线为根分区使用率，灰色表示采集失败。</p>
 <div class="bars"><div v-for="t in trend.slice().reverse()" :title="date(t.Checked)+(t.OK?' · 内存 '+t.RAM+'% · 根分区 '+t.Disk+'%':' · 采集失败')"><span :style="{height:(t.OK?t.RAM:100)+'%',background:t.OK?'#65bc98':'#bbb'}"></span><b v-if="t.OK" :style="{bottom:t.Disk+'%'}"></b></div></div>
 <div class="heading" v-if="trend.length"><small>{{date(trend.at(-1).Checked)}}</small><small>{{date(trend[0].Checked)}}</small></div>
 <button class="green" @click="$refs.trend.close();ask('巡检实验节点')">在对话中巡检</button></dialog>
<dialog ref="editor" @close="form={};kind=''"><form @submit.prevent="save">
<div class="heading"><h3>{{kind==='sessions'?'会话设置':(form.ID?'编辑':'添加')+(kind==='models'?'模型':'服务器')}}</h3><button type="button" title="关闭" @click="$refs.editor.close()"><X/></button></div>
<template v-if="kind==='sessions'">
<label>会话标题<input required maxlength="80" v-model="form.Title"></label>
<label>长期记忆<textarea maxlength="2000" v-model="form.Memory" placeholder="例如，优先用中文回答，本会话关注测试集群。"></textarea></label>
<p>仅在这次会话中使用。配置模型后随问题发送，不要填写密钥或密码。</p></template>
<template v-if="kind==='models'">
<label>显示名称<input required maxlength="50" v-model="form.Name" placeholder="例如，本地助手"></label>
<label>接口完整地址<input type="url" required v-model="form.Endpoint" placeholder="http://127.0.0.1:11434/v1/chat/completions"></label>
<label>模型 ID<input required v-model="form.Model" placeholder="接口提供的模型名称"></label>
<label>API 密钥<input type="password" autocomplete="new-password" :disabled="form.Clear" v-model="form.Key" :placeholder="form.HasKey?'留空保留原密钥':'可选'"></label>
<label v-if="form.HasKey"><input type="checkbox" v-model="form.Clear" @change="form.Key=''">清除原密钥</label>
<p>仅支持 HTTPS 或本机回环地址。保存后请到对话中发送消息验证连接。</p>
</template>
<template v-if="kind==='assets'">
<fieldset><label>服务器名称<input v-model="form.Name" maxlength="64" required placeholder="web-01"></label>
<label>IP 或主机名<input required v-model="form.Host" placeholder="192.0.2.10"></label>
<label>管理端口<input type="number" min="1" max="65535" v-model.number="form.Port" required></label>
<label>环境<input maxlength="40" required v-model="form.Env" placeholder="prod / test"></label>
<label>操作系统<input v-model="form.OS" placeholder="Ubuntu"></label>
<label>集群或分组<input v-model="form.Group"></label>
<label>负责人<input v-model="form.Owner"></label>
<label>登记状态<select v-model="form.Status"><option>在用</option><option>维护</option><option>下线</option></select></label></fieldset>
<label>标签<input v-model="form.Tags" placeholder="web, api"></label>
<label>备注<textarea v-model="form.Notes" maxlength="1000" placeholder="不要录入密码或私钥"></textarea></label></template>
<p v-if="formError" class="fail">{{formError}}</p>
<button class="green" :disabled="saving" type="submit">保存</button></form></dialog>
`
}).mount('#app')

import './workspace.css'

import './aurora.css'
