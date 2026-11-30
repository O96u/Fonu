package iplocate

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/netip"
	"reflect"
	"testing"
)

func TestRangeCIDRs(t *testing.T) {
	for _, tc := range []struct{ lo, hi string; want []string }{
		{"192.0.2.1","192.0.2.6",[]string{"192.0.2.1/32","192.0.2.2/31","192.0.2.4/31","192.0.2.6/32"}},
		{"0.0.0.0","255.255.255.255",[]string{"0.0.0.0/0"}},
		{"::","ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff",[]string{"::/0"}},
		{"ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff","ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff",[]string{"ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128"}},
	} {
		prefixes, err := appendRangeCIDRs(nil,netip.MustParseAddr(tc.lo),netip.MustParseAddr(tc.hi))
		if err != nil {t.Fatal(err)}
		var got []string
		for _, p := range prefixes {got=append(got,p.String())}
		if !reflect.DeepEqual(got,tc.want){t.Fatalf("%s-%s: %v != %v",tc.lo,tc.hi,got,tc.want)}
	}
}

func testXDB(v6 bool) []byte {
	raw := []byte("中国|四川省|成都市|武侯区|电信")
	width, family := 4, uint16(4)
	if v6 {width,family=16,6}
	start := xdbDataOffset+len(raw)
	stride := width*2+6
	data := make([]byte,start+stride)
	binary.LittleEndian.PutUint16(data[0:],3)
	binary.LittleEndian.PutUint16(data[2:],1)
	binary.LittleEndian.PutUint32(data[8:],uint32(start))
	binary.LittleEndian.PutUint32(data[12:],uint32(start))
	binary.LittleEndian.PutUint16(data[16:],family)
	binary.LittleEndian.PutUint16(data[18:],4)
	copy(data[xdbDataOffset:],raw)
	r := data[start:]
	if v6 {
		copy(r,netip.MustParseAddr("2001:db8::").AsSlice())
		copy(r[width:],netip.MustParseAddr("2001:db8::ff").AsSlice())
	} else {
		binary.LittleEndian.PutUint32(r,0xc0000200)
		binary.LittleEndian.PutUint32(r[width:],0xc00002ff)
	}
	binary.LittleEndian.PutUint16(r[width*2:],uint16(len(raw)))
	binary.LittleEndian.PutUint32(r[width*2+2:],xdbDataOffset)
	return data
}

func TestGenerateXDBCIDRs(t *testing.T) {
	match := func(r Region)bool{return r.Country=="中国"&&r.Province=="四川"&&r.City=="成都市"&&r.District=="武侯区"&&r.ISP=="电信"}
	for _, v6 := range []bool{false,true} {
		data := testXDB(v6)
		want := "192.0.2.0/24"
		if v6 {want="2001:db8::/120"}
		got,err:=generateXDBCIDRs(context.Background(),bytes.NewReader(data),int64(len(data)),v6,FormatStandard,match)
		if err!=nil||len(got)!=1||got[0].String()!=want{t.Fatalf("v6=%v got=%v err=%v",v6,got,err)}
		got,err=generateXDBCIDRs(context.Background(),bytes.NewReader(data),int64(len(data)),v6,FormatStandard,func(Region)bool{return false})
		if err!=nil||len(got)!=0{t.Fatalf("nonmatching: %v %v",got,err)}
		data[len(data)-1]=0xff
		got,err=generateXDBCIDRs(context.Background(),bytes.NewReader(data),int64(len(data)),v6,FormatStandard,match)
		if err==nil||got!=nil{t.Fatalf("corrupt pointer accepted: %v %v",got,err)}
	}
	ctx,cancel:=context.WithCancel(context.Background());cancel()
	data:=testXDB(false)
	if got,err:=generateXDBCIDRs(ctx,bytes.NewReader(data),int64(len(data)),false,FormatStandard,match);err==nil||got!=nil{t.Fatal("canceled generation accepted")}
}
