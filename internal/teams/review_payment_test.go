package teams

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

// These tests exercise validation without a database or a bypass.
// Real payment and document approvals remain mandatory in the live handler.
func TestSubmitReviewRejectsWrongMethod(t *testing.T) {
 rec:=httptest.NewRecorder()
 SubmitForReviewWithPayment(rec,httptest.NewRequest(http.MethodGet,"/api/teams/submit-review",nil))
 if rec.Code!=http.StatusMethodNotAllowed {t.Fatalf("want 405, got %d",rec.Code)}
}
func TestSubmitReviewRejectsMalformedPayload(t *testing.T) {
 for _,body:=range []string{"not-json",`{"team_id":0}`,`{"team_id":-12}`} {
  t.Run(body,func(t *testing.T){
   rec:=httptest.NewRecorder()
   SubmitForReviewWithPayment(rec,httptest.NewRequest(http.MethodPost,"/api/teams/submit-review",strings.NewReader(body)))
   if rec.Code!=http.StatusBadRequest {t.Fatalf("want 400, got %d",rec.Code)}
  })
 }
}
