package chat

import "testing"

func TestChatAuthorizationByMatchStatus(t *testing.T) {
 tests := []struct {
  name string
  status string
  eligible bool
  writable bool
 }{
  {"accepted match permits messages", "ACCEPTED", true, true},
  {"independently completed match remains accepted and writable", "ACCEPTED", true, true},
  {"confirmed result locks messages but permits history", "COMPLETED", true, false},
  {"pending match denies chat", "PENDING", false, false},
  {"rejected match denies chat", "REJECTED", false, false},
  {"cancelled match denies chat", "CANCELLED", false, false},
  {"unknown status fails closed", "", false, false},
 }
 for _, tt := range tests {
  t.Run(tt.name, func(t *testing.T) {
   if got := chatMatchEligible(tt.status); got != tt.eligible {
    t.Errorf("chatMatchEligible(%q)=%v, want %v", tt.status, got, tt.eligible)
   }
   if got := chatWritable(tt.status); got != tt.writable {
    t.Errorf("chatWritable(%q)=%v, want %v", tt.status, got, tt.writable)
   }
  })
 }
}
