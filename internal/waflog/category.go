package waflog

// Classify by official CRS request file group. One primary category per
// request keeps distribution counts additive; evaluation rules are not attacks.
var Categories=[]string{"sql_injection","xss","lfi","rfi","rce","method_policy","content_type_policy","protocol","protocol_attack","multipart","scanner","php","generic","session_fixation","java","parser","custom","path_traversal","response_leakage","other"}
func categoryForID(id int)string{
 if id>=100000&&id<=199999{return "custom"}
 switch id{case 200002,200003,200004,200005,200009:return "parser";case 920420:return "content_type_policy"}
 switch id/1000{case 911:return "method_policy";case 913:return "scanner";case 920:return "protocol";case 921:return "protocol_attack";case 922:return "multipart";case 930:return "lfi";case 931:return "rfi";case 932:return "rce";case 933:return "php";case 934:return "generic";case 941:return "xss";case 942:return "sql_injection";case 943:return "session_fixation";case 944:return "java";case 950,951,952,953,954,955,956:return "response_leakage"}
 return "other"
}
func CategoryForRules(ids []int)string{
 result:="other";rank:=len(Categories)
 for _,id:=range ids{c:=categoryForID(id);for i,k:=range Categories{if c==k&&i<rank{rank=i;result=c;break}}}
 return result
}
func ValidCategory(c string)bool{for _,k:=range Categories{if c==k{return true}};return false}
