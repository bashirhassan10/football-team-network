package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"football-team-network/internal/database"
)

type Payment struct {
	ID               int        `json:"id"`
	TeamID           int        `json:"team_id"`
	Amount           int        `json:"amount"`
	Currency         string     `json:"currency"`
	PaymentReference string     `json:"payment_reference"`
	Status           string     `json:"status"`
	PaidAt           *time.Time `json:"paid_at"`
	CreatedAt        time.Time  `json:"created_at"`
}

type PaystackResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AuthorizationURL string `json:"authorization_url"`
		AccessCode       string `json:"access_code"`
		Reference        string `json:"reference"`
	} `json:"data"`
}

type PaystackVerifyResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		Status    string `json:"status"`
		Reference string `json:"reference"`
		Amount    int    `json:"amount"`
		Currency  string `json:"currency"`
	} `json:"data"`
}

type PaystackWebhookEvent struct {
	Event string `json:"event"`
	Data  struct {
		Status    string `json:"status"`
		Reference string `json:"reference"`
		Amount    int    `json:"amount"`
		Currency  string `json:"currency"`
	} `json:"data"`
}

func CreatePayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request struct {
		TeamID int `json:"team_id"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if request.TeamID <= 0 {
		http.Error(w, "Team ID is required", http.StatusBadRequest)
		return
	}

 if !TestCheckoutEnabled() {http.Error(w,"Verification checkout is unavailable. Contact NFN support if you need help.",http.StatusServiceUnavailable);return}
	secretKey := os.Getenv("PAYSTACK_SECRET_KEY")
	if secretKey == "" {
		http.Error(w, "Paystack is not configured", http.StatusInternalServerError)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	var email, verificationStatus string
	var expiryDate *time.Time
	err = conn.QueryRow(r.Context(), `SELECT email, verification_status, expiry_date FROM teams WHERE id = $1`, request.TeamID).Scan(&email, &verificationStatus, &expiryDate)
	if err != nil {
		http.Error(w, "Team not found or email is missing", http.StatusBadRequest)
		return
	}

	// Do not sell another verification while the current one is active or under review.
	if verificationStatus == "PENDING_REVIEW" || (verificationStatus == "VERIFIED" && expiryDate != nil && expiryDate.After(time.Now())) {
		http.Error(w, "Team is not currently eligible to start a new verification payment", http.StatusConflict)
		return
	}

	// Enforce the document gate on the backend, not only in the frontend.
	// The most recently uploaded document of each required type must be approved.
	var approvedRequiredDocuments bool
	err = conn.QueryRow(r.Context(), `WITH latest AS (
		SELECT DISTINCT ON (document_type) document_type, status
		FROM verification_documents
		WHERE team_id = $1
		  AND document_type IN ('REGISTRATION', 'COACH_LETTER')
		ORDER BY document_type, uploaded_at DESC, id DESC
	)
	SELECT COUNT(*) = 2 AND BOOL_AND(status = 'APPROVED') FROM latest`, request.TeamID).Scan(&approvedRequiredDocuments)
	if err != nil {
		http.Error(w, "Failed to check verification documents", http.StatusInternalServerError)
		return
	}
	if !approvedRequiredDocuments {
		http.Error(w, "Both required verification documents must be approved before payment", http.StatusBadRequest)
		return
	}

	paystackRequest := map[string]interface{}{"email": email, "amount": 500000}
	requestBody, err := json.Marshal(paystackRequest)
	if err != nil {
		http.Error(w, "Failed to prepare payment", http.StatusInternalServerError)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "https://api.paystack.co/transaction/initialize", bytes.NewBuffer(requestBody))
	if err != nil {
		http.Error(w, "Failed to create Paystack request", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Authorization", "Bearer "+secretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		http.Error(w, "Failed to connect to Paystack", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Do not log Paystack response bodies: they may contain customer details.
		category := "upstream_error"
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			category = "authorization_rejected"
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			category = "request_rejected"
		case http.StatusTooManyRequests:
			category = "rate_limited"
		default:
			if resp.StatusCode >= 500 { category = "paystack_unavailable" }
		}
		log.Printf("paystack initialize rejected: upstream_status=%d category=%s", resp.StatusCode, category)
		http.Error(w, "Paystack returned an error", http.StatusBadGateway)
		return
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "Failed to read Paystack response", http.StatusInternalServerError)
		return
	}
	var paystackResponse PaystackResponse
	if err = json.Unmarshal(body, &paystackResponse); err != nil || !paystackResponse.Status {
		http.Error(w, "Paystack could not initialize payment", http.StatusBadGateway)
		return
	}

	_, err = conn.Exec(r.Context(), `INSERT INTO payments (team_id, amount, currency, payment_reference, status) VALUES ($1, $2, $3, $4, $5)`, request.TeamID, 5000, "NGN", paystackResponse.Data.Reference, "PENDING")
	if err != nil {
		http.Error(w, "Failed to save payment", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Payment initialized successfully", "authorization_url": paystackResponse.Data.AuthorizationURL, "access_code": paystackResponse.Data.AccessCode, "reference": paystackResponse.Data.Reference})
}

func VerifyPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok || teamIDString == "" {
		http.Error(w, "Authenticated team is required", http.StatusUnauthorized)
		return
	}
	teamID, err := strconv.Atoi(teamIDString)
	if err != nil || teamID <= 0 {
		http.Error(w, "Invalid authenticated team", http.StatusUnauthorized)
		return
	}

	var request struct{ Reference string `json:"reference"` }
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err = json.NewDecoder(r.Body).Decode(&request); err != nil || request.Reference == "" {
		http.Error(w, "Payment reference is required", http.StatusBadRequest)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	var storedStatus string
	err = conn.QueryRow(r.Context(), `SELECT status FROM payments WHERE payment_reference = $1 AND team_id = $2 AND amount = $3 AND currency = $4`, request.Reference, teamID, 5000, "NGN").Scan(&storedStatus)
	if err != nil {
		http.Error(w, "Payment reference does not belong to authenticated team", http.StatusForbidden)
		return
	}
	if storedStatus == "SUCCESS" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"message": "Payment already verified successfully"})
		return
	}
	if storedStatus != "PENDING" {
		http.Error(w, "Payment cannot be verified from its current status", http.StatusConflict)
		return
	}

	secretKey := os.Getenv("PAYSTACK_SECRET_KEY")
	if secretKey == "" {
		http.Error(w, "Paystack is not configured", http.StatusInternalServerError)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://api.paystack.co/transaction/verify/"+request.Reference, nil)
	if err != nil {
		http.Error(w, "Failed to create verification request", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Authorization", "Bearer "+secretKey)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		http.Error(w, "Failed to connect to Paystack", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		http.Error(w, "Paystack returned an error", http.StatusBadGateway)
		return
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "Failed to read Paystack response", http.StatusInternalServerError)
		return
	}
	var paystackResponse PaystackVerifyResponse
	if err = json.Unmarshal(body, &paystackResponse); err != nil || !paystackResponse.Status || paystackResponse.Data.Reference != request.Reference {
		http.Error(w, "Payment verification response is invalid", http.StatusBadGateway)
		return
	}
	// Only mark a transaction FAILED when Paystack explicitly confirms a terminal
	// failure for the matching reference. Network errors and pending transactions
	// must never be treated as final failures.
	switch paystackResponse.Data.Status {
	case "failed", "abandoned", "reversed":
		_, err = conn.Exec(r.Context(), `UPDATE payments SET status = 'FAILED' WHERE payment_reference = $1 AND team_id = $2 AND status = 'PENDING'`, request.Reference, teamID)
		if err != nil {
			http.Error(w, "Failed to update payment status", http.StatusInternalServerError)
			return
		}
		http.Error(w, "Payment failed. You may start a new test payment.", http.StatusBadRequest)
		return
	case "success":
		if !validPaystackSuccess(paystackResponse, request.Reference) {
			http.Error(w, "Payment amount or currency mismatch", http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, "Payment is not successful yet", http.StatusBadRequest)
		return
	}

	result, err := conn.Exec(r.Context(), `UPDATE payments SET status = 'SUCCESS', paid_at = COALESCE(paid_at, NOW()) WHERE payment_reference = $1 AND team_id = $2 AND status = 'PENDING'`, request.Reference, teamID)
	if err != nil {
		http.Error(w, "Failed to update payment", http.StatusInternalServerError)
		return
	}
	if result.RowsAffected() == 0 {
		// A concurrent webhook/verify request may have completed it first.
		var status string
		if err := conn.QueryRow(r.Context(), `SELECT status FROM payments WHERE payment_reference = $1 AND team_id = $2`, request.Reference, teamID).Scan(&status); err == nil && status == "SUCCESS" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"message": "Payment already verified successfully"})
			return
		}
		http.Error(w, "Payment could not be verified", http.StatusConflict)
		return
	}

	notifyPaymentSuccess(r.Context(), conn, request.Reference)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Payment verified successfully"})
}

func PaystackWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read webhook", http.StatusBadRequest)
		return
	}
	secretKey := os.Getenv("PAYSTACK_SECRET_KEY")
	if secretKey == "" {
		http.Error(w, "Paystack is not configured", http.StatusInternalServerError)
		return
	}
	hash := hmac.New(sha512.New, []byte(secretKey))
	hash.Write(body)
	if !hmac.Equal([]byte(hex.EncodeToString(hash.Sum(nil))), []byte(r.Header.Get("X-Paystack-Signature"))) {
		http.Error(w, "Invalid webhook signature", http.StatusUnauthorized)
		return
	}
	var event PaystackWebhookEvent
	if err = json.Unmarshal(body, &event); err != nil {
		http.Error(w, "Invalid webhook data", http.StatusBadRequest)
		return
	}
	if event.Event != "charge.success" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if event.Data.Status != "success" || event.Data.Reference == "" || event.Data.Amount != 500000 || event.Data.Currency != "NGN" {
		http.Error(w, "Invalid payment data", http.StatusBadRequest)
		return
	}
	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())
	result, err := conn.Exec(r.Context(), `UPDATE payments SET status = 'SUCCESS', paid_at = COALESCE(paid_at, NOW()) WHERE payment_reference = $1 AND amount = $2 AND currency = $3 AND status = 'PENDING'`, event.Data.Reference, 5000, "NGN")
	if err != nil {
		http.Error(w, "Failed to update payment", http.StatusInternalServerError)
		return
	}
	if result.RowsAffected() > 0 { notifyPaymentSuccess(r.Context(), conn, event.Data.Reference) }
	w.WriteHeader(http.StatusOK)
}

// validPaystackSuccess checks Paystack's returned transaction identity and value.
// This pure function can be tested with isolated synthetic fixtures: no keys,
// database changes, HTTP calls, or payment status mutations are involved.
func validPaystackSuccess(response PaystackVerifyResponse, expectedReference string) bool {
 return response.Status && expectedReference != "" &&
  response.Data.Status == "success" &&
  response.Data.Reference == expectedReference &&
  response.Data.Amount == 500000 && response.Data.Currency == "NGN"
}

