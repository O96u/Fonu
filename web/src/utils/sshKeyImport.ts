import {readImportArchive} from './importArchive'
export type SSHKeyCandidate = {name:string; content:string; format:string}
export function keyFormat(content:string):string {
 const s=content.trim()
 if(/^PuTTY-User-Key-File-[23]:/.test(s))return 'PPK'
 const kind=s.match(/^-----BEGIN (OPENSSH PRIVATE KEY|RSA PRIVATE KEY|EC PRIVATE KEY|DSA PRIVATE KEY|PRIVATE KEY|ENCRYPTED PRIVATE KEY)-----/)
 if(!kind||!s.endsWith('-----END '+kind[1]+'-----'))return ''
 return kind[1]==='RSA PRIVATE KEY'?'RSA':kind[1]==='EC PRIVATE KEY'?'ECDSA':kind[1]==='OPENSSH PRIVATE KEY'?'OpenSSH':kind[1]==='ENCRYPTED PRIVATE KEY'?'加密 PKCS#8':kind[1]==='DSA PRIVATE KEY'?'DSA':'PKCS#8'
}
function candidate(name:string,bytes:Uint8Array):SSHKeyCandidate|null{
 const content=new TextDecoder().decode(bytes).replace(/^\uFEFF/,'').trim()
 const format=keyFormat(content)
 return format?{name,content,format}:null
}
export async function readSSHKeyFile(file:File):Promise<SSHKeyCandidate[]>{
 const entries=await readImportArchive(file)
 const keys=entries.map(e=>candidate(e.name,e.bytes)).filter((k):k is SSHKeyCandidate=>!!k)
 if(!keys.length)throw Error(/\.zip$/i.test(file.name)?'ZIP 中未找到 SSH 私钥，请确认包含私钥而非公钥':'未识别到私钥。公钥（.pub）、证书或其他文件不能用于 SSH 登录。')
 return keys
}
