package auth

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "io"
 "log"
 "net/http"
 "net/mail"
 "net/url"
 "os"
 "strconv"
 "strings"
 "time"

 "football-team-network/internal/database"
 "github.com/golang-jwt/jwt/v5"
)

// RequestEmailChange requires the team's existing authenticated session.
// The new address is only installed after its recipient opens the confirmation link.
func RequestEmailChange(w http.ResponseWriter, r *http.Request) {
 if r.Method != http.MethodPost { http.Error(w,"Method not allowed",405); return }
 idText, ok := r.Context().Value("team_id").(string)
 if !ok { http.Error(w,"Unauthorized",401); return }
 teamID, err := strconv.Atoi(idText)
 if err != nil || teamID < 1 { http.Error(w,"Unauthorized",401); return }
 var input struct { Email string `json:"email"` }
 r.Body = http.MaxBytesReader(w,r.Body,4096)
 decoder := json.NewDecoder(r.Body); decoder.DisallowUnknownFields()
 if decoder.Decode(&input)!=nil { http.Error(w,"Invalid request",400); return }
 input.Email = strings.ToLower(strings.TrimSpace(input.Email))
 address, err := mail.ParseAddress(input.Email)
 if err!=nil || address.Address!=input.Email || len(input.Email)>254 { http.Error(w,"Invalid email",400); return }
 secret, from, apiKey, appURL := os.Getenv("JWT_SECRET"),os.Getenv("EMAIL_FROM"),os.Getenv("RESEND_API_KEY"),strings.TrimRight(os.Getenv("APP_URL"),"/")
 if secret=="" || from=="" || apiKey=="" || appURL=="" || os.Getenv("API_PUBLIC_URL")=="" {
  missing:=[]string{}
  if secret=="" {missing=append(missing,"JWT_SECRET")}
  if from=="" {missing=append(missing,"EMAIL_FROM")}
  if apiKey=="" {missing=append(missing,"RESEND_API_KEY")}
  if appURL=="" {missing=append(missing,"APP_URL")}
  if os.Getenv("API_PUBLIC_URL")=="" {missing=append(missing,"API_PUBLIC_URL")}
  log.Printf("email change: missing configuration keys: %s",strings.Join(missing,", "))
  http.Error(w,"Email service unavailable",503); return
 }
 db, err := database.ConnectContext(r.Context())
 if err!=nil { http.Error(w,"Database unavailable",503); return }
 defer db.Close(context.Background())
 var oldEmail string
 err=db.QueryRow(r.Context(),`SELECT email FROM teams WHERE id=$1`,teamID).Scan(&oldEmail)
 if err!=nil { http.Error(w,"Team not found",404); return }
 var exists bool
 err=db.QueryRow(r.Context(),`SELECT EXISTS(SELECT 1 FROM teams WHERE LOWER(TRIM(email))=$1 AND id<>$2)`,input.Email,teamID).Scan(&exists)
 if err!=nil { http.Error(w,"Database unavailable",503); return }
 if exists || strings.EqualFold(oldEmail,input.Email) { http.Error(w,"Email unavailable",409); return }
 token:=jwt.NewWithClaims(jwt.SigningMethodHS256,jwt.MapClaims{
  "purpose":"email_change","team_id":teamID,"old_email":oldEmail,"new_email":input.Email,
  "exp":time.Now().Add(30*time.Minute).Unix(),
 })
 signed,err:=token.SignedString([]byte(secret))
 if err!=nil { http.Error(w,"Unable to prepare verification",500); return }
 confirmURL:=strings.TrimRight(os.Getenv("API_PUBLIC_URL"),"/")+"/api/auth/confirm-email-change?token="+url.QueryEscape(signed)
 if os.Getenv("API_PUBLIC_URL")=="" { http.Error(w,"Email verification URL not configured",503); return }
 payload,_:=json.Marshal(map[string]interface{}{
  "from":from,"to":[]string{input.Email},"subject":"Confirm your NFN email change",
  "html":fmt.Sprintf("<p>Confirm your NFN account email change within 30 minutes:</p><p><a href=%q>Confirm email</a></p><p>If you did not request this, ignore this email.</p>",confirmURL),
 })
 req,err:=http.NewRequestWithContext(r.Context(),http.MethodPost,"https://api.resend.com/emails",bytes.NewReader(payload))
 if err!=nil { http.Error(w,"Email service unavailable",503); return }
 req.Header.Set("Authorization","Bearer "+apiKey);req.Header.Set("Content-Type","application/json")
 resp,err:=(&http.Client{Timeout:10*time.Second}).Do(req)
 if err!=nil { log.Printf("email change: delivery request failed: %v",err);http.Error(w,"Email service unavailable",503);return }
 defer resp.Body.Close()
 if resp.StatusCode<200 || resp.StatusCode>=300 {
  body,_:=io.ReadAll(io.LimitReader(resp.Body,2048))
  log.Printf("email change: provider rejected request (HTTP %d): %s",resp.StatusCode,string(body))
  http.Error(w,"Email service unavailable",503);return
 }
 log.Printf("email change: provider accepted verification request for team_id=%d (HTTP %d; delivery not confirmed)",teamID,resp.StatusCode)
 w.Header().Set("Content-Type","application/json")
 json.NewEncoder(w).Encode(map[string]string{"message":"Check your new email for a confirmation link."})
}

// ConfirmEmailChange verifies possession of the new inbox and changes only the
// requesting account, provided the old email still matches the signed token.
func ConfirmEmailChange(w http.ResponseWriter,r *http.Request) {
 if r.Method==http.MethodGet {
  w.Header().Set("Content-Type","text/html; charset=utf-8")
  w.Header().Set("Cache-Control","no-store")
  w.Header().Set("Referrer-Policy","no-referrer")
  fmt.Fprint(w,`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Confirm email change</title></head><body><main><h1>Confirm email change</h1><p>Only continue if you requested this email change for your NFN team.</p><form method="post"><button type="submit">Confirm my new email</button></form></main></body></html>`)
  return
 }
 if r.Method!=http.MethodPost { http.Error(w,"Method not allowed",405);return }
 secret:=os.Getenv("JWT_SECRET")
 if secret=="" { http.Error(w,"Verification unavailable",503);return }
 token,err:=jwt.Parse(r.URL.Query().Get("token"),func(t *jwt.Token)(interface{},error){
  if t.Method!=jwt.SigningMethodHS256 { return nil,fmt.Errorf("invalid signing method") };return []byte(secret),nil
 })
 if err!=nil || !token.Valid { http.Error(w,"Invalid or expired link",400);return }
 claims,ok:=token.Claims.(jwt.MapClaims)
 if !ok || claims["purpose"]!="email_change" { http.Error(w,"Invalid link",400);return }
 id,ok:=claims["team_id"].(float64);if !ok || id<1 { http.Error(w,"Invalid link",400);return }
 oldEmail,okOld:=claims["old_email"].(string)
 newEmail,okNew:=claims["new_email"].(string)
 if !okOld || !okNew || oldEmail=="" || newEmail=="" { http.Error(w,"Invalid link",400);return }
 db,err:=database.ConnectContext(r.Context())
 if err!=nil { http.Error(w,"Database unavailable",503);return }
 defer db.Close(context.Background())
 // A single atomic update protects against two accounts claiming one address.
 tag,err:=db.Exec(r.Context(),`UPDATE teams SET email=$1 WHERE id=$2 AND deletion_pending_at IS NULL AND LOWER(email)=LOWER($3) AND NOT EXISTS(SELECT 1 FROM teams WHERE LOWER(TRIM(email))=LOWER($1) AND id<>$2)`,newEmail,int(id),oldEmail)
 if err!=nil { http.Error(w,"Unable to confirm email",409);return }
 if tag.RowsAffected()!=1 { http.Error(w,"Link already used or email unavailable",409);return }
 http.Redirect(w,r,strings.TrimRight(os.Getenv("APP_URL"),"/")+"/login?email_verified=1",http.StatusSeeOther)
}

