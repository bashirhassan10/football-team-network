package teams

import (
 "context"
 "log"
 "os"
 "time"

 "football-team-network/internal/notifications"
 "github.com/jackc/pgx/v5"
)

// notifyFinalReview sends staging-only email after a successful database transition.
// Delivery failures must not reverse a completed admin review.
func notifyFinalReview(ctx context.Context, conn *pgx.Conn, teamID int, status, reason string) {
 if os.Getenv("NOTIFICATION_EMAILS_ENABLED") != "true" { return }
 var teamName,teamEmail string
 if err := conn.QueryRow(ctx, "SELECT team_name, email FROM teams WHERE id = $1", teamID).Scan(&teamName,&teamEmail); err != nil {
  log.Printf("final review notification team lookup failed: %v", err)
  return
 }
 recipient:=notifications.Recipient(teamEmail)
 subject := "NFN: Your team is now verified"
 body := "Naija Football Network\n\nYour team "+teamName+" has been verified. You can now access eligible match requests through your NFN dashboard.\n"
 if status == "REJECTED" {
  subject = "NFN: Your team verification needs attention"
  body = "Naija Football Network\n\nYour team "+teamName+" was not approved during final review.\nReason: "+reason+"\nPlease sign in to your dashboard to review the next steps.\n"
 }
 emailCtx,cancel := context.WithTimeout(context.Background(), 8*time.Second)
 defer cancel()
 if err := notifications.FromEnv().Send(emailCtx,recipient,subject,body); err != nil {
  log.Printf("final review notification send failed: %v",err)
 }
}
