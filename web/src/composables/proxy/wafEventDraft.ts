// Only already-redacted structural names from WAF diagnostics are eligible.
// Never use a matched value, arbitrary user-supplied key, or hidden path as a suggestion.
import schema from '../../wafschema/fields.json'
const safeSegments=new Set(schema.safeSegments)
const safeFields=new Set(schema.safeFields)
const cookieFields=new Set(schema.cookieFields)
const jsonFields=new Set(schema.jsonFields)
export const eventFieldVariables=['ARGS','ARGS_GET','ARGS_POST','REQUEST_COOKIES','REQUEST_HEADERS']
export function safeEventPath(value:unknown):string{
 if(typeof value!=='string'||value.length>256||!value.startsWith('/')||value.includes('//'))return ''
 return value.split('/').every(part=>!part||safeSegments.has(part))?value:''
}
export function safeEventField(variable:string,value:unknown):string{
 if(typeof value!=='string'||!eventFieldVariables.includes(variable)||!/^[A-Za-z0-9_.$-]{1,48}$/.test(value))return ''
 if(variable.startsWith('ARGS')&&value.startsWith('json.')){
  const parts=value.slice(5).split('.')
  return parts.length<=7&&parts.every(p=>jsonFields.has(p.toLowerCase())||/^(0|[1-9][0-9]{0,2})$/.test(p))?value:''
 }
 return safeFields.has(value.toLowerCase())||(variable==='REQUEST_COOKIES'&&cookieFields.has(value))?value:''
}
export function safeEventVariable(value:unknown):string{
 return typeof value==='string'&&[...eventFieldVariables,'ARGS_NAMES','REQUEST_COOKIES_NAMES','REQUEST_HEADERS_NAMES','REQUEST_BODY','REQUEST_URI','REQUEST_FILENAME','REQUEST_METHOD'].includes(value)?value:''
}
