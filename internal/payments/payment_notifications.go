package payments

import (
 "context"
 "log"
 "os"
 "time"

 "football-team-network/internal/notifications"
 "github.com/jackc/pgx/v5"
)

func paymentSuccessMessage(teamName, reference string) (string,string) {
 return "NFN: Payment Successful", "Naija Football Network\n\nPayment confirmed for "+teamName+".\nAmount: NGN 5,000\nReference: "+reference+"\n\nYou may continue to submit your team for final review. Payment does not automatically verify your team.\n\n"
}

// Called only after the PENDING -> SUCCESS database transition succeeds.
func notifyPaymentSuccess(ctx context.Context, conn *pgx.Conn, reference string) {
 if os.Getenv("NOTIFICATION_EMAILS_ENABLED")!="true" {return}
 var teamName,teamEmail string
 err:=conn.QueryRow(ctx,`SELECT t.team_name, t.email FROM payments p JOIN teams t ON t.id=p.team_id WHERE p.payment_reference=$1 AND p.status='SUCCESS' AND p.amount=5000 AND p.currency='NGN'`,reference).Scan(&teamName,&teamEmail)
 if err!=nil {log.Printf("payment notification lookup failed: %v",err);return}
 recipient:=notifications.Recipient(teamEmail)
 subject,body:=paymentSuccessMessage(teamName,reference)
 emailCtx,cancel:=context.WithTimeout(context.Background(),8*time.Second)
 defer cancel()
 if err:=notifications.FromEnv().Send(emailCtx,recipient,subject,body);err!=nil {log.Printf("payment notification send failed: %v",err)}
 // Notify the NFN administrator only after a verified successful payment.
 // ADMIN_NOTIFICATION_EMAIL is a separately configured NFN inbox, never Paystack's receipt address.
 if adminEmail:=os.Getenv("ADMIN_NOTIFICATION_EMAIL"); adminEmail!="" {
  adminSubject:="NFN: Verification payment received"
  adminBody:="Naija Football Network admin alert\n\n"+teamName+" has a confirmed NGN 5,000 verification payment.\nReference: "+reference+"\nReview the team's verification status in the NFN admin dashboard.\n"
  if err:=notifications.FromEnv().Send(emailCtx,adminEmail,adminSubject,adminBody);err!=nil {log.Printf("admin payment notification failed: %v",err)}
 }

}
