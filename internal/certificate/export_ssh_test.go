package certificate

import "testing"

func TestSSHExportValidate(t *testing.T) {
	cfg := SSHExportConfig{
		Enabled:  true,
		Host:     "10.0.0.1",
		Username: "root",
		Password: "secret",
		RemoteDir: "/etc/certs",
		AuthType: SSHAuthPassword,
	}.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	cfg.Password = ""
	cfg.HasPassword = true
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	cfg.RemoteDir = "relative"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected remote dir error")
	}
}

func TestMergeSSHSecrets(t *testing.T) {
	old := SSHExportConfig{Password: "keep", PrivateKey: "key"}
	newSSH := SSHExportConfig{}
	merged := mergeSSHSecrets(newSSH, old)
	if merged.Password != "keep" || merged.PrivateKey != "key" {
		t.Fatalf("merge failed %+v", merged)
	}
}

func TestSSHIdentityChangeDoesNotReuseSecrets(t *testing.T){
 old:=SSHExportConfig{Host:"old.test",Port:22,Username:"admin",HostKeyFingerprint:"SHA256:old",Password:"old-password",ProxyEnabled:true,ProxyHost:"proxy.test",ProxyPort:1080,ProxyPassword:"proxy-password"}
 next:=old;next.Host="new.test";next.Password="";next.ProxyPassword="";next.HasPassword=true;next.HasProxyPassword=true
 got:=mergeSSHSecrets(next,old)
 if got.Password!=""||got.ProxyPassword!=""||got.HasPassword||got.HasProxyPassword{t.Fatal("credentials reused across identity change")}
}
