import assert from 'node:assert/strict'
import test from 'node:test'
import {readFile} from 'node:fs/promises'
import ts from 'typescript'
const source=(await readFile(new URL('../src/utils/version.ts',import.meta.url),'utf8')).replace(/import \{ GITHUB_REPO \} from ['"][^'"]+['"]/,"const GITHUB_REPO='O96u/Fonu'").replace("from 'markdown-it'",'from '+JSON.stringify(import.meta.resolve('markdown-it')))
const {outputText}=ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}})
const {compareVersions,isNewerVersion,pickReleaseNotes,renderReleaseMarkdown,formatVersionDisplay,isValidVersion}=await import('data:text/javascript;base64,'+Buffer.from(outputText).toString('base64'))
test('stable ignores beta and beta can upgrade to stable',()=>{
 assert.equal(isNewerVersion('2.0.2-beta.3','2.0.1'),false)
 assert.equal(isNewerVersion('2.0.2','2.0.2-beta.3'),true)
 assert.equal(isNewerVersion('2.0.2-beta.10','2.0.2-beta.3'),true)
 assert.equal(compareVersions('2.0.2-rc.1','2.0.2-beta.3'),1)
 const notes=[{version:'2.0.2-beta.3',prerelease:true},{version:'2.0.1'},{version:'2.0.0'}]
 assert.deepEqual(pickReleaseNotes(notes,'2.0.1').map(x=>x.version),['2.0.1','2.0.0'])
 assert.equal(pickReleaseNotes(notes,'2.0.2-beta.2')[0].version,'2.0.2-beta.3')
})

test('parallel major versions never trigger cross-major updates',()=>{
 assert.equal(isNewerVersion('3.0.0','2.0.2'),false)
 assert.equal(isNewerVersion('3.0.0-beta.1','2.0.2-beta.3'),false)
 assert.equal(isNewerVersion('2.9.0','3.0.0-beta.1'),false)
 const notes=[{version:'3.0.0'},{version:'3.0.1-beta.1',prerelease:true},{version:'2.0.3'},{version:'2.0.4-beta.1',prerelease:true}]
 assert.deepEqual(pickReleaseNotes(notes,'2.0.2').map(x=>x.version),['2.0.3'])
 assert.deepEqual(pickReleaseNotes(notes,'3.0.0-beta.1').map(x=>x.version),['3.0.1-beta.1','3.0.0'])
})

test('2.0 Nginx and 2.1 native release tracks are independent',()=>{
 assert.equal(isNewerVersion('2.1.0','2.0.9'),false)
 assert.equal(isNewerVersion('2.1.0-beta.1','2.0.3-beta.1'),false)
 assert.equal(isNewerVersion('2.0.9','2.1.0-beta.1'),false)
 assert.equal(isNewerVersion('2.1.0','2.1.0-beta.1'),true)
 assert.equal(isNewerVersion('2.1.1','2.1.0'),true)
 const notes=[{version:'2.1.1-beta.1',prerelease:true},{version:'2.1.0'},{version:'2.0.4-beta.1',prerelease:true},{version:'2.0.3'}]
 assert.deepEqual(pickReleaseNotes(notes,'2.0.2').map(x=>x.version),['2.0.3'])
 assert.deepEqual(pickReleaseNotes(notes,'2.0.3-beta.1').map(x=>x.version),['2.0.4-beta.1','2.0.3'])
 assert.deepEqual(pickReleaseNotes(notes,'2.1.0-beta.1').map(x=>x.version),['2.1.1-beta.1','2.1.0'])
})

test('beta.19 receives beta.20 on its own track',()=>{
 assert.equal(isNewerVersion('3.0.0-beta.20','3.0.0-beta.19'),true)
 assert.equal(isNewerVersion('3.0.0-beta.20','3.0.0'),false)
 assert.equal(isNewerVersion('2.0.2','3.0.0-beta.19'),false)
})

 test('release markdown does not reparse generated tags inside attributes',()=>{
 const html=renderReleaseMarkdown('[safe](https://example.test/`x`) **ok** <img src=x onerror=alert(1)>')
 assert.match(html,/<a href="https:\/\/example\.test\/(?:`x`|%60x%60)"/i)
 assert.doesNotMatch(html,/<img|href="[^"]*<code>/)
 assert.match(html,/<strong>ok<\/strong>/)
 })

 test('footer uses the same version grammar as update comparisons',()=>{
 assert.deepEqual(formatVersionDisplay('v3.0.0'),{core:'v3.0.0',label:''})
 assert.deepEqual(formatVersionDisplay('3.0.0-beta.27+build.1'),{core:'v3.0.0',label:'Beta 27'})
 assert.deepEqual(formatVersionDisplay('3.0.0-rc.2'),{core:'v3.0.0',label:'RC 2'})
 assert.deepEqual(formatVersionDisplay('3.0.0-pr.9'),{core:'v3.0.0',label:'PR 9'})
 assert.equal(isValidVersion('invalid'),false)
 assert.equal(isNewerVersion('3.0.0','invalid'),false)
 assert.deepEqual(pickReleaseNotes([{version:'invalid'},{version:'3.0.0'}],'3.0.0').map(n=>n.version),['3.0.0'])
 })

test('release markdown renders tables, alignment and common document structures',()=>{
 const html=renderReleaseMarkdown('# 安装与升级\n\n| 文件 | 说明 |\n| --- | :---: |\n| \x60fonu.fpk\x60 | **开发者签名** |\n| SHA256SUMS.txt | 校验 |\n\n> 注意事项\n\n1. 备份\n2. 安装\n\n- 一级\n  - 二级\n\n~~旧版本~~\n\n---\n\n\x60\x60\x60sh\nls -lah\n\x60\x60\x60')
 assert.match(html,/<table>/)
 assert.match(html,/<thead>[\s\S]*<th>文件<\/th>/)
 assert.match(html,/<td><code>fonu\.fpk<\/code><\/td>/)
 assert.match(html,/<strong>开发者签名<\/strong>/)
 assert.match(html,/<blockquote>/)
 assert.match(html,/<ol>/)
 assert.match(html,/<ul>[\s\S]*<ul>/)
 assert.match(html,/<s>旧版本<\/s>/)
 assert.match(html,/<hr\s*\/?>/)
 assert.match(html,/<pre><code class="language-sh">ls -lah/)
})
test('release markdown rejects executable links and raw HTML without loading images',()=>{
 const html=renderReleaseMarkdown('[bad](javascript:alert(1)) [encoded](java&#x73;cript:alert(1)) [ok](https://example.test/a?q=1&b=2)\n\n<img src=x onerror=alert(1)>\n\n![remote](https://example.test/pixel.png)\n\n<script>alert(1)</script>')
 assert.doesNotMatch(html,/<script|<img|href="javascript:/i)
 assert.match(html,/href="https:\/\/example\.test\/a\?q=1&amp;b=2"/)
 assert.match(html,/rel="noopener noreferrer"/)
 assert.match(html,/target="_blank"/)
 assert.match(html,/remote/)
})
