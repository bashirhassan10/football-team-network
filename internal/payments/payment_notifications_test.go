package payments

import (
 "strings"
 "testing"
)

func TestPaymentSuccessMessage(t *testing.T) {
 subject,body:=paymentSuccessMessage("Test United","test-ref-123")
 if subject!="NFN: Payment Successful" {t.Fatalf("unexpected subject: %q",subject)}
 for _,part:=range []string{"Test United","NGN 5,000","test-ref-123","Payment does not automatically verify"} {
  if !strings.Contains(body,part) {t.Errorf("missing %q in receipt",part)}
 }
 if strings.Contains(body,`\n`) {t.Fatal("receipt contains literal escaped newlines")}
}
