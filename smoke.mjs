import {chromium} from 'playwright-core'
import assert from 'node:assert/strict'
import {spawn} from 'node:child_process'
import fs from 'node:fs/promises'
import path from 'node:path'
const cwd=await fs.mkdtemp('.tools/smoke-')
await fs.cp(process.env.DIST||'dist',cwd+'/dist',{recursive:true})
const server=spawn(path.resolve(process.env.BIN||'forrest.exe'),[],{cwd,windowsHide:true,stdio:'inherit',env:{...process.env,AI_URL:'',ALERT_TOKEN:''}})
try{
await new Promise(r=>setTimeout(r,600))
if(server.exitCode!==null)throw Error('port busy')
const b=await chromium.launch({channel:'chrome',headless:true})
try{
 const p=await b.newPage({viewport:{width:1380,height:850}})
 const errors=[]
 p.on('pageerror',e=>{console.error(e);errors.push(e.message)})
 p.setDefaultTimeout(5000)
 await p.goto("http://127.0.0.1:17890")
 await p.getByText("服务在线",{exact:false}).waitFor()
 await p.screenshot({path:'.tools/home.png'})
 await p.locator('.actions button').last().click()
 assert.match(await p.locator('code').first().innerText(),/runtime_info/)
 await p.locator('.lab button').click()
 await p.locator('.detail button').click()
 await p.getByText(/E4 · 应用/).waitFor()
 await p.locator('.lab button').click()
 await p.getByText(/尚未验证业务恢复/).waitFor()
 await (await import('./ui-test.mjs')).test(p)
 await (await import('./edge-test.mjs')).testEdge(p)
 await (await import('./business-test.mjs')).testBusiness(p)
 await p.setViewportSize({width:390,height:844})
 await p.reload()
 await p.locator('.actions').waitFor()
 assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
 assert.deepEqual(errors,[])
 console.log("PASS UI")
}finally{await b.close()}

}finally{server.kill()}
