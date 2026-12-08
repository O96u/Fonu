package publicip

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestInterfaceAddressSelection(t *testing.T){
	makeAddr:=func(ip string,index int,flags uint32)interfaceAddress{return interfaceAddress{ip:netip.MustParseAddr(ip),index:index,flags:flags}}
	for _,ip:=range []string{"10.0.0.1","100.64.0.1","192.0.2.1","198.18.0.1","224.0.0.1","240.0.0.1","127.0.0.1"}{
		if eligibleAddress(makeAddr(ip,1,0),false){t.Errorf("accepted %s",ip)}
	}
	for _,ip:=range []string{"fe80::1","fd00::1","::1","ff02::1","2001:db8::1","3fff::1","::ffff:8.8.8.8"}{
		if eligibleAddress(makeAddr(ip,1,0),true){t.Errorf("accepted %s",ip)}
	}
	for _,flags:=range []uint32{1,8,32,64}{
		if eligibleAddress(makeAddr("240e::1",1,flags),true){t.Errorf("accepted flags %x",flags)}
	}
	addrs:=[]interfaceAddress{makeAddr("240e::5",2,0),makeAddr("240e::2",1,1),makeAddr("240e::9",1,0),makeAddr("240e::3",1,0)}
	ip,ok:=selectInterfaceAddress(addrs,1,true,netip.MustParseAddr("240e::2"))
	if !ok||ip.String()!="240e::3"{t.Fatalf("got %v %v",ip,ok)}
	ip,ok=selectInterfaceAddress(addrs,1,true,netip.MustParseAddr("240e::9"))
	if !ok||ip.String()!="240e::9"{t.Fatalf("preferred got %v %v",ip,ok)}
}

func TestResolveFamilyStrategies(t *testing.T){
	ctx:=context.Background()
	localCalls,httpCalls:=0,0
	localOK:=true
	local:=func(context.Context,string,bool)(string,string,error){
		localCalls++
		if !localOK{return "","",errors.New("no public address")}
		return "240e::1","eth0",nil
	}
	httpProbe:=func(context.Context,[]string,bool,string)(string,string,error){httpCalls++;return "240e::2","example.test",nil}
	r:=resolveFamily(ctx,"auto","",nil,true,"system",local,httpProbe)
	if r.ip!="240e::1"||localCalls!=1||httpCalls!=0{t.Fatalf("NIC result %+v",r)}
	localOK=false
	r=resolveFamily(ctx,"auto","",nil,true,"system",local,httpProbe)
	if r.ip!="240e::2"||httpCalls!=1||r.detail==""{t.Fatalf("fallback %+v",r)}
	r=resolveFamily(ctx,"nic","",nil,true,"system",local,httpProbe)
	if r.err==nil||httpCalls!=1{t.Fatalf("NIC-only %+v",r)}
	r=resolveFamily(ctx,"http","",nil,true,"system",local,httpProbe)
	if r.ip!="240e::2"||localCalls!=3||httpCalls!=2{t.Fatalf("HTTP-only %+v",r)}
}

func TestStrategyDefaults(t *testing.T){
	cfg:=DefaultNetworkConfig()
	if cfg.IPv4Method!="auto"||cfg.IPv6Method!="auto"{t.Fatal("new defaults must prefer NIC")}
	cfg.IPv4Method,cfg.IPv6Method="",""
	cfg=cfg.Normalize()
	if cfg.IPv4Method!="http"||cfg.IPv6Method!="http"{t.Fatal("legacy config must remain HTTP")}
	cfg.IPv4Method="invalid"
	if cfg.Validate()==nil{t.Fatal("invalid strategy accepted")}
}
