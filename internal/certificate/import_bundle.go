package certificate

import (
 "bytes"
 "crypto"
 "crypto/sha256"
 "crypto/x509"
 "encoding/pem"
 "fmt"
 "strings"
 "path/filepath"
 pkcs12 "software.sslmate.com/src/go-pkcs12"
)

type ImportBundleFile struct {
 Name string `json:"name"`
 Data []byte `json:"data"`
}
type ImportBundlePair struct {
 Info ImportInfo `json:"info"`
 Certificate string `json:"certificate"`
 PrivateKey string `json:"private_key"`
 Error string `json:"error,omitempty"`
}
type ImportBundleResult struct {
 Pairs []ImportBundlePair `json:"pairs"`
 Warnings []string `json:"warnings"`
}

// MatchImportBundle never relies on file names to associate a key with a certificate.
func MatchImportBundle(files []ImportBundleFile,password string)(ImportBundleResult,error){
 out:=ImportBundleResult{Pairs:[]ImportBundlePair{},Warnings:[]string{}}
 if len(files)==0||len(files)>100{return out,fmt.Errorf("请选择 1–100 个文件")}
 if len(password)>1024{return out,fmt.Errorf("容器密码过长")}
 var certs []*x509.Certificate
 var keys []crypto.PrivateKey
 seenCert:=map[[32]byte]bool{}
 total:=0
 addCert:=func(c *x509.Certificate){id:=sha256.Sum256(c.Raw);if !seenCert[id]{seenCert[id]=true;certs=append(certs,c)}}
 for _,file:=range files{
  total+=len(file.Data)
  if total>8<<20||len(file.Data)>1<<20{return out,fmt.Errorf("文件大小超限：单文件 1 MiB，总计 8 MiB")}
  if len(file.Name)>512{return out,fmt.Errorf("文件名过长")}
  ext:=strings.ToLower(filepath.Ext(file.Name))
  if ext==".pfx"||ext==".p12"{
   key,cert,chain,err:=pkcs12.DecodeChain(file.Data,password)
   if err!=nil||cert==nil||key==nil{return out,fmt.Errorf("PFX/P12 解密失败：请检查容器密码及格式")}
   addCert(cert);for _,ca:=range chain{addCert(ca)};keys=append(keys,key)
  }else{
   rest:=file.Data;recognized:=false
   for {
    block,next:=pem.Decode(rest);if block==nil{break};rest=next
    switch block.Type{
    case "CERTIFICATE":
     c,err:=x509.ParseCertificate(block.Bytes);if err!=nil{return out,fmt.Errorf("证书 PEM 无效：%s",file.Name)};addCert(c);recognized=true
    case "RSA PRIVATE KEY","EC PRIVATE KEY","PRIVATE KEY":
     k,err:=parsePrivateKey(pem.EncodeToMemory(block));if err!=nil{return out,fmt.Errorf("私钥 PEM 无效或已加密：%s",file.Name)};keys=append(keys,k);recognized=true
    case "ENCRYPTED PRIVATE KEY":
     return out,fmt.Errorf("加密 PEM 私钥请先解密，PFX/P12 可直接填写容器密码")
    }
   }
   if !recognized{
    if c,err:=x509.ParseCertificate(file.Data);err==nil{addCert(c);recognized=true
    }else if k,err:=x509.ParsePKCS8PrivateKey(file.Data);err==nil{keys=append(keys,k);recognized=true
    }else if k,err:=x509.ParsePKCS1PrivateKey(file.Data);err==nil{keys=append(keys,k);recognized=true
    }else if k,err:=x509.ParseECPrivateKey(file.Data);err==nil{keys=append(keys,k);recognized=true}
   }
   if !recognized{out.Warnings=append(out.Warnings,"忽略无法识别的文件："+file.Name)}
  }
  if len(certs)>100||len(keys)>100{return out,fmt.Errorf("证书或私钥数量超限")}
 }
 for _,leaf:=range certs{
  if leaf.IsCA{continue}
  for _,key:=range keys{
   if !publicKeysMatch(leaf.PublicKey,key){continue}
   keyDER,err:=x509.MarshalPKCS8PrivateKey(key);if err!=nil{return out,fmt.Errorf("无法转换私钥格式")}
   keyPEM:=pem.EncodeToMemory(&pem.Block{Type:"PRIVATE KEY",Bytes:keyDER})
   certPEM:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:leaf.Raw})
   current:=leaf;visited:=map[[32]byte]bool{sha256.Sum256(leaf.Raw):true}
   for len(visited)<100{
    var parent *x509.Certificate
    for _,candidate:=range certs{
     if visited[sha256.Sum256(candidate.Raw)]||!bytes.Equal(current.RawIssuer,candidate.RawSubject)||current.CheckSignatureFrom(candidate)!=nil{continue}
     parent=candidate;break
    }
    if parent==nil||bytes.Equal(parent.RawIssuer,parent.RawSubject){break}
    visited[sha256.Sum256(parent.Raw)]=true
    certPEM=append(certPEM,pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:parent.Raw})...);current=parent
   }
   if len(certPEM)>1<<20||len(keyPEM)>1<<20{return out,fmt.Errorf("转换后 PEM 大小超限")}
   info,err:=InspectImport(certPEM,keyPEM);if err!=nil{out.Warnings=append(out.Warnings,err.Error());break}
   out.Pairs=append(out.Pairs,ImportBundlePair{Info:info,Certificate:string(certPEM),PrivateKey:string(keyPEM)})
   if len(out.Pairs)>20{return out,fmt.Errorf("单次最多识别 20 张证书")}
   break
  }
 }
 if len(out.Pairs)==0{out.Warnings=append(out.Warnings,"尚未找到匹配的证书与私钥，请补充文件")}
 for _,cert:=range certs{if cert.IsCA{continue};matched:=false;for _,key:=range keys{if publicKeysMatch(cert.PublicKey,key){matched=true;break}};if !matched{out.Warnings=append(out.Warnings,"证书缺少匹配私钥："+cert.Subject.CommonName)}}
 return out,nil
}
