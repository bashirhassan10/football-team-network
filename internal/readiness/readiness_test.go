package readiness

import (
 "encoding/json"
 "net/http/httptest"
 "strings"
 "testing"

 "football-team-network/internal/admin"
)
func TestReadinessRequiresAdminAndNeverExposesSecrets(t *testing.T){
 t.Setenv("ADMIN_API_KEY","admin-test-secret");t.Setenv("DATABASE_URL","");t.Setenv("RESEND_API_KEY","resend-test-secret");t.Setenv("PAYSTACK_SECRET_KEY","sk_live_test-secret")
 handler:=admin.Auth(Snapshot)
 w:=httptest.NewRecorder();handler(w,httptest.NewRequest("GET","/",nil));if w.Code!=401{t.Fatal("readiness accessible without admin")}
 r:=httptest.NewRequest("GET","/",nil);r.Header.Set("X-Admin-Key","admin-test-secret");w=httptest.NewRecorder();handler(w,r)
 if w.Code!=200{t.Fatal(w.Code)}
 for _,secret:=range []string{"admin-test-secret","resend-test-secret","sk_live_test-secret"}{if strings.Contains(w.Body.String(),secret){t.Fatal("readiness leaks credentials")}}
 var result struct{Ready bool `json:"ready_for_production"`;ReadOnly bool `json:"read_only"`;Checks []Check `json:"checks"`};if json.Unmarshal(w.Body.Bytes(),&result)!=nil||result.Ready||!result.ReadOnly{t.Fatal("incorrect release claim")}
 found:=false;for _,c:=range result.Checks{if c.ID=="database_schema"&&c.Status=="BLOCKED"{found=true}};if !found{t.Fatal("database failure not reported")}
 if w.Header().Get("Cache-Control")!="no-store"{t.Fatal("private readiness response may cache")}
}
