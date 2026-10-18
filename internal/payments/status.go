package payments

import (
 "context"
 "encoding/json"
 "errors"
 "github.com/jackc/pgx/v5"
 "net/http"
 "strconv"

 "football-team-network/internal/database"
)

// GetPaymentStatus returns the authenticated team's persisted verification payment state.
func GetPaymentStatus(w http.ResponseWriter, r *http.Request) {
 if r.Method != http.MethodGet { http.Error(w,"Method not allowed",http.StatusMethodNotAllowed);return }
 idText,ok:=r.Context().Value("team_id").(string)
 if !ok { http.Error(w,"Unauthorized",http.StatusUnauthorized);return }
 teamID,err:=strconv.Atoi(idText)
 if err!=nil || teamID<=0 { http.Error(w,"Unauthorized",http.StatusUnauthorized);return }
 conn,err:=database.ConnectContext(r.Context())
 if err!=nil { http.Error(w,"Database connection failed",http.StatusInternalServerError);return }
 defer conn.Close(context.Background())
 var teamVerificationStatus string
 if err=conn.QueryRow(r.Context(),`SELECT verification_status FROM teams WHERE id=$1`,teamID).Scan(&teamVerificationStatus);err!=nil { http.Error(w,"Failed to load team verification status",http.StatusInternalServerError);return }
 var status string
 var reference string
 var consumed bool
 err=conn.QueryRow(r.Context(),`SELECT status,payment_reference,review_consumed_at IS NOT NULL
 FROM payments WHERE team_id=$1 AND amount=5000 AND currency='NGN'
 AND status IN ('SUCCESS','PENDING','FAILED')
 ORDER BY CASE WHEN status='SUCCESS' AND review_consumed_at IS NULL THEN 0 WHEN status='SUCCESS' THEN 1 WHEN status='PENDING' THEN 2 ELSE 3 END,
 created_at DESC,id DESC LIMIT 1`,teamID).Scan(&status,&reference,&consumed)
 if err!=nil {
  // No payment is a normal state. Unexpected database errors are not.
  if errors.Is(err,pgx.ErrNoRows) { status="NOT_PAID";reference="";consumed=false
  } else { http.Error(w,"Failed to load payment status",http.StatusInternalServerError);return }
 }
 w.Header().Set("Content-Type","application/json")
 json.NewEncoder(w).Encode(map[string]interface{}{"status":status,"team_verification_status":teamVerificationStatus,"reference":reference,"review_consumed":consumed,"amount":5000,"currency":"NGN"})
}
