package certificate

import (
 "encoding/pem"
 "testing"
 "strings"
 "crypto/tls"
 pkcs12 "software.sslmate.com/src/go-pkcs12"
)

func TestMatchImportBundleFormatsAndPairs(t *testing.T){
 c1,k1:=generateTestCert("one.test");c2,k2:=generateTestCert("two.test")
 cert2,_:=pem.Decode(c2);key2,_:=pem.Decode(k2)
 out,err:=MatchImportBundle([]ImportBundleFile{
  {Name:"misleading.key",Data:c1},{Name:"different.crt",Data:k1},
  {Name:"certificate.der",Data:cert2.Bytes},{Name:"private.der",Data:key2.Bytes},
  {Name:"duplicate.pem",Data:append(append([]byte{},c1...),k1...)},
 }, "")
 if err!=nil||len(out.Pairs)!=2{t.Fatalf("bundle count=%d err=%v",len(out.Pairs),err)}
 for _,pair:=range out.Pairs{if _,err:=tls.X509KeyPair([]byte(pair.Certificate),[]byte(pair.PrivateKey));err!=nil{t.Fatal(err)}}
 if out.Pairs[0].Info.Primary!="one.test"||out.Pairs[1].Info.Primary!="two.test"{t.Fatal("incorrect pairing")}
 out,err=MatchImportBundle([]ImportBundleFile{{Name:"cert.pem",Data:c1},{Name:"wrong.key",Data:k2}},"")
 if err!=nil||len(out.Pairs)!=0||len(out.Warnings)==0{t.Fatalf("mismatch accepted: %v",err)}
}
func TestMatchImportBundlePKCS12(t *testing.T){
 c,k:=generateTestCert("pfx.test")
 cert,err:=parseCertificate(c);if err!=nil{t.Fatal(err)}
 key,err:=parsePrivateKey(k);if err!=nil{t.Fatal(err)}
 encoded,err:=pkcs12.Modern.Encode(key,cert,nil,"fixture-pass");if err!=nil{t.Fatal(err)}
 out,err:=MatchImportBundle([]ImportBundleFile{{Name:"server.pfx",Data:encoded}},"fixture-pass")
 if err!=nil||len(out.Pairs)!=1||out.Pairs[0].Info.Primary!="pfx.test"{t.Fatalf("PFX parse failed: %v",err)}
 if _,err=MatchImportBundle([]ImportBundleFile{{Name:"server.p12",Data:encoded}},"wrong");err==nil||!strings.Contains(err.Error(),"密码"){t.Fatalf("wrong password: %v",err)}
 if _,err=MatchImportBundle([]ImportBundleFile{{Name:"oversized",Data:make([]byte,(1<<20)+1)}},"");err==nil{t.Fatal("oversized file accepted")}
}
