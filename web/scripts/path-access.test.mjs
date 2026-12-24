import assert from 'node:assert/strict'
import test from 'node:test'
import {readFile} from 'node:fs/promises'
import ts from 'typescript'
const source=await readFile(new URL('../src/composables/proxy/securityDraft.ts',import.meta.url),'utf8')
const {outputText}=ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}})
const {defaultSecurityForm,loadSecurityDraft,buildSecurityPayload}=await import('data:text/javascript;base64,'+Buffer.from(outputText).toString('base64'))
test('legacy defaults to all paths and can explicitly disable restrictions',()=>{
 const form=defaultSecurityForm()
 loadSecurityDraft(form,{security:{}})
 assert.deepEqual(buildSecurityPayload(form).path_access,{enabled:false})
})
test('load, edit and save preserve independent path matching without mutating source',()=>{
 const original={enabled:true,rules:[{path:'/music/',match:'prefix'},{path:'/cover',match:'exact'}],root_redirect:true}
 const form=defaultSecurityForm()
 loadSecurityDraft(form,{security:{path_access:original}})
 assert.deepEqual(buildSecurityPayload(form).path_access,original)
 form.path_access_rules[0].path='/app/'
 assert.equal(original.rules[0].path,'/music/')
 assert.equal(buildSecurityPayload(form).path_access.rules[0].path,'/app/')
 form.path_access_enabled=false
 assert.deepEqual(buildSecurityPayload(form).path_access,{enabled:false})
})
