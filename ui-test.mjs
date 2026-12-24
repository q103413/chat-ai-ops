import assert from 'node:assert/strict'
import http from 'node:http'
export async function test(p){
 const by=t=>p.getByRole('button',{name:t,exact:true})
 const dialog=p.locator('dialog:not(.trend):not(.edge dialog)')
 const fill=(l,v)=>dialog.getByLabel(l).fill(v)
 const save=async()=>{await by('保存').click();await dialog.waitFor({state:'hidden'})}
 p.on('dialog',d=>d.accept())
 await by('服务器资产').click()
 await by('新增服务器').click()
 await fill('服务器名称','web01');await fill('IP 或主机名','192.0.2.50');await save()
 await p.getByText('web01',{exact:true}).waitFor()
 await p.getByTitle('编辑资产').click()
 await fill('负责人','TestOwner');await save()
 await p.getByText('TestOwner').waitFor()
 await p.getByTitle('删除资产').click()
 await p.getByText('还没有登记服务器').waitFor()
 const requests=[]
 const upstream=http.createServer(async(req,res)=>{
 let s='';for await(const b of req)s+=b
 requests.push(JSON.parse(s))
 res.writeHead(200,{'content-type':'text/event-stream'})
 const put=t=>res.write('data: '+JSON.stringify({choices:[{delta:{content:t}}]})+'\n\n')
 put('流式');setTimeout(()=>{put('成功');res.end('data: [DONE]\n\n')},550)
 })
 await new Promise(r=>upstream.listen(0,'127.0.0.1',r))
 try{
 await by('模型配置').click()
 for(let id of ['alpha','beta']){
 await by('添加模型').click()
 await fill('显示名称',id);await fill('接口完整地址','http://127.0.0.1:'+upstream.address().port+'/chat');await fill('模型 ID',id);await fill('API 密钥','test-key');await save()
 }
 await by('新建对话').click()
 await p.getByTitle('会话设置').click()
 await fill('会话标题','测试历史');await fill('长期记忆','测试独立记忆');await save()
 const ask=async(t)=>{
 await p.locator('.dock textarea').fill(t);await p.getByTitle('发送').click()
 await p.getByText('流式',{exact:true}).waitFor()
 await p.getByTitle('停止生成').waitFor({state:'hidden'})
 }
 await ask('hello-one')
 assert.equal(requests[0].model,'beta')
 assert(JSON.stringify(requests[0]).includes('测试独立记忆'))
 await p.reload();await p.getByText('流式成功').waitFor()
 await p.getByLabel('选择模型').selectOption({label:'alpha'})
 await ask('hello-two');assert.equal(requests[1].model,'alpha')
 assert(JSON.stringify(requests[1]).includes('hello-one'))
 await by('新建对话').click();await ask('hello-three')
 assert(!JSON.stringify(requests[2]).includes('hello-one'))
 assert(!JSON.stringify(requests[2]).includes('测试独立记忆'))
 await p.getByTitle('测试历史').click()
 await p.getByText('hello-two').waitFor()
 await p.getByTitle('删除会话').click()
 await p.locator('.actions').waitFor()
 await by('新建对话').click()
 }finally{upstream.close()}
}
