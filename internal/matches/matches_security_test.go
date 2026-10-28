package matches

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestCreateMatchRequestRejectsInvalidInputBeforeDatabase(t *testing.T) {
 cases := []struct{name,teamID,body string; want int}{
  {"missing team context","","{}",http.StatusUnauthorized},
  {"invalid team ID","not-a-number","{}",http.StatusUnauthorized},
  {"invalid JSON","6","{",http.StatusBadRequest},
  {"missing receiver","6","{}",http.StatusBadRequest},
  {"self match","6",`{"receiver_team_id":6}`,http.StatusBadRequest},
 }
 for _,tc:=range cases {t.Run(tc.name,func(t *testing.T){
  req:=httptest.NewRequest(http.MethodPost,"/api/matches",strings.NewReader(tc.body))
  if tc.teamID!="" {req=req.WithContext(context.WithValue(req.Context(),"team_id",tc.teamID))}
  w:=httptest.NewRecorder()
  CreateMatchRequest(w,req)
  if w.Code!=tc.want {t.Fatalf("got HTTP %d, want %d: %s",w.Code,tc.want,w.Body.String())}
 })}
}

func TestAcceptMatchRequestRejectsInvalidInputBeforeDatabase(t *testing.T) {
 cases:=[]struct{name,teamID,body string;want int}{
  {"missing team context","","{}",http.StatusUnauthorized},
  {"invalid team ID","bad","{}",http.StatusUnauthorized},
  {"invalid JSON","6","{",http.StatusBadRequest},
  {"missing match ID","6","{}",http.StatusBadRequest},
  {"negative match ID","6",`{"match_request_id":-1}`,http.StatusBadRequest},
 }
 for _,tc:=range cases {t.Run(tc.name,func(t *testing.T){
  req:=httptest.NewRequest(http.MethodPost,"/api/matches/accept",strings.NewReader(tc.body))
  if tc.teamID!="" {req=req.WithContext(context.WithValue(req.Context(),"team_id",tc.teamID))}
  w:=httptest.NewRecorder()
  AcceptMatchRequest(w,req)
  if w.Code!=tc.want {t.Fatalf("got HTTP %d, want %d: %s",w.Code,tc.want,w.Body.String())}
 })}
}

func TestMatchEndpointsRejectWrongMethod(t *testing.T) {
 for _,tc:=range []struct{name string;handler http.HandlerFunc}{
  {"create",CreateMatchRequest},{"accept",AcceptMatchRequest},
 } {t.Run(tc.name,func(t *testing.T){
  w:=httptest.NewRecorder()
  tc.handler(w,httptest.NewRequest(http.MethodGet,"/",nil))
  if w.Code!=http.StatusMethodNotAllowed {t.Fatalf("got HTTP %d",w.Code)}
 })}
}
