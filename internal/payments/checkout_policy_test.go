package payments

import (
 "net/http/httptest"
 "strings"
 "testing"
)

func TestStagingCheckoutPolicy(t *testing.T){
 for _,tc:=range []struct{name,environment,flag,key string;want bool}{
  {"disabled by default","","","",false},
  {"test opt in","staging","true","sk_test_disposable",true},
  {"live key denied","staging","true","sk_live_never_send",false},
  {"unknown key denied","staging","true","secret",false},
  {"production denied","production","true","sk_test_disposable",false},
  {"missing environment denied","","true","sk_test_disposable",false},
  {"flag required","staging","false","sk_test_disposable",false},
 }{t.Run(tc.name,func(t *testing.T){t.Setenv("APP_ENVIRONMENT",tc.environment);t.Setenv("STAGING_TEST_CHECKOUT_ENABLED",tc.flag);t.Setenv("PAYSTACK_SECRET_KEY",tc.key);if TestCheckoutEnabled()!=tc.want{t.Fatal("incorrect checkout gate")}})}
}
func TestDisabledCheckoutNeverReachesDatabaseOrProvider(t *testing.T){
 t.Setenv("STAGING_TEST_CHECKOUT_ENABLED","false");t.Setenv("DATABASE_URL","");t.Setenv("PAYSTACK_SECRET_KEY","sk_live_never_send")
 r:=httptest.NewRequest("POST","/api/payments",strings.NewReader(`{"team_id":1}`));w:=httptest.NewRecorder();CreatePayment(w,r)
 if w.Code!=503{t.Fatalf("status %d: %s",w.Code,w.Body.String())}
 if strings.Contains(w.Body.String(),"sk_live"){t.Fatal("credential leaked")}
}
