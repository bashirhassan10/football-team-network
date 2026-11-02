package payments

import (
 "context"
 "log"
 "os"
 "strings"
 "time"

 "football-team-network/internal/notifications"
 "github.com/jackc/pgx/v5"
)

func paymentSuccessMessage(teamName, reference string) (string,string) {
 return "NFN: Payment Successful", "Naija Football Network\n\nPayment confirmed for "+teamName+".\nAmount: NGN 5,000\nReference: "+reference+"\n\nYou may continue to submit your team for final review. Payment does not automatically verify your team.\n\nStaging test only; notification intended for a registered team.\n"
}

// Called only after the PENDING -> SUCCESS database transition succeeds.
func notifyPaymentSuccess(ctx context.Context, conn *pgx.Conn, reference string) {
 if os.Getenv("NOTIFICATION_EMAILS_ENABLED")!="true" {return}
 inbox:=strings.TrimSpace(os.Getenv("NOTIFICATION_TEST_EMAIL"))
 if inbox=="" {log.Print("payment notification skipped: staging inbox not configured");return}
 var teamName string
 err:=conn.QueryRow(ctx,`SELECT t.team_name FROM payments p JOIN teams t ON t.id=p.team_id WHERE p.payment_reference=$1 AND p.status='SUCCESS' AND p.amount=5000 AND p.currency='NGN'`,reference).Scan(&teamName)
 if err!=nil {log.Printf("payment notification lookup failed: %v",err);return}
 subject,body:=paymentSuccessMessage(teamName,reference)
 emailCtx,cancel:=context.WithTimeout(context.Background(),8*time.Second)
 defer cancel()
 if err:=notifications.FromEnv().Send(emailCtx,inbox,subject,body);err!=nil {log.Printf("payment notification send failed: %v",err)}
}
