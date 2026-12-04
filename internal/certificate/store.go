package certificate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
 "math"
 "reflect"
	"strings"
	"time"

	"github.com/fonu/fonu/internal/secret"
)

type Record struct {
 Renewal RenewalState `json:"renewal"`
 ExportCredentialError string `json:"export_credential_error,omitempty"`
	AutoRenew bool `json:"auto_renew"`
	DNSConfigID int64 `json:"dns_config_id"`
	ID          int64      `json:"id"`
	Domain      string     `json:"domain"`
	Name        string     `json:"name"`
	Domains     []string   `json:"domains,omitempty"`
	Wildcard    bool       `json:"wildcard"`
	ACMECA      string     `json:"acme_ca,omitempty"`
	CertPath    string     `json:"cert_path,omitempty"`
	KeyPath     string     `json:"key_path,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	LastRenewAt *time.Time `json:"last_renew_at,omitempty"`
	Status      string     `json:"status"`
	LastError   string            `json:"last_error,omitempty"`
	DaysLeft    int               `json:"days_left"`
	Export      ExportConfig `json:"export,omitempty"`
}

type Store struct {
	db *sql.DB
	box *secret.Box
}

func NewStore(db *sql.DB, boxes ...*secret.Box) *Store {
	s := &Store{db: db}
	if len(boxes) > 0 { s.box = boxes[0] }
	return s
}

func (s *Store) List(ctx context.Context) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, domain, COALESCE(name, ''), COALESCE(domains, ''), wildcard, COALESCE(acme_ca, ''), COALESCE(cert_path, ''), COALESCE(key_path, ''),
		       expires_at, last_renew_at, status, COALESCE(last_error, ''), COALESCE(export_json, ''), auto_renew, dns_config_id, renewal_json
		FROM certificates ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []Record
	for rows.Next() {
		rec, err := s.scanRecord(rows,true)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func (s *Store) Upsert(ctx context.Context, domain string, wildcard bool, domainsJSON, acmeCA, certPath, keyPath string, expiresAt time.Time, status string, lastError string) (Record, error) {
 return s.upsert(ctx,domain,wildcard,domainsJSON,acmeCA,certPath,keyPath,expiresAt,status,lastError,RenewalState{},false)
}

// UpsertRenewed commits the signed certificate metadata and pending delivery
// stages in one SQLite statement. A restart cannot mistake issuance for delivery.
func (s *Store) UpsertRenewed(ctx context.Context, domain string, wildcard bool, domainsJSON, acmeCA, certPath,keyPath string,expiresAt time.Time) (Record,error) {
 now:=time.Now().UTC()
 return s.upsert(ctx,domain,wildcard,domainsJSON,acmeCA,certPath,keyPath,expiresAt,"ok","",RenewalState{IssuedAt:&now,LastCheckedAt:&now,Gateway:"pending",Local:"pending",SSH:"pending"},true)
}
func (s *Store) upsert(ctx context.Context, domain string,wildcard bool,domainsJSON,acmeCA,certPath,keyPath string,expiresAt time.Time,status,lastError string,state RenewalState,tolerant bool,exports ...ExportConfig)(Record,error){
 var exportRaw any
 if len(exports)>0{encoded,err:=s.encodeExportConfig(exports[0]);if err!=nil{return Record{},err};exportRaw=encoded}
 raw,err:=json.Marshal(state);if err!=nil{return Record{},err}
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return Record{},err};defer tx.Rollback()
 _, err = tx.ExecContext(ctx, `
		INSERT INTO certificates(domain, domains, wildcard, acme_ca, cert_path, key_path, expires_at, last_renew_at, status, last_error, updated_at, renewal_json, export_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, datetime('now'), ?, ?, datetime('now'), ?, COALESCE(?, '{}'))
		ON CONFLICT(domain) DO UPDATE SET
			domains = excluded.domains,
			wildcard = excluded.wildcard,
			acme_ca = excluded.acme_ca,
			cert_path = excluded.cert_path,
			key_path = excluded.key_path,
			expires_at = excluded.expires_at,
			last_renew_at = datetime('now'),
			status = excluded.status,
			last_error = excluded.last_error,
   renewal_json = excluded.renewal_json,
   export_json=COALESCE(?,certificates.export_json),
			updated_at = datetime('now')
	`, domain, domainsJSON, boolInt(wildcard), acmeCA, certPath, keyPath, expiresAt.UTC().Format(time.RFC3339), status, lastError,string(raw),exportRaw,exportRaw)
	if err != nil {
		return Record{}, err
	}
	rec,err:=s.scanRecord(tx.QueryRowContext(ctx,certificateSelectByDomain,domain),tolerant)
 if err!=nil{return Record{},err}
 if err=tx.Commit();err!=nil{return Record{},err}
 return rec,nil
}

func (s *Store) SetDNSConfig(ctx context.Context, domain string, id int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE certificates SET dns_config_id = ? WHERE domain = ?", id, domain)
	return err
}

type DeploymentEvent struct {
	ID int64 `json:"id"`
	Domain string `json:"domain"`
	Channel string `json:"channel"`
	Operation string `json:"operation"`
	OK bool `json:"ok"`
	CreatedAt string `json:"created_at"`
 Detail string `json:"detail,omitempty"`
}

func (s *Store) AddDeploymentEvent(ctx context.Context, domain, channel, operation string, ok bool,details ...string) error {
 detail:="";if len(details)>0{detail=details[0]}
	_, err := s.db.ExecContext(ctx, "INSERT INTO cert_deployment_history(domain, channel, operation, ok, detail) VALUES (?, ?, ?, ?, ?)", domain, channel, operation, boolInt(ok),detail)
	return err
}

func (s *Store) DeploymentHistory(ctx context.Context, domain string) ([]DeploymentEvent, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, domain, channel, operation, ok, created_at, detail FROM cert_deployment_history WHERE domain = ? ORDER BY id DESC LIMIT 5", domain)
	if err != nil { return nil, err }; defer rows.Close()
	out := []DeploymentEvent{}
	for rows.Next() { var e DeploymentEvent; if err := rows.Scan(&e.ID,&e.Domain,&e.Channel,&e.Operation,&e.OK,&e.CreatedAt,&e.Detail); err != nil { return nil,err }; out = append(out,e) }
	return out, rows.Err()
}

func (s *Store) SetAutoRenew(ctx context.Context, domain string, enabled bool, states ...RenewalState) error {
 var renewal any
 if len(states)>0{
  state:=states[0];state.ThresholdDays=0;state.NextCheckAt=nil
  raw,err:=json.Marshal(state);if err!=nil{return err};renewal=string(raw)
 }
 result,err:=s.db.ExecContext(ctx,"UPDATE certificates SET auto_renew=?,renewal_json=COALESCE(?,renewal_json),updated_at=datetime('now') WHERE domain=?",boolInt(enabled),renewal,domain)
 if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil{return err};if n!=1{return fmt.Errorf("证书不存在")};return nil
}

func (s *Store) UpdateStatus(ctx context.Context, domain, status, lastError string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE certificates SET status = ?, last_error = ?, updated_at = datetime('now') WHERE domain = ?
	`, status, lastError, domain)
	return err
}

// SetName 更新证书的自定义显示名称（仅用于本地识别，不影响域名匹配）。
func (s *Store) SetName(ctx context.Context, domain, name string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE certificates SET name = ?, updated_at = datetime('now') WHERE domain = ?
	`, strings.TrimSpace(name), domain)
	return err
}

func (s *Store) SetExport(ctx context.Context, domain string, cfg ExportConfig) error {
	raw, err := s.encodeExportConfig(cfg)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE certificates SET export_json = ?, updated_at = datetime('now') WHERE domain = ?
	`, raw, domain)
	return err
}

// SetDeploymentResult updates only status fields, preserving concurrent edits and encrypted credentials.
func (s *Store) SetDeploymentResult(ctx context.Context,domain string,remote bool,at,detail string)error{
	atPath,errorPath:="$.last_sync_at","$.last_error"
	if remote{atPath,errorPath="$.ssh.last_sync_at","$.ssh.last_error"}
	_,err:=s.db.ExecContext(ctx,"UPDATE certificates SET export_json = json_set(CASE WHEN export_json IS NULL OR export_json = '' THEN '{}' ELSE export_json END, ?, ?, ?, ?) WHERE domain = ?",atPath,at,errorPath,detail,domain)
	return err
}

// UpdateMeta updates display name and export mapping for an existing certificate.
func (s *Store) UpdateMeta(ctx context.Context, domain, name string, cfg ExportConfig,states ...RenewalState) error {
 return s.UpdateMetaWithDNS(ctx,domain,name,cfg,nil,states...)
}
func (s *Store) UpdateMetaWithDNS(ctx context.Context, domain, name string,cfg ExportConfig,dnsID *int64,states ...RenewalState) error {
	raw, err := s.encodeExportConfig(cfg)
	if err != nil {
		return err
	}
	var renewal any
 if len(states)>0{state:=states[0];state.ThresholdDays=0;state.NextCheckAt=nil;b,e:=json.Marshal(state);if e!=nil{return e};renewal=string(b)}
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var oldRaw string
 if err=tx.QueryRowContext(ctx,"SELECT export_json FROM certificates WHERE domain=?",domain).Scan(&oldRaw);err!=nil{return err}
 old,decodeErr:=s.decodeExportConfig(oldRaw)
 localChanged:=old.Enabled!=cfg.Enabled||!reflect.DeepEqual(old.Targets,cfg.Targets)||old.OnChangeShell!=cfg.OnChangeShell
 priorSSH,nextSSH:=old.SSH,cfg.SSH
 priorSSH.LastError="";nextSSH.LastError="";priorSSH.LastSyncAt="";nextSSH.LastSyncAt=""
 sshChanged:=decodeErr!=nil||!reflect.DeepEqual(priorSSH,nextSSH)
 if localChanged{if _,err=tx.ExecContext(ctx,"DELETE FROM cert_deployment_targets WHERE domain=? AND channel IN ('local','local-hook')",domain);err!=nil{return err}}
 if sshChanged{if _,err=tx.ExecContext(ctx,"DELETE FROM cert_deployment_targets WHERE domain=? AND channel IN ('ssh','ssh-hook')",domain);err!=nil{return err}}
 _,err=tx.ExecContext(ctx,`
  UPDATE certificates SET name=?, export_json=?, renewal_json=COALESCE(?,renewal_json), dns_config_id=COALESCE(?,dns_config_id), updated_at=datetime('now') WHERE domain=?
 `,strings.TrimSpace(name),raw,renewal,dnsID,domain)
 if err!=nil{return err};return tx.Commit()
}

func (s *Store) Delete(ctx context.Context, domain string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM certificates WHERE domain = ?`, domain)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("证书不存在")
	}
	return nil
}

func (s *Store) GetByDomain(ctx context.Context, domain string) (Record, error) {
 return s.getByDomain(ctx,domain,false)
}
// GetForRenewal permits unrelated local certificate work when deployment
// credentials cannot be decrypted. It never returns guessed plaintext.
func (s *Store) GetForRenewal(ctx context.Context,domain string)(Record,error){
 return s.getByDomain(ctx,domain,true)
}
func (s *Store) getByDomain(ctx context.Context,domain string,tolerant bool)(Record,error){
 row := s.db.QueryRowContext(ctx, certificateSelectByDomain, domain)
	rec, err := s.scanRecord(row,tolerant)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, fmt.Errorf("证书不存在")
	}
	return rec, err
}

func (s *Store) scanRecord(row interface{ Scan(dest ...any) error },tolerant bool) (Record, error) {
	var rec Record
	var wildcard, autoRenew int
	var domainsJSON string
	var expiresAt, lastRenewAt sql.NullString
	var exportJSON,renewalJSON string
	if err := row.Scan(&rec.ID, &rec.Domain, &rec.Name, &domainsJSON, &wildcard, &rec.ACMECA, &rec.CertPath, &rec.KeyPath, &expiresAt, &lastRenewAt, &rec.Status, &rec.LastError, &exportJSON, &autoRenew, &rec.DNSConfigID,&renewalJSON); err != nil {
		return Record{}, err
	}
	exportCfg, err := s.decodeExportConfig(exportJSON)
 if err != nil {
  if !tolerant{return Record{},err}
  // Preserve deployment metadata for display and local copying, but never
  // expose or reuse failed SSH credentials. Editing still uses strict reads.
  var envelope exportEnvelope
  if json.Unmarshal([]byte(exportJSON),&envelope)!=nil{return Record{},err}
  exportCfg=envelope.ExportConfig.RedactSecrets()
  rec.ExportCredentialError="证书部署凭据无法解密，请重新配置"
 }
 if err:=json.Unmarshal([]byte(renewalJSON),&rec.Renewal);err!=nil{return Record{},fmt.Errorf("证书续签状态格式无效")}
 rec.Export = exportCfg
	rec.Wildcard = wildcard == 1
	rec.AutoRenew = autoRenew == 1 && rec.ACMECA != "imported"
	rec.Domains = decodeDomains(domainsJSON, rec.Domain, rec.Wildcard)
	if expiresAt.Valid {
		t := parseTime(expiresAt.String)
		if !t.IsZero(){
   rec.ExpiresAt=&t
   days:=time.Until(t).Hours()/24
   if days>0{rec.DaysLeft=int(math.Ceil(days))}else{rec.DaysLeft=int(math.Floor(days))}
  }
	}
	if lastRenewAt.Valid {
		t := parseTime(lastRenewAt.String)
		rec.LastRenewAt = &t
	}
	return rec, nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func decodeDomains(raw string, domain string, wildcard bool) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if wildcard {
			return []string{domain, "*." + domain}
		}
		return []string{domain}
	}
	var domains []string
	if err := json.Unmarshal([]byte(raw), &domains); err != nil || len(domains) == 0 {
		if wildcard {
			return []string{domain, "*." + domain}
		}
		return []string{domain}
	}
	return domains
}

func parseTime(v string) time.Time {
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		t, _ = time.Parse("2006-01-02 15:04:05", v)
	}
	return t.UTC()
}

const certificateSelectByDomain = `
		SELECT id, domain, COALESCE(name, ''), COALESCE(domains, ''), wildcard, COALESCE(acme_ca, ''), COALESCE(cert_path, ''), COALESCE(key_path, ''),
		       expires_at, last_renew_at, status, COALESCE(last_error, ''), COALESCE(export_json, ''), auto_renew, dns_config_id, renewal_json
		FROM certificates WHERE domain = ?
	`

func(s *Store) ImportNew(ctx context.Context,info ImportInfo,certPath,keyPath string,export ExportConfig)(Record,error){
 now:=time.Now().UTC()
 state:=RenewalState{Origin:"import",IssuedAt:&now,LastCheckedAt:&now,Gateway:"pending",Local:"pending",SSH:"pending"}
 status:="ok";if !info.ExpiresAt.After(now){status="expired"}
 raw,err:=json.Marshal(info.Domains);if err!=nil{return Record{},err}
 return s.upsert(ctx,info.Primary,info.Wildcard,string(raw),"imported",certPath,keyPath,info.ExpiresAt,status,"",state,true,export)
}
func(s *Store) CheckStorageConflict(ctx context.Context,primary string,domains []string,allowOwn bool)error{
 rows,err:=s.List(ctx);if err!=nil{return err}
 names:=map[string]bool{};for _,name:=range StorageNames(domains){names[name]=true}
 for _,row:=range rows{
  if allowOwn&&row.Domain==primary{continue}
  if row.Domain==primary{return fmt.Errorf("已有同域名证书，请在现有证书中编辑或续签")}
  for _,name:=range RecordStorageNames(row){if names[name]{return fmt.Errorf("证书存储目录与已有证书冲突：%s",row.Domain)}}
 }
 return nil
}

func(s *Store) UpsertIssued(ctx context.Context,domain string,wildcard bool,domainsJSON,ca,certPath,keyPath string,expires time.Time,export ExportConfig)(Record,error){
 now:=time.Now().UTC()
 return s.upsert(ctx,domain,wildcard,domainsJSON,ca,certPath,keyPath,expires,"ok","",RenewalState{Origin:"apply",IssuedAt:&now,LastCheckedAt:&now,Gateway:"pending",Local:"pending",SSH:"pending"},true,export)
}
func(s *Store) CheckApplyConflict(ctx context.Context,primary string,domains []string)error{
 rows,err:=s.List(ctx);if err!=nil{return err}
 for _,row:=range rows{if row.Domain==primary&&row.CertPath!=""{return fmt.Errorf("已有证书，请使用续签或编辑")}}
 return s.CheckStorageConflict(ctx,primary,domains,true)
}
