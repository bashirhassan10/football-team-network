package deletion

import (
 "context"
 "fmt"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
 "golang.org/x/crypto/bcrypt"
)

// Disposable schema only: never use DATABASE_URL or production fixtures as input.
func TestDeletionLifecycle(t *testing.T) {
 raw := os.Getenv("TEST_DATABASE_URL")
 if raw == "" { t.Skip("isolated TEST_DATABASE_URL required") }
 ctx := context.Background()
 db, err := pgx.Connect(ctx, raw); if err != nil { t.Fatal(err) }; defer db.Close(ctx)
 schema := fmt.Sprintf("nfn_deletion_%d", time.Now().UnixNano())
 quoted := pgx.Identifier{schema}.Sanitize()
 if _, err = db.Exec(ctx, "CREATE SCHEMA " + quoted); err != nil { t.Fatal(err) }
 defer func(){ if _, e := db.Exec(ctx,"DROP SCHEMA " + quoted + " CASCADE"); e != nil {t.Error(e)} }()
 if _, err = db.Exec(ctx, "SET search_path TO " + quoted); err != nil { t.Fatal(err) }
 parsed, err := url.Parse(raw); if err != nil { t.Fatal(err) }
 query := parsed.Query(); query.Set("search_path",schema); parsed.RawQuery=query.Encode()
 t.Setenv("DATABASE_URL", parsed.String())
 t.Setenv("DELETION_RETENTION_POLICY_APPROVED", "true")
 exec := func(sql string, args ...any){t.Helper(); if _, e:=db.Exec(ctx,sql,args...);e!=nil {t.Fatal(e)}}
 exec(`CREATE TABLE teams(id integer PRIMARY KEY, team_name text, contact_name text, email text, phone text, password_hash text, pitch_address text, pitch_name text, pitch_latitude float8, pitch_longitude float8, rejection_reason text, deletion_pending_at timestamptz)`)
 exec(`CREATE TABLE account_deletion_requests(id bigint PRIMARY KEY,team_id integer,team_name text,requester_email text,reason text,status text,ownership_verified boolean,ownership_verified_at timestamptz,approved_at timestamptz,approval_note text,updated_at timestamptz,completed_at timestamptz,admin_notes text,deletion_impact jsonb)`)
 exec(`CREATE TABLE account_deletion_audit(request_id bigint,event_type text,actor_type text,details jsonb)`)
 exec(`CREATE TABLE verification_documents(team_id integer,storage_key text)`)
 exec(`CREATE TABLE team_logos(team_id integer)`)
 exec(`CREATE TABLE squad_players(team_id integer)`)
 exec(`CREATE TABLE match_messages(sender_team_id integer,message text)`)
 exec(`CREATE TABLE match_requests(sender_team_id integer,receiver_team_id integer,message text)`)
 exec(`CREATE TABLE payments(team_id integer,reference text)`)
 hash, err := bcrypt.GenerateFromPassword([]byte("disposable-password"),bcrypt.MinCost);if err!=nil {t.Fatal(err)}
 exec(`INSERT INTO teams(id,team_name,email,password_hash) VALUES(1,'Disposable team','test@invalid.example',$1),(2,'Opponent','opponent@invalid.example',$1)`,string(hash))
 exec(`INSERT INTO account_deletion_requests(id,team_id,team_name,requester_email,status,ownership_verified) VALUES(1,1,'Disposable team','test@invalid.example','PENDING',false)`)
 call := func(handler http.HandlerFunc, body string) int {t.Helper();req:=httptest.NewRequest("POST","/",strings.NewReader(body));req=req.WithContext(context.WithValue(req.Context(),"team_id","1"));w:=httptest.NewRecorder();handler(w,req);return w.Code}
 want := func(got, expected int){t.Helper();if got!=expected {t.Fatalf("status %d want %d",got,expected)}}
 want(call(VerifyOwnership,`{"request_id":1}`),400)
 want(call(VerifyOwnership,`{"request_id":1,"password":"wrong"}`),403)
 want(call(VerifyOwnership,`{"request_id":1,"password":"disposable-password"}`),200)
 exec(`UPDATE account_deletion_requests SET ownership_verified_at=NOW()-INTERVAL '25 hours'`)
 approve := `{"id":1,"confirmation":"APPROVE REVIEW ONLY","note":"Disposable test retention review"}`
 want(call(Approve,approve),409)
 want(call(VerifyOwnership,`{"request_id":1,"password":"disposable-password"}`),200)
 want(call(Approve,approve),200)
 executeBody:=`{"id":1,"confirmation":"ERASE PRIVATE TEAM DATA"}`
 want(call(ExecuteDeletion,executeBody),409)
 t.Setenv("DELETION_RETENTION_POLICY_APPROVED", "false")
 want(call(PrepareDeactivation,`{"id":1,"confirmation":"DEACTIVATE APPROVED TEAM"}`),503)
 t.Setenv("DELETION_RETENTION_POLICY_APPROVED", "true")
 want(call(PrepareDeactivation,`{"id":1,"confirmation":"DEACTIVATE APPROVED TEAM"}`),200)
 // A failed storage cleanup leaves the DB and request retryable.
 root:=t.TempDir();t.Setenv("VERIFICATION_STORAGE_PROVIDER","local");t.Setenv("VERIFICATION_STORAGE_DIR",root)
 exec(`INSERT INTO verification_documents VALUES(1,'document.pdf')`)
 exec(`INSERT INTO squad_players VALUES(1)`)
 exec(`INSERT INTO team_logos VALUES(1)`)
 exec(`INSERT INTO payments VALUES(1,'retained-test-reference')`)
 exec(`INSERT INTO match_messages VALUES(1,'private'),(2,'opponent message')`)
 exec(`INSERT INTO match_requests VALUES(1,2,'private request')`)
 // LocalStorage rejects an unsafe key before database cleanup starts.
 exec(`UPDATE verification_documents SET storage_key='../unsafe'`)
 want(call(ExecuteDeletion,executeBody),503)
 var status string
 if err=db.QueryRow(ctx,`SELECT status FROM account_deletion_requests WHERE id=1`).Scan(&status);err!=nil||status!="APPROVED_FOR_DELETION" {t.Fatalf("failed cleanup changed request: %s %v",status,err)}
 exec(`UPDATE verification_documents SET storage_key='document.pdf'`)
 if err=os.WriteFile(filepath.Join(root,"document.pdf"),[]byte("disposable"),0600);err!=nil {t.Fatal(err)}
 // Inject a database failure after external deletion: DB changes roll back,
 // and a retry tolerates the already-removed object.
 exec(`ALTER TABLE teams ADD CONSTRAINT test_prevent_anonymization CHECK (email NOT LIKE 'deleted-team-%')`)
 want(call(ExecuteDeletion,executeBody),503)
 if err=db.QueryRow(ctx,`SELECT status FROM account_deletion_requests WHERE id=1`).Scan(&status);err!=nil||status!="APPROVED_FOR_DELETION" {t.Fatal("DB failure completed request",err)}
 var remaining int
 if err=db.QueryRow(ctx,`SELECT count(*) FROM verification_documents WHERE team_id=1`).Scan(&remaining);err!=nil||remaining!=1 {t.Fatal("DB cleanup did not roll back",err)}
 exec(`ALTER TABLE teams DROP CONSTRAINT test_prevent_anonymization`)
 want(call(ExecuteDeletion,executeBody),200)
 if _,err=os.Stat(filepath.Join(root,"document.pdf"));!os.IsNotExist(err) {t.Fatalf("object remains: %v",err)}
 var name,email string
 if err=db.QueryRow(ctx,`SELECT team_name,email FROM teams WHERE id=1`).Scan(&name,&email);err!=nil||!strings.HasPrefix(name,"Deleted team")||email!="deleted-team-1@invalid.example" {t.Fatalf("profile not anonymized: %q %q %v",name,email,err)}
 var count int
 if err=db.QueryRow(ctx,`SELECT count(*) FROM payments WHERE team_id=1`).Scan(&count);err!=nil||count!=1 {t.Fatal("payment association lost",err)}
 if err=db.QueryRow(ctx,`SELECT message FROM match_messages WHERE sender_team_id=2`).Scan(&name);err!=nil||name!="opponent message" {t.Fatal("opponent data changed",err)}
 for _, table:=range []string{"verification_documents","team_logos","squad_players"} {if err=db.QueryRow(ctx,`SELECT count(*) FROM `+table).Scan(&count);err!=nil||count!=0 {t.Fatalf("%s not cleared: %v",table,err)}}
 want(call(ExecuteDeletion,executeBody),409)
}
