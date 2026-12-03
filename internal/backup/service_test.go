package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"testing"
 "time"
 certstore "github.com/fonu/fonu/internal/certificate"

	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/secret"
)

func TestRestoreStagesDatabaseUntilNextStart(t *testing.T) {
	ctx := context.Background()
	srcDir := t.TempDir()
	srcDB := filepath.Join(srcDir, "fonu.db")
	conn, err := db.Open(srcDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`CREATE TABLE kept (id INTEGER); INSERT INTO kept VALUES (7)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(srcDB)
	if err != nil {
		t.Fatal(err)
	}

	dataDir := t.TempDir()
	live := filepath.Join(dataDir, "fonu.db")
	if err := os.WriteFile(live, []byte("still-here"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err:=os.MkdirAll(filepath.Join(dataDir,"gateway"),0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dataDir,"gateway","china_cidr.txt"),[]byte("stale"),0600);err!=nil{t.Fatal(err)}
	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	if err := writeArchive(archive, map[string][]byte{
		"fonu.db":        payload,
		"certs/a.crt":    []byte("cert"),
		"../outside.txt": []byte("nope"),
	}); err != nil {
		t.Fatal(err)
	}

	svc := New(dataDir)
	if err := svc.Restore(ctx, archive); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(live)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "still-here" {
		t.Fatalf("live database was overwritten: %q", got)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dataDir), "evil")); err == nil {
		t.Fatal("restore wrote outside the data directory")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dataDir), "outside.txt")); err == nil {
		t.Fatal("restore wrote outside the data directory")
	}

	if err := ApplyPending(dataDir); err != nil {
		t.Fatal(err)
	}
	if _,err:=os.Stat(filepath.Join(dataDir,"gateway"));!os.IsNotExist(err){t.Fatal("old backup retained stale native gateway state")}
	if err := db.QuickCheck(live); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, pendingDirName)); !os.IsNotExist(err) {
		t.Fatalf("pending restore still present: %v", err)
	}
	cert, err := os.ReadFile(filepath.Join(dataDir, "certs", "a.crt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(cert) != "cert" {
		t.Fatalf("cert = %q", cert)
	}
}

func TestRestoreRejectsBrokenDatabase(t *testing.T) {
	dataDir := t.TempDir()
	live := filepath.Join(dataDir, "fonu.db")
	if err := os.WriteFile(live, []byte("still-here"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "broken.tar.gz")
	if err := writeArchive(archive, map[string][]byte{"fonu.db": []byte("not a database")}); err != nil {
		t.Fatal(err)
	}
	if err := New(dataDir).Restore(context.Background(), archive); err == nil {
		t.Fatal("expected broken database to be rejected")
	}
	got, err := os.ReadFile(live)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "still-here" {
		t.Fatalf("live database changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dataDir, pendingDirName)); !os.IsNotExist(err) {
		t.Fatalf("pending dir left behind: %v", err)
	}
}

func TestRestoreRejectsPathEscape(t *testing.T) {
	dataDir := t.TempDir()
	srcDir := t.TempDir()
	srcDB := filepath.Join(srcDir, "fonu.db")
	conn, err := db.Open(srcDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`CREATE TABLE kept (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(srcDB)
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "escape.tar.gz")
	if err := writeArchive(archive, map[string][]byte{
		"fonu.db":          payload,
		"certs/../../evil": []byte("nope"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := New(dataDir).Restore(context.Background(), archive); err == nil {
		t.Fatal("expected path escape to be rejected")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dataDir), "evil")); err == nil {
		t.Fatal("restore wrote outside the data directory")
	}
}

func TestExportSnapshotsOpenDatabase(t *testing.T) {
	dataDir := t.TempDir()
	conn, err := db.Open(filepath.Join(dataDir, "fonu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`CREATE TABLE kept (id INTEGER); INSERT INTO kept VALUES (7)`); err != nil {
		t.Fatal(err)
	}

	if err:=os.MkdirAll(filepath.Join(dataDir,"nginx"),0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dataDir,"nginx","obsolete.conf"),[]byte("retired"),0600);err!=nil{t.Fatal(err)}
	archive, err := New(dataDir).Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(archive)

	outDir := t.TempDir()
	if err := New(outDir).Restore(context.Background(), archive); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPending(outDir); err != nil {
		t.Fatal(err)
	}
	restored, err := db.Open(filepath.Join(outDir, "fonu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if _,err:=os.Stat(filepath.Join(outDir,"nginx"));!os.IsNotExist(err){t.Fatal("native backup exported retired files")}
	var id int
	if err := restored.QueryRow(`SELECT id FROM kept`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != 7 {
		t.Fatalf("id = %d", id)
	}
}

func writeArchive(path string, files map[string][]byte) error {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(body)),
		}); err != nil {
			return err
		}
		if _, err := tw.Write(body); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gw.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func TestRestoreRollsBackAllMoves(t *testing.T) {
	dir := t.TempDir()
	pending := filepath.Join(dir, pendingDirName)
	if err := os.Mkdir(pending, 0700); err != nil { t.Fatal(err) }
	for _, name := range []string{"fonu.db", "certs", "nginx", ".secret_key"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old-"+name), 0600); err != nil { t.Fatal(err) }
		if err := os.WriteFile(filepath.Join(pending, name), []byte("new-"+name), 0600); err != nil { t.Fatal(err) }
	}
	err := swapRestoreFiles(dir, pending, func(from, to string) error {
		if from == filepath.Join(pending, "nginx") { return os.ErrPermission }
		return os.Rename(from, to)
	})
	if err == nil { t.Fatal("expected restore failure") }
	for _, name := range []string{"fonu.db", "certs", "nginx", ".secret_key"} {
		got, err := os.ReadFile(filepath.Join(dir, name)); if err != nil || string(got) != "old-"+name { t.Fatalf("live %s: %q %v", name, got, err) }
		got, err = os.ReadFile(filepath.Join(pending, name)); if err != nil || string(got) != "new-"+name { t.Fatalf("staged %s: %q %v", name, got, err) }
	}
}

func TestRecoverInterruptedRestore(t *testing.T) {
	dir := t.TempDir()
	pending := filepath.Join(dir, pendingDirName)
	rollback := filepath.Join(dir, restoreRollbackName)
	for _, p := range []string{pending, rollback} { if err := os.Mkdir(p,0700); err != nil { t.Fatal(err) } }
	live := filepath.Join(dir, "fonu.db")
	staged := filepath.Join(pending, "fonu.db")
	old := filepath.Join(rollback, "fonu.db")
	if err := os.WriteFile(live, []byte("old"),0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(staged, []byte("new"),0600); err != nil { t.Fatal(err) }
	j := restoreJournal{Moves: []restoreMove{{From: live, To: old},{From: staged,To:live}}}
	if err := saveRestoreJournal(dir,j); err != nil { t.Fatal(err) }
	if err := os.Rename(live,old); err != nil { t.Fatal(err) }
	if err := os.Rename(staged,live); err != nil { t.Fatal(err) }
	if err := recoverRestore(dir); err != nil { t.Fatal(err) }
	for p,want := range map[string]string{live:"old",staged:"new"} {
		got,err := os.ReadFile(p); if err != nil || string(got)!=want { t.Fatalf("%s: %q %v",p,got,err) }
	}
	if err := recoverRestore(dir); err != nil { t.Fatal(err) }
}

func TestRejectAliasedArchivePath(t *testing.T) {
	if _,err := safeJoin(t.TempDir(),"certs/../fonu.db"); err == nil { t.Fatal("accepted aliased database path") }
}

func TestRecoverEmptyRollbackDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir,restoreRollbackName)
	if err := os.Mkdir(path,0700); err != nil { t.Fatal(err) }
	if err := recoverRestore(dir); err != nil { t.Fatal(err) }
	if _,err := os.Stat(path); !os.IsNotExist(err) { t.Fatal("orphan directory remains") }
}

func TestRestoreRejectsMismatchedCredentialKey(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)}
 key:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 wrong:="abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
 box,err:=secret.NewBox(key);if err!=nil{t.Fatal(err)}
 enc,err:=box.Encrypt("test-token");if err!=nil{t.Fatal(err)}
 if _,err:=conn.Exec("CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT)");err!=nil{t.Fatal(err)}
 if _,err:=conn.Exec("INSERT INTO settings VALUES('frp_auth_token',?)",enc);err!=nil{t.Fatal(err)}
 if err:=conn.Close();err!=nil{t.Fatal(err)}
 raw,err:=os.ReadFile(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)}
 archive:=filepath.Join(t.TempDir(),"backup.tar.gz")
 target:=t.TempDir()
 if err:=writeArchive(archive,map[string][]byte{"fonu.db":raw,secret.KeyFileName:[]byte(wrong)});err!=nil{t.Fatal(err)}
 if err:=New(target).Restore(ctx,archive);err==nil{t.Fatal("wrong key accepted")}
 if _,err:=os.Stat(filepath.Join(target,pendingDirName));!os.IsNotExist(err){t.Fatal("invalid backup published")}
 if err:=writeArchive(archive,map[string][]byte{"fonu.db":raw,secret.KeyFileName:[]byte(key)});err!=nil{t.Fatal(err)}
 if err:=New(target).Restore(ctx,archive);err!=nil{t.Fatal(err)}
 if err:=ApplyPending(target);err!=nil{t.Fatal(err)}
}

func TestRestoreKeylessBackupWithLegacyAndManualKey(t *testing.T){
 ctx:=context.Background()
 key:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 fresh:="abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
 src:=t.TempDir()
 conn,err:=db.Open(filepath.Join(src,"fonu.db"));if err!=nil{t.Fatal(err)}
 box,err:=secret.NewBox(key);if err!=nil{t.Fatal(err)}
 enc,err:=box.Encrypt("original-token");if err!=nil{t.Fatal(err)}
 if _,err=conn.Exec("CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT);");err!=nil{t.Fatal(err)}
 if _,err=conn.Exec("INSERT INTO settings VALUES('frp_auth_token',?)",enc);err!=nil{t.Fatal(err)}
 if err=conn.Close();err!=nil{t.Fatal(err)}
 raw,err:=os.ReadFile(filepath.Join(src,"fonu.db"));if err!=nil{t.Fatal(err)}
 for _,mode:=range []string{"legacy","manual","wrong-embedded","wrong-manual","explicit-conflict"}{
  t.Run(mode,func(t *testing.T){
   target:=t.TempDir()
   if err:=secret.SaveStoredKey(target,fresh);err!=nil{t.Fatal(err)}
   archive:=filepath.Join(t.TempDir(),"backup.tar.gz")
   contents:=map[string][]byte{"fonu.db":raw}
   if mode=="wrong-embedded"{contents[secret.KeyFileName]=[]byte(fresh)}
   if err:=writeArchive(archive,contents);err!=nil{t.Fatal(err)}
   t.Setenv("FONU_LEGACY_FPK_KEY_FILE","")
   svc:=New(target);manual:=""
   switch mode{
   case "legacy":
    legacy:=filepath.Join(t.TempDir(),"session_secret")
    if err:=os.WriteFile(legacy,[]byte(key+"\n"),0600);err!=nil{t.Fatal(err)}
    t.Setenv("FONU_LEGACY_FPK_KEY_FILE",legacy)
   case "manual","wrong-embedded":manual=key
   case "wrong-manual":manual=fresh
   case "explicit-conflict":svc=New(target,fresh);manual=key
   }
   err:=svc.Restore(ctx,archive,manual)
   if mode=="wrong-manual"||mode=="explicit-conflict"{
    if err==nil{t.Fatal("invalid key accepted")}
    if _,e:=os.Stat(filepath.Join(target,pendingDirName));!os.IsNotExist(e){t.Fatal("failed restore staged")}
   }else{
    if err!=nil{t.Fatal(err)}
    if err=ApplyPending(target);err!=nil{t.Fatal(err)}
    saved,e:=os.ReadFile(filepath.Join(target,secret.KeyFileName));if e!=nil||string(saved)!=key{t.Fatalf("wrong restored key: %v",e)}
    restored,e:=db.Open(filepath.Join(target,"fonu.db"));if e!=nil{t.Fatal(e)};defer restored.Close()
    var value string;if e=restored.QueryRow("SELECT value FROM settings WHERE key='frp_auth_token'").Scan(&value);e!=nil{t.Fatal(e)}
    restoredBox,e:=secret.NewBox(string(saved));if e!=nil{t.Fatal(e)}
    if plain,e:=restoredBox.Decrypt(value);e!=nil||plain!="original-token"{t.Fatal("restored credential failed")}
   }
   if mode=="wrong-manual"||mode=="explicit-conflict"{saved,e:=os.ReadFile(filepath.Join(target,secret.KeyFileName));if e!=nil||string(saved)!=fresh{t.Fatal("live key changed after failure")}}
  })
 }
}

func TestExportUsesEffectiveRuntimeKey(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 actual:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 stale:="abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
 if err:=secret.SaveStoredKey(dir,stale);err!=nil{t.Fatal(err)}
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 box,err:=secret.NewBox(actual);if err!=nil{t.Fatal(err)}
 enc,err:=box.Encrypt("fixture");if err!=nil{t.Fatal(err)}
 if _,err=conn.Exec("CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT)");err!=nil{t.Fatal(err)}
 if _,err=conn.Exec("INSERT INTO settings VALUES('frp_auth_token',?)",enc);err!=nil{t.Fatal(err)}
 svc:=New(dir,"",actual)
 if key,err:=svc.EncryptionKey();err!=nil||key!=actual{t.Fatal("wrong displayed key")}
 archive,err:=svc.Export(ctx);if err!=nil{t.Fatal(err)};defer os.Remove(archive)
 target:=t.TempDir()
 if err=secret.SaveStoredKey(target,stale);err!=nil{t.Fatal(err)}
 if err=New(target).Restore(ctx,archive);err!=nil{t.Fatal(err)}
 if err=ApplyPending(target);err!=nil{t.Fatal(err)}
 saved,err:=os.ReadFile(filepath.Join(target,secret.KeyFileName));if err!=nil||string(saved)!=actual{t.Fatal("backup did not restore runtime key")}
 if path,err:=New(dir,"",stale).Export(ctx);err==nil{os.Remove(path);t.Fatal("mismatched backup exported")}
}

func TestAutomaticRecoveryPreservesOtherCredentialsAndConfig(t *testing.T){
 ctx:=context.Background()
 key:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 wrong:="abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
 for _,mode:=range []string{"reset","legacy","valid","all-invalid","wrong-key","auto","historical"}{
  t.Run(mode,func(t *testing.T){
   dir:=t.TempDir()
   box,e:=secret.NewBox(key);if e!=nil{t.Fatal(e)}
   good,e:=box.Encrypt("notify-fixture");if e!=nil{t.Fatal(e)}
   frpKey:=wrong
   if mode=="legacy"{frpKey=secret.LegacyDefaultKey}
   if mode=="valid"{frpKey=key}
   frpBox,e:=secret.NewBox(frpKey);if e!=nil{t.Fatal(e)}
   token,e:=frpBox.Encrypt("frp-fixture");if e!=nil{t.Fatal(e)}
   if mode=="all-invalid"{good=token}
   c,e:=db.Open(filepath.Join(dir,"fonu.db"));if e!=nil{t.Fatal(e)}
   if _,e=c.Exec("CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT)");e!=nil{t.Fatal(e)}
   if _,e=c.Exec("INSERT INTO settings VALUES('frp_auth_token',?),('frp_enabled','true'),('frp_started_at','old'),('frp_server_addr','test.invalid'),('notify_telegram_token',?)",token,good);e!=nil{t.Fatal(e)}
   if e=c.Close();e!=nil{t.Fatal(e)}
   raw,e:=os.ReadFile(filepath.Join(dir,"fonu.db"));if e!=nil{t.Fatal(e)}
   archive:=filepath.Join(t.TempDir(),"original.tar.gz")
   if e=writeArchive(archive,map[string][]byte{"fonu.db":raw,secret.KeyFileName:[]byte(key)});e!=nil{t.Fatal(e)}
   target:=t.TempDir();unrelated:="1111111111111111111111111111111111111111111111111111111111111111";if e=secret.SaveStoredKey(target,unrelated);e!=nil{t.Fatal(e)}
   manual:=key
   if mode=="historical"{if e=secret.SaveStoredKey(target,wrong);e!=nil{t.Fatal(e)}}
   if mode=="auto"{manual=""}
   if mode=="wrong-key"{manual=unrelated}
   report,e:=New(target).RestoreWithReport(ctx,archive,manual)
   if mode=="all-invalid"||mode=="wrong-key"{
    if e==nil{t.Fatal("invalid restore accepted")}
    if _,e=os.Stat(filepath.Join(target,pendingDirName));!os.IsNotExist(e){t.Fatal("failed restore staged")}
    return
   }
   if e!=nil{t.Fatal(e)}
   if e=ApplyPending(target);e!=nil{t.Fatal(e)}
   restored,e:=db.Open(filepath.Join(target,"fonu.db"));if e!=nil{t.Fatal(e)};defer restored.Close()
   get:=func(k string)string{t.Helper();var v string;if e:=restored.QueryRow("SELECT value FROM settings WHERE key=?",k).Scan(&v);e!=nil{t.Fatal(e)};return v}
   if get("frp_server_addr")!="test.invalid"||get("notify_telegram_token")!=good{t.Fatal("unrelated config changed")}
   if mode=="reset"||mode=="auto"{
    if len(report)!=1||report[0]!="FRP 认证 Token"{t.Fatalf("incorrect report: %v",report)}
    if get("frp_auth_token")!=""||get("frp_enabled")!="false"||get("frp_started_at")!=""{t.Fatal("invalid FRP not disabled")}
   }else{
    if p,e:=box.Decrypt(get("frp_auth_token"));e!=nil||p!="frp-fixture"||get("frp_enabled")!="true"{t.Fatal("recoverable FRP not preserved")}
   }
  })
 }
}

func TestAutomaticRecoveryReportsMultipleIgnoredFields(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 key:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 box,e:=secret.NewBox(key);if e!=nil{t.Fatal(e)}
 good,e:=box.Encrypt("valid-fixture");if e!=nil{t.Fatal(e)}
 c,e:=db.Open(filepath.Join(dir,"fonu.db"));if e!=nil{t.Fatal(e)}
 if _,e=c.Exec(`CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT);
 CREATE TABLE ddns_configs(id INTEGER PRIMARY KEY,enabled INTEGER,api_token_enc TEXT);
 CREATE TABLE certificates(id INTEGER PRIMARY KEY,export_json TEXT);
 INSERT INTO settings VALUES('frp_auth_token','broken'),('frp_enabled','true'),('notify_smtp_password','broken'),('notify_type','email'),('dnshe_accounts','[{"api_key_enc":"broken","api_secret_enc":"broken","name":"keep"}]'),('dnshe_auto_renew_enabled','true');
 INSERT INTO ddns_configs VALUES(7,1,'broken');
 INSERT INTO certificates VALUES(9,'{"enabled":true,"ssh":{"enabled":true,"host":"test.invalid"},"ssh_secrets_encrypted":"broken"}');`);e!=nil{t.Fatal(e)}
 if _,e=c.Exec("INSERT INTO settings VALUES('notify_telegram_token',?)",good);e!=nil{t.Fatal(e)}
 if e=c.Close();e!=nil{t.Fatal(e)}
 raw,e:=os.ReadFile(filepath.Join(dir,"fonu.db"));if e!=nil{t.Fatal(e)}
 archive:=filepath.Join(t.TempDir(),"mixed.tar.gz")
 if e=writeArchive(archive,map[string][]byte{"fonu.db":raw,secret.KeyFileName:[]byte(key)});e!=nil{t.Fatal(e)}
 target:=t.TempDir()
 report,e:=New(target).RestoreWithReport(ctx,archive);if e!=nil{t.Fatal(e)}
 if len(report)!=6{t.Fatalf("unexpected ignored count: %v",report)}
 if e=ApplyPending(target);e!=nil{t.Fatal(e)}
 restored,e:=db.Open(filepath.Join(target,"fonu.db"));if e!=nil{t.Fatal(e)};defer restored.Close()
 checks:=map[string]string{
  "SELECT value FROM settings WHERE key='notify_telegram_token'":good,
  "SELECT value FROM settings WHERE key='notify_type'":"",
  "SELECT value FROM settings WHERE key='frp_enabled'":"false",
  "SELECT value FROM settings WHERE key='dnshe_auto_renew_enabled'":"false",
  "SELECT json_extract(value,'$[0].name') FROM settings WHERE key='dnshe_accounts'":"keep",
  "SELECT json_extract(value,'$[0].api_key_enc') FROM settings WHERE key='dnshe_accounts'":"",
  "SELECT CAST(enabled AS TEXT) FROM ddns_configs WHERE id=7":"0",
  "SELECT api_token_enc FROM ddns_configs WHERE id=7":"",
  "SELECT json_extract(export_json,'$.ssh.host') FROM certificates WHERE id=9":"test.invalid",
  "SELECT CAST(json_extract(export_json,'$.ssh.enabled') AS TEXT) FROM certificates WHERE id=9":"0",
 }
 for query,want:=range checks{var got string;if e=restored.QueryRow(query).Scan(&got);e!=nil||got!=want{t.Fatalf("restore check %s failed: %v",query,e)}}
}


func TestPartialCredentialFailureBackupPreservesCiphertextAndRestoreRepairs(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 key:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 if err:=secret.SaveStoredKey(dir,key);err!=nil{t.Fatal(err)}
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 box,_:=secret.NewBox(key);good,_:=box.Encrypt("telegram-fixture")
 if _,err=conn.Exec("CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT)");err!=nil{t.Fatal(err)}
 if _,err=conn.Exec("INSERT INTO settings VALUES('frp_auth_token','invalid-ciphertext'),('frp_enabled','true'),('notify_telegram_token',?)",good);err!=nil{t.Fatal(err)}
 svc:=New(dir,"",key)
 row,err:=svc.CreateLocal(ctx);if err!=nil{t.Fatal(err)}
 if len(row.CredentialWarnings)!=1||row.CredentialWarnings[0]!="FRP 认证 Token"{t.Fatalf("wrong report: %+v",row)}
 rows,err:=svc.ListLocal();if err!=nil||len(rows)!=1||len(rows[0].CredentialWarnings)!=1{t.Fatalf("lost report: %v %v",rows,err)}
 archive:=filepath.Join(dir,"backups","local",row.Name)
 target:=t.TempDir()
 ignored,err:=New(target).RestoreWithReport(ctx,archive);if err!=nil{t.Fatal(err)}
 if len(ignored)!=1||ignored[0]!="FRP 认证 Token"{t.Fatalf("ignored: %v",ignored)}
 if err=ApplyPending(target);err!=nil{t.Fatal(err)}
 restored,err:=db.Open(filepath.Join(target,"fonu.db"));if err!=nil{t.Fatal(err)};defer restored.Close()
 var value string
 if err=restored.QueryRow("SELECT value FROM settings WHERE key='frp_auth_token'").Scan(&value);err!=nil||value!=""{t.Fatal("invalid restored token was not cleared")}
 if err=restored.QueryRow("SELECT value FROM settings WHERE key='frp_enabled'").Scan(&value);err!=nil||value!="false"{t.Fatal("FRP not disabled")}
 if err=restored.QueryRow("SELECT value FROM settings WHERE key='notify_telegram_token'").Scan(&value);err!=nil||value!=good{t.Fatal("valid credential changed")}
 if err=conn.QueryRow("SELECT value FROM settings WHERE key='frp_auth_token'").Scan(&value);err!=nil||value!="invalid-ciphertext"{t.Fatal("live credential changed")}
 if err=svc.DeleteLocal(row.Name);err!=nil{t.Fatal(err)}
 if _,err=os.Stat(archive+".report.json");!os.IsNotExist(err){t.Fatal("report not removed")}
}

func TestSSHHostBackupRestoreKeepsReferencesAndEncryptedCredentials(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir();key:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 if err:=secret.SaveStoredKey(dir,key);err!=nil{t.Fatal(err)}
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 box,_:=secret.NewBox(key);store:=certstore.NewStore(conn,box)
 id,err:=store.SaveSSHHost(ctx,certstore.SSHHost{Name:"fixture",SSH:certstore.SSHExportConfig{Host:"host.test",Username:"admin",Password:"fixture-host-secret",HostKeyFingerprint:"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}});if err!=nil{t.Fatal(err)}
 if _,err=store.Upsert(ctx,"example.test",false,"","imported","cert","key",time.Now().Add(time.Hour),"ok","");err!=nil{t.Fatal(err)}
 if err=store.SetExport(ctx,"example.test",certstore.ExportConfig{SSH:certstore.SSHExportConfig{Enabled:true,HostID:id,RemoteDir:"/srv/certs"}});err!=nil{t.Fatal(err)}
 if err=store.SaveDeploymentTarget(ctx,"example.test","ssh","target","fixture-generation",true,"");err!=nil{t.Fatal(err)}
 svc:=New(dir,"",key);row,err:=svc.CreateLocal(ctx);if err!=nil{t.Fatal(err)}
 target:=t.TempDir();report,err:=New(target).RestoreWithReport(ctx,filepath.Join(dir,"backups","local",row.Name));if err!=nil||len(report)>0{t.Fatalf("restore: %v %v",report,err)}
 if err=ApplyPending(target);err!=nil{t.Fatal(err)}
 restored,err:=db.Open(filepath.Join(target,"fonu.db"));if err!=nil{t.Fatal(err)};defer restored.Close()
 rs:=certstore.NewStore(restored,box);rec,err:=rs.GetForRenewal(ctx,"example.test");if err!=nil{t.Fatal(err)}
 cfg,err:=rs.ResolveSSH(ctx,rec.Export.SSH);if err!=nil||cfg.Password!="fixture-host-secret"||cfg.RemoteDir!="/srv/certs"{t.Fatal("SSH association or credential missing")}
 if ok,err:=rs.DeploymentDone(ctx,"example.test","ssh","target","fixture-generation");err!=nil||!ok{t.Fatal("deployment checkpoint missing",err)}
}
