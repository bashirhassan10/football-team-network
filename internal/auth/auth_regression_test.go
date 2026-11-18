package auth

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestRegistrationLoginPasswordRoundTrip(t *testing.T) {
 passwords := []string{
  "TestPassword123!",
  "with spaces inside 123",
  "LeadingSpace123 ",
  "UnicodePasswørd123!",
 }
 for _, password := range passwords {
  t.Run(password, func(t *testing.T) {
   hash, err := HashPassword(password)
   if err != nil { t.Fatalf("hash registration password: %v", err) }
   if hash == password { t.Fatal("plaintext password stored") }
   if !CheckPassword(password, hash) { t.Fatal("login rejected password used at registration") }
   if CheckPassword(password+"wrong", hash) { t.Fatal("login accepted wrong password") }
  })
 }
}

func TestLoginRejectsInvalidRequestsWithoutDatabase(t *testing.T) {
 tests := []struct{
  name string
  method string
  body string
  wantStatus int
 }{
  {"wrong method", http.MethodGet, "", http.StatusMethodNotAllowed},
  {"malformed json", http.MethodPost, "{", http.StatusBadRequest},
  {"missing email", http.MethodPost, `{"email":"","password":"TestPassword123!"}`, http.StatusBadRequest},
  {"missing password", http.MethodPost, `{"email":"test@example.com","password":""}`, http.StatusBadRequest},
 }
 for _, tc := range tests {
  t.Run(tc.name, func(t *testing.T) {
   req := httptest.NewRequest(tc.method, "/api/auth/login", strings.NewReader(tc.body))
   rec := httptest.NewRecorder()
   Login(rec, req)
   if rec.Code != tc.wantStatus { t.Fatalf("status = %d; want %d", rec.Code, tc.wantStatus) }
  })
 }
}
