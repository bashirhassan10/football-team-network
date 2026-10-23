package payments

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestCreatePaymentRejectsWrongMethod(t *testing.T) {
 rec:=httptest.NewRecorder()
 CreatePayment(rec,httptest.NewRequest(http.MethodGet,"/api/payments",nil))
 if rec.Code!=http.StatusMethodNotAllowed {t.Fatalf("want 405, got %d",rec.Code)}
}
func TestCreatePaymentRejectsInvalidTeamWithoutPaystack(t *testing.T) {
 for _,body:=range []string{"invalid",`{"team_id":0}`,`{"team_id":-1}`} {
  t.Run(body,func(t *testing.T){
   rec:=httptest.NewRecorder()
   CreatePayment(rec,httptest.NewRequest(http.MethodPost,"/api/payments",strings.NewReader(body)))
   if rec.Code!=http.StatusBadRequest {t.Fatalf("want 400, got %d",rec.Code)}
  })
 }
}
func TestVerifyPaymentRequiresAuthenticatedTeam(t *testing.T) {
 rec:=httptest.NewRecorder()
 VerifyPayment(rec,httptest.NewRequest(http.MethodPost,"/api/payments/verify",strings.NewReader(`{"reference":"fake"}`)))
 if rec.Code!=http.StatusUnauthorized {t.Fatalf("want 401, got %d",rec.Code)}
}
func TestVerifyPaymentRejectsWrongMethod(t *testing.T) {
 rec:=httptest.NewRecorder()
 VerifyPayment(rec,httptest.NewRequest(http.MethodGet,"/api/payments/verify",nil))
 if rec.Code!=http.StatusMethodNotAllowed {t.Fatalf("want 405, got %d",rec.Code)}
}
