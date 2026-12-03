// Local-only key import. No archive or unselected key is sent to the server.
const maxArchive = 4 * 1024 * 1024
const maxKey = 1024 * 1024
const maxTotal = 8 * 1024 * 1024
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
function crc32(bytes:Uint8Array){
 let crc=0xffffffff
 for(const b of bytes){crc^=b;for(let j=0;j<8;j++)crc=(crc>>>1)^((crc&1)?0xedb88320:0)}
 return (crc^0xffffffff)>>>0
}
async function expand(data:ArrayBuffer,method:number,size:number){
 if(method===0){if(data.byteLength!==size)throw Error('ZIP 文件大小不匹配');return new Uint8Array(data)}
 if(method!==8)throw Error('ZIP 压缩算法不支持，请先解压')
 if(typeof DecompressionStream==='undefined')throw Error('当前浏览器不支持 ZIP 解压，请先解压')
 const reader=new Blob([data]).stream().pipeThrough(new DecompressionStream('deflate-raw')).getReader()
 const result=new Uint8Array(size);let offset=0
 try{
  while(true){const {value,done}=await reader.read();if(done)break;if(offset+value.length>size){await reader.cancel();throw Error('ZIP 解压大小超限')}result.set(value,offset);offset+=value.length}
 }finally{reader.releaseLock()}
 if(offset!==size)throw Error('ZIP 解压大小不匹配')
 return result
}
export async function readSSHKeyFile(file:File):Promise<SSHKeyCandidate[]>{
 if(file.size>maxArchive)throw Error('文件不能超过 4 MiB')
 const buffer=await file.arrayBuffer(),view=new DataView(buffer),n=buffer.byteLength
 const u16=(i:number)=>view.getUint16(i,true),u32=(i:number)=>view.getUint32(i,true)
 const zip=n>=4&&(u32(0)===0x04034b50||u32(0)===0x06054b50)||/\.zip$/i.test(file.name)
 if(!zip){
  if(n>maxKey)throw Error('私钥文件不能超过 1 MiB')
  const key=candidate(file.name,new Uint8Array(buffer))
  if(!key)throw Error('未识别到私钥。公钥（.pub）、证书或其他文件不能用于 SSH 登录。')
  return [key]
 }
 let end=-1
 for(let i=n-22;i>=Math.max(0,n-65557);i--){if(u32(i)===0x06054b50&&i+22+u16(i+20)===n){end=i;break}}
 if(end<0||u16(end+4)||u16(end+6)||u16(end+8)!==u16(end+10))throw Error('ZIP 已损坏或为分卷压缩包')
 const count=u16(end+10),centralSize=u32(end+12),central=u32(end+16)
 if(count>100||central+centralSize!==end)throw Error('ZIP 文件过多或格式不支持')
 let pos=central,total=0;const keys:SSHKeyCandidate[]=[]
 for(let i=0;i<count;i++){
  if(pos+46>end||u32(pos)!==0x02014b50)throw Error('ZIP 目录损坏')
  const flags=u16(pos+8),method=u16(pos+10),checksum=u32(pos+16),packed=u32(pos+20),size=u32(pos+24),nameLen=u16(pos+28),extra=u16(pos+30),comment=u16(pos+32),local=u32(pos+42)
  if(pos+46+nameLen+extra+comment>end)throw Error('ZIP 目录损坏')
  const name=new TextDecoder().decode(buffer.slice(pos+46,pos+46+nameLen))
  pos+=46+nameLen+extra+comment
  if(flags&1)throw Error('ZIP 已加密，请先在本地解压再导入')
  total+=size
  if(total>maxTotal||size>maxKey)throw Error('ZIP 解压大小超限（总计 8 MiB，单文件 1 MiB）')
  if(name.endsWith('/')||name.startsWith('__MACOSX/')||/\.(pub|zip|gz|tar|rar|7z)$/i.test(name))continue
  if(local+30>central||u32(local)!==0x04034b50||u16(local+6)!==flags||u16(local+8)!==method)throw Error('ZIP 文件头损坏')
  const start=local+30+u16(local+26)+u16(local+28)
  if(start>central||start+packed>central)throw Error('ZIP 文件内容损坏')
  const bytes=await expand(buffer.slice(start,start+packed),method,size)
  if(crc32(bytes)!==checksum)throw Error('ZIP 文件校验失败')
  const key=candidate(name,bytes);if(key)keys.push(key)
 }
 if(pos!==end)throw Error('ZIP 目录大小异常')
 if(!keys.length)throw Error('ZIP 中未找到 SSH 私钥，请确认包含私钥而非公钥')
 return keys
}
