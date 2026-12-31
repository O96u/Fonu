//go:build !fnstore

package certexport
import("crypto/ed25519";"crypto/rand";"encoding/pem";"strings";"testing";certstore "github.com/fonu/fonu/internal/certificate";"golang.org/x/crypto/ssh")
func TestPrivateKeyValidation(t *testing.T){
 _,key,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 block,err:=ssh.MarshalPrivateKeyWithPassphrase(key,"fixture",[]byte("correct"));if err!=nil{t.Fatal(err)}
 cfg:=certstore.SSHExportConfig{PrivateKey:string(pem.EncodeToMemory(block))}
 if _,err=loadSSHSigner(cfg);err==nil||!strings.Contains(err.Error(),"已加密"){t.Fatalf("missing passphrase: %v",err)}
 cfg.PrivateKeyPassphrase="wrong";if _,err=loadSSHSigner(cfg);err==nil||!strings.Contains(err.Error(),"口令"){t.Fatalf("wrong passphrase: %v",err)}
 cfg.PrivateKeyPassphrase="correct";signer,err:=loadSSHSigner(cfg);if err!=nil||signer.PublicKey().Type()!=ssh.KeyAlgoED25519{t.Fatalf("valid key: %v",err)}
 cfg.PrivateKey="PuTTY-User-Key-File-3: ssh-ed25519";if _,err=loadSSHSigner(cfg);err==nil||!strings.Contains(err.Error(),"PuTTYgen"){t.Fatalf("PPK: %v",err)}
}
