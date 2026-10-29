package matches

import (
 "context"
 "os"
 "testing"

 "github.com/jackc/pgx/v5"
)

// This integration test requires an isolated PostgreSQL TEST_DATABASE_URL.
// It tests verification and category eligibility using a combined SQL predicate.\n// Production code performs verification separately from its category SQL.
// It does not test the HTTP handler or verification gate end-to-end.
func TestMatchCategoryCompatibilitySQL(t *testing.T) {
 url := os.Getenv("TEST_DATABASE_URL")
 if url == "" {
  t.Skip("set TEST_DATABASE_URL to an isolated test PostgreSQL database")
 }
 ctx := context.Background()
 conn, err := pgx.Connect(ctx, url)
 if err != nil { t.Fatal(err) }
 defer conn.Close(ctx)

 tx, err := conn.Begin(ctx)
 if err != nil { t.Fatal(err) }
 defer tx.Rollback(ctx)

 // A temporary table shadows the production teams table in this connection.
 _, err = tx.Exec(ctx, `CREATE TEMP TABLE teams (
  id integer PRIMARY KEY,
  football_division text,
  age_category text,
  verification_status text
 ) ON COMMIT DROP`)
 if err != nil { t.Fatal(err) }
 _, err = tx.Exec(ctx, `INSERT INTO teams (id,football_division,age_category,verification_status) VALUES
 (1,'MENS','U17','VERIFIED'),(2,'MENS','U17','VERIFIED'),(3,'WOMENS','U17','VERIFIED'),
 (4,'MENS','SENIOR','VERIFIED'),(5,NULL,NULL,'VERIFIED'),(6,'WOMENS','SENIOR','VERIFIED'),
 (7,'MENS','U17','UNVERIFIED')`)
 if err != nil { t.Fatal(err) }

 cases := []struct {name string; sender, receiver int; allowed bool}{
  {"same division and age",1,2,true},
  {"different gender division",1,3,false},
  {"different age",1,4,false},
  {"unclassified receiver",1,5,false},
  {"unclassified sender",5,1,false},
  {"different gender and age",1,6,false},
  {"unknown receiver",1,99,false},
  {"unverified receiver",1,7,false},
  {"unverified sender",7,1,false},
 }
 for _, tc := range cases {
  t.Run(tc.name,func(t *testing.T){
   var got bool
   err := tx.QueryRow(ctx, `SELECT EXISTS (
    SELECT 1 FROM teams sender JOIN teams receiver ON receiver.id = $2
    WHERE sender.id = $1
    AND sender.verification_status = 'VERIFIED'
    AND receiver.verification_status = 'VERIFIED'
    AND sender.football_division IS NOT NULL
    AND sender.age_category IS NOT NULL
    AND sender.football_division = receiver.football_division
    AND sender.age_category = receiver.age_category
   )`,tc.sender,tc.receiver).Scan(&got)
   if err != nil {t.Fatal(err)}
   if got != tc.allowed {t.Fatalf("allowed=%v, want %v",got,tc.allowed)}
  })
 }
}
