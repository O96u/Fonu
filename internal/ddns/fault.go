package ddns

type ddnsFault struct{code string;err error}
func(e *ddnsFault)Error()string{return e.err.Error()}
func(e *ddnsFault)Unwrap()error{return e.err}

// Preserve all independent address-family errors, not just the last one.
func appendDDNSFaults(out []string,err error)[]string{
 if err==nil{return out}
 if e,ok:=err.(*ddnsFault);ok{return append(out,e.code)}
 if e,ok:=err.(interface{Unwrap()[]error});ok{
  for _,child:=range e.Unwrap(){out=appendDDNSFaults(out,child)}
  return out
 }
 return append(out,"provider")
}
