// Package accountsecurity stores revocable, hashed session identifiers. It never stores JWTs.
package accountsecurity

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "strconv"
 "strings"
 "time"
 "football-team-network/internal/database"
 "github.com/golang-jwt/jwt/v5"
 "github.com/jackc/pgx/v5"
 "golang.org/x/crypto/bcrypt"
)
func Enabled() bool {return strings.EqualFold(os.Getenv("SESSION_TRACKING_ENABLED"),"true")}
func Digest(jti string) string { h:=sha256.Sum256([]byte(jti));return hex.EncodeToString(h[:]) }
func Device(ua string) string {
 for _,p:=range []struct{key,label string}{{"Android","Android browser"},{"iPhone","iPhone browser"},{"iPad","iPad browser"},{"Edg/","Edge browser"},{"Firefox/","Firefox browser"},{"Chrome/","Chrome browser"},{"Safari/","Safari browser"}} {if strings.Contains(ua,p.key){return p.label}}
 return "Unknown browser"
}
// Issue locks the credentials row so a concurrent reset cannot create a session using an old hash.
func Issue(ctx context.Context,db *pgx.Conn,id int,checkedHash,ua string)(string,error){
 secret:=os.Getenv("JWT_SECRET");if secret==""{return "",errors.New("signing unavailable")}
 tx,e:=db.Begin(ctx);if e!=nil{return "",e};defer tx.Rollback(context.Background())
 var current string
 if e=tx.QueryRow(ctx,`SELECT password_hash FROM teams WHERE id=$1 AND deletion_pending_at IS NULL FOR UPDATE`,id).Scan(&current);e!=nil||current!=checkedHash{return "",errors.New("credentials changed")}
 b:=make([]byte,32);if _,e=rand.Read(b);e!=nil{return "",e};jti:=hex.EncodeToString(b);exp:=time.Now().Add(24*time.Hour)
 token,e:=jwt.NewWithClaims(jwt.SigningMethodHS256,jwt.MapClaims{"team_id":id,"jti":jti,"purpose":"team_session","exp":exp.Unix()}).SignedString([]byte(secret));if e!=nil{return "",e}
 // Keep at most 50 active sessions. Historical/expired identifiers are removed on login.
 _,e=tx.Exec(ctx,`DELETE FROM account_sessions WHERE team_id=$1 AND (expires_at<=NOW() OR revoked_at IS NOT NULL)`,id);if e!=nil{return "",e}
 _,e=tx.Exec(ctx,`UPDATE account_sessions SET revoked_at=NOW() WHERE session_id IN (SELECT session_id FROM account_sessions WHERE team_id=$1 AND revoked_at IS NULL ORDER BY created_at DESC OFFSET 49)`,id);if e!=nil{return "",e}
 _,e=tx.Exec(ctx,`INSERT INTO account_sessions(session_id,team_id,device_label,expires_at) VALUES($1,$2,$3,$4)`,Digest(jti),id,Device(ua),exp);if e!=nil{return "",e}
 if e=tx.Commit(ctx);e!=nil{return "",e};return token,nil
}
func Valid(ctx context.Context,db *pgx.Conn,id int,jti string)(bool,error){
 if len(jti)!=64{return false,nil};if _,e:=hex.DecodeString(jti);e!=nil{return false,nil}
 var ok bool;e:=db.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM account_sessions WHERE team_id=$1 AND session_id=$2 AND revoked_at IS NULL AND expires_at>NOW())`,id,Digest(jti)).Scan(&ok);return ok,e
}
func reply(w http.ResponseWriter,status int,v any){w.Header().Set("Cache-Control","no-store");w.Header().Set("Content-Type","application/json");w.WriteHeader(status);json.NewEncoder(w).Encode(v)}
func fail(w http.ResponseWriter,status int,s string){reply(w,status,map[string]string{"error":s})}
func owner(r *http.Request)int{s,_:=r.Context().Value("team_id").(string);id,_:=strconv.Atoi(s);return id}
func Me(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{fail(w,405,"Method not allowed");return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Account service unavailable");return};defer db.Close(context.Background())
 var name string;if db.QueryRow(r.Context(),`SELECT team_name FROM teams WHERE id=$1`,owner(r)).Scan(&name)!=nil{fail(w,503,"Account service unavailable");return}
 reply(w,200,map[string]any{"authenticated":true,"team_id":owner(r),"team_name":name})
}
func Sessions(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{fail(w,405,"Method not allowed");return};if !Enabled(){reply(w,200,map[string]any{"enabled":false,"sessions":[]any{}});return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Session service unavailable");return};defer db.Close(context.Background())
 rows,e:=db.Query(r.Context(),`SELECT session_id,device_label,created_at,expires_at FROM account_sessions WHERE team_id=$1 AND revoked_at IS NULL AND expires_at>NOW() ORDER BY created_at DESC`,owner(r));if e!=nil{fail(w,503,"Session service unavailable");return};defer rows.Close()
 out:=[]map[string]any{};current,_:=r.Context().Value("session_id").(string)
 for rows.Next(){var id,label string;var created,expires time.Time;if rows.Scan(&id,&label,&created,&expires)!=nil{fail(w,503,"Session service unavailable");return};out=append(out,map[string]any{"id":id,"device":label,"created_at":created,"expires_at":expires,"current":id==current})};if rows.Err()!=nil{fail(w,503,"Session service unavailable");return}
 reply(w,200,map[string]any{"enabled":true,"sessions":out})
}
func Logout(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{fail(w,405,"Method not allowed");return};if !Enabled() && r.Context().Value("session_id")==Digest(""){reply(w,200,map[string]bool{"revoked":false});return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Session service unavailable");return};defer db.Close(context.Background())
 _,e=db.Exec(r.Context(),`UPDATE account_sessions SET revoked_at=NOW() WHERE team_id=$1 AND session_id=$2`,owner(r),r.Context().Value("session_id"));if e!=nil{fail(w,503,"Unable to revoke session");return};reply(w,200,map[string]bool{"revoked":true})
}
func Revoke(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{fail(w,405,"Method not allowed");return};if !Enabled(){fail(w,409,"Session tracking is not enabled");return}
 var input struct{SessionID string `json:"session_id"`};r.Body=http.MaxBytesReader(w,r.Body,4096);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields();if d.Decode(&input)!=nil||len(input.SessionID)!=64{fail(w,400,"Invalid session identifier");return};if _,e:=hex.DecodeString(input.SessionID);e!=nil{fail(w,400,"Invalid session identifier");return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Session service unavailable");return};defer db.Close(context.Background())
 tag,e:=db.Exec(r.Context(),`UPDATE account_sessions SET revoked_at=COALESCE(revoked_at,NOW()) WHERE team_id=$1 AND session_id=$2`,owner(r),input.SessionID);if e!=nil{fail(w,503,"Unable to revoke session");return};if tag.RowsAffected()!=1{fail(w,404,"Session not found");return};reply(w,200,map[string]bool{"revoked":true,"current":r.Context().Value("session_id")==input.SessionID})
}
// challenge persists failed attempts before comparing passwords, so concurrent requests share a budget.
func challenge(w http.ResponseWriter,r *http.Request,purpose string)(*pgx.Conn,bool){
 if r.Method!="POST"{fail(w,405,"Method not allowed");return nil,false};if !Enabled(){fail(w,409,"Account security is not enabled");return nil,false}
 var input struct{Password string `json:"password"`};r.Body=http.MaxBytesReader(w,r.Body,4096);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields();if d.Decode(&input)!=nil||len(input.Password)==0||len(input.Password)>72{fail(w,400,"Current password required");return nil,false}
 db,e:=database.ConnectContext(r.Context());if e!=nil{fail(w,503,"Account service unavailable");return nil,false}
 var attempts int
 e=db.QueryRow(r.Context(),`INSERT INTO security_action_attempts(team_id,purpose) VALUES($1,$2) ON CONFLICT(team_id,purpose) DO UPDATE SET attempts=CASE WHEN security_action_attempts.window_start < NOW()-INTERVAL '15 minutes' THEN 1 ELSE security_action_attempts.attempts+1 END, window_start=CASE WHEN security_action_attempts.window_start < NOW()-INTERVAL '15 minutes' THEN NOW() ELSE security_action_attempts.window_start END RETURNING attempts`,owner(r),purpose).Scan(&attempts)
 if e!=nil{db.Close(context.Background());fail(w,503,"Account service unavailable");return nil,false};if attempts>5{db.Close(context.Background());fail(w,429,"Too many attempts. Try again in 15 minutes.");return nil,false}
 var hash string;e=db.QueryRow(r.Context(),`SELECT password_hash FROM teams WHERE id=$1 AND deletion_pending_at IS NULL`,owner(r)).Scan(&hash)
 if e!=nil||bcrypt.CompareHashAndPassword([]byte(hash),[]byte(input.Password))!=nil{db.Close(context.Background());fail(w,403,"Current password did not match");return nil,false}
 // A fixed per-action window also limits successful repeated downloads. Password never leaves this function.
 return db,true
}
func RevokeAll(w http.ResponseWriter,r *http.Request){db,ok:=challenge(w,r,"REVOKE_ALL");if !ok{return};defer db.Close(context.Background())
 tx,e:=db.Begin(r.Context());if e!=nil{fail(w,503,"Unable to revoke sessions");return};defer tx.Rollback(context.Background())
 // Serialize with issuance so a login checked before this operation cannot escape it.
 var id int;if tx.QueryRow(r.Context(),`SELECT id FROM teams WHERE id=$1 FOR UPDATE`,owner(r)).Scan(&id)!=nil{fail(w,503,"Unable to revoke sessions");return}
 if _,e=tx.Exec(r.Context(),`UPDATE account_sessions SET revoked_at=NOW() WHERE team_id=$1 AND revoked_at IS NULL`,id);e!=nil{fail(w,503,"Unable to revoke sessions");return};if tx.Commit(r.Context())!=nil{fail(w,503,"Unable to revoke sessions");return};reply(w,200,map[string]bool{"revoked":true})
}
func Export(w http.ResponseWriter,r *http.Request){db,ok:=challenge(w,r,"DATA_EXPORT");if !ok{return};defer db.Close(context.Background())
 // Explicit whitelist: no password/hash, token, storage key, admin note or opponent data.
 var account json.RawMessage
 e:=db.QueryRow(r.Context(),`SELECT jsonb_build_object('id',id,'team_name',team_name,'email',email,'contact_name',to_jsonb(teams)->'contact_name','phone',to_jsonb(teams)->'phone','state_id',to_jsonb(teams)->'state_id','lga_id',to_jsonb(teams)->'lga_id','created_at',to_jsonb(teams)->'created_at') FROM teams WHERE id=$1`,owner(r)).Scan(&account);if e!=nil{fail(w,503,"Unable to export account");return}
 rows,e:=db.Query(r.Context(),`SELECT jsonb_build_object('full_name',full_name,'jersey_number',jersey_number,'position',position,'is_captain',is_captain) FROM squad_players WHERE team_id=$1 ORDER BY jersey_number`,owner(r));if e!=nil{fail(w,503,"Unable to export squad");return};defer rows.Close();squad:=[]json.RawMessage{}
 for rows.Next(){var p json.RawMessage;if rows.Scan(&p)!=nil{fail(w,503,"Unable to export squad");return};squad=append(squad,p)};if rows.Err()!=nil{fail(w,503,"Unable to export squad");return}
 w.Header().Set("Content-Disposition",`attachment; filename="nfn-account-data.json"`)
 reply(w,200,map[string]any{"scope":"account_and_squad_only","generated_at":time.Now().UTC(),"account":account,"squad":squad,"excluded":"Private documents, payments, shared fixtures/messages and moderation records. Contact support for a broader data request."})
}
