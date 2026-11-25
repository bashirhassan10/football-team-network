package deletion

import (
 "context"
 "encoding/json"
 "net/http"
 "os"
 "time"

 "football-team-network/internal/accountstate"
 "football-team-network/internal/database"
 "football-team-network/internal/verification"
 "github.com/jackc/pgx/v5"
)

func lockAccount(ctx context.Context,db *pgx.Conn,id int64,w http.ResponseWriter)*accountstate.Lease{
 lease,ok,err:=accountstate.Acquire(ctx,db,int(id),false);if err!=nil{jsonReply(w,503,map[string]string{"error":"Account maintenance unavailable"});return nil};if !ok{jsonReply(w,409,map[string]string{"error":"Account is busy with another request. Refresh and try again."});return nil};return lease
}
func policyAllows(ctx context.Context,db *pgx.Conn,id int64,w http.ResponseWriter)bool{
 p,err:=deletionPolicy(ctx,db,id);if err!=nil{jsonReply(w,503,map[string]string{"error":"Unable to inspect deletion policy and dependencies"});return false}
 if len(p.Blockers)>0{jsonReply(w,409,map[string]any{"error":"Deletion is blocked by policy or schema prerequisites","blockers":p.Blockers});return false};return true
}

func PrepareDeactivation(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost{jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 if os.Getenv("DELETION_RETENTION_POLICY_APPROVED")!="true"{jsonReply(w,503,map[string]string{"error":"Deletion awaits operator retention-policy approval"});return}
 r.Body=http.MaxBytesReader(w,r.Body,2048);var b struct{ID int64 `json:"id"`;Confirmation string `json:"confirmation"`}
 if json.NewDecoder(r.Body).Decode(&b)!=nil||b.ID<1||b.Confirmation!="DEACTIVATE APPROVED TEAM"{jsonReply(w,400,map[string]string{"error":"Explicit deactivation confirmation required"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),10*time.Second);defer cancel();db,err:=database.ConnectContext(ctx);if err!=nil{jsonReply(w,503,map[string]string{"error":"Service unavailable"});return};defer db.Close(context.Background())
 var id int64;err=db.QueryRow(ctx,`SELECT team_id FROM account_deletion_requests WHERE id=$1 AND status='APPROVED_FOR_DELETION'`,b.ID).Scan(&id);if err!=nil{jsonReply(w,409,map[string]string{"error":"Request not eligible"});return}
 lease:=lockAccount(ctx,db,id,w);if lease==nil{return};defer lease.Release()
 if !policyAllows(ctx,db,id,w){return}
 tx:=lease.Tx
 err=tx.QueryRow(ctx,`SELECT d.team_id FROM account_deletion_requests d JOIN teams t ON t.id=d.team_id WHERE d.id=$1 AND d.ownership_verified AND d.status='APPROVED_FOR_DELETION' AND d.approved_at IS NOT NULL AND d.ownership_verified_at>now()-interval '24 hours' AND t.deletion_pending_at IS NULL FOR UPDATE OF d,t`,b.ID).Scan(&id)
 if err!=nil{jsonReply(w,409,map[string]string{"error":"Fresh verified approval is required and the team must still be active"});return}
 if _,err=tx.Exec(ctx,`UPDATE teams SET deletion_pending_at=now() WHERE id=$1`,id);err==nil{_,err=tx.Exec(ctx,`INSERT INTO account_deletion_audit(request_id,event_type,actor_type,details) VALUES($1,'DELETION_PREPARED','ADMIN',jsonb_build_object('team_id',$2::bigint,'data_deleted',false))`,b.ID,id)}
 if err!=nil||tx.Commit(ctx)!=nil{jsonReply(w,503,map[string]string{"error":"Unable to commit deactivation"});return}
 jsonReply(w,200,map[string]any{"message":"Account access deactivated; private data has not been erased.","request_id":b.ID,"team_id":id})
}

func ExecuteDeletion(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost{jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 if os.Getenv("DELETION_RETENTION_POLICY_APPROVED")!="true"{jsonReply(w,503,map[string]string{"error":"Deletion awaits operator retention-policy approval"});return}
 r.Body=http.MaxBytesReader(w,r.Body,2048);var b struct{ID int64 `json:"id"`;Confirmation string `json:"confirmation"`}
 if json.NewDecoder(r.Body).Decode(&b)!=nil||b.ID<1||b.Confirmation!="ERASE PRIVATE TEAM DATA"{jsonReply(w,400,map[string]string{"error":"Explicit deletion confirmation required"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),45*time.Second);defer cancel();db,err:=database.ConnectContext(ctx);if err!=nil{jsonReply(w,503,map[string]string{"error":"Database unavailable"});return};defer db.Close(context.Background())
 var id int64;var status string
 err=db.QueryRow(ctx,`SELECT d.team_id,d.status FROM account_deletion_requests d JOIN teams t ON t.id=d.team_id WHERE d.id=$1 AND (d.status='COMPLETED' OR (d.ownership_verified AND d.status='APPROVED_FOR_DELETION' AND t.deletion_pending_at IS NOT NULL AND d.approved_at IS NOT NULL AND d.ownership_verified_at IS NOT NULL))`,b.ID).Scan(&id,&status)
 if err!=nil{jsonReply(w,409,map[string]string{"error":"Request is not eligible for execution"});return}
 completed:=func(){jsonReply(w,200,map[string]any{"status":"COMPLETED","request_id":b.ID,"already_completed":true,"documents_removed":0})}
 if status=="COMPLETED"{completed();return}
 lease:=lockAccount(ctx,db,id,w);if lease==nil{return};defer lease.Release()
 if err=db.QueryRow(ctx,`SELECT status FROM account_deletion_requests WHERE id=$1`,b.ID).Scan(&status);err!=nil{jsonReply(w,503,map[string]string{"error":"Unable to inspect request"});return};if status=="COMPLETED"{completed();return}
 if !policyAllows(ctx,db,id,w){return}
 success:=false;stage:="storage_inventory"
 defer func(){if success{return};lease.Release();auditCtx,stop:=context.WithTimeout(context.Background(),2*time.Second);defer stop();_,_=db.Exec(auditCtx,`INSERT INTO account_deletion_audit(request_id,event_type,actor_type,details) VALUES($1,'DELETION_FAILED','SYSTEM',jsonb_build_object('stage',$2::text,'retryable',true))`,b.ID,stage)}()
 rows,err:=db.Query(ctx,`SELECT storage_key FROM verification_documents WHERE team_id=$1`,id);if err!=nil{jsonReply(w,503,map[string]string{"error":"Unable to inspect documents"});return}
 keys:=[]string{};for rows.Next(){var key string;if rows.Scan(&key)!=nil{rows.Close();jsonReply(w,503,map[string]string{"error":"Unable to inspect documents"});return};keys=append(keys,key)};err=rows.Err();rows.Close();if err!=nil{jsonReply(w,503,map[string]string{"error":"Unable to inspect documents"});return}
 stage="storage_cleanup";if len(keys)>0{storage,e:=verification.NewStorageFromEnv();if e!=nil{jsonReply(w,503,map[string]string{"error":"Document storage unavailable"});return};for _,key:=range keys{if storage.Delete(ctx,key)!=nil{jsonReply(w,503,map[string]string{"error":"Document cleanup failed. Retry is required; completion was not recorded."});return}}}
 stage="database_cleanup";tx:=lease.Tx
 err=tx.QueryRow(ctx,`SELECT status FROM account_deletion_requests WHERE id=$1 AND team_id=$2 FOR UPDATE`,b.ID,id).Scan(&status);if err!=nil||status!="APPROVED_FOR_DELETION"{jsonReply(w,409,map[string]string{"error":"Request changed during cleanup"});return}
 for _,q:=range []string{
  `DELETE FROM verification_documents WHERE team_id=$1`,`DELETE FROM team_logos WHERE team_id=$1`,`DELETE FROM squad_players WHERE team_id=$1`,
  `UPDATE match_messages SET message='[Removed account]' WHERE sender_team_id=$1`,
  `UPDATE match_requests SET message=NULL WHERE sender_team_id=$1`,
  `UPDATE teams SET team_name='Deleted team #'||id::text,contact_name='Deleted',email='deleted-team-'||id::text||'@invalid.example',phone='',password_hash='ACCOUNT_DELETED',pitch_address='[redacted]',pitch_name=NULL,pitch_latitude=NULL,pitch_longitude=NULL,rejection_reason=NULL WHERE id=$1 AND deletion_pending_at IS NOT NULL`,
 }{if _,err=tx.Exec(ctx,q,id);err!=nil{jsonReply(w,503,map[string]string{"error":"Private data cleanup failed; completion was not recorded"});return}}
 if os.Getenv("COMMUNITY_DELETION_POLICY")=="redact"{if redactCommunity(ctx,tx,id)!=nil{jsonReply(w,503,map[string]string{"error":"Community cleanup failed; retry required"});return}}
 // Optional security schema may exist even when tracking was subsequently disabled.
 for _,table:=range []string{"account_sessions","security_action_attempts"}{
  var exists bool;if tx.QueryRow(ctx,`SELECT to_regclass($1) IS NOT NULL`,table).Scan(&exists)!=nil{jsonReply(w,503,map[string]string{"error":"Security schema unavailable"});return}
  if exists {if _,err=tx.Exec(ctx,"DELETE FROM "+table+" WHERE team_id=$1",id);err!=nil{jsonReply(w,503,map[string]string{"error":"Security metadata cleanup failed"});return}}
 }
 if _,err=tx.Exec(ctx,`DELETE FROM deletion_auth_windows WHERE team_id=$1`,id);err!=nil{jsonReply(w,503,map[string]string{"error":"Security metadata cleanup failed"});return}
 _,err=tx.Exec(ctx,`UPDATE account_deletion_requests SET status=CASE WHEN id=$2 THEN 'COMPLETED' ELSE status END,completed_at=CASE WHEN id=$2 THEN now() ELSE completed_at END,updated_at=now(),team_name='Deleted team',requester_email='[redacted]',reason='[redacted]',admin_notes=NULL,approval_note=NULL,deletion_impact=NULL WHERE team_id=$1`,id,b.ID)
 if err==nil{_,err=tx.Exec(ctx,`INSERT INTO account_deletion_audit(request_id,event_type,actor_type,details) VALUES($1,'DELETION_COMPLETED','ADMIN',jsonb_build_object('team_id',$2::bigint,'documents_removed',$3::integer,'financial_records_retained',true,'community_redacted',$4::boolean))`,b.ID,id,len(keys),os.Getenv("COMMUNITY_DELETION_POLICY")=="redact")}
 if err!=nil{jsonReply(w,503,map[string]string{"error":"Unable to record completion"});return};stage="commit";if tx.Commit(ctx)!=nil{jsonReply(w,503,map[string]string{"error":"Unable to commit cleanup. Inspect the request before retrying."});return};success=true
 jsonReply(w,200,map[string]any{"status":"COMPLETED","request_id":b.ID,"documents_removed":len(keys),"already_completed":false})
}

