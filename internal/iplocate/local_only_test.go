package iplocate
import("testing";"github.com/fonu/fonu/internal/config")
func TestAttributionLocalOnly(t *testing.T){
 s:=New(config.Config{DataDir:t.TempDir()})
 if got:=s.ParseRegion("192.168.1.1");got.Country!="本地"{t.Fatalf("local IP %+v",got)}
 if s.Options().CacheKey("223.5.5.5")==""{t.Fatal("missing local revision key")}
}
