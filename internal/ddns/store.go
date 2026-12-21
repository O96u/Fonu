package ddns

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fonu/fonu/internal/db"
)

type Config struct {
	ID            int64      `json:"id"`
	Provider      string     `json:"provider"`
	Remark        string     `json:"remark"`
	RootDomain    string     `json:"root_domain"`
	RecordName    string     `json:"record_name"`
	RecordNames   []string   `json:"record_names"`
	IPv4Enabled   bool       `json:"ipv4_enabled"`
	IPv6Enabled   bool       `json:"ipv6_enabled"`
	Enabled       bool       `json:"enabled"`
	AcmeOnly      bool       `json:"acme_only"`
	HasToken      bool       `json:"has_token"`
	LastIPv4      string         `json:"last_ipv4"`
	LastIPv6      string         `json:"last_ipv6"`
	LastStatus    string         `json:"last_status"`
	LastError     string         `json:"last_error,omitempty"`
	DomainRecords []DomainRecord `json:"domain_records"`
	LastUpdatedAt *time.Time     `json:"last_updated_at,omitempty"`
}

type SaveInput struct {
	Provider    string
	Remark      string
	PreserveRemark bool // omitted on partial HTTP updates
	RootDomain  string
	RecordName  string
	RecordNames []string
	Domains     []string
	IPv4Enabled bool
	IPv6Enabled bool
	Enabled     bool
	AcmeOnly    bool
	APIToken    string
	APITokenID  string
	APISecret   string
}

func (in SaveInput) HasCredentialUpdate() bool {
	return strings.TrimSpace(in.APIToken) != "" ||
		strings.TrimSpace(in.APITokenID) != "" ||
		strings.TrimSpace(in.APISecret) != ""
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) List(ctx context.Context) ([]Config, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, provider, root_domain, record_name, COALESCE(record_names, '[]'), ipv4_enabled, ipv6_enabled, enabled,
		       COALESCE(acme_only, 0),
		       CASE WHEN api_token_enc IS NOT NULL AND api_token_enc != '' THEN 1 ELSE 0 END,
		       COALESCE(last_ipv4, ''), COALESCE(last_ipv6, ''), last_status, COALESCE(last_error, ''),
		       COALESCE(domain_records, '[]'), last_updated_at, COALESCE(remark, '')
		FROM ddns_configs ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var configs []Config
	for rows.Next() {
		cfg, err := scanConfig(rows)
		if err != nil {
			return nil, err
		}
		configs = append(configs, cfg)
	}
	return configs, rows.Err()
}

func (s *Store) GetByID(ctx context.Context, id int64) (Config, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, provider, root_domain, record_name, COALESCE(record_names, '[]'), ipv4_enabled, ipv6_enabled, enabled,
		       COALESCE(acme_only, 0),
		       CASE WHEN api_token_enc IS NOT NULL AND api_token_enc != '' THEN 1 ELSE 0 END,
		       COALESCE(last_ipv4, ''), COALESCE(last_ipv6, ''), last_status, COALESCE(last_error, ''),
		       COALESCE(domain_records, '[]'), last_updated_at, COALESCE(remark, '')
		FROM ddns_configs WHERE id = ?
	`, id)
	cfg, err := scanConfig(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Config{}, fmt.Errorf("DDNS 配置不存在")
	}
	return cfg, err
}

func (s *Store) GetByRootDomain(ctx context.Context, rootDomain string) (Config, error) {
	rootDomain = strings.ToLower(strings.TrimSpace(rootDomain))
	row := s.db.QueryRowContext(ctx, `
		SELECT id, provider, root_domain, record_name, COALESCE(record_names, '[]'), ipv4_enabled, ipv6_enabled, enabled,
		       COALESCE(acme_only, 0),
		       CASE WHEN api_token_enc IS NOT NULL AND api_token_enc != '' THEN 1 ELSE 0 END,
		       COALESCE(last_ipv4, ''), COALESCE(last_ipv6, ''), last_status, COALESCE(last_error, ''),
		       COALESCE(domain_records, '[]'), last_updated_at, COALESCE(remark, '')
		FROM ddns_configs WHERE root_domain = ? AND provider NOT IN ('esa','edgeone') AND (enabled = 1 OR acme_only = 1) ORDER BY id LIMIT 1
	`, rootDomain)
	cfg, err := scanConfig(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Config{}, fmt.Errorf("未找到域名 %s 的 DDNS 配置", rootDomain)
	}
	return cfg, err
}

func (s *Store) GetTokenByID(ctx context.Context, id int64) (string, error) {
	var enc string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(api_token_enc, '') FROM ddns_configs WHERE id = ?`, id).Scan(&enc)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("DDNS 配置不存在")
		}
		return "", err
	}
	return enc, nil
}

// checkTaskConflict compares every canonical domain, not just the first record.
// Certificate-only credentials never write A/AAAA or origin addresses.
func checkTaskConflict(ctx context.Context, tx *sql.Tx, id int64, in SaveInput, provider string) error {
	if in.AcmeOnly {
		return nil
	}
	domains, err := FQDNsFromSaveInput(in)
	if err != nil {
		return err
	}
	wanted := make(map[string]bool, len(domains))
	for _, domain := range domains {
		wanted[strings.ToLower(strings.TrimSuffix(domain, "."))] = true
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, root_domain, record_name, COALESCE(record_names, '[]'), COALESCE(remark, '')
		FROM ddns_configs WHERE provider = ? AND acme_only = 0 AND id <> ?
	`, provider, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cfg Config
		var raw string
		if err := rows.Scan(&cfg.ID, &cfg.RootDomain, &cfg.RecordName, &raw, &cfg.Remark); err != nil {
			return err
		}
		cfg.RecordNames = DecodeRecordNames(raw, cfg.RecordName)
		for _, domain := range cfg.DomainLines() {
			if wanted[strings.ToLower(strings.TrimSuffix(domain, "."))] {
				name := cfg.Remark
				if name == "" {
					name = fmt.Sprintf("#%d", cfg.ID)
				}
				return fmt.Errorf("域名 %s 已由同一服务商的任务「%s」管理", domain, name)
			}
		}
	}
	return rows.Err()
}

// Legacy installations could already contain a duplicate in a non-first record.
// Keep both configurations intact, but refuse conflicting remote writes until resolved.
func (s *Store) checkExistingTaskConflict(ctx context.Context, cfg Config) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return checkTaskConflict(ctx, tx, cfg.ID, SaveInput{Domains: cfg.DomainLines(), AcmeOnly: cfg.AcmeOnly}, cfg.Provider)
}

// Acquire the SQLite write reservation before checking conflicts so concurrent
// creates/updates cannot both validate against the same old snapshot.
func (s *Store) beginTaskWrite(ctx context.Context) (*sql.Tx, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE ddns_configs SET id = id WHERE 0"); err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func (s *Store) Create(ctx context.Context, in SaveInput, tokenEnc string) (Config, error) {
	rootDomain, recordName, recordNamesJSON, provider, err := normalizeInput(in)
	if err != nil {
		return Config{}, err
	}
	tx, err := s.beginTaskWrite(ctx)
	if err != nil {
		return Config{}, err
	}
	defer tx.Rollback()
	if err := checkTaskConflict(ctx, tx, 0, in, provider); err != nil {
		return Config{}, err
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO ddns_configs(provider, root_domain, record_name, record_names, ipv4_enabled, ipv6_enabled, enabled, acme_only, api_token_enc, remark, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'))
	`, provider, rootDomain, recordName, recordNamesJSON, boolInt(in.IPv4Enabled), boolInt(in.IPv6Enabled), boolInt(in.Enabled), boolInt(in.AcmeOnly), tokenEnc, strings.TrimSpace(in.Remark))
	if err != nil {
		return Config{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Config{}, err
	}
	if err := tx.Commit(); err != nil {
		return Config{}, err
	}
	return s.GetByID(ctx, id)
}

func (s *Store) Update(ctx context.Context, id int64, in SaveInput, tokenEnc string, updateToken bool) (Config, error) {
	rootDomain, recordName, recordNamesJSON, provider, err := normalizeInput(in)
	if err != nil {
		return Config{}, err
	}
	tx, err := s.beginTaskWrite(ctx)
	if err != nil {
		return Config{}, err
	}
	defer tx.Rollback()
	if err := checkTaskConflict(ctx, tx, id, in, provider); err != nil {
		return Config{}, err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE ddns_configs
		SET domain_records = CASE WHEN ? IN ('esa','edgeone') THEN '[]' ELSE domain_records END,
		    last_status = CASE WHEN ? IN ('esa','edgeone') THEN 'pending' ELSE last_status END,
		    last_error = CASE WHEN ? IN ('esa','edgeone') THEN '' ELSE last_error END,
		    provider = ?, root_domain = ?, record_name = ?, record_names = ?, ipv4_enabled = ?, ipv6_enabled = ?, enabled = ?, acme_only = ?,
		    api_token_enc = CASE WHEN ? THEN ? ELSE api_token_enc END,
		    remark = CASE WHEN ? THEN remark ELSE ? END, updated_at = datetime('now')
		WHERE id = ?
	`, provider, provider, provider, provider, rootDomain, recordName, recordNamesJSON, boolInt(in.IPv4Enabled), boolInt(in.IPv6Enabled), boolInt(in.Enabled), boolInt(in.AcmeOnly), updateToken, tokenEnc, in.PreserveRemark, strings.TrimSpace(in.Remark), id)
	if err != nil {
		return Config{}, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return Config{}, fmt.Errorf("DDNS 配置不存在")
	}
	if err := tx.Commit(); err != nil {
		return Config{}, err
	}
	return s.GetByID(ctx, id)
}

type TaskFlags struct{
 Enabled *bool `json:"enabled"`
 IPv4Enabled *bool `json:"ipv4_enabled"`
 IPv6Enabled *bool `json:"ipv6_enabled"`
}

// SetFlags commits all affected tasks together or none of them.
func(s *Store) SetFlags(ctx context.Context,ids []int64,flags TaskFlags)([]Config,error){
 if len(ids)==0||len(ids)>1000||flags.Enabled==nil&&flags.IPv4Enabled==nil&&flags.IPv6Enabled==nil{return nil,fmt.Errorf("无效的 DDNS 开关参数")}
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return nil,err};defer tx.Rollback()
 seen:=map[int64]bool{}
 out:=make([]Config,0,len(ids))
 for _,id:=range ids{
  if id<=0||seen[id]{return nil,fmt.Errorf("无效或重复的 DDNS 配置 ID")}
  seen[id]=true
  var acmeOnly,enabled,v4,v6 int
  if err=tx.QueryRowContext(ctx,"SELECT acme_only,enabled,ipv4_enabled,ipv6_enabled FROM ddns_configs WHERE id=?",id).Scan(&acmeOnly,&enabled,&v4,&v6);err!=nil{return nil,err}
  if acmeOnly!=0{return nil,fmt.Errorf("仅证书凭证不支持 DDNS 开关")}
  oldEnabled,oldV4,oldV6:=enabled,v4,v6
  if flags.Enabled!=nil{enabled=boolInt(*flags.Enabled)}
  if flags.IPv4Enabled!=nil{v4=boolInt(*flags.IPv4Enabled)}
  if flags.IPv6Enabled!=nil{v6=boolInt(*flags.IPv6Enabled)}
  // A newly enabled task or changed address family has not yet been verified.
  reset:=boolInt(enabled!=0&&(oldEnabled==0||oldV4!=v4||oldV6!=v6))
  if _,err=tx.ExecContext(ctx,"UPDATE ddns_configs SET enabled=?,ipv4_enabled=?,ipv6_enabled=?,last_status=CASE WHEN ?=1 THEN 'pending' ELSE last_status END,last_error=CASE WHEN ?=1 THEN '' ELSE last_error END,domain_records=CASE WHEN ?=1 THEN '[]' ELSE domain_records END,updated_at=datetime('now') WHERE id=?",enabled,v4,v6,reset,reset,reset,id);err!=nil{return nil,err}
  cfg,err:=scanConfig(tx.QueryRowContext(ctx,`SELECT id,provider,root_domain,record_name,COALESCE(record_names,'[]'),ipv4_enabled,ipv6_enabled,enabled,COALESCE(acme_only,0),CASE WHEN api_token_enc IS NOT NULL AND api_token_enc!='' THEN 1 ELSE 0 END,COALESCE(last_ipv4,''),COALESCE(last_ipv6,''),last_status,COALESCE(last_error,''),COALESCE(domain_records,'[]'),last_updated_at,COALESCE(remark,'') FROM ddns_configs WHERE id=?`,id));if err!=nil{return nil,err}
  sanitizeConfig(&cfg)
  out=append(out,cfg)
 }
 if err=tx.Commit();err!=nil{return nil,err}
 return out,nil
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ddns_configs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("DDNS 配置不存在")
	}
	return nil
}

func (s *Store) UpdateStatus(ctx context.Context, id int64, ipv4, ipv6, status, lastError string) error {
	return s.UpdateSyncResult(ctx, id, ipv4, ipv6, status, lastError, nil)
}

func (s *Store) UpdateSyncResult(ctx context.Context, id int64, ipv4, ipv6, status, lastError string, records []DomainRecord) error {
	domainRecordsJSON := ""
	if records != nil {
		domainRecordsJSON = EncodeDomainRecords(records)
	}
	// Retry only the local, idempotent UPDATE. DNS providers have already
	// been called and must never be invoked again because of a database lock.
	return db.RetryBusy(ctx, func(ctx context.Context) error {
		if domainRecordsJSON != "" {
			_, err := s.db.ExecContext(ctx, `
				UPDATE ddns_configs
				SET last_ipv4 = ?, last_ipv6 = ?, last_status = ?, last_error = ?, domain_records = ?,
				    last_updated_at = datetime('now'), updated_at = datetime('now')
				WHERE id = ?
			`, ipv4, ipv6, status, lastError, domainRecordsJSON, id)
			return err
		}
		_, err := s.db.ExecContext(ctx, `
			UPDATE ddns_configs
			SET last_ipv4 = ?, last_ipv6 = ?, last_status = ?, last_error = ?, last_updated_at = datetime('now'), updated_at = datetime('now')
			WHERE id = ?
		`, ipv4, ipv6, status, lastError, id)
		return err
	})
}

func normalizeInput(in SaveInput) (rootDomain, recordName, recordNamesJSON, provider string, err error) {
	provider = strings.TrimSpace(in.Provider)
	if provider == "" {
		provider = "cloudflare"
	}

	var names []string
	if len(in.Domains) > 0 {
		rootDomain, names, err = ParseDomainLines(in.Domains)
		if err != nil {
			return "", "", "", "", err
		}
	} else {
		rootDomain = strings.ToLower(strings.TrimSpace(in.RootDomain))
		if rootDomain == "" {
			return "", "", "", "", fmt.Errorf("至少需要一个域名")
		}
		names, err = ParseRecordNames(in.RecordNames, in.RecordName)
		if err != nil {
			return "", "", "", "", err
		}
	}
	return rootDomain, names[0], EncodeRecordNames(names), provider, nil
}

func scanConfig(row interface{ Scan(dest ...any) error }) (Config, error) {
	var cfg Config
	var ipv4Enabled, ipv6Enabled, enabled, acmeOnly, hasToken int
	var recordNamesRaw, domainRecordsRaw string
	var lastUpdated sql.NullString
	if err := row.Scan(&cfg.ID, &cfg.Provider, &cfg.RootDomain, &cfg.RecordName, &recordNamesRaw, &ipv4Enabled, &ipv6Enabled, &enabled, &acmeOnly, &hasToken, &cfg.LastIPv4, &cfg.LastIPv6, &cfg.LastStatus, &cfg.LastError, &domainRecordsRaw, &lastUpdated, &cfg.Remark); err != nil {
		return Config{}, err
	}
	cfg.RecordNames = DecodeRecordNames(recordNamesRaw, cfg.RecordName)
	cfg.DomainRecords = DecodeDomainRecords(domainRecordsRaw)
	cfg.DomainRecords = BuildDomainRecords(cfg)
	cfg.IPv4Enabled = ipv4Enabled == 1
	cfg.IPv6Enabled = ipv6Enabled == 1
	cfg.Enabled = enabled == 1
	cfg.AcmeOnly = acmeOnly == 1
	cfg.HasToken = hasToken == 1
	if lastUpdated.Valid {
		t := parseTime(lastUpdated.String)
		cfg.LastUpdatedAt = &t
	}
	return cfg, nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func parseTime(v string) time.Time {
	t, err := time.Parse("2006-01-02 15:04:05", v)
	if err != nil {
		t, _ = time.Parse(time.RFC3339, v)
	}
	return t.UTC()
}
