import {Globe,Plus,X,Trash2,Pencil} from '@lucide/vue'
import './edge.css'
export default {
 props:['api'],components:{Globe,Plus,X,Trash2,Pencil},
 data:()=>({rows:[],query:'',tab:'全部',selected:'',item:null,error:'',busy:false}),
 computed:{
 filtered(){return this.rows.filter(x=>{
 const text=[x.Name,x.Registrar,x.DNSProvider,x.Owner,x.CDN?.Provider,x.CDN?.Origin,x.CDN?.CNAME,...x.Records.map(r=>r.Value)].join(' ').toLowerCase()
 return text.includes(this.query.trim().toLowerCase())&&(this.tab==='全部'||this.tab==='需关注'&&x.Warnings.length||this.tab==='已启用 CDN'&&x.CDN?.Enabled||this.tab==='未登记 CDN'&&!x.CDN||this.tab==='已暂停'&&x.CDN&&!x.CDN.Enabled)
 })},
 counts(){return [['全部',this.rows.length],['已启用 CDN',this.rows.filter(x=>x.CDN?.Enabled).length],['已暂停',this.rows.filter(x=>x.CDN&&!x.CDN.Enabled).length],['需关注',this.rows.filter(x=>x.Warnings.length).length]]}
 },
 mounted(){this.refresh();this.timer=setInterval(()=>this.refresh(),60000)},
 beforeUnmount(){clearInterval(this.timer)},
 methods:{
 async refresh(){try{this.rows=(await this.api('domains')).map(x=>({...x,Records:x.Records||[]}))}catch(e){this.error=e.message}},
 open(x){this.item=x?JSON.parse(JSON.stringify(x)):{Records:[],CDN:null};this.error='';this.$refs.form.showModal()},
 async save(){
 if(this.busy)return
 this.busy=true
 try{const r=await this.api('domains',this.item);this.$refs.form.close();this.query='';this.tab='全部';this.selected=r.ID;this.error='';await this.refresh()}catch(e){this.error=e.message}finally{this.busy=false}
 },
 async remove(x){
 if(!confirm('删除 '+x.Name+' 的本地登记、DNS 和 CDN 配置？不会变更线上服务。'))return
 try{await this.api('domains/'+x.ID,null,'DELETE');this.error='';await this.refresh()}catch(e){this.error=e.message}
 },
 match(){if(this.item.Records.length&&!confirm('用 CDN CNAME 替换草稿中的全部 DNS 记录？保存后才会生效。'))return
 this.item.Records=[{Type:'CNAME',Value:this.item.CDN.CNAME,TTL:600}]}
 },
 template:`
 <section class="edge">
 <div class="heading"><h2>域名清单</h2><button class="green" @click="open()"><Plus/>新增域名</button></div>
 <p>本地登记 · 未连接云厂商。保存不会发布 DNS 或修改线上 CDN。</p>
 <div class="totals"><button v-for="[label,n] in counts" @click="tab=label" :aria-pressed="label===tab"><span>{{label}}</span><strong>{{n}}</strong></button></div>
 <div class="filters"><input type="search" placeholder="搜索域名、服务商、源站或负责人" v-model="query"><select v-model="tab"><option v-for="x in counts">{{x[0]}}</option><option>未登记 CDN</option></select></div>
 <p class="fail" v-if="error&&!item">{{error}}</p>
 <div v-if="!filtered.length" class="empty"><Globe/><h3>{{rows.length?'没有匹配的域名':'还没有登记域名'}}</h3><p>可为每个完整域名登记解析、证书和加速配置，提前 30 天提示到期。</p></div>
 <div class="row" v-for="x in filtered" :key="x.ID">
 <button class="domain" @click="selected=selected===x.ID?'':x.ID">
 <span><strong>{{x.Name}}</strong><small>{{x.Owner||'未分配'}} · {{x.Records.length}} 条解析</small></span>
 <span>{{x.CDN?x.CDN.Provider+' · '+(x.CDN.Enabled?'启用':'暂停'):'未登记 CDN'}}<small>{{x.CDN?.Origin}}</small></span>
 <span>域名 {{x.Expiry||'日期未知'}}<small>证书 {{x.Certificate||'日期未知'}}</small></span>
 <span :class="{fail:x.Warnings.length}">{{x.Warnings.join(' · ')||'查看详情'}}</span></button>
 <div v-if="selected===x.ID" class="edgeDetail">
 <p>注册商 {{x.Registrar||'—'}}　 DNS {{x.DNSProvider||'—'}}</p>
 <div v-for="r in x.Records"><code>{{r.Type}}</code>　{{r.Value}}　<small>TTL {{r.TTL}} 秒</small></div>
 <p v-if="x.CDN">加速 CNAME　{{x.CDN.CNAME}}<br>回源　{{x.CDN.Protocol}}://{{x.CDN.Origin.includes(':')?'['+x.CDN.Origin+']':x.CDN.Origin}}:{{x.CDN.Port}}　 缓存 {{x.CDN.Cache}} 秒</p>
 <p>{{x.Notes}}</p><div class="heading"><button @click="open(x)"><Pencil/>编辑配置</button><button @click="remove(x)"><Trash2/>删除登记</button></div></div></div>
 <dialog ref="form" @close="item=null;error=''">
 <form v-if="item" @submit.prevent="save">
 <div class="heading"><h3>{{item.ID?'编辑配置':'新增域名'}}</h3><button type="button" title="取消" @click="$refs.form.close()"><X/></button></div>
 <fieldset>
 <label>完整域名<input v-model="item.Name" placeholder="www.example.com" required></label>
 <label>负责人<input v-model="item.Owner"></label>
 <label>注册商<input v-model="item.Registrar"></label>
 <label>DNS 服务商<input v-model="item.DNSProvider"></label>
 <label>域名到期日<input type="date" v-model="item.Expiry"></label>
 <label>证书到期日<input type="date" v-model="item.Certificate"></label>
 </fieldset>
 <div class="heading"><strong>DNS 记录</strong><button type="button" @click="item.Records.push({Type:'A',Value:'',TTL:600})">添加记录</button></div>
 <div class="record" v-for="(r,i) in item.Records"><select v-model="r.Type"><option v-for="t in ['A','AAAA','CNAME','TXT']">{{t}}</option></select>
 <input required v-model="r.Value" placeholder="记录值"><input type="number" required min="1" title="TTL 秒" v-model.number="r.TTL"><button type="button" title="移除记录" @click="item.Records.splice(i,1)"><X/></button></div>
 <div class="heading"><strong>CDN 加速</strong>
 <button v-if="!item.CDN" type="button" @click="item.CDN={Enabled:true,Protocol:'https',Port:443,Cache:3600}">配置 CDN</button>
 <button v-else type="button" @click="item.CDN=null">移除 CDN 配置</button></div>
 <template v-if="item.CDN">
 <fieldset>
 <label>CDN 服务商<input required v-model="item.CDN.Provider"></label>
 <label>登记状态<select v-model="item.CDN.Enabled"><option :value="true">启用</option><option :value="false">暂停</option></select></label>
 <label>加速 CNAME<input required v-model="item.CDN.CNAME"></label>
 <label>源站 IP 或域名<input required v-model="item.CDN.Origin"></label>
 <label>回源协议<select v-model="item.CDN.Protocol" @change="item.CDN.Port=item.CDN.Protocol==='https'?443:80"><option>https</option><option>http</option></select></label>
 <label>回源端口<input type="number" min="1" max="65535" required v-model.number="item.CDN.Port"></label>
 <label>缓存秒数<input type="number" min="0" max="31536000" required v-model.number="item.CDN.Cache"></label>
 <button type="button" :disabled="!item.CDN.CNAME" @click="match">填入 DNS 草稿</button>
 </fieldset>
 </template>
 <label>备注<input v-model="item.Notes" placeholder="请勿输入密钥或凭据"></label>
 <p v-if="error" class="fail">{{error}}</p>
 <button class="green" type="submit" :disabled="busy">保存到本地</button>
 </form></dialog></section>`
}
