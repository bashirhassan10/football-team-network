package notifications

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "net/http"
 "net/mail"
 "os"
 "strings"
 "time"
)

type Sender struct { Client *http.Client; APIKey, From string }
func FromEnv() Sender { return Sender{Client: &http.Client{Timeout: 8*time.Second}, APIKey: os.Getenv("RESEND_API_KEY"), From: os.Getenv("EMAIL_FROM")} }
func (s Sender) Send(ctx context.Context, to, subject, body string) error {
 if s.APIKey == "" || s.From == "" { return errors.New("email sender is not configured") }
 if _,err:=mail.ParseAddress(s.From);err!=nil{return fmt.Errorf("invalid sender address: %w",err)}
 if _,err:=mail.ParseAddress(to);err!=nil{return fmt.Errorf("invalid recipient address: %w",err)}
 if strings.ContainsAny(subject,"\r\n") || strings.TrimSpace(subject)=="" { return errors.New("invalid subject") }
 payload,err:=json.Marshal(map[string]any{"from":s.From,"to":[]string{to},"subject":subject,"text":body});if err!=nil{return err}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,"https://api.resend.com/emails",bytes.NewReader(payload));if err!=nil{return err}
 req.Header.Set("Authorization","Bearer "+s.APIKey);req.Header.Set("Content-Type","application/json")
 client:=s.Client;if client==nil{client=&http.Client{Timeout:8*time.Second}}
 resp,err:=client.Do(req);if err!=nil{return err};defer resp.Body.Close()
 if resp.StatusCode<200||resp.StatusCode>=300{return fmt.Errorf("email provider returned HTTP %d",resp.StatusCode)}
 return nil
}

func DocumentReviewSubject(status string) string {
 if status=="APPROVED" {return "NFN: Your document was approved"}
 return "NFN: Your document needs attention"
}
func DocumentReviewBody(documentType,status,reason string) string {
 var b strings.Builder
 b.WriteString("Naija Football Network\n\nYour "+documentType+" document has been "+strings.ToLower(status)+".\n")
 if status=="REJECTED" && strings.TrimSpace(reason)!="" {b.WriteString("Reason: "+reason+"\n")}
 b.WriteString("\nSign in to your NFN dashboard to review your verification status.\n")
 return b.String()
}

// Recipient routes staging notifications to an optional test inbox. In production,
// leave NOTIFICATION_TEST_EMAIL unset to deliver to the registered team.
func Recipient(teamEmail string) string {
 if inbox := strings.TrimSpace(os.Getenv("NOTIFICATION_TEST_EMAIL")); inbox != "" { return inbox }
 return strings.TrimSpace(teamEmail)
}
