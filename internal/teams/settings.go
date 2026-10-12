package teams

import (
 "context"
 "encoding/json"
 "net/http"
 "strconv"
 "strings"
 "football-team-network/internal/database"
)
type TeamSettings struct{
 TeamName string `json:"team_name"`
 ContactName string `json:"contact_name"`
 Phone string `json:"phone"`
 Email string `json:"email"`
 PitchAddress string `json:"pitch_address"`
}
func AccountSettings(w http.ResponseWriter,r *http.Request){
 raw,_:=r.Context().Value("team_id").(string);id,_:=strconv.Atoi(raw)
 if id<=0{http.Error(w,"Unauthorized",401);return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{http.Error(w,"Database unavailable",500);return};defer db.Close(context.Background())
 switch r.Method{
 case "GET":
  var t TeamSettings
  e=db.QueryRow(r.Context(),`SELECT team_name,contact_name,phone,COALESCE(email,''),pitch_address FROM teams WHERE id=$1`,id).Scan(&t.TeamName,&t.ContactName,&t.Phone,&t.Email,&t.PitchAddress)
  if e!=nil{http.Error(w,"Unable to load team",404);return}
  w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(t)
 case "PATCH":
  var v struct{ContactName string `json:"contact_name"`;Phone string `json:"phone"`;PitchAddress string `json:"pitch_address"`}
  r.Body=http.MaxBytesReader(w,r.Body,4096);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
  if d.Decode(&v)!=nil{http.Error(w,"Invalid settings",400);return}
  v.ContactName=strings.TrimSpace(v.ContactName);v.Phone=strings.TrimSpace(v.Phone);v.PitchAddress=strings.TrimSpace(v.PitchAddress)
  if len(v.ContactName)<2||len(v.ContactName)>120||len(v.Phone)<5||len(v.Phone)>30||len(v.PitchAddress)<3||len(v.PitchAddress)>500{http.Error(w,"Invalid contact information",400);return}
  tag,e:=db.Exec(r.Context(),`UPDATE teams SET contact_name=$1,phone=$2,pitch_address=$3 WHERE id=$4`,v.ContactName,v.Phone,v.PitchAddress,id)
  if e!=nil{http.Error(w,"Unable to update settings",500);return}
  if tag.RowsAffected()==0{http.Error(w,"Team not found",404);return}
  w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(map[string]string{"message":"Settings saved"})
 default:http.Error(w,"Method not allowed",405)
 }
}
