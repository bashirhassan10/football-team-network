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

func TestPaystackSuccessContractIsolatedFixtures(t *testing.T) {
 fixture:=func(status string, amount int, currency, reference string) PaystackVerifyResponse {
  var response PaystackVerifyResponse
  response.Status=true
  response.Data.Status=status
  response.Data.Amount=amount
  response.Data.Currency=currency
  response.Data.Reference=reference
  return response
 }
 tests:=[]struct{name string; response PaystackVerifyResponse; expectedReference string; want bool}{
  {"valid test success",fixture("success",500000,"NGN","test-ref-1"),"test-ref-1",true},
  {"wrong amount",fixture("success",499999,"NGN","test-ref-1"),"test-ref-1",false},
  {"wrong currency",fixture("success",500000,"USD","test-ref-1"),"test-ref-1",false},
  {"wrong reference",fixture("success",500000,"NGN","other-ref"),"test-ref-1",false},
  {"pending",fixture("pending",500000,"NGN","test-ref-1"),"test-ref-1",false},
  {"failed",fixture("failed",500000,"NGN","test-ref-1"),"test-ref-1",false},
  {"empty reference",fixture("success",500000,"NGN",""),"",false},
 }
 for _,tc:=range tests {
  t.Run(tc.name,func(t *testing.T){
   if got:=validPaystackSuccess(tc.response,tc.expectedReference);got!=tc.want {
    t.Fatalf("got %v want %v",got,tc.want)
   }
  })
 }
}

func TestPaystackWebhookRejectsInvalidSignatureWithoutDatabase(t *testing.T) {
 t.Setenv("PAYSTACK_SECRET_KEY","sk_test_isolated_fixture_not_real")
 rec:=httptest.NewRecorder()
 req:=httptest.NewRequest(http.MethodPost,"/api/payments/webhook",strings.NewReader(`{"event":"charge.success","data":{"status":"success","reference":"fake","amount":500000,"currency":"NGN"}}`))
 req.Header.Set("X-Paystack-Signature","invalid")
 PaystackWebhook(rec,req)
 if rec.Code!=http.StatusUnauthorized {t.Fatalf("want 401, got %d",rec.Code)}
}
func TestPaystackWebhookRejectsWrongMethod(t *testing.T) {
 rec:=httptest.NewRecorder()
 PaystackWebhook(rec,httptest.NewRequest(http.MethodGet,"/api/payments/webhook",nil))
 if rec.Code!=http.StatusMethodNotAllowed {t.Fatalf("want 405, got %d",rec.Code)}
}
