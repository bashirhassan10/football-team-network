package matches

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

// These checks stop before database access. Verification and age/division
// enforcement require separate integration tests with an isolated test DB.
func TestCreateMatchRequestEarlyGuards(t *testing.T) {
 cases := []struct {
  name, method, teamID, body string
  want int
 }{
  {"reject GET", http.MethodGet, "1", "", http.StatusMethodNotAllowed},
  {"missing identity", http.MethodPost, "", `{"receiver_team_id":2}`, http.StatusUnauthorized},
  {"invalid identity", http.MethodPost, "abc", `{"receiver_team_id":2}`, http.StatusUnauthorized},
  {"malformed JSON", http.MethodPost, "1", "{", http.StatusBadRequest},
  {"missing receiver", http.MethodPost, "1", `{"receiver_team_id":0}`, http.StatusBadRequest},
  {"self challenge", http.MethodPost, "7", `{"receiver_team_id":7}`, http.StatusBadRequest},
 }
 for _, tc := range cases {
  t.Run(tc.name, func(t *testing.T) {
   req := httptest.NewRequest(tc.method, "/api/matches", strings.NewReader(tc.body))
   if tc.teamID != "" {
    req = req.WithContext(context.WithValue(req.Context(), "team_id", tc.teamID))
   }
   rec := httptest.NewRecorder()
   CreateMatchRequest(rec, req)
   if rec.Code != tc.want {
    t.Fatalf("status = %d; want %d; body = %q", rec.Code, tc.want, rec.Body.String())
   }
  })
 }
}
