package teams

import (
 "context"
 "encoding/json"
 "net/http"
 "strings"

 "football-team-network/internal/database"
)

// ClassifyRegistration is admin-only (the route must be wrapped with admin.Auth).
// NFN verification and legal registration are separate decisions.
func ClassifyRegistration(w http.ResponseWriter, r *http.Request) {
 if r.Method != http.MethodPost { http.Error(w,"Method not allowed",http.StatusMethodNotAllowed); return }
 r.Body = http.MaxBytesReader(w,r.Body,64<<10)
 var input struct { TeamID int `json:"team_id"`; Classification string `json:"classification"` }
 if err:=json.NewDecoder(r.Body).Decode(&input); err!=nil || input.TeamID<=0 { http.Error(w,"Invalid request",http.StatusBadRequest);return }
 input.Classification=strings.ToUpper(strings.TrimSpace(input.Classification))
 if input.Classification!="GRASSROOTS" && input.Classification!="OFFICIALLY_REGISTERED" { http.Error(w,"Invalid classification",http.StatusBadRequest);return }
 conn,err:=database.ConnectContext(r.Context());if err!=nil {http.Error(w,"Database connection failed",500);return};defer conn.Close(context.Background())
 // An approved registration document is required. A grassroots declaration can NEVER
 // be promoted into official-registration evidence, even by an admin request.
 var filename string
 err=conn.QueryRow(r.Context(),`SELECT original_filename FROM verification_documents
 WHERE team_id=$1 AND document_type='REGISTRATION' AND status='APPROVED'
 ORDER BY uploaded_at DESC,id DESC LIMIT 1`,input.TeamID).Scan(&filename)
 if err!=nil {http.Error(w,"Approved registration evidence required",http.StatusConflict);return}
 isDeclaration:=strings.HasPrefix(strings.ToLower(filename),"nfn-grassroots-declaration")
 if input.Classification=="OFFICIALLY_REGISTERED" && isDeclaration {http.Error(w,"Grassroots declaration cannot establish official registration",http.StatusConflict);return}
 if input.Classification=="GRASSROOTS" && !isDeclaration {http.Error(w,"Grassroots classification requires an approved grassroots declaration",http.StatusConflict);return}
 _,err=conn.Exec(r.Context(),`UPDATE teams SET registration_classification=$2 WHERE id=$1`,input.TeamID,input.Classification)
 if err!=nil {http.Error(w,"Failed to update classification",500);return}
 w.Header().Set("Content-Type","application/json")
 _=json.NewEncoder(w).Encode(map[string]string{"registration_classification":input.Classification})
}
