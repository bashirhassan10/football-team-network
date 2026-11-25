package accountsecurity_test

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "strings"
 "testing"
 "time"
 "football-team-network/internal/accountsecurity"
 "football-team-network/internal/auth"
 "github.com/golang-jwt/jwt/v5"
 "github.com/jackc/pgx/v5"
 "golang.org/x/crypto/bcrypt"
)
func TestAccountSecurityLifecycle(t *testing.T){
 raw:=os.Getenv("TEST_DATABASE_URL");if raw==""{t.Skip("disposable TEST_DATABASE_URL required")};ctx:=context.Background();db,e:=pgx.Connect(ctx,raw);if e!=nil{t.Fatal(e)};defer db.Close(ctx)
 schema:=fmt.Sprintf("nfn_security_%d",time.Now().UnixNano());quoted:=pgx.Identifier{schema}.Sanitize()
 exec:=func(q string,args ...any){t.Helper();if _,e:=db.Exec(ctx,q,args...);e!=nil{t.Fatal(e)}}
 exec("CREATE SCHEMA "+quoted);defer db.Exec(ctx,"DROP SCHEMA "+quoted+" CASCADE");exec("SET search_path TO "+quoted)
 u,e:=url.Parse(raw);if e!=nil{t.Fatal(e)};q:=u.Query();q.Set("search_path",schema);u.RawQuery=q.Encode();t.Setenv("DATABASE_URL",u.String());t.Setenv("JWT_SECRET","disposable-security-test");t.Setenv("COMMUNITY_SAFETY_ENABLED","false");t.Setenv("SESSION_TRACKING_ENABLED","true")
 exec(`CREATE TABLE teams(id integer PRIMARY KEY,team_name text,email text,contact_name text,phone text,password_hash text,created_at timestamptz DEFAULT NOW(),deletion_pending_at timestamptz)`)
 exec(`CREATE TABLE squad_players(team_id integer,full_name text,jersey_number integer,position text,is_captain boolean)`)
 migration,e:=os.ReadFile("../../migrations/028_account_security.sql");if e!=nil{t.Fatal(e)};exec(string(migration))
 h,e:=bcrypt.GenerateFromPassword([]byte("test-password"),bcrypt.MinCost);if e!=nil{t.Fatal(e)};hash:=string(h)
 exec(`INSERT INTO teams(id,team_name,email,password_hash) VALUES(1,'Own club','own@invalid.example',$1),(2,'Other club','other@invalid.example',$1)`,hash)
 exec(`INSERT INTO squad_players VALUES(1,'Own player',1,'Goalkeeper',true),(2,'Other private player',2,'Forward',false)`)
 call:=func(handler http.HandlerFunc,token,method,body string)*httptest.ResponseRecorder{t.Helper();r:=httptest.NewRequest(method,"/",strings.NewReader(body));r.Header.Set("Authorization","Bearer "+token);w:=httptest.NewRecorder();handler(w,r);return w}
 want:=func(w *httptest.ResponseRecorder,status int){t.Helper();if w.Code!=status{t.Fatalf("got %d want %d: %s",w.Code,status,w.Body.String())}}
 login:=func()string{t.Helper();w:=call(auth.Login,"","POST",`{"email":"own@invalid.example","password":"test-password"}`);want(w,200);var v struct{Token string `json:"token"`};if json.Unmarshal(w.Body.Bytes(),&v)!=nil||v.Token==""{t.Fatal("no token")};return v.Token}
 a:=login();b:=login();other,e:=accountsecurity.Issue(ctx,db,2,hash,"Android Chrome/");if e!=nil{t.Fatal(e)}
 check:=auth.Middleware(accountsecurity.Me);want(call(check,a,"GET",""),200)
 // An unavailable session store fails closed without claiming the credentials were revoked.
 exec(`ALTER TABLE account_sessions RENAME TO account_sessions_unavailable`);want(call(check,a,"GET",""),503)
 exec(`ALTER TABLE account_sessions_unavailable RENAME TO account_sessions`);want(call(check,a,"GET",""),200)
 list:=call(auth.Middleware(accountsecurity.Sessions),a,"GET","");want(list,200);if list.Header().Get("Cache-Control")!="no-store"{t.Fatal("private response cacheable")}
 var data struct{Sessions []struct{ID string `json:"id"`;Current bool `json:"current"`}};if json.Unmarshal(list.Body.Bytes(),&data)!=nil||len(data.Sessions)!=2{t.Fatal("owner list incorrect")}
 var currentID,secondID string;for _,s:=range data.Sessions{if s.Current{currentID=s.ID}else{secondID=s.ID}};if currentID==""||secondID==""{t.Fatal("current session missing")}
 token,_:=jwt.Parse(other,func(*jwt.Token)(any,error){return []byte(os.Getenv("JWT_SECRET")),nil});otherID:=accountsecurity.Digest(token.Claims.(jwt.MapClaims)["jti"].(string))
 revoke:=auth.Middleware(accountsecurity.Revoke)
 want(call(revoke,a,"POST",fmt.Sprintf(`{"session_id":%q}`,otherID)),404)
 want(call(revoke,a,"POST",fmt.Sprintf(`{"session_id":%q,"team_id":2}`,otherID)),400)
 want(call(revoke,a,"POST",fmt.Sprintf(`{"session_id":%q}`,secondID)),200);want(call(check,b,"GET",""),401);want(call(check,other,"GET",""),200)
 // Recovery and legacy tokens cannot bypass tracked-session validation.
 legacy,_:=auth.GenerateToken(1);want(call(check,legacy,"GET",""),401)
 fp:=sha256.Sum256([]byte(hash));reset,_:=jwt.NewWithClaims(jwt.SigningMethodHS256,jwt.MapClaims{"team_id":1,"email":"own@invalid.example","purpose":"password_reset","password_fingerprint":hex.EncodeToString(fp[:]),"exp":time.Now().Add(time.Hour).Unix()}).SignedString([]byte(os.Getenv("JWT_SECRET")))
 want(call(check,reset,"GET",""),401)
 export:=auth.Middleware(accountsecurity.Export)
 want(call(export,a,"GET",""),405)
 want(call(export,a,"POST",`{"password":"wrong"}`),403)
 output:=call(export,a,"POST",`{"password":"test-password"}`);want(output,200)
 for _,forbidden:=range []string{"Other private player","Other club","password_hash",hash,a,"session_id"}{if strings.Contains(output.Body.String(),forbidden){t.Fatal("export leaked private data")}}
 if !strings.Contains(output.Body.String(),"Own player")||!strings.Contains(output.Body.String(),"account_and_squad_only"){t.Fatal("export incomplete")}
 for i:=0;i<3;i++{want(call(export,a,"POST",`{"password":"wrong"}`),403)}
 want(call(export,a,"POST",`{"password":"test-password"}`),429)
 // Reset is single-use and atomically revokes all sessions for the owner, not opponents.
 body:=fmt.Sprintf(`{"token":%q,"password":"new-test-password"}`,reset)
 want(call(auth.ResetPassword,"","POST",body),200);want(call(auth.ResetPassword,"","POST",body),400);want(call(check,a,"GET",""),401);want(call(check,other,"GET",""),200)
 if _,e=accountsecurity.Issue(ctx,db,1,hash,"Chrome/");e==nil{t.Fatal("old credential hash issued session after reset")}
 exec(`UPDATE teams SET password_hash=$1 WHERE id=1`,hash);c:=login();d:=login()
 all:=auth.Middleware(accountsecurity.RevokeAll)
 want(call(all,c,"POST",`{"password":"wrong"}`),403);want(call(check,d,"GET",""),200)
 want(call(all,c,"POST",`{"password":"test-password"}`),200);want(call(check,c,"GET",""),401);want(call(check,d,"GET",""),401);want(call(check,other,"GET",""),200)
 c=login();want(call(auth.Middleware(accountsecurity.Logout),c,"POST","{}"),200);want(call(check,c,"GET",""),401)
 c=login();exec(`UPDATE account_sessions SET expires_at=NOW()-INTERVAL '1 minute' WHERE team_id=1`);want(call(check,c,"GET",""),401)
 t.Setenv("SESSION_TRACKING_ENABLED","false");want(call(check,legacy,"GET",""),200);want(call(check,c,"GET",""),401);want(call(check,reset,"GET",""),401)
 if accountsecurity.Device("Android full identifying UA")!="Android browser"{t.Fatal("device label")}
}
