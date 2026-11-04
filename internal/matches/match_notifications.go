package matches

import (
 "context"
 "fmt"
 "log"
 "os"
 "time"

 "football-team-network/internal/notifications"
 "github.com/jackc/pgx/v5"
)

func matchNotificationText(event, sender, receiver, when, location string) (string,string) {
 details := fmt.Sprintf("Match: %s vs %s\nDate: %s\nVenue: %s\n",sender,receiver,when,location)
 switch event {
 case "REQUESTED":
  return "NFN: New Match Request", "Naija Football Network\n\n"+sender+" has requested a match with "+receiver+".\n"+details+"\nSign in to your NFN dashboard to accept or decline.\n"
 case "ACCEPTED":
  return "NFN: Match Request Accepted", "Naija Football Network\n\n"+receiver+" accepted your match request.\n"+details+"\nCheck your NFN fixtures dashboard.\n"
 case "DECLINED":
  return "NFN: Match Request Declined", "Naija Football Network\n\n"+receiver+" declined your match request.\n"+details+"\nCheck your NFN dashboard for other eligible teams.\n"
 default:
  return "", ""
 }
}

// Sends to a controlled test inbox only. Call after a successful insert/status transition.
func notifyMatchEvent(ctx context.Context, conn *pgx.Conn, matchID int64, event string) {
 if os.Getenv("NOTIFICATION_EMAILS_ENABLED")!="true" {return}
 var sender,receiver,location,senderEmail,receiverEmail string
 var matchDate time.Time
 err:=conn.QueryRow(ctx,`SELECT s.team_name, r.team_name, m.match_date, m.location, s.email, r.email
 FROM match_requests m JOIN teams s ON s.id=m.sender_team_id JOIN teams r ON r.id=m.receiver_team_id
 WHERE m.id=$1`,matchID).Scan(&sender,&receiver,&matchDate,&location,&senderEmail,&receiverEmail)
 if err!=nil {log.Printf("match email lookup failed: %v",err);return}
 subject,body:=matchNotificationText(event,sender,receiver,matchDate.Format(time.RFC1123),location)
 if subject=="" {return}
 recipient:=receiverEmail
 if event=="ACCEPTED" || event=="DECLINED" {recipient=senderEmail}
 recipient=notifications.Recipient(recipient)
 emailCtx,cancel:=context.WithTimeout(context.Background(),8*time.Second)
 defer cancel()
 if err:=notifications.FromEnv().Send(emailCtx,recipient,subject,body);err!=nil {log.Printf("match notification send failed: %v",err)}
}
