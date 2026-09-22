package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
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

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.TeamID <= 0 {
		http.Error(w, "Team ID is required", http.StatusBadRequest)
		return
	}

	secretKey := os.Getenv("PAYSTACK_SECRET_KEY")
	if secretKey == "" {
		http.Error(w, "Paystack is not configured", http.StatusInternalServerError)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	var email string

	err = conn.QueryRow(
		context.Background(),
		`SELECT email FROM teams WHERE id = $1`,
		request.TeamID,
	).Scan(&email)

	if err != nil {
		http.Error(w, "Team not found or email is missing", http.StatusBadRequest)
		return
	}

	paystackRequest := map[string]interface{}{
		"email":  email,
		"amount": 500000,
	}

	requestBody, err := json.Marshal(paystackRequest)
	if err != nil {
		http.Error(w, "Failed to prepare payment", http.StatusInternalServerError)
		return
	}

	req, err := http.NewRequest(
		http.MethodPost,
		"https://api.paystack.co/transaction/initialize",
		bytes.NewBuffer(requestBody),
	)
	if err != nil {
		http.Error(w, "Failed to create Paystack request", http.StatusInternalServerError)
		return
	}

	req.Header.Set("Authorization", "Bearer "+secretKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{
		Timeout: 15 * time.Second,
	}

	resp, err := client.Do(req)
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

	var paystackResponse PaystackResponse

	err = json.Unmarshal(body, &paystackResponse)
	if err != nil {
		http.Error(w, "Invalid response from Paystack", http.StatusBadGateway)
		return
	}

	if !paystackResponse.Status {
		http.Error(w, "Paystack could not initialize payment", http.StatusBadGateway)
		return
	}

	_, err = conn.Exec(
		context.Background(),
		`INSERT INTO payments (
			team_id,
			amount,
			currency,
			payment_reference,
			status
		)
		VALUES ($1, $2, $3, $4, $5)`,
		request.TeamID,
		5000,
		"NGN",
		paystackResponse.Data.Reference,
		"PENDING",
	)

	if err != nil {
		http.Error(w, "Failed to save payment", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message":           "Payment initialized successfully",
		"authorization_url": paystackResponse.Data.AuthorizationURL,
		"access_code":       paystackResponse.Data.AccessCode,
		"reference":         paystackResponse.Data.Reference,
	})
}

func VerifyPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request struct {
		Reference string `json:"reference"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.Reference == "" {
		http.Error(w, "Payment reference is required", http.StatusBadRequest)
		return
	}

	secretKey := os.Getenv("PAYSTACK_SECRET_KEY")
	if secretKey == "" {
		http.Error(w, "Paystack is not configured", http.StatusInternalServerError)
		return
	}

	req, err := http.NewRequest(
		http.MethodGet,
		"https://api.paystack.co/transaction/verify/"+request.Reference,
		nil,
	)
	if err != nil {
		http.Error(w, "Failed to create verification request", http.StatusInternalServerError)
		return
	}

	req.Header.Set("Authorization", "Bearer "+secretKey)

	client := &http.Client{
		Timeout: 15 * time.Second,
	}

	resp, err := client.Do(req)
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

	err = json.Unmarshal(body, &paystackResponse)
	if err != nil {
		http.Error(w, "Invalid response from Paystack", http.StatusBadGateway)
		return
	}

	if !paystackResponse.Status ||
		paystackResponse.Data.Status != "success" ||
		paystackResponse.Data.Reference != request.Reference ||
		paystackResponse.Data.Amount != 500000 ||
		paystackResponse.Data.Currency != "NGN" {

		http.Error(w, "Payment is not successful", http.StatusBadRequest)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	result, err := conn.Exec(
		context.Background(),
		`UPDATE payments
		SET status = 'SUCCESS',
			paid_at = NOW()
		WHERE payment_reference = $1
		AND status = 'PENDING'`,
		request.Reference,
	)

	if err != nil {
		http.Error(w, "Failed to update payment", http.StatusInternalServerError)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(w, "Payment not found or already processed", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Payment verified successfully",
	})
}

func PaystackWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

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

	// Verify Paystack signature
	hash := hmac.New(sha512.New, []byte(secretKey))
	hash.Write(body)

	expectedSignature := hex.EncodeToString(hash.Sum(nil))
	paystackSignature := r.Header.Get("X-Paystack-Signature")

	if !hmac.Equal([]byte(expectedSignature), []byte(paystackSignature)) {
		http.Error(w, "Invalid webhook signature", http.StatusUnauthorized)
		return
	}

	// Read webhook event
	var event PaystackWebhookEvent

	err = json.Unmarshal(body, &event)
	if err != nil {
		http.Error(w, "Invalid webhook data", http.StatusBadRequest)
		return
	}

	// Ignore events that are not successful charges
	if event.Event != "charge.success" {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Verify payment details
	if event.Data.Status != "success" ||
		event.Data.Reference == "" ||
		event.Data.Amount != 500000 ||
		event.Data.Currency != "NGN" {

		http.Error(w, "Invalid payment data", http.StatusBadRequest)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	// Mark the payment as successful.
	// Only a payment already created by our system can be updated.
	_, err = conn.Exec(
		context.Background(),
		`UPDATE payments
		SET status = 'SUCCESS',
			paid_at = COALESCE(paid_at, NOW())
		WHERE payment_reference = $1
		AND amount = $2
		AND currency = $3`,
		event.Data.Reference,
		5000,
		"NGN",
	)

	if err != nil {
		http.Error(w, "Failed to update payment", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}