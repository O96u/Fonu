package iplocate
import("testing";"github.com/fonu/fonu/internal/config")
func TestGeoHistoryPersistentBounded(t *testing.T){
 cfg:=config.Config{DataDir:t.TempDir()};s:=New(cfg)
 for i:=0;i<25;i++{s.RecordGeoUpdate("xdb","IPv4","refresh",true)}
 s.RecordGeoUpdate("apnic","","apply",false)
 h:=New(cfg).GeoUpdateHistory()
 if len(h)!=20||h[0].Success||h[0].Source!="apnic"||h[1].Family!="IPv4"{t.Fatalf("unexpected history %+v",h)}
}
