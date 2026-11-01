package teams

import (
 "context"
 "log"
 "os"
 "strings"
 "time"

 "football-team-network/internal/notifications"
 "github.com/jackc/pgx/v5"
)

// notifyFinalReview sends staging-only email after a successful database transition.
// Delivery failures must not reverse a completed admin review.
func notifyFinalReview(ctx context.Context, conn *pgx.Conn, teamID int, status, reason string) {
 if os.Getenv("NOTIFICATION_EMAILS_ENABLED") != "true" { return }
 testInbox := strings.TrimSpace(os.Getenv("NOTIFICATION_TEST_EMAIL"))
 if testInbox == "" { log.Print("final review notification skipped: staging test inbox not configured"); return }
 var teamName string
 if err := conn.QueryRow(ctx, "SELECT team_name FROM teams WHERE id = $1", teamID).Scan(&teamName); err != nil {
  log.Printf("final review notification team lookup failed: %v", err)
  return
 }
 subject := "NFN: Your team is now verified"
 body := "Naija Football Network\n\nYour team "+teamName+" has been verified. You can now access eligible match requests through your NFN dashboard.\n"
 if status == "REJECTED" {
  subject = "NFN: Your team verification needs attention"
  body = "Naija Football Network\n\nYour team "+teamName+" was not approved during final review.\nReason: "+reason+"\nPlease sign in to your dashboard to review the next steps.\n"
 }
 body += "\nStaging test only; notification intended for a registered team.\n"
 emailCtx,cancel := context.WithTimeout(context.Background(), 8*time.Second)
 defer cancel()
 if err := notifications.FromEnv().Send(emailCtx,testInbox,subject,body); err != nil {
  log.Printf("final review notification send failed: %v",err)
 }
}
