package safety_test

import (
 "context"
 "fmt"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "strings"
 "testing"
 "time"

 "football-team-network/internal/admin"
 "football-team-network/internal/chat"
 "football-team-network/internal/safety"
 "github.com/jackc/pgx/v5"
)

func TestCommunitySafetyLifecycle(t *testing.T){
 raw:=os.Getenv("TEST_DATABASE_URL");if raw==""{t.Skip("isolated TEST_DATABASE_URL required")}
 ctx:=context.Background();db,e:=pgx.Connect(ctx,raw);if e!=nil{t.Fatal(e)};defer db.Close(ctx)
 schema:=fmt.Sprintf("nfn_safety_%d",time.Now().UnixNano());quoted:=pgx.Identifier{schema}.Sanitize()
 exec:=func(q string,args ...any){t.Helper();if _,e:=db.Exec(ctx,q,args...);e!=nil{t.Fatal(e)}}
 exec("CREATE SCHEMA "+quoted);defer db.Exec(ctx,"DROP SCHEMA "+quoted+" CASCADE");exec("SET search_path TO "+quoted)
 u,e:=url.Parse(raw);if e!=nil{t.Fatal(e)};query:=u.Query();query.Set("search_path",schema);u.RawQuery=query.Encode()
 t.Setenv("DATABASE_URL",u.String());t.Setenv("COMMUNITY_SAFETY_ENABLED","true");t.Setenv("ADMIN_API_KEY","isolated-moderation-key")
 exec(`CREATE TABLE teams(id integer PRIMARY KEY,team_name text,deletion_pending_at timestamptz)`)
 exec(`CREATE TABLE match_requests(id integer PRIMARY KEY,sender_team_id integer,receiver_team_id integer,status text)`)
 exec(`CREATE TABLE match_messages(id serial PRIMARY KEY,match_request_id integer,sender_team_id integer,message text,created_at timestamptz DEFAULT now())`)
 exec(`CREATE TABLE match_chat_reads(match_request_id integer,team_id integer,last_read_at timestamptz,PRIMARY KEY(match_request_id,team_id))`)
 migration,e:=os.ReadFile("../../migrations/026_community_safety.sql");if e!=nil{t.Fatal(e)};exec(string(migration))
 exec(`INSERT INTO teams VALUES(1,'Team one'),(2,'Team two'),(3,'Unrelated team')`)
 exec(`INSERT INTO match_requests VALUES(1,1,2,'ACCEPTED')`)
 exec(`INSERT INTO match_messages(match_request_id,sender_team_id,message) VALUES(1,2,'reported evidence'),(1,1,'own message')`)
 call:=func(handler http.HandlerFunc,team int,method,path,body string,key bool)*httptest.ResponseRecorder{t.Helper();r:=httptest.NewRequest(method,path,strings.NewReader(body));if team>0{r=r.WithContext(context.WithValue(r.Context(),"team_id",fmt.Sprint(team)))};if key{r.Header.Set("X-Admin-Key","isolated-moderation-key")};w:=httptest.NewRecorder();handler(w,r);return w}
 want:=func(w *httptest.ResponseRecorder,status int){t.Helper();if w.Code!=status{t.Fatalf("HTTP %d want %d: %s",w.Code,status,w.Body.String())}}
 send:=safety.RequirePolicy(safety.GuardInteraction(chat.HandleMessages,false))
 want(call(send,1,"POST","/",`{"match_request_id":1,"message":"hello"}`,false),428)
 want(call(safety.Policy,1,"POST","/",`{"version":"2026-11-24","accepted":false}`,false),400)
 want(call(safety.Policy,1,"POST","/",`{"version":"old","accepted":true}`,false),400)
 want(call(safety.Policy,1,"POST","/",`{"version":"2026-11-24","accepted":true}`,false),200)
 want(call(send,1,"POST","/",`{"match_request_id":1,"message":"hello"}`,false),201)
 // Message reports must belong to the reporter's match, never another team's chat.
 report:=`{"message_id":1,"reason":"HARASSMENT","details":"Test concern"}`
 want(call(safety.Reports,0,"POST","/",report,false),401)
 want(call(safety.Reports,3,"POST","/",report,false),404)
 want(call(safety.Reports,1,"POST","/",`{"message_id":2,"reason":"SPAM"}`,false),404)
 want(call(safety.Reports,1,"POST","/",report,false),201)
 want(call(safety.Reports,1,"POST","/",report,false),409)
 want(call(safety.Reports,1,"POST","/",`{"team_id":2,"reason":"IMPERSONATION"}`,false),201)
 want(call(safety.Reports,1,"POST","/",`{"team_id":1,"reason":"SPAM"}`,false),404)
 want(call(safety.Blocks,1,"POST","/",`{"team_id":1}`,false),400)
 want(call(safety.Blocks,1,"POST","/",`{"team_id":2}`,false),200)
 want(call(safety.Blocks,1,"POST","/",`{"team_id":2}`,false),200)
 want(call(send,1,"POST","/",`{"match_request_id":1,"message":"blocked send"}`,false),403)
 interaction:=func(w http.ResponseWriter,r *http.Request){w.WriteHeader(204)}
 want(call(safety.GuardInteraction(interaction,true),1,"POST","/",`{"receiver_team_id":2}`,false),403)
 want(call(safety.GuardInteraction(interaction,false),2,"POST","/",`{"match_request_id":1}`,false),403)
 want(call(safety.Policy,2,"POST","/",`{"version":"2026-11-24","accepted":true}`,false),200)
 want(call(send,2,"POST","/",`{"match_request_id":1,"message":"blocked reply"}`,false),403)
 // Another team cannot remove team one's block by supplying its own identity.
 want(call(safety.Blocks,2,"DELETE","/",`{"team_id":1}`,false),200)
 want(call(send,2,"POST","/",`{"match_request_id":1,"message":"still blocked"}`,false),403)
 want(call(safety.Blocks,1,"DELETE","/",`{"team_id":2}`,false),200)
 want(call(send,2,"POST","/",`{"match_request_id":1,"message":"unblocked"}`,false),201)
 want(call(safety.GuardInteraction(interaction,true),1,"POST","/",`{"receiver_team_id":2}`,false),204)
 // A block waits for an already authorized interaction to finish, then
 // prevents any following interaction from reaching its handler.
 entered:=make(chan struct{});release:=make(chan struct{});interactionDone:=make(chan int,1);blockDone:=make(chan int,1)
 guarded:=safety.GuardInteraction(func(w http.ResponseWriter,r *http.Request){close(entered);<-release;w.WriteHeader(204)},true)
 go func(){interactionDone<-call(guarded,1,"POST","/",`{"receiver_team_id":3}`,false).Code}()
 select{case <-entered:case <-time.After(5*time.Second):t.Fatal("interaction did not enter")}
 go func(){blockDone<-call(safety.Blocks,1,"POST","/",`{"team_id":3}`,false).Code}()
 select{case code:=<-blockDone:close(release);t.Fatalf("block bypassed active pair lock: %d",code);case <-time.After(100*time.Millisecond):}
 close(release)
 if code:=<-interactionDone;code!=204{t.Fatalf("interaction status %d",code)}
 select{case code:=<-blockDone:if code!=200{t.Fatalf("block status %d",code)};case <-time.After(5*time.Second):t.Fatal("block did not finish")}
 want(call(safety.GuardInteraction(interaction,true),1,"POST","/",`{"receiver_team_id":3}`,false),403)
 action:=admin.Auth(safety.AdminAction)
 want(call(action,0,"POST","/",`{"id":1,"action":"HIDE_MESSAGE","note":"Confirmed test violation"}`,false),401)
 want(call(action,0,"POST","/",`{"id":1,"action":"HIDE_MESSAGE","note":"Confirmed test violation"}`,true),200)
 var content string;if e=db.QueryRow(ctx,`SELECT message FROM match_messages WHERE id=1`).Scan(&content);e!=nil||content!="[Removed by moderator]"{t.Fatal("message not hidden",e)}
 var evidence string;if e=db.QueryRow(ctx,`SELECT evidence FROM community_reports WHERE id=1`).Scan(&evidence);e!=nil||evidence!="reported evidence"{t.Fatal("report evidence changed",e)}
 want(call(action,0,"POST","/",`{"id":1,"action":"SUSPEND_TEAM","note":"Confirmed test violation"}`,true),200)
 allowed,e:=safety.AccountAllowed(ctx,2);if e!=nil||allowed{t.Fatal("suspension not enforced",e)}
 want(call(action,0,"POST","/",`{"id":1,"action":"RESTORE_TEAM","note":"Appeal reviewed and accepted"}`,true),200)
 allowed,e=safety.AccountAllowed(ctx,2);if e!=nil||!allowed{t.Fatal("restoration not enforced",e)}
 var count int;if e=db.QueryRow(ctx,`SELECT count(*) FROM community_moderation_audit WHERE report_id=1`).Scan(&count);e!=nil||count!=3{t.Fatal("audit missing",e)}
 want(call(admin.Auth(safety.AdminReports),0,"GET","/","",false),401)
 want(call(admin.Auth(safety.AdminReports),0,"GET","/","",true),200)
 t.Setenv("COMMUNITY_SAFETY_ENABLED","false")
 want(call(safety.Reports,1,"POST","/",report,false),503)
}

