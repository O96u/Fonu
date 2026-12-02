package api
import("bytes";"image";"image/png";"testing")
func TestNormalizeCustomIcon(t *testing.T){
 src:=testIconPNG(t)
 got,err:=normalizeCustomIcon(src);if err!=nil||faviconImageMIME(got)!="image/png"{t.Fatalf("normalize: %v",err)}
 for _,bad:=range [][]byte{nil,[]byte("<svg onload='alert(1)'/>"),make([]byte,faviconMax+1)}{if _,err=normalizeCustomIcon(bad);err==nil{t.Fatal("invalid image accepted")}}
 var b bytes.Buffer
 if err=png.Encode(&b,image.NewRGBA(image.Rect(0,0,513,1)));err!=nil{t.Fatal(err)}
 if _,err=normalizeCustomIcon(b.Bytes());err==nil{t.Fatal("oversized dimensions accepted")}
}
