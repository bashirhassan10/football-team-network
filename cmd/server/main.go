package main

import (
	"context"
	"fmt"
	"net/http"

	"football-team-network/internal/database"
	"football-team-network/internal/payments"
	"football-team-network/internal/states"
	"football-team-network/internal/teams"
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

	http.HandleFunc("/", homeHandler)
	http.HandleFunc("/api/states", states.GetStates)
	http.HandleFunc("/api/states/", states.GetLGAs)
	http.HandleFunc("/api/teams", teams.HandleTeams)
	http.HandleFunc("/api/teams/approve", teams.ApproveTeam)
	http.HandleFunc("/api/teams/reject", teams.RejectTeam)
	http.HandleFunc("/api/teams/submit-review", teams.SubmitForReview)
	http.HandleFunc("/api/payments", payments.CreatePayment)

	fmt.Println("Server running on http://localhost:8080")

	err = http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Println(err)
	}
}
