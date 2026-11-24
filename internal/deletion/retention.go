package deletion

import (
 "context"
 "os"
 "github.com/jackc/pgx/v5"
)

type policyPreview struct{Blockers []string `json:"blockers"`;Community []impactItem `json:"community"`;CommunityRows int64 `json:"community_rows"`;RedactionSelected bool `json:"redaction_selected"`}
func deletionPolicy(ctx context.Context,db *pgx.Conn,id int64)(policyPreview,error){
 p:=policyPreview{Blockers:[]string{},Community:[]impactItem{},RedactionSelected:os.Getenv("COMMUNITY_DELETION_POLICY")=="redact"}
 if os.Getenv("DELETION_RETENTION_POLICY_APPROVED")!="true"{p.Blockers=append(p.Blockers,"Operator retention-policy approval has not been configured.")}
 var authSchema bool
 if err:=db.QueryRow(ctx,`SELECT to_regclass('deletion_auth_windows') IS NOT NULL`).Scan(&authSchema);err!=nil{return p,err};if !authSchema{p.Blockers=append(p.Blockers,"Apply deletion migrations 025 and 027 before deactivation.")}
 missingCommunity:=false
 for _,x:=range []struct{table,where string}{
  {"community_acceptances","team_id=$1"},{"team_blocks","blocker_team_id=$1 OR blocked_team_id=$1"},
  {"community_reports","reporter_team_id=$1 OR target_team_id=$1"},{"community_suspensions","team_id=$1"},
 }{
  var exists bool;if err:=db.QueryRow(ctx,`SELECT to_regclass($1) IS NOT NULL`,x.table).Scan(&exists);err!=nil{return p,err};if !exists{missingCommunity=true;continue}
  var count int64;if err:=db.QueryRow(ctx,"SELECT count(*) FROM "+x.table+" WHERE "+x.where,id).Scan(&count);err!=nil{return p,err}
  p.Community=append(p.Community,impactItem{Table:x.table,Count:count});p.CommunityRows+=count
 }
 if missingCommunity&&(os.Getenv("COMMUNITY_SAFETY_ENABLED")=="true"||len(p.Community)>0){p.Blockers=append(p.Blockers,"Community safety is enabled but its required schema is incomplete.")}
 if p.CommunityRows>0&&!p.RedactionSelected{p.Blockers=append(p.Blockers,"Community records exist. An operator must approve and explicitly select the documented redaction plan.")}
 return p,nil
}

// This option is prepared for operator review, never enabled by code/migration.
// Reports keep tombstone associations and decision metadata, but no free-text
// evidence/details/notes involving the deleted team. Other reports are untouched.
func redactCommunity(ctx context.Context,tx pgx.Tx,id int64)error{
 for _,x:=range []struct{table,sql string}{
  {"community_moderation_audit",`UPDATE community_moderation_audit SET note='[Redacted after account deletion]' WHERE report_id IN (SELECT id FROM community_reports WHERE reporter_team_id=$1 OR target_team_id=$1)`},
  {"community_reports",`UPDATE community_reports SET details='[Redacted after account deletion]',evidence='[Redacted after account deletion]',updated_at=now() WHERE reporter_team_id=$1 OR target_team_id=$1`},
  {"team_blocks",`DELETE FROM team_blocks WHERE blocker_team_id=$1 OR blocked_team_id=$1`},
  {"community_acceptances",`DELETE FROM community_acceptances WHERE team_id=$1`},
  {"community_suspensions",`DELETE FROM community_suspensions WHERE team_id=$1`},
 }{
  var exists bool;if err:=tx.QueryRow(ctx,`SELECT to_regclass($1) IS NOT NULL`,x.table).Scan(&exists);err!=nil{return err};if !exists{continue}
  if _,err:=tx.Exec(ctx,x.sql,id);err!=nil{return err}
 }
 return nil
}

// Publicly callable only by source, not an HTTP endpoint; used by readiness.
func RetentionConfigured()bool{return os.Getenv("DELETION_RETENTION_POLICY_APPROVED")=="true"&&os.Getenv("COMMUNITY_DELETION_POLICY")=="redact"}
