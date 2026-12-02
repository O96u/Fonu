package iplocate
import "testing"
func TestLocalRevisionCacheIsolation(t *testing.T){
 a,b:=LocalOptions{LocalRevision:"a"},LocalOptions{LocalRevision:"b"}
 if a.CacheKey("1.1.1.1")==b.CacheKey("1.1.1.1"){t.Fatal("cache namespace collision")}
}
