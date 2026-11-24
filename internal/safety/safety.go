package safety

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "os"
 "strconv"
 "strings"

 "football-team-network/internal/database"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgconn"
)

const PolicyVersion = "2026-11-24"
func Enabled() bool { return os.Getenv("COMMUNITY_SAFETY_ENABLED")=="true" }
type Queryer interface { QueryRow(context.Context,string,...any) pgx.Row }
func reply(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func fail(w http.ResponseWriter,status int,message string){reply(w,status,map[string]string{"error":message})}
func teamID(r *http.Request) int {s,_:=r.Context().Value("team_id").(string);id,_:=strconv.Atoi(s);return id}
func decode(w http.ResponseWriter,r *http.Request,v any) bool {r.Body=http.MaxBytesReader(w,r.Body,8192);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields();if d.Decode(v)!=nil {fail(w,400,"Invalid request");return false};return true}
func available(w http.ResponseWriter) bool {if !Enabled(){fail(w,503,"Community safety is not enabled on this environment");return false};return true}

func AccountAllowed(ctx context.Context,id int) (bool,error) {
 if !Enabled(){return true,nil};db,e:=database.ConnectContext(ctx);if e!=nil{return false,e};defer db.Close(context.Background())
 var blocked bool;e=db.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM community_suspensions WHERE team_id=$1 AND active)`,id).Scan(&blocked);return !blocked,e
}
func PolicyAccepted(ctx context.Context,q Queryer,id int) (bool,error){var ok bool;e:=q.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM community_acceptances WHERE team_id=$1 AND version=$2)`,id,PolicyVersion).Scan(&ok);return ok,e}
func PairAllowed(ctx context.Context,q Queryer,a,b int) (bool,error) {
 if !Enabled(){return true,nil};var blocked bool
 e:=q.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM team_blocks WHERE (blocker_team_id=$1 AND blocked_team_id=$2) OR (blocker_team_id=$2 AND blocked_team_id=$1)) OR EXISTS(SELECT 1 FROM community_suspensions WHERE team_id IN ($1,$2) AND active)`,a,b).Scan(&blocked);return !blocked,e
}
// Pair locks serialize blocking against sends/new challenges for the same teams.
func LockPair(ctx context.Context,tx pgx.Tx,a,b int) error {if a>b {a,b=b,a};_,e:=tx.Exec(ctx,`SELECT pg_advisory_xact_lock($1::integer,$2::integer)`,a,b);return e}
// GuardInteraction holds a pair lock while the original handler runs, so a
// successful block cannot race a subsequent send or match acceptance.
func GuardInteraction(next http.HandlerFunc, direct bool) http.HandlerFunc {return func(w http.ResponseWriter,r *http.Request){
 if !Enabled(){next(w,r);return};id:=teamID(r);if id<1{fail(w,401,"Unauthorized");return}
 var target,match int
 if r.Method==http.MethodGet {match,_=strconv.Atoi(r.URL.Query().Get("match_request_id"))} else {
  body,e:=io.ReadAll(http.MaxBytesReader(w,r.Body,64<<10));if e!=nil{fail(w,400,"Invalid request");return};r.Body=io.NopCloser(bytes.NewReader(body))
  var input struct{Receiver int `json:"receiver_team_id"`;Match int `json:"match_request_id"`};if json.Unmarshal(body,&input)!=nil{fail(w,400,"Invalid request");return};target=input.Receiver;match=input.Match
 }
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Safety service unavailable");return};defer db.Close(context.Background())
 tx,e:=db.Begin(r.Context());if e!=nil{fail(w,503,"Safety service unavailable");return};defer tx.Rollback(context.Background())
 if !direct {var sender,receiver int;e=tx.QueryRow(r.Context(),`SELECT sender_team_id,receiver_team_id FROM match_requests WHERE id=$1 AND ($2=sender_team_id OR $2=receiver_team_id)`,match,id).Scan(&sender,&receiver);if e!=nil{fail(w,403,"Match unavailable");return};target=sender;if sender==id{target=receiver}}
 if target<1||target==id{fail(w,400,"Choose another team");return}
 if LockPair(r.Context(),tx,id,target)!=nil{fail(w,503,"Safety service unavailable");return}
 ok,e:=PairAllowed(r.Context(),tx,id,target);if e!=nil{fail(w,503,"Safety service unavailable");return};if !ok{fail(w,403,"Communication is unavailable between these teams");return};next(w,r)
}}
func RequirePolicy(next http.HandlerFunc) http.HandlerFunc {return func(w http.ResponseWriter,r *http.Request){
 if !Enabled()||r.Method==http.MethodGet {next(w,r);return}
 id:=teamID(r);if id<1 {fail(w,401,"Unauthorized");return}
 db,e:=database.ConnectContext(r.Context());if e!=nil {fail(w,503,"Community safety unavailable");return};defer db.Close(context.Background())
 ok,e:=PolicyAccepted(r.Context(),db,id);if e!=nil {fail(w,503,"Community safety unavailable");return};if !ok{fail(w,428,"Accept the current Community Terms before creating content");return};next(w,r)
}}

func Policy(w http.ResponseWriter,r *http.Request){
 id:=teamID(r);if id<1 {fail(w,401,"Unauthorized");return}
 if r.Method!=http.MethodGet&&r.Method!=http.MethodPost {fail(w,405,"Method not allowed");return}
 if !Enabled(){reply(w,200,map[string]any{"enabled":false,"accepted":false,"version":PolicyVersion});return}
 db,e:=database.ConnectContext(r.Context());if e!=nil {fail(w,503,"Community safety unavailable");return};defer db.Close(context.Background())
 if r.Method==http.MethodPost {var b struct{Version string `json:"version"`;Accepted bool `json:"accepted"`};if !decode(w,r,&b){return};if !b.Accepted||b.Version!=PolicyVersion{fail(w,400,"Explicit acceptance of current Terms is required");return}
  _,e=db.Exec(r.Context(),`INSERT INTO community_acceptances(team_id,version) VALUES($1,$2) ON CONFLICT DO NOTHING`,id,PolicyVersion);if e!=nil {fail(w,503,"Unable to save acceptance");return}}
 ok,e:=PolicyAccepted(r.Context(),db,id);if e!=nil{fail(w,503,"Unable to load acceptance");return};reply(w,200,map[string]any{"enabled":true,"accepted":ok,"version":PolicyVersion})
}

func Blocks(w http.ResponseWriter,r *http.Request){
 if !available(w){return};id:=teamID(r);if id<1{fail(w,401,"Unauthorized");return}
 db,e:=database.ConnectContext(r.Context());if e!=nil {fail(w,503,"Safety service unavailable");return};defer db.Close(context.Background())
 if r.Method==http.MethodGet {
  rows,e:=db.Query(r.Context(),`SELECT b.blocked_team_id,t.team_name FROM team_blocks b JOIN teams t ON t.id=b.blocked_team_id WHERE b.blocker_team_id=$1 ORDER BY b.created_at DESC LIMIT 500`,id);if e!=nil{fail(w,503,"Unable to load blocks");return};defer rows.Close()
  out:=[]map[string]any{};for rows.Next(){var target int;var name string;if rows.Scan(&target,&name)!=nil{fail(w,503,"Unable to load blocks");return};out=append(out,map[string]any{"team_id":target,"team_name":name})};if rows.Err()!=nil{fail(w,503,"Unable to load blocks");return};reply(w,200,out);return
 }
 if r.Method!=http.MethodPost&&r.Method!=http.MethodDelete {fail(w,405,"Method not allowed");return}
 var b struct{TeamID int `json:"team_id"`};if !decode(w,r,&b){return};if b.TeamID<1||b.TeamID==id{fail(w,400,"Choose another team");return}
 tx,e:=db.Begin(r.Context());if e!=nil{fail(w,503,"Unable to save block");return};defer tx.Rollback(context.Background())
 if LockPair(r.Context(),tx,id,b.TeamID)!=nil{fail(w,503,"Unable to save block");return}
 if r.Method==http.MethodDelete {_,e=tx.Exec(r.Context(),`DELETE FROM team_blocks WHERE blocker_team_id=$1 AND blocked_team_id=$2`,id,b.TeamID)} else {
  var targetID int;if tx.QueryRow(r.Context(),`SELECT id FROM teams WHERE id=$1 AND deletion_pending_at IS NULL FOR SHARE`,b.TeamID).Scan(&targetID)!=nil{fail(w,404,"Team not found");return}
  _,e=tx.Exec(r.Context(),`INSERT INTO team_blocks(blocker_team_id,blocked_team_id) VALUES($1,$2) ON CONFLICT DO NOTHING`,id,b.TeamID)
 };if e!=nil||tx.Commit(r.Context())!=nil{fail(w,503,"Unable to save block");return};reply(w,200,map[string]bool{"blocked":r.Method==http.MethodPost})
}

func Reports(w http.ResponseWriter,r *http.Request){
 if !available(w){return};if r.Method!=http.MethodPost{fail(w,405,"Method not allowed");return};id:=teamID(r);if id<1{fail(w,401,"Unauthorized");return}
 var b struct{TeamID int `json:"team_id"`;MessageID int `json:"message_id"`;Reason string `json:"reason"`;Details string `json:"details"`};if !decode(w,r,&b){return}
 b.Details=strings.TrimSpace(b.Details);if len(b.Details)>1000||b.MessageID<0||b.TeamID<0||(b.MessageID==0)==(b.TeamID==0){fail(w,400,"Choose one report target and keep details within 1000 characters");return}
 switch b.Reason{case "HARASSMENT","THREATS","CHILD_SAFETY","SPAM","IMPERSONATION","OTHER":default:fail(w,400,"Choose a valid report reason");return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Reporting unavailable");return};defer db.Close(context.Background())
 tx,e:=db.Begin(r.Context());if e!=nil{fail(w,503,"Reporting unavailable");return};defer tx.Rollback(context.Background())
 var reporter int;if tx.QueryRow(r.Context(),`SELECT id FROM teams WHERE id=$1 AND deletion_pending_at IS NULL FOR SHARE`,id).Scan(&reporter)!=nil{fail(w,403,"Account unavailable");return}
 var evidence string;target:=b.TeamID
 if b.MessageID>0 {e=tx.QueryRow(r.Context(),`SELECT m.sender_team_id,m.message FROM match_messages m JOIN match_requests f ON f.id=m.match_request_id JOIN teams target ON target.id=m.sender_team_id WHERE target.deletion_pending_at IS NULL AND m.id=$1 AND ($2=f.sender_team_id OR $2=f.receiver_team_id) AND m.sender_team_id<>$2 FOR SHARE OF target`,b.MessageID,id).Scan(&target,&evidence)} else {e=tx.QueryRow(r.Context(),`SELECT team_name FROM teams WHERE id=$1 AND id<>$2 AND deletion_pending_at IS NULL FOR SHARE`,target,id).Scan(&evidence)}
 if errors.Is(e,pgx.ErrNoRows){fail(w,404,"Report target unavailable");return};if e!=nil{fail(w,503,"Reporting unavailable");return}
 var reportID int64;var messageID any;if b.MessageID>0{messageID=b.MessageID}
 e=tx.QueryRow(r.Context(),`INSERT INTO community_reports(reporter_team_id,target_team_id,message_id,reason,details,evidence) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,id,target,messageID,b.Reason,b.Details,evidence).Scan(&reportID)
 var pgErr *pgconn.PgError;if errors.As(e,&pgErr)&&pgErr.Code=="23505" {fail(w,409,"You already have an open report for this target");return};if e!=nil{fail(w,503,"Unable to save report");return}
 if tx.Commit(r.Context())!=nil{fail(w,503,"Unable to save report");return}
 reply(w,201,map[string]any{"id":reportID,"message":"Report received for moderator review. You can also block the team."})
}

func AdminReports(w http.ResponseWriter,r *http.Request){
 if !available(w){return};if r.Method!=http.MethodGet{fail(w,405,"Method not allowed");return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Moderation unavailable");return};defer db.Close(context.Background())
 rows,e:=db.Query(r.Context(),`SELECT r.id,r.reporter_team_id,r.target_team_id,COALESCE(r.message_id,0),r.reason,r.details,r.evidence,r.status,r.created_at::text,EXISTS(SELECT 1 FROM community_suspensions s WHERE s.team_id=r.target_team_id AND s.active),(SELECT COALESCE(jsonb_agg(jsonb_build_object('action',a.action,'note',a.note,'actor',a.actor,'created_at',a.created_at)),'[]'::jsonb)::text FROM (SELECT action,note,actor,created_at FROM community_moderation_audit WHERE report_id=r.id ORDER BY id DESC LIMIT 20) a) FROM community_reports r ORDER BY CASE WHEN r.status IN ('OPEN','REVIEWING') THEN 0 ELSE 1 END,r.created_at DESC LIMIT 100`);if e!=nil{fail(w,503,"Unable to load reports");return};defer rows.Close()
 out:=[]map[string]any{};for rows.Next(){var id int64;var reporter,target,message int;var reason,details,evidence,status,created,audit string;var suspended bool;if rows.Scan(&id,&reporter,&target,&message,&reason,&details,&evidence,&status,&created,&suspended,&audit)!=nil{fail(w,503,"Unable to load reports");return};out=append(out,map[string]any{"id":id,"reporter_team_id":reporter,"target_team_id":target,"message_id":message,"reason":reason,"details":details,"evidence":evidence,"status":status,"created_at":created,"suspended":suspended,"audit":json.RawMessage(audit)})};if rows.Err()!=nil{fail(w,503,"Unable to load reports");return};reply(w,200,out)
}

func AdminAction(w http.ResponseWriter,r *http.Request){
 if !available(w){return};if r.Method!=http.MethodPost{fail(w,405,"Method not allowed");return}
 var b struct{ID int64 `json:"id"`;Action string `json:"action"`;Note string `json:"note"`};if !decode(w,r,&b){return};b.Note=strings.TrimSpace(b.Note);if b.ID<1||len(b.Note)<10||len(b.Note)>1000{fail(w,400,"Report and review note (10-1000 characters) required");return}
 switch b.Action{case "REVIEWING","DISMISSED","HIDE_MESSAGE","SUSPEND_TEAM","RESTORE_TEAM":default:fail(w,400,"Invalid moderation action");return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Moderation unavailable");return};defer db.Close(context.Background());tx,e:=db.Begin(r.Context());if e!=nil{fail(w,503,"Moderation unavailable");return};defer tx.Rollback(context.Background())
 var target,message int;var status string;e=tx.QueryRow(r.Context(),`SELECT target_team_id,COALESCE(message_id,0),status FROM community_reports WHERE id=$1 FOR UPDATE`,b.ID).Scan(&target,&message,&status);if errors.Is(e,pgx.ErrNoRows){fail(w,404,"Report not found");return};if e!=nil{fail(w,503,"Unable to inspect report");return}
 if b.Action=="HIDE_MESSAGE" {if message==0{fail(w,400,"This report has no message");return};_,e=tx.Exec(r.Context(),`UPDATE match_messages SET message='[Removed by moderator]' WHERE id=$1`,message);status="RESOLVED"}
 if b.Action=="SUSPEND_TEAM"||b.Action=="RESTORE_TEAM" {_,e=tx.Exec(r.Context(),`INSERT INTO community_suspensions(team_id,active) VALUES($1,$2) ON CONFLICT(team_id) DO UPDATE SET active=EXCLUDED.active,updated_at=now()`,target,b.Action=="SUSPEND_TEAM");status="RESOLVED"}
 if b.Action=="REVIEWING"||b.Action=="DISMISSED"{status=b.Action}
 if e!=nil{fail(w,503,"Unable to apply moderation");return}
 if _,e=tx.Exec(r.Context(),`UPDATE community_reports SET status=$2,updated_at=now() WHERE id=$1`,b.ID,status);e!=nil{fail(w,503,"Unable to update report");return}
 if _,e=tx.Exec(r.Context(),`INSERT INTO community_moderation_audit(report_id,action,note) VALUES($1,$2,$3)`,b.ID,b.Action,b.Note);e!=nil{fail(w,503,"Unable to record moderation");return}
 if tx.Commit(r.Context())!=nil{fail(w,503,"Unable to commit moderation");return};reply(w,200,map[string]string{"message":"Moderation action saved","status":status})
}

