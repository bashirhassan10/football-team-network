package readiness

import (
 "context"
 "encoding/json"
 "net/http"
 "os"
 "strings"
 "time"

 "football-team-network/internal/database"
 "football-team-network/internal/accountsecurity"
 "football-team-network/internal/payments"
 "football-team-network/internal/deletion"
)

type Check struct {ID string `json:"id"`;Status string `json:"status"`;Detail string `json:"detail"`}
func configured(names ...string)bool{for _,name:=range names{if strings.TrimSpace(os.Getenv(name))==""{return false}};return true}
func state(ok bool)string{if ok{return "PASS"};return "BLOCKED"}
func Snapshot(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet{http.Error(w,"Method not allowed",405);return}
 checks:=[]Check{
  {"staging_environment",state(os.Getenv("APP_ENVIRONMENT")=="staging"),"Configured environment label only; hosting/database isolation needs operator verification."},
  {"test_checkout",state(payments.TestCheckoutEnabled()),"Checkout requires explicit staging/test opt-in and a test key. This is not billing-policy approval."},
  {"email_configuration",state(configured("RESEND_API_KEY","EMAIL_FROM","APP_URL")),"Credential presence only; email delivery and link origin are not tested here."},
  {"storage_configuration",state(os.Getenv("VERIFICATION_STORAGE_PROVIDER")=="supabase"&&configured("SUPABASE_STORAGE_BUCKET","SUPABASE_S3_ENDPOINT","SUPABASE_S3_ACCESS_KEY_ID","SUPABASE_S3_SECRET_ACCESS_KEY")),"Configuration presence only; private bucket permissions and cleanup need runtime validation."},
 }
 ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel()
 db,err:=database.ConnectContext(ctx)
 if err!=nil{checks=append(checks,Check{"database_schema","BLOCKED","Database/schema inspection unavailable. No credentials or raw database errors are returned."})}else{
  defer db.Close(context.Background())
  var sessionSchema bool
  sessionErr:=db.QueryRow(ctx,`SELECT to_regclass('account_sessions') IS NOT NULL AND to_regclass('security_action_attempts') IS NOT NULL`).Scan(&sessionSchema)
  checks=append(checks,Check{"account_security_schema",state(sessionErr==nil&&sessionSchema),"Migration 028 table presence only; no session/user records are inspected."},Check{"session_tracking_enabled",state(sessionErr==nil&&sessionSchema&&accountsecurity.Enabled()),"Opt-in tracking rejects old stateless tokens. Hosted session/recovery/export QA remains required."})
  var community,freshOwnership bool
  err=db.QueryRow(ctx,`SELECT to_regclass('community_acceptances') IS NOT NULL AND to_regclass('team_blocks') IS NOT NULL AND to_regclass('community_reports') IS NOT NULL AND to_regclass('community_suspensions') IS NOT NULL AND to_regclass('community_moderation_audit') IS NOT NULL, EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=ANY(current_schemas(false)) AND table_name='account_deletion_requests' AND column_name='ownership_verified_at') AND to_regclass('deletion_auth_windows') IS NOT NULL`).Scan(&community,&freshOwnership)
  if err!=nil{checks=append(checks,Check{"database_schema","BLOCKED","Unable to inspect required schema."})}else{
   checks=append(checks,Check{"community_schema",state(community),"Presence of migration 026 tables; does not prove data correctness or permissions."},Check{"community_enabled",state(community&&os.Getenv("COMMUNITY_SAFETY_ENABLED")=="true"),"Community controls must be enabled after applying the schema."},Check{"fresh_ownership_schema",state(freshOwnership),"Migrations 025/027 schema signals only; runtime deletion QA and policy review remain required."})
  }
 }
 checks=append(checks,
  Check{"deletion_implementation","PASS","Fresh password/expiry, owner request tracking/cancellation and serialized cleanup are implemented in staging; this is not operator approval or hosted QA."},
  Check{"deletion_retention_configuration",state(deletion.RetentionConfigured()),"Operator must approve retention and explicitly select the documented community redaction plan. Presence of flags is not evidence of approval."},
  Check{"billing_review","UNVERIFIED","Operator must resolve verification-fee classification and Play Billing requirements before Android release."},
  Check{"retention_and_disclosures","UNVERIFIED","Operator retention decisions and final Data Safety declaration are outstanding."},
  Check{"signing_and_device_qa","UNVERIFIED","Play Console, app signing, domain association and physical-device journeys require external verification."},
 )
 w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store")
 _=json.NewEncoder(w).Encode(map[string]any{"ready_for_production":false,"read_only":true,"checked_at":time.Now().UTC().Format(time.RFC3339),"checks":checks})
}


