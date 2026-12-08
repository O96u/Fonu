package publicip

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
)

type familyResult struct {
	ip, source, detail string
	err error
}

func familyError(r familyResult) string {
	if r.err == nil { return "" }
	if r.source == "网卡" { return r.err.Error() }
	return probeError(r.err)
}

func resolveFamily(ctx context.Context, method, name string, endpoints []string, v6 bool, dns string,
	local func(context.Context,string,bool)(string,string,error),
	httpProbe func(context.Context,[]string,bool,string)(string,string,error)) familyResult {
	var detail string
	if method != "http" {
		ip, iface, err := local(ctx,name,v6)
		if err == nil { return familyResult{ip:ip,source:"网卡",detail:iface} }
		if method == "nic" { return familyResult{source:"网卡",err:err} }
		detail = "网卡回退："+err.Error()
	}
	ip, host, err := httpProbe(ctx,endpoints,v6,dns)
 if host!=""{if detail!=""{detail+="；"};detail+="检测源："+host}
	return familyResult{ip:ip,source:"HTTP",detail:detail,err:err}
}

func InterfaceNames() []string {
	names:=[]string{}
	ifaces,err:=net.Interfaces()
	if err!=nil{return names}
	for _,iface:=range ifaces {
		if iface.Flags&net.FlagLoopback==0 { names=append(names,iface.Name) }
	}
	sort.Strings(names)
	return names
}

type interfaceAddress struct {
	ip netip.Addr
	index int
	// Linux IFA flags; other platforms only supply IPv4.
	flags uint32
}

var excludedIPv4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
}
var globalV6 = netip.MustParsePrefix("2000::/3")
var excludedIPv6 = []netip.Prefix{
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func eligibleAddress(a interfaceAddress, v6 bool) bool {
	ip:=a.ip
	if !ip.IsValid() || ip.Is4In6() || ip.Is6()!=v6 || !ip.IsGlobalUnicast() || ip.IsPrivate() {return false}
	// DADFAILED, DEPRECATED, TENTATIVE; IPv6 TEMPORARY (IPv4 SECONDARY is allowed).
	if a.flags & 0x68 != 0 || (v6 && a.flags & 0x01 != 0) {return false}
	if v6 {
		if !globalV6.Contains(ip){return false}
		for _,p:=range excludedIPv6{if p.Contains(ip){return false}}
	} else {
		for _,p:=range excludedIPv4{if p.Contains(ip){return false}}
	}
	return true
}

func selectInterfaceAddress(addrs []interfaceAddress,index int,v6 bool,preferred netip.Addr) (netip.Addr,bool) {
	var best netip.Addr
	for _,a:=range addrs {
		if a.index!=index || !eligibleAddress(a,v6){continue}
		if a.ip==preferred{return a.ip,true}
		if !best.IsValid() || a.ip.Compare(best)<0 {best=a.ip}
	}
	return best,best.IsValid()
}

// routeSource asks the kernel which source it would use. UDP connect sends no
// application packet, requires no DNS and follows the process network namespace.
func routeSource(ctx context.Context,v6 bool)(netip.Addr,error){
	network,endpoint:="udp4","1.1.1.1:53"
	if v6{network,endpoint="udp6","[2606:4700:4700::1111]:53"}
	var d net.Dialer
	conn,err:=d.DialContext(ctx,network,endpoint)
	if err!=nil{return netip.Addr{},err}
	defer conn.Close()
	addr,ok:=conn.LocalAddr().(*net.UDPAddr)
	if !ok{return netip.Addr{},fmt.Errorf("unexpected local address")}
	return addr.AddrPort().Addr().Unmap(),nil
}

func interfaceIP(ctx context.Context,name string,v6 bool)(string,string,error){
	if err:=ctx.Err();err!=nil{return "","",err}
	ifaces,err:=net.Interfaces()
	if err!=nil{return "","",fmt.Errorf("无法读取网络接口")}
	addrs,err:=readInterfaceAddresses(v6)
	if err!=nil{return "","",err}
	var preferred netip.Addr
	if name=="" {
		preferred,err=routeSource(ctx,v6)
		if err!=nil{return "","",fmt.Errorf("无法确定对应协议的出口网卡")}
	}
	for _,iface:=range ifaces {
		if iface.Flags&net.FlagUp==0 || iface.Flags&net.FlagLoopback!=0 {continue}
		if name!="" {
			if iface.Name!=name{continue}
		} else {
			found:=false
			for _,a:=range addrs{if a.index==iface.Index && a.ip==preferred{found=true;break}}
			if !found{continue}
		}
		if ip,ok:=selectInterfaceAddress(addrs,iface.Index,v6,preferred);ok{return ip.String(),iface.Name,nil}
		return "","",fmt.Errorf("网卡 %s 没有合格的公网地址",iface.Name)
	}
	if name!=""{return "","",fmt.Errorf("网卡 %s 不存在或未启用",strings.TrimSpace(name))}
	return "","",fmt.Errorf("未找到出口网卡")
}
