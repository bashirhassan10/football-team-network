package auth

import (
	"bytes"
	"crypto/sha256"
 "crypto/subtle"
	"encoding/hex"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"football-team-network/internal/database"
 "football-team-network/internal/accountsecurity"
 "football-team-network/internal/accountstate"
 "football-team-network/internal/safety"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// HashPassword converts a normal password into a secure hash.
func HashPassword(password string) (string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return "", err
	}

	return string(hashedPassword), nil
}

// CheckPassword compares a password with its stored hash.
func CheckPassword(password, hashedPassword string) bool {
	err := bcrypt.CompareHashAndPassword(
		[]byte(hashedPassword),
		[]byte(password),
	)

	return err == nil
}

// GenerateToken creates a JWT token for a team.
func GenerateToken(teamID int) (string, error) {
	secret := os.Getenv("JWT_SECRET")

	if secret == "" {
		return "", errors.New("JWT_SECRET is not configured")
	}

	claims := jwt.MapClaims{
		"team_id": teamID,
		"exp":     time.Now().Add(24 * time.Hour).Unix(),
	}

	token := jwt.NewWithClaims(
		jwt.SigningMethodHS256,
		claims,
	)

	return token.SignedString([]byte(secret))
}

// Login checks email and password and returns a JWT token.
func Login(w http.ResponseWriter, r *http.Request) {
 w.Header().Set("Cache-Control","no-store")
	if r.Method != http.MethodPost { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
	var request struct { Email string `json:"email"`; Password string `json:"password"` }
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil { http.Error(w, "Invalid request body", http.StatusBadRequest); return }
	request.Email = strings.TrimSpace(request.Email)
	if request.Email == "" || request.Password == "" { http.Error(w, "Email and password are required", http.StatusBadRequest); return }

	conn, err := database.ConnectContext(r.Context())
	if err != nil { http.Error(w, "Database connection failed", http.StatusInternalServerError); return }
	defer conn.Close(context.Background())

	rows, err := conn.Query(r.Context(), `SELECT id, team_name, password_hash FROM teams WHERE LOWER(email) = LOWER($1) AND deletion_pending_at IS NULL ORDER BY created_at ASC, id ASC`, request.Email)
	if err != nil { http.Error(w, "Invalid email or password", http.StatusUnauthorized); return }
	defer rows.Close()

	var teamID int
	var teamName string
 var checkedHash string
	matched := false
	for rows.Next() {
		var id int
		var name, passwordHash string
		if err := rows.Scan(&id, &name, &passwordHash); err != nil { continue }
		if CheckPassword(request.Password, passwordHash) { teamID, teamName, checkedHash, matched = id, name, passwordHash, true; break }
	}
	if !matched { http.Error(w, "Invalid email or password", http.StatusUnauthorized); return }

	rows.Close()
 var token string
 if accountsecurity.Enabled() {token,err=accountsecurity.Issue(r.Context(),conn,teamID,checkedHash,r.UserAgent())} else {token,err=GenerateToken(teamID)}
	if err != nil { http.Error(w, "Failed to generate token", http.StatusInternalServerError); return }
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"message":"Login successful","team_id":teamID,"team_name":teamName,"token":token})
}

// ForgotPassword sends a short-lived reset link without revealing whether an account exists.
func ForgotPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
	var request struct { Email string `json:"email"` }
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil { http.Error(w, "Invalid request body", http.StatusBadRequest); return }
	request.Email = strings.TrimSpace(request.Email)
	if request.Email == "" { http.Error(w, "Email is required", http.StatusBadRequest); return }

	// Always return the same public response to prevent account enumeration.
	generic := func() { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(map[string]string{"message":"If that email is registered, a password reset link has been sent."}) }

	log.Printf("password reset: request received")
	conn, err := database.ConnectContext(r.Context())
	if err != nil { log.Printf("password reset: database connection failed: %v", err); generic(); return }
	defer conn.Close(context.Background())

	var teamID int
	var email string
	var matchingAccounts int
	var oldHash string
	err = conn.QueryRow(r.Context(), `SELECT COUNT(*) FROM teams WHERE LOWER(TRIM(email))=LOWER($1) AND deletion_pending_at IS NULL`, request.Email).Scan(&matchingAccounts)
	if err != nil || matchingAccounts != 1 {
		if err != nil { log.Printf("password reset: account count query failed: %v", err) } else if matchingAccounts > 1 { log.Printf("password reset: ambiguous email address (%d accounts); manual ownership resolution required", matchingAccounts) }
		generic()
		return
	}
	err = conn.QueryRow(r.Context(), `SELECT id, email, password_hash FROM teams WHERE LOWER(TRIM(email))=LOWER($1) AND deletion_pending_at IS NULL`, request.Email).Scan(&teamID, &email, &oldHash)
	if err != nil { log.Printf("password reset: account lookup did not produce a reset target: %v", err); generic(); return }
	log.Printf("password reset: reset target found (team_id=%d)", teamID)

	secret := os.Getenv("JWT_SECRET")
	appURL := strings.TrimRight(os.Getenv("APP_URL"), "/")
	apiKey := os.Getenv("RESEND_API_KEY")
	from := os.Getenv("EMAIL_FROM")
	missing := make([]string, 0, 4)
	if secret == "" { missing = append(missing, "JWT_SECRET") }
	if appURL == "" { missing = append(missing, "APP_URL") }
	if apiKey == "" { missing = append(missing, "RESEND_API_KEY") }
	if from == "" { missing = append(missing, "EMAIL_FROM") }
	if len(missing) > 0 {
		log.Printf("password reset: missing configuration: %s", strings.Join(missing, ", "))
		generic()
		return
	}
	log.Printf("password reset: required configuration present")

	fingerprint := sha256.Sum256([]byte(oldHash))
	claims := jwt.MapClaims{"team_id":teamID,"email":email,"password_fingerprint":hex.EncodeToString(fingerprint[:]),"purpose":"password_reset","exp":time.Now().Add(30*time.Minute).Unix()}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token, err := t.SignedString([]byte(secret))
	if err != nil { log.Printf("password reset: failed to sign reset token: %v", err); generic(); return }
	log.Printf("password reset: reset token created")
	resetURL := appURL + "/reset-password?token=" + url.QueryEscape(token)
	// In staging, send reset links only to the configured test inbox.
	// Do not issue a reset email to an unrelated account holder during testing.
	if strings.EqualFold(os.Getenv("NOTIFICATION_EMAILS_ENABLED"), "true") && os.Getenv("NOTIFICATION_TEST_EMAIL") != "" {
		if !strings.EqualFold(strings.TrimSpace(email), strings.TrimSpace(os.Getenv("NOTIFICATION_TEST_EMAIL"))) {
			log.Printf("password reset: staging safety guard blocked non-test recipient")
			generic()
			return
		}
	}

	payload, _ := json.Marshal(map[string]interface{}{
		"from": from, "to": []string{email}, "subject": "Reset your Football Team Network password",
		"html": fmt.Sprintf("<p>We received a request to reset your Football Team Network password.</p><p><a href=\"%s\">Reset password</a></p><p>This link expires in 30 minutes. If you did not request this, ignore this email.</p>", resetURL),
	})
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		log.Printf("password reset email: failed to create Resend request: %v", err)
		generic()
		return
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, sendErr := (&http.Client{Timeout:10*time.Second}).Do(req)
	if sendErr != nil {
		log.Printf("password reset email: Resend request failed: %v", sendErr)
		generic()
		return
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if readErr != nil {
		log.Printf("password reset email: Resend returned HTTP %d; response body could not be read: %v", resp.StatusCode, readErr)
	} else if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		log.Printf("password reset email: Resend returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	} else {
		log.Printf("password reset email: accepted by Resend (HTTP %d) for team_id=%d", resp.StatusCode, teamID)
	}
	generic()
}

// ResetPassword validates the reset token and stores a new bcrypt password.
func ResetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
	var request struct { Token string `json:"token"`; Password string `json:"password"` }
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil { http.Error(w, "Invalid request body", http.StatusBadRequest); return }
	if request.Token == "" || len(request.Password) < 8 { http.Error(w, "A valid token and password of at least 8 characters are required", http.StatusBadRequest); return }

	secret := os.Getenv("JWT_SECRET")
	token, err := jwt.Parse(request.Token, func(token *jwt.Token)(interface{},error){ if token.Method != jwt.SigningMethodHS256 { return nil, errors.New("unexpected signing method") }; return []byte(secret),nil })
	if err != nil || !token.Valid { http.Error(w, "Invalid or expired reset link", http.StatusBadRequest); return }
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || claims["purpose"] != "password_reset" { http.Error(w, "Invalid or expired reset link", http.StatusBadRequest); return }
	idFloat, ok := claims["team_id"].(float64)
	if !ok { http.Error(w, "Invalid or expired reset link", http.StatusBadRequest); return }

	fingerprintClaim, ok := claims["password_fingerprint"].(string)
	if !ok || len(fingerprintClaim) != 64 { http.Error(w, "Invalid reset link", http.StatusBadRequest); return }
	hash, err := HashPassword(request.Password)
	if err != nil { http.Error(w, "Failed to secure password", http.StatusInternalServerError); return }
	conn, err := database.ConnectContext(r.Context())
	if err != nil { http.Error(w, "Database connection failed", http.StatusInternalServerError); return }
	defer conn.Close(context.Background())
 tx,err:=conn.Begin(r.Context());if err!=nil{http.Error(w,"Unable to reset password",503);return};defer tx.Rollback(context.Background())
 var existingHash string
 err = tx.QueryRow(r.Context(), `SELECT password_hash FROM teams WHERE id=$1 AND LOWER(email)=LOWER($2) AND deletion_pending_at IS NULL FOR UPDATE`, int(idFloat), claims["email"]).Scan(&existingHash)
 if err != nil { http.Error(w, "Invalid or expired reset link", http.StatusBadRequest); return }
 currentFingerprint := sha256.Sum256([]byte(existingHash))
 expectedFingerprint, decodeErr := hex.DecodeString(fingerprintClaim)
 if decodeErr != nil || subtle.ConstantTimeCompare(currentFingerprint[:], expectedFingerprint) != 1 { http.Error(w, "Invalid or already used reset link", http.StatusBadRequest); return }
 result, err := tx.Exec(r.Context(), `UPDATE teams SET password_hash=$1 WHERE id=$2 AND LOWER(email)=LOWER($3) AND password_hash=$4 AND deletion_pending_at IS NULL`, hash, int(idFloat), claims["email"], existingHash)
 if err != nil { http.Error(w, "Unable to reset password", http.StatusInternalServerError); return }
 if result.RowsAffected() != 1 { http.Error(w, "Invalid or already used reset link", http.StatusBadRequest); return }
 // Revoke any tracked sessions even during a tracking rollback. Legacy schemas still work.
 var sessionsExist bool
 if tx.QueryRow(r.Context(),`SELECT to_regclass('account_sessions') IS NOT NULL`).Scan(&sessionsExist)!=nil{http.Error(w,"Unable to reset password",503);return}
 if sessionsExist {if _,err=tx.Exec(r.Context(),`UPDATE account_sessions SET revoked_at=NOW() WHERE team_id=$1 AND revoked_at IS NULL`,int(idFloat));err!=nil{http.Error(w,"Unable to reset password",503);return}}
 if tx.Commit(r.Context())!=nil{http.Error(w,"Unable to reset password",503);return}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message":"Password reset successfully. You can now sign in."})
}

// Middleware protects routes using JWT authentication.
func Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
 w.Header().Set("Cache-Control","no-store")
		authHeader := r.Header.Get("Authorization")

		if authHeader == "" {
			http.Error(
				w,
				"Authorization token required",
				http.StatusUnauthorized,
			)
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)

		if len(parts) != 2 || parts[0] != "Bearer" {
			http.Error(
				w,
				"Invalid authorization header",
				http.StatusUnauthorized,
			)
			return
		}

		tokenString := parts[1]

		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			http.Error(
				w,
				"Authentication configuration error",
				http.StatusInternalServerError,
			)
			return
		}

		token, err := jwt.Parse(
			tokenString,
			func(token *jwt.Token) (interface{}, error) {
				if token.Method != jwt.SigningMethodHS256 {
					return nil, errors.New(
						"unexpected signing method",
					)
				}

				return []byte(secret), nil
			},
		)

		if err != nil || !token.Valid {
			http.Error(
				w,
				"Invalid or expired token",
				http.StatusUnauthorized,
			)
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			http.Error(
				w,
				"Invalid token claims",
				http.StatusUnauthorized,
			)
			return
		}

		teamIDFloat, ok := claims["team_id"].(float64)
		if !ok {
			http.Error(
				w,
				"Invalid team ID in token",
				http.StatusUnauthorized,
			)
			return
		}

		teamID := int(teamIDFloat)
        if teamID<1 || float64(teamID)!=teamIDFloat {http.Error(w,"Invalid team ID",401);return}
        purpose,_:=claims["purpose"].(string)
        // Recovery/email tokens must never authorize team APIs, including legacy mode.
        if purpose!="" && purpose!="team_session" {http.Error(w,"Invalid session token",401);return}
        jti,_:=claims["jti"].(string)
        if accountsecurity.Enabled() && purpose!="team_session" {http.Error(w,"Please sign in again",401);return}

        // Check current account state for every authenticated request.
        // A valid previously issued JWT must not bypass deactivation.
        dbCtx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
        conn, dbErr := database.ConnectContext(dbCtx)
        if dbErr != nil {
            cancel()
            http.Error(w, "Authentication service unavailable", http.StatusServiceUnavailable)
            return
        }
        defer conn.Close(context.Background())
        lease, locked, lockErr := accountstate.Acquire(dbCtx,conn,teamID,true)
        if lockErr != nil || !locked {cancel();http.Error(w,"Account maintenance is in progress. Try again shortly.",http.StatusConflict);return}
        defer lease.Release()
        var active bool
        dbErr = conn.QueryRow(dbCtx, `SELECT deletion_pending_at IS NULL FROM teams WHERE id=$1`, teamID).Scan(&active)
        if dbErr==nil && active && (accountsecurity.Enabled() || purpose=="team_session") {
            var sessionErr error
            active,sessionErr=accountsecurity.Valid(dbCtx,conn,teamID,jti)
            if sessionErr!=nil {cancel();http.Error(w,"Session service unavailable",http.StatusServiceUnavailable);return}
        }
        cancel()
        if dbErr != nil || !active {
            http.Error(w, "Account unavailable", http.StatusUnauthorized)
            return
        }

        allowed, safetyErr := safety.AccountAllowed(r.Context(), teamID)
        if safetyErr != nil {http.Error(w,"Account safety service unavailable",http.StatusServiceUnavailable);return}
        if !allowed {http.Error(w,"Account suspended. Contact support@naijafootballnetwork.com to appeal.",http.StatusForbidden);return}
		ctx := context.WithValue(
			r.Context(),
			"team_id",
			strconv.Itoa(teamID),
		)

		ctx=context.WithValue(ctx,"session_id",accountsecurity.Digest(jti))
        next(w, r.WithContext(ctx))
	}
}


