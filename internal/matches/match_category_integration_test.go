package matches

import (
 "context"
 "os"
 "testing"

 "github.com/jackc/pgx/v5"
)

// This integration test requires an isolated PostgreSQL TEST_DATABASE_URL.
// It exercises the same SQL compatibility predicate used by CreateMatchRequest.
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
  age_category text
 ) ON COMMIT DROP`)
 if err != nil { t.Fatal(err) }
 _, err = tx.Exec(ctx, `INSERT INTO teams (id,football_division,age_category) VALUES
 (1,'MENS','U17'),(2,'MENS','U17'),(3,'WOMENS','U17'),
 (4,'MENS','SENIOR'),(5,NULL,NULL),(6,'WOMENS','SENIOR')`)
 if err != nil { t.Fatal(err) }

 cases := []struct {name string; sender, receiver int; allowed bool}{
  {"same division and age",1,2,true},
  {"different gender division",1,3,false},
  {"different age",1,4,false},
  {"unclassified receiver",1,5,false},
  {"unclassified sender",5,1,false},
  {"different gender and age",1,6,false},
  {"unknown receiver",1,99,false},
 }
 for _, tc := range cases {
  t.Run(tc.name,func(t *testing.T){
   var got bool
   err := tx.QueryRow(ctx, `SELECT EXISTS (
    SELECT 1 FROM teams sender JOIN teams receiver ON receiver.id = $2
    WHERE sender.id = $1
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
