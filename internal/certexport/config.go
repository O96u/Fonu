//go:build !fnstore

package certexport

const (
	certFileName = "fullchain.pem"
	keyFileName  = "privatekey.pem"
)

// CertMeta is passed to the on-change shell hook.
type CertMeta struct {
 TargetDir string
 TargetCertFile string
 TargetKeyFile string
	Name        string
	StorageName string
	Deleted     bool
	CertDir     string
	CertFile    string
	KeyFile     string
}
