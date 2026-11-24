package payments

import (
 "encoding/json"
 "net/http"
 "os"
 "strings"
)

// Staging checkout is opt-in and can never initialize a live-key transaction.
// This is a test safeguard, not a determination of Play Billing eligibility.
func TestCheckoutEnabled() bool {
 return os.Getenv("APP_ENVIRONMENT")=="staging" && os.Getenv("STAGING_TEST_CHECKOUT_ENABLED")=="true" && strings.HasPrefix(strings.TrimSpace(os.Getenv("PAYSTACK_SECRET_KEY")),"sk_test_")
}
func CheckoutCapabilities(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet{http.Error(w,"Method not allowed",405);return}
 w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store")
 _=json.NewEncoder(w).Encode(map[string]any{"enabled":TestCheckoutEnabled(),"test_only":true,"message":"Verification checkout is available only for authorized staging tests. Payment availability does not imply Play Billing approval."})
}
