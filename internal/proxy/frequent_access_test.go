package proxy
import "testing"
func TestFrequentAccessThresholdValidation(t *testing.T){
 for _,n:=range []int{-1,0,10,300,10000}{s,err:=MergeSecurity(SecurityConfig{},SecurityInput{FrequentAccessThreshold:&n});if err!=nil||s.FrequentAccessThreshold!=n{t.Fatalf("threshold %d: %+v %v",n,s,err)}}
 for _,n:=range []int{-2,1,9,10001}{if _,err:=MergeSecurity(SecurityConfig{},SecurityInput{FrequentAccessThreshold:&n});err==nil{t.Fatalf("accepted %d",n)}}
 s,err:=MergeSecurity(SecurityConfig{FrequentAccessThreshold:300},SecurityInput{});if err!=nil||s.FrequentAccessThreshold!=300{t.Fatal("unrelated update changed threshold")}
}
