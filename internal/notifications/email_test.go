package notifications

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestDocumentReviewTemplates(t *testing.T) {
 if got:=DocumentReviewSubject("APPROVED"); !strings.Contains(got,"approved") {t.Fatalf("subject=%q",got)}
 if got:=DocumentReviewBody("OWNER_ID","REJECTED","Image unreadable"); !strings.Contains(got,"Image unreadable") {t.Fatalf("missing rejection reason: %q",got)}
 if got:=DocumentReviewBody("OWNER_ID","APPROVED","secret");strings.Contains(got,"secret"){t.Fatal("approval must not include rejection reason")}
}

func TestSenderRequiresConfiguration(t *testing.T) {
 if err:=(Sender{}).Send(context.Background(),"test@example.com","Subject","Message");err==nil {t.Fatal("expected missing configuration error")}
}

func TestSenderPostsToResend(t *testing.T) {
 called:=false
 client:=&http.Client{Transport:roundTripFunc(func(r *http.Request)(*http.Response,error){
  called=true
  if r.Method!="POST"||r.URL.Host!="api.resend.com"||r.Header.Get("Authorization")!="Bearer staging-key"{t.Fatalf("unexpected request")}
  return &http.Response{StatusCode:200,Body:http.NoBody,Header:make(http.Header)},nil
 })}
 s:=Sender{Client:client,APIKey:"staging-key",From:"NFN <support@naijafootballnetwork.com>"}
 if err:=s.Send(context.Background(),"test@example.com","Review update","Approved");err!=nil{t.Fatal(err)}
 if !called{t.Fatal("no request")}
}
type roundTripFunc func(*http.Request)(*http.Response,error)
func (f roundTripFunc)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
var _ = httptest.NewRecorder
