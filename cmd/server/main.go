package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"football-team-network/internal/admin"
	"football-team-network/internal/auth"
	"football-team-network/internal/chat"
	"football-team-network/internal/config"
	"football-team-network/internal/database"
	"football-team-network/internal/matches"
	"football-team-network/internal/payments"
	"football-team-network/internal/states"
	"football-team-network/internal/teams"
)

func homeHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "Football Team Network API is running!")
}

func main() {
	// Validate required environment variables
	if err := config.Validate(); err != nil {
		fmt.Println("Configuration error:", err)
		return
	}

	// Connect to database
	conn, err := database.Connect()
	if err != nil {
		fmt.Println("Database connection failed:", err)
		return
	}
	defer conn.Close(context.Background())

	fmt.Println("Database connected successfully!")

	// Check expired verified teams when server starts
	err = teams.ExpireVerifiedTeams()
	if err != nil {
		fmt.Println("Failed to expire verified teams:", err)
		return
	}

	// Check expired pending matches when server starts
	err = matches.ExpirePendingMatches()
	if err != nil {
		fmt.Println("Failed to expire pending matches:", err)
		return
	}

	// Check expirations every 1 hour
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			// Expire verified teams
			err := teams.ExpireVerifiedTeams()
			if err != nil {
				fmt.Println("Failed to expire verified teams:", err)
			}

			// Expire pending matches
			err = matches.ExpirePendingMatches()
			if err != nil {
				fmt.Println("Failed to expire pending matches:", err)
			}
		}
	}()

	// Home
	http.HandleFunc("/", homeHandler)

	// States and LGAs
	http.HandleFunc("/api/states", states.GetStates)
	http.HandleFunc("/api/states/", states.GetLGAs)

	// Teams
	http.HandleFunc(
		"/api/teams",
		teams.HandleTeams,
	)

	http.HandleFunc(
		"/api/teams/approve",
		admin.Auth(teams.ApproveTeam),
	)

	http.HandleFunc(
		"/api/teams/reject",
		admin.Auth(teams.RejectTeam),
	)

	// A logged-in team may only submit its own team for review.
	http.HandleFunc(
		"/api/teams/submit-review",
		auth.Middleware(auth.RequireTeamOwnership(teams.SubmitForReview)),
	)

	// Matches - JWT protected
	http.HandleFunc(
		"/api/matches",
		auth.Middleware(matches.CreateMatchRequest),
	)

	http.HandleFunc(
		"/api/matches/accept",
		auth.Middleware(matches.AcceptMatchRequest),
	)

	http.HandleFunc(
		"/api/matches/decline",
		auth.Middleware(matches.DeclineMatchRequest),
	)

	http.HandleFunc(
		"/api/matches/cancel",
		auth.Middleware(matches.CancelMatchRequest),
	)

	http.HandleFunc(
		"/api/matches/complete",
		auth.Middleware(matches.CompleteMatchRequest),
	)

	http.HandleFunc(
		"/api/matches/team",
		auth.Middleware(matches.GetTeamMatches),
	)

	// Private match chat - JWT protected
	// POST = send message
	// GET  = get messages
	http.HandleFunc(
		"/api/chat/messages",
		auth.Middleware(chat.HandleMessages),
	)

	// Authentication
	http.HandleFunc(
		"/api/auth/login",
		auth.Login,
	)

	// Payments - creation is JWT protected and limited to the logged-in team.
	http.HandleFunc(
		"/api/payments",
		auth.Middleware(auth.RequireTeamOwnership(payments.CreatePayment)),
	)

	// Verification is intentionally separate from team ownership because the
	// payment reference is validated against Paystack and our stored payment.
	http.HandleFunc(
		"/api/payments/verify",
		payments.VerifyPayment,
	)

	// Paystack authenticates webhooks using the signed webhook payload.
	http.HandleFunc(
		"/api/payments/webhook",
		payments.PaystackWebhook,
	)

	// Server port
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fmt.Println("Server running on port", port)

	err = http.ListenAndServe(":"+port, nil)
	if err != nil {
		fmt.Println("Server error:", err)
	}
}
