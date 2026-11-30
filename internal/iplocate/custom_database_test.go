package iplocate
import "testing"
func TestCustomDatabaseFormats(t *testing.T){
 for _,tc:=range []struct{format,raw,district string}{
 {FormatOpen,"中国|四川省|成都市|电信|CN",""},
 {FormatStandard,"中国|四川|成都|武侯区|电信|CN","武侯区"},
 {FormatFull,"亚洲|中国|四川省|成都市|武侯|电信|CN","武侯"},
 {FormatCompact,"中国|四川|成都|电信|CN",""},
 }{r:=regionFromFormat(tc.raw,tc.format);if r.Country!="中国"||r.Province!="四川"||r.District!=tc.district{t.Fatalf("%s: %+v",tc.format,r)}}
 if r:=regionFromFormat("中国|四川|成都|电信|CN",FormatStandard);r.Country!=""{t.Fatalf("free database misinterpreted as district: %+v",r)}
}
