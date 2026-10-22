package teams

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "net/http"
 "strconv"

 "football-team-network/internal/database"
)

const maxLogoBytes = 1024 * 1024

// TeamLogo allows the authenticated team to replace its own logo.
// The logo is stored separately from private verification documents.
func TeamLogo(w http.ResponseWriter, r *http.Request) {
 raw, _ := r.Context().Value("team_id").(string)
 id, _ := strconv.Atoi(raw)
 if id <= 0 { http.Error(w, "Unauthorized", http.StatusUnauthorized); return }
 switch r.Method {
 case http.MethodPost:
  r.Body = http.MaxBytesReader(w, r.Body, maxLogoBytes+4096)
  if err := r.ParseMultipartForm(maxLogoBytes+4096); err != nil { http.Error(w,"Invalid upload or file too large",http.StatusBadRequest); return }
  file, _, err := r.FormFile("logo")
  if err != nil { http.Error(w,"Choose a logo",http.StatusBadRequest); return }
  defer file.Close()
  data, err := io.ReadAll(io.LimitReader(file,maxLogoBytes+1))
  if err != nil || len(data)==0 || len(data)>maxLogoBytes { http.Error(w,"Logo must be 1 MiB or smaller",http.StatusBadRequest); return }
  kind := http.DetectContentType(data)
  if kind!="image/png" && kind!="image/jpeg" { http.Error(w,"Only PNG and JPEG logos are supported",http.StatusBadRequest); return }
  db, err := database.ConnectContext(r.Context())
  if err != nil { http.Error(w,"Database unavailable",http.StatusServiceUnavailable); return }
  defer db.Close(context.Background())
  _, err=db.Exec(r.Context(),`INSERT INTO team_logos(team_id, content_type, image_data, updated_at)
    VALUES ($1,$2,$3,NOW()) ON CONFLICT(team_id) DO UPDATE SET
    content_type=EXCLUDED.content_type,image_data=EXCLUDED.image_data,updated_at=NOW()`,id,kind,data)
  if err != nil { http.Error(w,"Unable to save logo",http.StatusInternalServerError); return }
  w.Header().Set("Content-Type","application/json")
  _=json.NewEncoder(w).Encode(map[string]string{"message":"Logo saved"})
 case http.MethodDelete:
  db,err:=database.ConnectContext(r.Context())
  if err!=nil {http.Error(w,"Database unavailable",http.StatusServiceUnavailable);return}
  defer db.Close(context.Background())
  if _,err=db.Exec(r.Context(),"DELETE FROM team_logos WHERE team_id=$1",id);err!=nil {http.Error(w,"Unable to remove logo",http.StatusInternalServerError);return}
  w.WriteHeader(http.StatusNoContent)
 default: w.Header().Set("Allow","POST, DELETE");http.Error(w,"Method not allowed",http.StatusMethodNotAllowed)
 }
}

// PublicTeamLogo serves the logo image for a team by numeric ID.
// Public team branding is not a verification identity document.
func PublicTeamLogo(w http.ResponseWriter,r *http.Request) {
 if r.Method!=http.MethodGet && r.Method!=http.MethodHead {http.Error(w,"Method not allowed",http.StatusMethodNotAllowed);return}
 id,err:=strconv.Atoi(r.URL.Query().Get("team_id"))
 if err!=nil || id<=0 {http.Error(w,"Invalid team ID",http.StatusBadRequest);return}
 db,err:=database.ConnectContext(r.Context())
 if err!=nil {http.Error(w,"Database unavailable",http.StatusServiceUnavailable);return}
 defer db.Close(context.Background())
 var kind string
 var data []byte
 if err=db.QueryRow(r.Context(),"SELECT content_type,image_data FROM team_logos WHERE team_id=$1",id).Scan(&kind,&data);err!=nil {http.NotFound(w,r);return}
 if kind!="image/png" && kind!="image/jpeg" || len(data)>maxLogoBytes {http.NotFound(w,r);return}
 w.Header().Set("Content-Type",kind)
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Cache-Control","public, max-age=60")
 w.Header().Set("Content-Length",strconv.Itoa(len(data)))
 if r.Method==http.MethodGet {_,_=io.Copy(w,bytes.NewReader(data))}
}
