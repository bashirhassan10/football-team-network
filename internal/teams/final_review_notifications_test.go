package teams

import (
 "os"
 "strings"
 "testing"
)

func TestFinalReviewNotificationGuard(t *testing.T) {
 // Notifications must be opt-in and use the registered team's email unless a staging test inbox is configured.
 source, err := os.ReadFile("final_review_notifications.go")
 if err != nil { t.Fatal(err) }
 s := string(source)
 for _, required := range []string{
  "NOTIFICATION_EMAILS_ENABLED",
  "notifications.Recipient(teamEmail)",
  "SELECT team_name, email FROM teams WHERE id = $1",
  "NFN: Your team is now verified",
  "NFN: Your team verification needs attention",
 } {
  if !strings.Contains(s, required) { t.Errorf("missing notification behavior %q", required) }
 }
}
