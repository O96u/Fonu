package iplocate

import("fmt";"net";"net/url";"strings")

// Validate legacy dataset configuration only; no per-IP network lookup exists.
func ValidateRemoteURL(raw string) error {
	u,err:=url.Parse(strings.TrimSpace(raw))
	if err!=nil||u.Hostname()==""||(u.Scheme!="http"&&u.Scheme!="https")||u.User!=nil||u.Fragment!=""||len(raw)>2048{return fmt.Errorf("请输入有效的 HTTP/HTTPS 批量查询地址")}
	return nil
}

func IsPublicIP(ip string)bool{
	p:=net.ParseIP(strings.TrimSpace(ip))
	if p==nil||!p.IsGlobalUnicast()||p.IsPrivate()||p.IsLoopback()||p.IsLinkLocalUnicast(){return false}
	if v4:=p.To4();v4!=nil&&v4[0]==100&&v4[1]>=64&&v4[1]<=127{return false}
	return true
}
