package main

import (
	"context"
	"fmt"
	"football-team-network/internal/admin"
	"football-team-network/internal/database"
	"football-team-network/internal/matches"
	"football-team-network/internal/payments"
	"football-team-network/internal/states"
	"football-team-network/internal/teams"
	"net/http"
	"time"
)

func homeHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "Football Team Network API is running!")
}

func main() {
	conn, err := database.Connect()
	if err != nil {
		fmt.Println("Database connection failed:", err)
		return
	}
	defer conn.Close(context.Background())

	fmt.Println("Database connected successfully!")

	// Check expired teams when server starts
	err = teams.ExpireVerifiedTeams()
	if err != nil {
		fmt.Println("Failed to expire verified teams:", err)
		return
	}
	err = matches.ExpirePendingMatches()
    if err != nil {
	   fmt.Println("Failed to expire pending matches:", err)
	   return
    }

	// Check expired teams every 1 hour
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			err := teams.ExpireVerifiedTeams()
			if err != nil {
				fmt.Println("Failed to expire verified teams:", err)
			}
		}
	}()

	// Home
	http.HandleFunc("/", homeHandler)

	// States and LGAs
	http.HandleFunc("/api/states", states.GetStates)
	http.HandleFunc("/api/states/", states.GetLGAs)

	// Teams
	http.HandleFunc("/api/teams", teams.HandleTeams)
	http.HandleFunc("/api/teams/approve", admin.Auth(teams.ApproveTeam))
	http.HandleFunc("/api/teams/reject", admin.Auth(teams.RejectTeam))
	http.HandleFunc("/api/teams/submit-review", teams.SubmitForReview)

	// Matches
	http.HandleFunc("/api/matches", matches.CreateMatchRequest)
	http.HandleFunc("/api/matches/accept", matches.AcceptMatchRequest)
	http.HandleFunc("/api/matches/decline", matches.DeclineMatchRequest)
	http.HandleFunc("/api/matches/cancel", matches.CancelMatchRequest)
	http.HandleFunc("/api/matches/complete", matches.CompleteMatchRequest)
	http.HandleFunc("/api/matches/team", matches.GetTeamMatches)

	// Payments
	// Payments
	http.HandleFunc("/api/payments", payments.CreatePayment)
	http.HandleFunc("/api/payments/verify", payments.VerifyPayment)
	http.HandleFunc("/api/payments/webhook", payments.PaystackWebhook)

	fmt.Println("Server running on http://localhost:8080")

	err = http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Println(err)
	}
}
