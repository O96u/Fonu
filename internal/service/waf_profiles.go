package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/fonu/fonu/internal/nativegateway"
	"github.com/fonu/fonu/internal/proxy"
)

type wafRowQuery interface {
	QueryRowContext(context.Context,string,...any)*sql.Row
}
func readWAFProfilesRaw(ctx context.Context,q wafRowQuery,key string)(string,error){
	var raw string
	err:=q.QueryRowContext(ctx,"SELECT value FROM settings WHERE key=?",key).Scan(&raw)
	if errors.Is(err,sql.ErrNoRows){return "",nil}
	return raw,err
}
func validateWAFBindings(ctx context.Context,tx *sql.Tx,profiles proxy.WAFProfiles) error{
	rows,err:=tx.QueryContext(ctx,"SELECT id,security_json FROM proxy_rules")
	if err!=nil{return err}
	defer rows.Close()
	for rows.Next(){
		var id int64
		var raw string
		if err=rows.Scan(&id,&raw);err!=nil{return err}
		sec,err:=proxy.ParseSecurityJSON(raw);if err!=nil{return err}
		profile,err:=profiles.Resolve(sec.WAFProfileID);if err!=nil{return fmt.Errorf("服务 #%d：%w",id,err)}
 if err=nativegateway.ValidateProfileExceptions(sec.WAFExceptions,profile);err!=nil{return fmt.Errorf("服务 #%d：%w",id,err)}
	}
	return rows.Err()
}
type WAFProfileState struct {
	Config proxy.WAFProfiles `json:"config"`
	Revision string `json:"revision"`
	CanRollback bool `json:"can_rollback"`
	Files []nativegateway.RuleFile `json:"files"`
	CRSVersion string `json:"crs_version"`
 CompatibilityIssues []string `json:"compatibility_issues,omitempty"`
}
func profileState(raw,previous string)(WAFProfileState,error){
	cfg:=proxy.DefaultWAFProfiles()
 if raw!=""{cfg=proxy.WAFProfiles{};if err:=json.Unmarshal([]byte(raw),&cfg);err!=nil{return WAFProfileState{},err}}
 cfg.NormalizeHTTPPolicies()
 if err:=cfg.Validate();err!=nil{return WAFProfileState{},err}
 var issues []string
 if err:=nativegateway.ValidateWAFProfiles(cfg);err!=nil{issues=append(issues,err.Error())}
	files,err:=nativegateway.RuleCatalog();if err!=nil{return WAFProfileState{},err}
	return WAFProfileState{Config:cfg,Revision:fmt.Sprintf("%x",sha256.Sum256([]byte(raw))),CanRollback:previous!="",Files:files,CRSVersion:nativegateway.CRSVersion,CompatibilityIssues:issues},nil
}
func(s *ProxyService) WAFProfiles(ctx context.Context)(WAFProfileState,error){
	s.applyMu.Lock();defer s.applyMu.Unlock()
	raw,err:=readWAFProfilesRaw(ctx,s.db,proxy.WAFProfileKey);if err!=nil{return WAFProfileState{},err}
	previous,err:=readWAFProfilesRaw(ctx,s.db,proxy.WAFProfilePreviousKey);if err!=nil{return WAFProfileState{},err}
	return profileState(raw,previous)
}
func(s *ProxyService) SaveWAFProfiles(ctx context.Context,config proxy.WAFProfiles,revision string,rollback bool)(WAFProfileState,error){
	s.applyMu.Lock();defer s.applyMu.Unlock()
	raw,err:=readWAFProfilesRaw(ctx,s.db,proxy.WAFProfileKey);if err!=nil{return WAFProfileState{},err}
	previous,err:=readWAFProfilesRaw(ctx,s.db,proxy.WAFProfilePreviousKey);if err!=nil{return WAFProfileState{},err}
	current,err:=profileState(raw,previous);if err!=nil{return WAFProfileState{},err}
	if revision==""||revision!=current.Revision{return WAFProfileState{},fmt.Errorf("规则组已被其他操作修改，请刷新后重试")}
	if rollback{
		if previous==""{return WAFProfileState{},fmt.Errorf("没有可回滚版本")}
		config,err=nativegateway.ParseWAFProfiles(previous);if err!=nil{return WAFProfileState{},err}
	}
	config.NormalizeHTTPPolicies()
 config.CRSVersion=nativegateway.CRSVersion
 if err=nativegateway.CheckWAFProfiles(config);err!=nil{return WAFProfileState{},err}
	next,err:=json.Marshal(config);if err!=nil{return WAFProfileState{},err}
	old,err:=json.Marshal(current.Config);if err!=nil{return WAFProfileState{},err}
	if string(old)==string(next){return current,nil}
	if err=s.saveSettingsWithPublicationLocked(ctx,map[string]string{proxy.WAFProfileKey:string(next),proxy.WAFProfilePreviousKey:string(old)});err!=nil{return WAFProfileState{},err}
	return profileState(string(next),string(old))
}
