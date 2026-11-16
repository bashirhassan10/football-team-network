package teams

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestRegistrationRequiresPrivacyConsent(t *testing.T) {
 body := `{"team_name":"Sample FC","category":"Football Club","football_division":"MENS","age_category":"SENIOR","contact_name":"Test","phone":"08000000000","email":"test@example.com","password":"password123","pitch_address":"Sample Pitch","state_id":1,"lga_id":1}`
 request := httptest.NewRequest(http.MethodPost, "/api/teams", strings.NewReader(body))
 recorder := httptest.NewRecorder()
 CreateTeam(recorder, request)
 if recorder.Code != http.StatusBadRequest { t.Fatalf("expected 400, got %d", recorder.Code) }
 if !strings.Contains(recorder.Body.String(), "Privacy Policy acceptance is required") { t.Fatalf("unexpected response: %s", recorder.Body.String()) }
}
