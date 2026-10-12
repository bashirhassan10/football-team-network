package teams

import (
 "context"
 "encoding/json"
 "net/http"
 "strconv"
 "strings"
 "football-team-network/internal/database"
)
type Player struct {
 ID int64 `json:"id"`
 FullName string `json:"full_name"`
 JerseyNumber int `json:"jersey_number"`
 Position string `json:"position"`
 IsCaptain bool `json:"is_captain"`
}
func playerTeam(r *http.Request) int {s,_:=r.Context().Value("team_id").(string);n,_:=strconv.Atoi(s);return n}
func playerInput(w http.ResponseWriter,r *http.Request)(Player,bool){
 var p Player;r.Body=http.MaxBytesReader(w,r.Body,4096)
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(&p)!=nil{return p,false}
 p.FullName=strings.TrimSpace(p.FullName)
 if len(p.FullName)<2||len(p.FullName)>120||p.JerseyNumber<1||p.JerseyNumber>99{return p,false}
 switch p.Position{case "Goalkeeper","Defender","Midfielder","Forward":return p,true}
 return p,false
}
func Squad(w http.ResponseWriter,r *http.Request){
 id:=playerTeam(r);if id<1{http.Error(w,"Unauthorized",401);return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{http.Error(w,"Database unavailable",500);return};defer db.Close(context.Background())
 switch r.Method{
 case "GET":
  rows,e:=db.Query(r.Context(),`SELECT id,full_name,jersey_number,position,is_captain FROM squad_players WHERE team_id=$1 ORDER BY jersey_number`,id)
  if e!=nil{http.Error(w,"Unable to load squad",500);return};defer rows.Close()
  out:=[]Player{};for rows.Next(){var p Player;if rows.Scan(&p.ID,&p.FullName,&p.JerseyNumber,&p.Position,&p.IsCaptain)!=nil{http.Error(w,"Unable to read players",500);return};out=append(out,p)}
  if rows.Err()!=nil{http.Error(w,"Unable to read players",500);return}
  w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(out)
 case "POST":
  p,ok:=playerInput(w,r);if !ok{http.Error(w,"Invalid player",400);return}
  tx,e:=db.Begin(r.Context());if e!=nil{http.Error(w,"Unable to save",500);return};defer tx.Rollback(r.Context())
  if p.IsCaptain{if _,e=tx.Exec(r.Context(),`UPDATE squad_players SET is_captain=false WHERE team_id=$1`,id);e!=nil{http.Error(w,"Unable to update captain",500);return}}
  e=tx.QueryRow(r.Context(),`INSERT INTO squad_players(team_id,full_name,jersey_number,position,is_captain) VALUES($1,$2,$3,$4,$5) RETURNING id`,id,p.FullName,p.JerseyNumber,p.Position,p.IsCaptain).Scan(&p.ID)
  if e!=nil{http.Error(w,"Jersey number already used or invalid",409);return}
  if tx.Commit(r.Context())!=nil{http.Error(w,"Unable to save",500);return}
  w.Header().Set("Content-Type","application/json");w.WriteHeader(201);json.NewEncoder(w).Encode(p)
 default:http.Error(w,"Method not allowed",405)
 }
}
func SquadByID(w http.ResponseWriter,r *http.Request){
 id:=playerTeam(r);if id<1{http.Error(w,"Unauthorized",401);return}
 pid,e:=strconv.ParseInt(strings.TrimPrefix(r.URL.Path,"/api/squad/"),10,64);if e!=nil||pid<1{http.Error(w,"Invalid ID",400);return}
 db,e:=database.ConnectContext(r.Context());if e!=nil{http.Error(w,"Database unavailable",500);return};defer db.Close(context.Background())
 switch r.Method{
 case "DELETE":
  tag,e:=db.Exec(r.Context(),`DELETE FROM squad_players WHERE team_id=$1 AND id=$2`,id,pid)
  if e!=nil{http.Error(w,"Unable to delete",500);return};if tag.RowsAffected()==0{http.Error(w,"Not found",404);return};w.WriteHeader(204)
 case "PUT":
  p,ok:=playerInput(w,r);if !ok{http.Error(w,"Invalid player",400);return}
  tx,e:=db.Begin(r.Context());if e!=nil{http.Error(w,"Unable to update",500);return};defer tx.Rollback(r.Context())
  var exists bool
  if tx.QueryRow(r.Context(),`SELECT EXISTS(SELECT 1 FROM squad_players WHERE team_id=$1 AND id=$2)`,id,pid).Scan(&exists)!=nil||!exists{http.Error(w,"Not found",404);return}
  if p.IsCaptain{if _,e=tx.Exec(r.Context(),`UPDATE squad_players SET is_captain=false WHERE team_id=$1`,id);e!=nil{http.Error(w,"Unable to update",500);return}}
  _,e=tx.Exec(r.Context(),`UPDATE squad_players SET full_name=$1,jersey_number=$2,position=$3,is_captain=$4,updated_at=NOW() WHERE team_id=$5 AND id=$6`,p.FullName,p.JerseyNumber,p.Position,p.IsCaptain,id,pid)
  if e!=nil{http.Error(w,"Jersey number already used or invalid",409);return}
  if tx.Commit(r.Context())!=nil{http.Error(w,"Unable to update",500);return}
  p.ID=pid;w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(p)
 default:http.Error(w,"Method not allowed",405)
 }
}
