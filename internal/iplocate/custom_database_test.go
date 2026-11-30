package iplocate
import (
 "testing"
 "context"
 "strings"
 "os"
 "path/filepath"
 "github.com/fonu/fonu/internal/config"
)
func TestCustomDatabaseFormats(t *testing.T){
 for _,tc:=range []struct{format,raw,district string}{
 {FormatOpen,"中国|四川省|成都市|电信|CN",""},
 {FormatStandard,"中国|四川|成都|武侯区|电信|CN","武侯区"},
 {FormatFull,"亚洲|中国|四川省|成都市|武侯|电信|CN","武侯"},
 {FormatCompact,"中国|四川|成都|电信|CN",""},
 }{r:=regionFromFormat(tc.raw,tc.format);if r.Country!="中国"||r.Province!="四川"||r.District!=tc.district{t.Fatalf("%s: %+v",tc.format,r)}}
 if r:=regionFromFormat("中国|四川|成都|电信|CN",FormatStandard);r.Country!=""{t.Fatalf("free database misinterpreted as district: %+v",r)}
}

func TestInvalidXDBImportDoesNotPublish(t *testing.T){
 s:=New(config.Config{DataDir:t.TempDir()})
 if err:=s.ImportDatabase(context.Background(),false,FormatStandard,"223.5.5.5",strings.NewReader("invalid"));err==nil{t.Fatal("invalid import accepted")}
 if _,err:=os.Stat(s.selectionPath(false));!os.IsNotExist(err){t.Fatalf("selection created: %v",err)}
 files,_:=filepath.Glob(filepath.Join(filepath.Dir(s.DBPath()),"custom-v4-*"))
 if len(files)!=0{t.Fatalf("staging files leaked: %v",files)}
}
