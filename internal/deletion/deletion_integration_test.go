package deletion

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "football-team-network/internal/accountstate"
 "football-team-network/internal/auth"
 "football-team-network/internal/safety"
 "github.com/jackc/pgx/v5"
 "github.com/golang-jwt/jwt/v5"
 "golang.org/x/crypto/bcrypt"
)

type deletionFixture struct{t *testing.T;db *pgx.Conn;ctx context.Context}
func newDeletionFixture(t *testing.T)*deletionFixture{
 t.Helper();raw:=os.Getenv("TEST_DATABASE_URL");if raw==""{t.Skip("isolated TEST_DATABASE_URL required")};ctx:=context.Background()
 db,err:=pgx.Connect(ctx,raw);if err!=nil{t.Fatal(err)};t.Cleanup(func(){db.Close(ctx)})
 schema:=fmt.Sprintf("nfn_deletion_%d",time.Now().UnixNano());quoted:=pgx.Identifier{schema}.Sanitize()
 f:=&deletionFixture{t,db,ctx};f.exec("CREATE SCHEMA "+quoted);t.Cleanup(func(){if _,e:=db.Exec(ctx,"DROP SCHEMA "+quoted+" CASCADE");e!=nil{t.Error(e)}});f.exec("SET search_path TO "+quoted)
 parsed,err:=url.Parse(raw);if err!=nil{t.Fatal(err)};q:=parsed.Query();q.Set("search_path",schema);parsed.RawQuery=q.Encode();t.Setenv("DATABASE_URL",parsed.String())
 t.Setenv("DELETION_RETENTION_POLICY_APPROVED","true");t.Setenv("COMMUNITY_DELETION_POLICY","");t.Setenv("COMMUNITY_SAFETY_ENABLED","false");t.Setenv("JWT_SECRET","isolated-deletion-test-secret")
 f.exec(`CREATE TABLE teams(id integer PRIMARY KEY,team_name text,contact_name text,email text,phone text,password_hash text,pitch_address text,pitch_name text,pitch_latitude float8,pitch_longitude float8,rejection_reason text,deletion_pending_at timestamptz)`)
 f.exec(`CREATE TABLE account_deletion_requests(id bigint PRIMARY KEY,team_id integer,team_name text,requester_email text,reason text,status text,ownership_verified boolean DEFAULT false,ownership_verified_at timestamptz,approved_at timestamptz,approval_note text,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),completed_at timestamptz,admin_notes text,deletion_impact jsonb)`)
 f.exec(`CREATE TABLE account_deletion_audit(request_id bigint,event_type text,actor_type text,details jsonb)`)
 f.exec(`CREATE TABLE verification_documents(team_id integer,storage_key text)`);f.exec(`CREATE TABLE team_logos(team_id integer)`);f.exec(`CREATE TABLE squad_players(team_id integer)`)
 f.exec(`CREATE TABLE match_messages(id serial PRIMARY KEY,match_request_id integer,sender_team_id integer,message text)`)
 f.exec(`CREATE TABLE match_requests(id serial PRIMARY KEY,sender_team_id integer,receiver_team_id integer,message text)`)
 f.exec(`CREATE TABLE match_chat_reads(team_id integer)`);f.exec(`CREATE TABLE match_result_submissions(team_id integer)`);f.exec(`CREATE TABLE match_team_completions(team_id integer)`)
 f.exec(`CREATE TABLE payments(team_id integer,reference text)`)
 for _,path:=range []string{"../../migrations/025_deletion_fresh_ownership.sql","../../migrations/026_community_safety.sql","../../migrations/027_deletion_self_service.sql","../../migrations/028_account_security.sql"}{data,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)};f.exec(strings.ReplaceAll(string(data),"public.",""))}
 hash,err:=bcrypt.GenerateFromPassword([]byte("disposable-password"),bcrypt.MinCost);if err!=nil{t.Fatal(err)}
 f.exec(`INSERT INTO teams(id,team_name,email,password_hash) VALUES(1,'Disposable team','test@invalid.example',$1),(2,'Opponent','opponent@invalid.example',$1),(3,'Unrelated','other@invalid.example',$1)`,string(hash))
 f.exec(`INSERT INTO account_sessions(session_id,team_id,device_label,expires_at) VALUES(repeat('a',64),1,'Test browser',NOW()+interval '1 day'),(repeat('b',64),2,'Test opponent',NOW()+interval '1 day')`)
 f.exec(`INSERT INTO security_action_attempts(team_id,purpose) VALUES(1,'DATA_EXPORT'),(2,'DATA_EXPORT')`)
 f.request(1,1);return f
}
func(f *deletionFixture)exec(q string,args ...any){f.t.Helper();if _,e:=f.db.Exec(f.ctx,q,args...);e!=nil{f.t.Fatal(e)}}
func(f *deletionFixture)request(id,team int){f.exec(`INSERT INTO account_deletion_requests(id,team_id,team_name,requester_email,status) SELECT $1,id,team_name,email,'PENDING' FROM teams WHERE id=$2`,id,team)}
func(f *deletionFixture)call(h http.HandlerFunc,team int,method,path,body string)*httptest.ResponseRecorder{f.t.Helper();r:=httptest.NewRequest(method,path,strings.NewReader(body));if team>0{r=r.WithContext(context.WithValue(r.Context(),"team_id",fmt.Sprint(team)))};w:=httptest.NewRecorder();h(w,r);return w}
func(f *deletionFixture)want(w *httptest.ResponseRecorder,status int){f.t.Helper();if w.Code!=status{f.t.Fatalf("HTTP %d want %d: %s",w.Code,status,w.Body.String())}}
const confirmOwnership=`{"request_id":1,"password":"disposable-password"}`
const approveReview=`{"id":1,"confirmation":"APPROVE REVIEW ONLY","note":"Disposable test retention review"}`
const prepareDelete=`{"id":1,"confirmation":"DEACTIVATE APPROVED TEAM"}`
const executeDelete=`{"id":1,"confirmation":"ERASE PRIVATE TEAM DATA"}`

func TestDeletionLifecycle(t *testing.T){
 f:=newDeletionFixture(t);f.want(f.call(VerifyOwnership,1,"POST","/",`{"request_id":1}`),400)
 f.want(f.call(VerifyOwnership,1,"POST","/",`{"request_id":1,"password":"wrong"}`),403)
 f.want(f.call(VerifyOwnership,1,"POST","/",confirmOwnership),200)
 f.exec(`UPDATE account_deletion_requests SET ownership_verified_at=now()-interval '25 hours' WHERE id=1`)
 f.want(f.call(Approve,0,"POST","/",approveReview),409)
 f.want(f.call(VerifyOwnership,1,"POST","/",confirmOwnership),200);f.want(f.call(Approve,0,"POST","/",approveReview),200)
 f.want(f.call(ExecuteDeletion,0,"POST","/",executeDelete),409)
 f.exec(`INSERT INTO community_acceptances(team_id,version) VALUES(1,'test'),(2,'test')`)
 f.exec(`INSERT INTO team_blocks(blocker_team_id,blocked_team_id) VALUES(1,2),(2,1),(2,3)`)
 f.exec(`INSERT INTO match_messages(match_request_id,sender_team_id,message) VALUES(1,1,'private'),(1,2,'opponent message')`)
 f.exec(`INSERT INTO community_reports(id,reporter_team_id,target_team_id,message_id,reason,details,evidence) VALUES(1,1,2,2,'HARASSMENT','personal details','private report evidence'),(2,2,3,NULL,'SPAM','unrelated details','unrelated evidence')`)
 f.exec(`INSERT INTO community_moderation_audit(report_id,action,note) VALUES(1,'REVIEWING','personal review note'),(2,'REVIEWING','unrelated review note')`)
 preview:=f.call(Impact,0,"GET","/?id=1","");f.want(preview,200);var impact struct{Policy policyPreview `json:"policy"`};if json.Unmarshal(preview.Body.Bytes(),&impact)!=nil||len(impact.Policy.Blockers)==0||impact.Policy.CommunityRows==0{t.Fatal("community policy blockers missing")}
 t.Setenv("DELETION_RETENTION_POLICY_APPROVED","false");f.want(f.call(PrepareDeactivation,0,"POST","/",prepareDelete),503)
 t.Setenv("DELETION_RETENTION_POLICY_APPROVED","true");f.want(f.call(PrepareDeactivation,0,"POST","/",prepareDelete),409)
 // Explicit test-only selection; no operator or production choice is made here.
 t.Setenv("COMMUNITY_DELETION_POLICY","redact");f.want(f.call(PrepareDeactivation,0,"POST","/",prepareDelete),200)
 root:=t.TempDir();t.Setenv("VERIFICATION_STORAGE_PROVIDER","local");t.Setenv("VERIFICATION_STORAGE_DIR",root)
 f.exec(`INSERT INTO verification_documents VALUES(1,'../unsafe')`);f.exec(`INSERT INTO team_logos VALUES(1)`);f.exec(`INSERT INTO squad_players VALUES(1)`);f.exec(`INSERT INTO payments VALUES(1,'retained-test-reference')`);f.exec(`INSERT INTO match_requests(sender_team_id,receiver_team_id,message) VALUES(1,2,'private request')`)
 f.want(f.call(ExecuteDeletion,0,"POST","/",executeDelete),503)
 f.exec(`UPDATE verification_documents SET storage_key='document.pdf'`);if os.WriteFile(filepath.Join(root,"document.pdf"),[]byte("disposable"),0600)!=nil{t.Fatal("unable to write fixture")}
 f.exec(`ALTER TABLE teams ADD CONSTRAINT test_prevent_cleanup CHECK(email NOT LIKE 'deleted-team-%')`);f.want(f.call(ExecuteDeletion,0,"POST","/",executeDelete),503)
 var count int;var content string
 if f.db.QueryRow(f.ctx,`SELECT count(*) FROM verification_documents WHERE team_id=1`).Scan(&count)!=nil||count!=1{t.Fatal("database rollback failed")}
 f.exec(`ALTER TABLE teams DROP CONSTRAINT test_prevent_cleanup`);f.want(f.call(ExecuteDeletion,0,"POST","/",executeDelete),200)
 for _,table:=range []string{"account_sessions","security_action_attempts"}{
  if f.db.QueryRow(f.ctx,"SELECT count(*) FROM "+table+" WHERE team_id=1").Scan(&count)!=nil||count!=0{t.Fatal("deleted account security metadata remains")}
  if f.db.QueryRow(f.ctx,"SELECT count(*) FROM "+table+" WHERE team_id=2").Scan(&count)!=nil||count!=1{t.Fatal("opponent security metadata changed")}
 }
 if _,e:=os.Stat(filepath.Join(root,"document.pdf"));!os.IsNotExist(e){t.Fatal("external object remains")}
 if f.db.QueryRow(f.ctx,`SELECT email FROM teams WHERE id=1`).Scan(&content)!=nil||content!="deleted-team-1@invalid.example"{t.Fatal("profile not anonymized")}
 if f.db.QueryRow(f.ctx,`SELECT evidence FROM community_reports WHERE id=1`).Scan(&content)!=nil||content!="[Redacted after account deletion]"{t.Fatal("report evidence retained")}
 if f.db.QueryRow(f.ctx,`SELECT note FROM community_moderation_audit WHERE report_id=1`).Scan(&content)!=nil||content!="[Redacted after account deletion]"{t.Fatal("moderation note retained")}
 if f.db.QueryRow(f.ctx,`SELECT evidence FROM community_reports WHERE id=2`).Scan(&content)!=nil||content!="unrelated evidence"{t.Fatal("unrelated report modified")}
 if f.db.QueryRow(f.ctx,`SELECT message FROM match_messages WHERE sender_team_id=2`).Scan(&content)!=nil||content!="opponent message"{t.Fatal("opponent message modified")}
 if f.db.QueryRow(f.ctx,`SELECT count(*) FROM payments WHERE team_id=1`).Scan(&count)!=nil||count!=1{t.Fatal("payment association lost")}
 for _,table:=range []string{"verification_documents","team_logos","squad_players"}{if f.db.QueryRow(f.ctx,`SELECT count(*) FROM `+table+` WHERE team_id=1`).Scan(&count)!=nil||count!=0{t.Fatal("private rows remain",table)}}
 if f.db.QueryRow(f.ctx,`SELECT count(*) FROM team_blocks WHERE blocker_team_id=1 OR blocked_team_id=1`).Scan(&count)!=nil||count!=0{t.Fatal("block relationships remain")}
 f.want(f.call(ExecuteDeletion,0,"POST","/",executeDelete),200)
 if f.db.QueryRow(f.ctx,`SELECT count(*) FROM account_deletion_audit WHERE request_id=1 AND event_type='DELETION_COMPLETED'`).Scan(&count)!=nil||count!=1{t.Fatal("completion was duplicated")}
 if f.db.QueryRow(f.ctx,`SELECT count(*) FROM account_deletion_audit WHERE request_id=1 AND event_type='DELETION_FAILED'`).Scan(&count)!=nil||count!=2{t.Fatal("failure audit missing")}
 t.Setenv("COMMUNITY_SAFETY_ENABLED","true")
 f.want(f.call(safety.Reports,2,"POST","/",`{"team_id":1,"reason":"SPAM"}`),404)
}

func TestDeletionSelfService(t *testing.T){
 f:=newDeletionFixture(t);f.request(2,2);f.exec(`UPDATE account_deletion_requests SET admin_notes='private operator note'`)
 own:=f.call(MyRequests,1,"GET","/","");f.want(own,200);var list []struct{ID int64 `json:"id"`};if json.Unmarshal(own.Body.Bytes(),&list)!=nil||len(list)!=1||list[0].ID!=1{t.Fatal("another team's request leaked")};if strings.Contains(own.Body.String(),"operator note"){t.Fatal("admin notes leaked")}
 f.want(f.call(MyRequests,0,"GET","/",""),401)
 f.want(f.call(Cancel,1,"POST","/",`{"request_id":2,"password":"disposable-password"}`),409)
 for i:=0;i<5;i++{f.want(f.call(VerifyOwnership,1,"POST","/",`{"request_id":1,"password":"wrong"}`),403)}
 f.want(f.call(VerifyOwnership,1,"POST","/",confirmOwnership),429)
 f.exec(`UPDATE deletion_auth_windows SET window_start=now()-interval '16 minutes'`);f.want(f.call(VerifyOwnership,1,"POST","/",confirmOwnership),200)
 f.want(f.call(Cancel,1,"POST","/",confirmOwnership),200);f.want(f.call(Cancel,1,"POST","/",confirmOwnership),200);f.want(f.call(VerifyOwnership,1,"POST","/",confirmOwnership),403)
 var count int;if f.db.QueryRow(f.ctx,`SELECT count(*) FROM account_deletion_audit WHERE request_id=1 AND event_type='DELETION_CANCELLED'`).Scan(&count)!=nil||count!=1{t.Fatal("cancellation not idempotent")}
 f.request(3,1);f.want(f.call(VerifyOwnership,1,"POST","/",`{"request_id":3,"password":"disposable-password"}`),200)
 f.want(f.call(Approve,0,"POST","/",strings.Replace(approveReview,`"id":1`,`"id":3`,1)),200)
 token1,e:=auth.GenerateToken(1);if e!=nil{t.Fatal(e)}
 entered:=make(chan struct{});release:=make(chan struct{});finished:=make(chan int,1)
 defer func(){select{case <-release:default:close(release)}}()
 go func(){r:=httptest.NewRequest("POST","/",nil);r.Header.Set("Authorization","Bearer "+token1);w:=httptest.NewRecorder();auth.Middleware(func(w http.ResponseWriter,r *http.Request){close(entered);<-release;w.WriteHeader(204)})(w,r);finished<-w.Code}()
 select{case <-entered:case <-time.After(5*time.Second):t.Fatal("authenticated request did not enter handler")}
 f.want(f.call(PrepareDeactivation,0,"POST","/",strings.Replace(prepareDelete,`"id":1`,`"id":3`,1)),409)
 close(release);if code:=<-finished;code!=204{t.Fatalf("active handler status %d",code)}
 f.want(f.call(PrepareDeactivation,0,"POST","/",strings.Replace(prepareDelete,`"id":1`,`"id":3`,1)),200)
 f.want(f.call(Cancel,1,"POST","/",`{"request_id":3,"password":"disposable-password"}`),403)
 // A pre-existing valid JWT cannot authorize a handler during exclusive
 // maintenance or after deactivation; successful active access still works.
 token,e:=auth.GenerateToken(2);if e!=nil{t.Fatal(e)}
 authenticated:=func()*httptest.ResponseRecorder{r:=httptest.NewRequest("GET","/",nil);r.Header.Set("Authorization","Bearer "+token);w:=httptest.NewRecorder();auth.Middleware(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(204)})(w,r);return w}
 lockLease,locked,e:=accountstate.Acquire(f.ctx,f.db,2,false);if e!=nil||!locked{t.Fatal(e)};f.want(authenticated(),409);lockLease.Release();f.want(authenticated(),204)
 f.exec(`UPDATE teams SET deletion_pending_at=now() WHERE id=2`);f.want(authenticated(),401)
 emailToken,e:=jwt.NewWithClaims(jwt.SigningMethodHS256,jwt.MapClaims{"purpose":"email_change","team_id":2,"old_email":"opponent@invalid.example","new_email":"should-not-change@invalid.example","exp":time.Now().Add(time.Hour).Unix()}).SignedString([]byte("isolated-deletion-test-secret"));if e!=nil{t.Fatal(e)}
 f.want(f.call(auth.ConfirmEmailChange,0,"POST","/?token="+url.QueryEscape(emailToken),""),409)
 var email string;if f.db.QueryRow(f.ctx,`SELECT email FROM teams WHERE id=2`).Scan(&email)!=nil||email!="opponent@invalid.example"{t.Fatal("deactivated account email changed")}

 lockLease,locked,e=accountstate.Acquire(f.ctx,f.db,1,false);if e!=nil||!locked{t.Fatal(e)}
 f.want(f.call(ExecuteDeletion,0,"POST","/",strings.Replace(executeDelete,`"id":1`,`"id":3`,1)),409);lockLease.Release()
 f.want(f.call(ExecuteDeletion,0,"POST","/",strings.Replace(executeDelete,`"id":1`,`"id":3`,1)),200)
}

