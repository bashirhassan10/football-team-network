package payments

import (
	"context"
	"encoding/json"
	"net/http"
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

func CreatePayment(w http.ResponseWriter, r *http.Request) {
	var request struct {
		TeamID           int    `json:"team_id"`
		PaymentReference string `json:"payment_reference"`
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

	if request.PaymentReference == "" {
		http.Error(w, "Payment reference is required", http.StatusBadRequest)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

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
		request.PaymentReference,
		"PENDING",
	)

	if err != nil {
		http.Error(w, "Failed to create payment", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Payment created successfully",
	})
}
