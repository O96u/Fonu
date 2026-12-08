//go:build !linux

package publicip

import (
	"fmt"
	"net"
	"net/netip"
)

// Without reliable IPv6 address-state metadata, prefer HTTP rather than
// publish a temporary or deprecated IPv6 address.
func readInterfaceAddresses(v6 bool)([]interfaceAddress,error){
	if v6{return nil,fmt.Errorf("当前平台不支持可靠的 IPv6 网卡状态读取")}
	ifaces,err:=net.Interfaces()
	if err!=nil{return nil,fmt.Errorf("无法读取网络接口")}
	var out []interfaceAddress
	for _,iface:=range ifaces{
		addrs,err:=iface.Addrs()
		if err!=nil{continue}
		for _,addr:=range addrs{
			p,err:=netip.ParsePrefix(addr.String())
			if err==nil && p.Addr().Is4(){out=append(out,interfaceAddress{ip:p.Addr(),index:iface.Index})}
		}
	}
	return out,nil
}
