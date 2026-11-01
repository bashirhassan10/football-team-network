package teams

import (
 "os"
 "strings"
 "testing"
)

func TestFinalReviewNotificationGuard(t *testing.T) {
 // The staging email path must be opt-in and restricted to the configured test inbox.
 source,err:=os.ReadFile("final_review_notifications.go")
 if err!=nil {t.Fatal(err)}
 s:=string(source)
 for _,required:=range []string{
  "NOTIFICATION_EMAILS_ENABLED",
  "NOTIFICATION_TEST_EMAIL",
  "SELECT team_name FROM teams WHERE id = $1",
  "NFN: Your team is now verified",
  "NFN: Your team verification needs attention",
 } {
  if !strings.Contains(s,required) {t.Errorf("missing guard or template %q",required)}
 }
}
