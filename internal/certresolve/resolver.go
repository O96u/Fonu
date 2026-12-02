package certresolve

import (
	"crypto/tls"
	"crypto/x509"
	"os"
 "path/filepath"
	"strings"
	"time"
)

func osReadDir(path string) ([]os.DirEntry, error) {
	return os.ReadDir(path)
}

type CertSource struct {
	Domains  []string
	CertPath string
	KeyPath  string
}


func HasCertificateForHosts(certsDir string, hostnames []string, certs []CertSource) bool {
	return certUsable(findCertificateForHosts(certsDir, hostnames, certs))
}

// A resolver lives for one generation/publication only. Each certificate/key
// pair is parsed at most once; subsequent host matches use its actual SANs.
type Resolver struct {
	dir string
	sources []CertSource
	leaves map[Files]*x509.Certificate
	disk []os.DirEntry
	scanned bool
}
func NewResolver(dir string,sources []CertSource)*Resolver{
	return &Resolver{dir:dir,sources:sources,leaves:make(map[Files]*x509.Certificate)}
}
func (r *Resolver) Find(hosts []string)*Files{
	if len(hosts)==0{return nil}
	for _,source:=range r.sources{
		if cert:=certFromSource(source);r.covers(cert,hosts){return cert}
		for _,domain:=range source.Domains{
			if cert:=certAt(r.dir,storageDirName(domain));r.covers(cert,hosts){return cert}
		}
	}
	if !r.scanned{r.disk,_=osReadDir(r.dir);r.scanned=true}
	for _,entry:=range r.disk{
		if !entry.IsDir(){continue}
		if cert:=certAt(r.dir,entry.Name());r.covers(cert,hosts){return cert}
	}
	return nil
}
func(r *Resolver) covers(cert *Files,hosts []string)bool{
	if len(hosts)==0||cert==nil{return false}
	leaf,ok:=r.leaves[*cert]
	if !ok{
		leaf=loadCertificateLeaf(cert)
		r.leaves[*cert]=leaf
	}
	if leaf==nil{return false}
	now:=time.Now()
	if now.Before(leaf.NotBefore)||!now.Before(leaf.NotAfter){return false}
	for _,host:=range hosts{if leaf.VerifyHostname(host)!=nil{return false}}
	return true
}
func loadCertificateLeaf(cert *Files)*x509.Certificate{
	if !certUsable(cert){return nil}
	pair,err:=tls.LoadX509KeyPair(cert.CertPath,cert.KeyPath)
	if err!=nil||len(pair.Certificate)==0{return nil}
	leaf,err:=x509.ParseCertificate(pair.Certificate[0])
	if err!=nil{return nil}
	return leaf
}
func findCertificateForHosts(certsDir string,hostnames []string,certs []CertSource)*Files{
	return NewResolver(certsDir,certs).Find(hostnames)
}

func storageDirName(domain string) string {
	domain = strings.TrimSpace(domain)
	if strings.HasPrefix(domain, "*.") {
		return "wildcard." + strings.TrimPrefix(domain, "*.")
	}
	return domain
}

func certFromSource(source CertSource) *Files {
	cert := &Files{
		CertPath: absolutePath(source.CertPath),
		KeyPath:  absolutePath(source.KeyPath),
	}
	if !certUsable(cert) {
		return nil
	}
	return cert
}

type Files struct {CertPath string;KeyPath string}

func absolutePath(path string) string {
 if path=="" {return ""}
 abs,err:=filepath.Abs(path);if err!=nil{return filepath.ToSlash(path)}
 return filepath.ToSlash(abs)
}
func fileExists(path string)bool{info,err:=os.Stat(path);return err==nil&&!info.IsDir()}
func certUsable(c *Files)bool{return c!=nil&&fileExists(c.CertPath)&&fileExists(c.KeyPath)}
func certAt(dir,name string)*Files{
 root:=filepath.Join(dir,strings.ReplaceAll(name,"*","wildcard"))
 c:=&Files{CertPath:absolutePath(filepath.Join(root,"fullchain.pem")),KeyPath:absolutePath(filepath.Join(root,"privatekey.pem"))}
 if !certUsable(c){return nil};return c
}
