package matches

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

// These are HTTP handler tests for validation paths that reject requests
// before database access. Category/verification paths still require a
// separate authenticated end-to-end test against an isolated database.
func TestCreateMatchRequestEarlyHTTPGuards(t *testing.T) {
 cases := []struct {
  name, method, teamID, body string
  want int
 }{
  {"wrong method", http.MethodGet, "", "", http.StatusMethodNotAllowed},
  {"missing auth context", http.MethodPost, "", `{"receiver_team_id":2}`, http.StatusUnauthorized},
  {"invalid team ID", http.MethodPost, "not-an-id", `{"receiver_team_id":2}`, http.StatusUnauthorized},
  {"zero team ID", http.MethodPost, "0", `{"receiver_team_id":2}`, http.StatusUnauthorized},
  {"invalid JSON", http.MethodPost, "1", "{", http.StatusBadRequest},
  {"missing receiver", http.MethodPost, "1", `{"receiver_team_id":0}`, http.StatusBadRequest},
  {"self challenge", http.MethodPost, "1", `{"receiver_team_id":1}`, http.StatusBadRequest},
 }
 for _, tc := range cases {
  t.Run(tc.name, func(t *testing.T) {
   req := httptest.NewRequest(tc.method, "/api/matches/request", strings.NewReader(tc.body))
   if tc.teamID != "" { req = req.WithContext(context.WithValue(req.Context(), "team_id", tc.teamID)) }
   rec := httptest.NewRecorder()
   CreateMatchRequest(rec, req)
   if rec.Code != tc.want { t.Fatalf("HTTP %d, want %d; body=%s", rec.Code, tc.want, rec.Body.String()) }
  })
 }
}
