import assert from 'node:assert/strict'
import test from 'node:test'
import {readFile} from 'node:fs/promises'
import vm from 'node:vm'
import ts from 'typescript'

const read = path => readFile(new URL('../'+path,import.meta.url),'utf8')
const bundle = source => 'data:text/javascript;base64,'+Buffer.from(ts.transpileModule(source,{
  compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}
}).outputText).toString('base64')
const mount = await read('src/utils/adminBase.ts')
const client = await read('src/api/client.ts')
const html = await read('index.html')

for (const [pathname,prefix] of [['/dashboard',''],['/app/fonux',''],['/app/fonu','/app/fonu'],['/app/fonu/certificates','/app/fonu']]) {
  test('boot, API and streams at '+pathname,async t=>{
    const base={}
    vm.runInNewContext(html.match(/<script>([\s\S]*?)<\/script>/)[1],{
      location:{pathname},document:{createElement:()=>base,head:{appendChild(){}}}
    })
    assert.equal(base.href,prefix+'/')
    const mod=bundle(mount.replace('window.location.pathname',JSON.stringify(pathname)))
    const {api}=await import(bundle(client.replace("'../utils/adminBase'",JSON.stringify(mod))))
    assert.equal(api.certificateApplyStreamURL('abc'),prefix+'/api/certificates/jobs/abc/stream')
    const calls=[]
    t.mock.method(globalThis,'fetch',async (url,init)=>{
      calls.push(url)
      assert.equal(init.mode,'same-origin')
      if (url.endsWith('/status')) return Response.json({initialized:true},{headers:{'X-Fonu-Page':'fresh'}})
      if (calls.length===1) return Response.json({}, {status:403,headers:{'X-Fonu-Refresh':'1'}})
      assert.equal(init.headers.get('X-Fonu-Page'),'fresh')
      return Response.json({message:'ok'})
    })
    await api.login('user','fixture')
    assert.deepEqual(calls,['login','status','login'].map(x=>prefix+'/api/auth/'+x))
  })
}

test('ordinary rejections are never replayed; stale proof retries once',async t=>{
  const mod=bundle(mount.replace('window.location.pathname',"'/app/fonu/'"))
  const {api}=await import(bundle(client.replace("'../utils/adminBase'",JSON.stringify(mod))))
  let attempts=0
  t.mock.method(globalThis,'fetch',async url=>{
    if(url.endsWith('/status'))return Response.json({}, {headers:{'X-Fonu-Page':'fresh'}})
    attempts++
    return Response.json({error:'denied'},{status:403,headers:attempts===1?{}:{'X-Fonu-Refresh':'1'}})
  })
  await assert.rejects(api.logout(),/denied/)
  assert.equal(attempts,1)
  await assert.rejects(api.logout(),/页面验证失败/)
  assert.equal(attempts,3)
})
