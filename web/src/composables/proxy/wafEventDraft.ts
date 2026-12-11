// Only already-redacted structural names from WAF diagnostics are eligible.
// Never use a matched value, arbitrary user-supplied key, or hidden path as a suggestion.
const safeSegments=new Set('api v1 v2 v3 sync accounts revision-date identity connect token login logout register upload uploads download files images assets static send events event track collect comments comment health healthz index.html favicon.ico websocket notifications hub admin auth data search rpc users status config settings twikoo umami'.split(' '))
const safeFields=new Set('authorization cookie set-cookie user-agent accept accept-language accept-encoding content-type content-length host origin referer x-forwarded-for x-real-ip q query url referrer title name email username password token access_token refresh_token id data payload content message text file filename path session sessionid jwt code event page search'.split(' '))
const cookieFields=new Set('_ga _gid _gat _gcl_au _fbp __cf_bm _cfuvid cf_clearance session sessionid csrftoken XSRF-TOKEN PHPSESSID JSESSIONID'.split(' '))
export const eventFieldVariables=['ARGS','ARGS_GET','ARGS_POST','REQUEST_COOKIES','REQUEST_HEADERS']
export function safeEventPath(value:unknown):string{
 if(typeof value!=='string'||value.length>256||!value.startsWith('/')||value.includes('//'))return ''
 return value.split('/').every(part=>!part||safeSegments.has(part))?value:''
}
export function safeEventField(variable:string,value:unknown):string{
 if(typeof value!=='string'||!eventFieldVariables.includes(variable)||!/^[A-Za-z0-9_.$-]{1,48}$/.test(value))return ''
 return safeFields.has(value.toLowerCase())||(variable==='REQUEST_COOKIES'&&cookieFields.has(value))?value:''
}
export function safeEventVariable(value:unknown):string{
 return typeof value==='string'&&[...eventFieldVariables,'ARGS_NAMES','REQUEST_COOKIES_NAMES','REQUEST_HEADERS_NAMES','REQUEST_BODY','REQUEST_URI','REQUEST_FILENAME','REQUEST_METHOD'].includes(value)?value:''
}
