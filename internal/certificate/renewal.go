package certificate

import (
 "context"
 "encoding/json"
 "fmt"
 "time"
)

// RenewalState contains only status, fixed error messages and timestamps.
type RenewalState struct {
 Origin string `json:"origin,omitempty"`
 IssuedAt *time.Time `json:"issued_at,omitempty"`
 LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
 NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
 RateLimitedUntil *time.Time `json:"rate_limited_until,omitempty"`
 CompletedAt *time.Time `json:"completed_at,omitempty"`
 Failures int `json:"failures,omitempty"`
 IssueError string `json:"issue_error,omitempty"`
 IssueStage string `json:"issue_stage,omitempty"`
 Gateway string `json:"gateway,omitempty"`
 GatewayError string `json:"gateway_error,omitempty"`
 Local string `json:"local,omitempty"`
 LocalError string `json:"local_error,omitempty"`
 SSH string `json:"ssh,omitempty"`
 SSHError string `json:"ssh_error,omitempty"`
 // Derived at the API boundary; not authoritative persisted scheduling data.
 ThresholdDays int `json:"threshold_days,omitempty"`
 NextCheckAt *time.Time `json:"next_check_at,omitempty"`
}
func StagePending(value string)bool{return value=="pending"||value=="failed"}
func (r RenewalState) HasPendingStages()bool{return StagePending(r.Gateway)||StagePending(r.Local)||StagePending(r.SSH)}
func (r RenewalState) Pending()bool{return r.HasPendingStages()||(r.IssuedAt!=nil&&r.CompletedAt==nil)}
func (s *Store) SaveRenewal(ctx context.Context,domain string,state RenewalState,lastError *string)error{
 state.ThresholdDays=0;state.NextCheckAt=nil
 raw,err:=json.Marshal(state);if err!=nil{return err}
 result,err:=s.db.ExecContext(ctx,"UPDATE certificates SET renewal_json=?, last_error=COALESCE(?,last_error) WHERE domain=?",string(raw),lastError,domain)
 if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil{return err};if n!=1{return fmt.Errorf("证书不存在")}
 return nil
}
