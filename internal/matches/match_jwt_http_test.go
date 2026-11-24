package matches

import (
 "context"
 "os"
 "net/url"
 "fmt"
 "time"
 "github.com/jackc/pgx/v5"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "football-team-network/internal/auth"
)

func TestMatchRequestJWTAuthenticationHTTP(t *testing.T) {
 t.Setenv("JWT_SECRET","isolated-http-test-secret-not-for-production")
 dbURL := os.Getenv("TEST_DATABASE_URL")
 if dbURL == "" { t.Skip("isolated TEST_DATABASE_URL required for authenticated JWT test") }
 ctx := context.Background()
 conn, err := pgx.Connect(ctx,dbURL)
 if err != nil { t.Fatal(err) }
 defer conn.Close(ctx)
 // Keep this minimal middleware fixture separate from the full E2E schema.
 schema := fmt.Sprintf("nfn_jwt_http_%d", time.Now().UnixNano())
 quotedSchema := pgx.Identifier{schema}.Sanitize()
 if _, err = conn.Exec(ctx, "CREATE SCHEMA " + quotedSchema); err != nil { t.Fatal(err) }
 defer func() {
  if _, cleanupErr := conn.Exec(ctx, "DROP SCHEMA " + quotedSchema + " CASCADE"); cleanupErr != nil { t.Errorf("cleanup JWT test schema: %v", cleanupErr) }
 }()
 if _, err = conn.Exec(ctx, "SET search_path TO " + quotedSchema); err != nil { t.Fatal(err) }
 scopedURL, err := url.Parse(dbURL)
 if err != nil { t.Fatal(err) }
 query := scopedURL.Query()
 query.Set("search_path", schema)
 scopedURL.RawQuery = query.Encode()
 t.Setenv("DATABASE_URL", scopedURL.String())
 _, err = conn.Exec(ctx,`CREATE TABLE IF NOT EXISTS teams (id integer PRIMARY KEY, deletion_pending_at timestamptz)`)
 if err != nil { t.Fatal(err) }
 _, err = conn.Exec(ctx,`INSERT INTO teams (id) VALUES (101) ON CONFLICT (id) DO UPDATE SET deletion_pending_at=NULL`)
 if err != nil { t.Fatal(err) }
 token, err := auth.GenerateToken(101)
 if err != nil { t.Fatal(err) }
 cases := []struct{name, authorization string; want int}{
  {"no bearer", "",http.StatusUnauthorized},
  {"invalid bearer","Bearer invalid.jwt.value",http.StatusUnauthorized},
  {"valid JWT reaches handler","Bearer "+token,http.StatusBadRequest},
 }
 for _,tc := range cases {
  t.Run(tc.name,func(t *testing.T){
   req:=httptest.NewRequest(http.MethodPost,"/api/matches",strings.NewReader(`{"receiver_team_id":101}`))
   if tc.authorization!="" {req.Header.Set("Authorization",tc.authorization)}
   rec:=httptest.NewRecorder()
   auth.Middleware(CreateMatchRequest)(rec,req)
   if rec.Code!=tc.want {t.Fatalf("status %d want %d: %s",rec.Code,tc.want,rec.Body.String())}
  })
 }
}
