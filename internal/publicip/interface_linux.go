package publicip

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"syscall"
)

// Read kernel address metadata, including extended IFA_FLAGS, without root.
func readInterfaceAddresses(v6 bool)([]interfaceAddress,error){
	family:=syscall.AF_INET
	if v6{family=syscall.AF_INET6}
	rib,err:=syscall.NetlinkRIB(syscall.RTM_GETADDR,family)
	if err!=nil{return nil,fmt.Errorf("无法读取网卡地址状态: %w",err)}
	msgs,err:=syscall.ParseNetlinkMessage(rib)
	if err!=nil{return nil,fmt.Errorf("无法解析网卡地址状态: %w",err)}
	var out []interfaceAddress
	for _,m:=range msgs{
		if m.Header.Type!=syscall.RTM_NEWADDR || len(m.Data)<syscall.SizeofIfAddrmsg || int(m.Data[0])!=family{continue}
		index:=int(binary.NativeEndian.Uint32(m.Data[4:8]))
		flags:=uint32(m.Data[2])
		attrs,err:=syscall.ParseNetlinkRouteAttr(&m)
		if err!=nil{return nil,fmt.Errorf("无法解析网卡属性: %w",err)}
		var address,local netip.Addr
		for _,a:=range attrs{
			switch a.Attr.Type{
			case syscall.IFA_ADDRESS:
				address,_=netip.AddrFromSlice(a.Value)
			case syscall.IFA_LOCAL:
				local,_=netip.AddrFromSlice(a.Value)
			case 8: // IFA_FLAGS
				if len(a.Value)>=4{flags=binary.NativeEndian.Uint32(a.Value[:4])}
			}
		}
		if local.IsValid(){address=local}
		if address.IsValid(){out=append(out,interfaceAddress{ip:address,index:index,flags:flags})}
	}
	return out,nil
}
