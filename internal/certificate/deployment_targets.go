package certificate
import("context";"database/sql";"time")
type DeploymentTarget struct{
 Channel string `json:"channel"`
 Target string `json:"target"`
 OK bool `json:"ok"`
 Detail string `json:"detail"`
 UpdatedAt string `json:"updated_at"`
}
func(s *Store) DeploymentDone(ctx context.Context,domain,channel,target,generation string)(bool,error){
 var ok bool;err:=s.db.QueryRowContext(ctx,"SELECT ok FROM cert_deployment_targets WHERE domain=? AND channel=? AND target=? AND generation=?",domain,channel,target,generation).Scan(&ok)
 if err==sql.ErrNoRows{return false,nil};return ok,err
}
func(s *Store) SaveDeploymentTarget(ctx context.Context,domain,channel,target,generation string,ok bool,detail string)error{
 _,err:=s.db.ExecContext(ctx,"INSERT INTO cert_deployment_targets(domain,channel,target,generation,ok,detail,updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(domain,channel,target) DO UPDATE SET generation=excluded.generation,ok=excluded.ok,detail=excluded.detail,updated_at=excluded.updated_at",domain,channel,target,generation,boolInt(ok),detail,time.Now().UTC().Format(time.RFC3339));return err
}
func(s *Store) DeploymentTargets(ctx context.Context,domain string)([]DeploymentTarget,error){
 rows,err:=s.db.QueryContext(ctx,"SELECT channel,target,ok,detail,updated_at FROM cert_deployment_targets WHERE domain=? ORDER BY channel,target",domain);if err!=nil{return nil,err};defer rows.Close()
 out:=[]DeploymentTarget{};for rows.Next(){var v DeploymentTarget;if err=rows.Scan(&v.Channel,&v.Target,&v.OK,&v.Detail,&v.UpdatedAt);err!=nil{return nil,err};out=append(out,v)};return out,rows.Err()
}
func(s *Store) ResetDeploymentTargets(ctx context.Context,domain string)error{_,err:=s.db.ExecContext(ctx,"DELETE FROM cert_deployment_targets WHERE domain=?",domain);return err}
