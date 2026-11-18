package matches

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"
 "football-team-network/internal/auth"
 "github.com/jackc/pgx/v5"
)

// Exercises JWT middleware, real verification queries, compatibility SQL,
// and match request INSERT/UPDATE over HTTP against isolated PostgreSQL.
func TestMatchRequestAuthenticatedDatabaseE2E(t *testing.T) {
 url:=os.Getenv("TEST_DATABASE_URL")
 if url=="" {t.Skip("isolated TEST_DATABASE_URL required")}
 t.Setenv("DATABASE_URL",url)
 t.Setenv("JWT_SECRET","isolated-e2e-secret")
 ctx:=context.Background()
 conn,err:=pgx.Connect(ctx,url);if err!=nil {t.Fatal(err)};defer conn.Close(ctx)
 _,err=conn.Exec(ctx,`CREATE TABLE IF NOT EXISTS teams (
 id integer PRIMARY KEY, verification_status text, expiry_date timestamptz,
 football_division text, age_category text, category text, deletion_pending_at timestamptz
 )`);if err!=nil {t.Fatal(err)}
 _,err=conn.Exec(ctx,`CREATE TABLE IF NOT EXISTS match_requests (
 id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 sender_team_id integer, receiver_team_id integer, match_date timestamptz,
 location text, venue_latitude double precision, venue_longitude double precision,
 message text, status text, created_at timestamptz DEFAULT now(), updated_at timestamptz
 )`);if err!=nil {t.Fatal(err)}
 _,err=conn.Exec(ctx,`TRUNCATE TABLE match_requests, teams RESTART IDENTITY`);if err!=nil {t.Fatal(err)}
 _,err=conn.Exec(ctx,`INSERT INTO teams (id,verification_status,expiry_date,football_division,age_category,category) VALUES
 (101,'VERIFIED',now()+interval '30 days','MENS','U17','Football Club'),
 (102,'VERIFIED',now()+interval '30 days','MENS','U17','Football Club'),
 (103,'VERIFIED',now()+interval '30 days','WOMENS','U17','Football Club'),
 (104,'VERIFIED',now()+interval '30 days','MENS','SENIOR','Football Club'),
 (105,'PENDING',NULL,'MENS','U17','Football Club')`);if err!=nil {t.Fatal(err)}
 token:=func(id int)string{t.Helper();v,e:=auth.GenerateToken(id);if e!=nil{t.Fatal(e)};return v}
 send:=func(id int,handler http.HandlerFunc,body string)int{
  t.Helper()
  req:=httptest.NewRequest(http.MethodPost,"/api/matches",strings.NewReader(body))
  req.Header.Set("Authorization","Bearer "+token(id))
  rec:=httptest.NewRecorder()
  auth.Middleware(handler)(rec,req)
  return rec.Code
 }
 body:=func(receiver int)string{return fmt.Sprintf(`{"receiver_team_id":%d,"match_date":%q,"location":"Isolated Test Stadium"}`,receiver,time.Now().Add(48*time.Hour).Format(time.RFC3339))}
 for _,tc:=range []struct{name string;sender,receiver,want int}{
  {"unverified sender",105,102,403},
  {"unverified receiver",101,105,403},
  {"different division",101,103,403},
  {"different age",101,104,403},
  {"verified compatible",101,102,201},
 }{
  t.Run(tc.name,func(t *testing.T){got:=send(tc.sender,CreateMatchRequest,body(tc.receiver));if got!=tc.want{t.Fatalf("HTTP %d want %d",got,tc.want)}})
 }
 var id int
 if err:=conn.QueryRow(ctx,`SELECT id FROM match_requests WHERE sender_team_id=101 AND receiver_team_id=102 AND status='PENDING'`).Scan(&id);err!=nil{t.Fatal(err)}
 accept:=fmt.Sprintf(`{"match_request_id":%d}`,id)
 if got:=send(101,AcceptMatchRequest,accept);got!=400{t.Fatalf("sender accepted: %d",got)}
 if got:=send(102,AcceptMatchRequest,accept);got!=200{t.Fatalf("receiver accept: %d",got)}
 var status string
 if err:=conn.QueryRow(ctx,`SELECT status FROM match_requests WHERE id=$1`,id).Scan(&status);err!=nil{t.Fatal(err)}
 if status!="ACCEPTED"{t.Fatalf("status=%s",status)}
 // The same confirmed fixture must be visible to both teams and the network calendar.
 get:=func(teamID int,handler http.HandlerFunc,path string) *httptest.ResponseRecorder {
  t.Helper()
  req:=httptest.NewRequest(http.MethodGet,path,nil)
  req.Header.Set("Authorization","Bearer "+token(teamID))
  rec:=httptest.NewRecorder()
  auth.Middleware(handler)(rec,req)
  if rec.Code!=http.StatusOK {t.Fatalf("GET %s for team %d: HTTP %d: %s",path,teamID,rec.Code,rec.Body.String())}
  return rec
 }
 // Match Centre requires these related tables even if the test match has no scores or chat.
 for _,sql:=range []string{
  `CREATE TABLE IF NOT EXISTS match_results (match_request_id integer PRIMARY KEY,sender_score integer,receiver_score integer)`,
  `CREATE TABLE IF NOT EXISTS match_result_submissions (match_request_id integer,team_id integer)`,
  `CREATE TABLE IF NOT EXISTS match_team_completions (match_request_id integer,team_id integer)`,
  `CREATE TABLE IF NOT EXISTS match_messages (match_request_id integer,sender_team_id integer,created_at timestamptz)`,
  `CREATE TABLE IF NOT EXISTS match_chat_reads (match_request_id integer,team_id integer,last_read_at timestamptz)`,
 } {if _,err:=conn.Exec(ctx,sql);err!=nil{t.Fatal(err)}}
 for _,teamID:=range []int{101,102}{
  rec:=get(teamID,GetTeamMatches,"/api/matches/team")
  var mine []MatchRequest
  if err:=json.Unmarshal(rec.Body.Bytes(),&mine);err!=nil{t.Fatal(err)}
  found:=false
  for _,m:=range mine {if m.ID==id && m.Status=="ACCEPTED" {found=true}}
  if !found {t.Fatalf("team %d My Fixtures missing accepted match %d",teamID,id)}
 }
 rec:=get(101,AcceptedFixtures,"/api/matches/fixtures")
 var fixtures []Fixture
 if err:=json.Unmarshal(rec.Body.Bytes(),&fixtures);err!=nil{t.Fatal(err)}
 found:=false
 for _,f:=range fixtures {if f.ID==id && f.Status=="ACCEPTED" && f.SenderTeamID==101 && f.ReceiverTeamID==102 {found=true}}
 if !found {t.Fatalf("All Fixtures missing accepted match %d",id)}

}
