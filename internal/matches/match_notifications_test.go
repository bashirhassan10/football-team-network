package matches

import (
 "strings"
 "testing"
)

func TestMatchNotificationText(t *testing.T) {
 cases:=[]struct{event,subject,phrase string}{
  {"REQUESTED","NFN: New Match Request","has requested"},
  {"ACCEPTED","NFN: Match Request Accepted","accepted your"},
  {"DECLINED","NFN: Match Request Declined","declined your"},
 }
 for _,tc:=range cases {
  subject,body:=matchNotificationText(tc.event,"Kano Stars","Jigawa United","3 Nov 2026","Kano Stadium")
  if subject!=tc.subject {t.Errorf("%s subject %q",tc.event,subject)}
  for _,part:=range []string{tc.phrase,"Kano Stars","Jigawa United","Kano Stadium","3 Nov 2026"} {
   if !strings.Contains(body,part) {t.Errorf("%s missing %q",tc.event,part)}
  }
  if strings.Contains(body,`\n`) {t.Errorf("%s contains literal backslash-n",tc.event)}
 }
 subject,_:=matchNotificationText("UNKNOWN","","","","")
 if subject!="" {t.Fatal("unknown event must not generate email")}
}
