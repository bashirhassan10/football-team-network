package matches

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "football-team-network/internal/auth"
)

func TestMatchRequestJWTAuthenticationHTTP(t *testing.T) {
 t.Setenv("JWT_SECRET","isolated-http-test-secret-not-for-production")
 token, err := auth.GenerateToken(101)
 if err != nil { t.Fatal(err) }
 cases := []struct{name, authorization string; want int}{
  {"no bearer", "",http.StatusUnauthorized},
  {"invalid bearer","Bearer invalid.jwt.value",http.StatusUnauthorized},
  {"valid JWT reaches handler","Bearer "+token,http.StatusBadRequest},
 }
 for _,tc := range cases {
  t.Run(tc.name,func(t *testing.T){
   req:=httptest.NewRequest(http.MethodPost,"/api/matches",strings.NewReader(`{"receiver_team_id":101}`))
   if tc.authorization!="" {req.Header.Set("Authorization",tc.authorization)}
   rec:=httptest.NewRecorder()
   auth.Middleware(CreateMatchRequest)(rec,req)
   if rec.Code!=tc.want {t.Fatalf("status %d want %d: %s",rec.Code,tc.want,rec.Body.String())}
  })
 }
}
