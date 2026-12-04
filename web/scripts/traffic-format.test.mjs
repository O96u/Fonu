import assert from 'node:assert/strict'
import test from 'node:test'
import {readFile} from 'node:fs/promises'
import ts from 'typescript'
const source=await readFile(new URL('../src/utils/format.ts',import.meta.url),'utf8')
const {outputText}=ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}})
const {formatTrafficTotal,formatExactBytes,formatRate}=await import('data:text/javascript;base64,'+Buffer.from(outputText).toString('base64'))
test('cumulative labels resolve smaller changes without changing rate formatting',()=>{
 assert.equal(formatTrafficTotal(20*1024**3),'20.000 GB')
 assert.equal(formatTrafficTotal(20*1024**3+1024**2),'20.001 GB')
 assert.equal(formatTrafficTotal(112*1024**2+512*1024),'112.50 MB')
 assert.equal(formatTrafficTotal(0),'0 B')
 assert.equal(formatExactBytes(21474836480),'21,474,836,480 B')
 assert.equal(formatExactBytes(undefined),'—')
 assert.equal(formatRate(207*1024),'207 KB/s')
})
