package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"football-team-network/internal/admin"
	"football-team-network/internal/auth"
 "football-team-network/internal/accountsecurity"
	"football-team-network/internal/chat"
	"football-team-network/internal/config"
	"football-team-network/internal/database"
	"football-team-network/internal/deletion"
	"football-team-network/internal/matches"
	"football-team-network/internal/payments"
	"football-team-network/internal/states"
 "football-team-network/internal/safety"
 "football-team-network/internal/readiness"
	"football-team-network/internal/teams"
	"football-team-network/internal/verification"
)

func homeHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "Football Team Network API is running!")
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		fmt.Fprintln(w, `{"status":"ok"}`)
	}
}

func readyHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, `{"status":"not_ready"}`, http.StatusServiceUnavailable)
		return
	}
	defer conn.Close(context.Background())

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := conn.Ping(ctx); err != nil {
		http.Error(w, `{"status":"not_ready"}`, http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		fmt.Fprintln(w, `{"status":"ready"}`)
	}
}

func main() {
	if err := config.Validate(); err != nil {
		fmt.Println("Configuration error:", err)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		fmt.Println("Database connection failed:", err)
		return
	}
	defer conn.Close(context.Background())

	fmt.Println("Database connected successfully!")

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

	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			err := teams.ExpireVerifiedTeams()
			if err != nil {
				fmt.Println("Failed to expire verified teams:", err)
			}

			err = matches.ExpirePendingMatches()
			if err != nil {
				fmt.Println("Failed to expire pending matches:", err)
			}
		}
	}()

	http.HandleFunc("/", homeHandler)
	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/ready", readyHandler)

	http.HandleFunc("/api/account-deletion/requests", deletion.Submit)
	http.HandleFunc("/api/account-deletion/my-requests", auth.Middleware(deletion.MyRequests))
 http.HandleFunc("/api/account-deletion/cancel", auth.Middleware(deletion.Cancel))
 http.HandleFunc("/api/account-deletion/verify-ownership", auth.Middleware(deletion.VerifyOwnership))
	http.HandleFunc("/api/admin/account-deletion/requests", admin.Auth(deletion.List))
	http.HandleFunc("/api/admin/account-deletion/requests/update", admin.Auth(deletion.Update))
	http.HandleFunc("/api/admin/account-deletion/impact", admin.Auth(deletion.Impact))
	http.HandleFunc("/api/admin/account-deletion/approve", admin.Auth(deletion.Approve))
	http.HandleFunc("/api/admin/account-deletion/prepare-deactivation", admin.Auth(deletion.PrepareDeactivation))
	http.HandleFunc("/api/admin/account-deletion/execute", admin.Auth(deletion.ExecuteDeletion))

	http.HandleFunc("/api/admin/release-readiness", admin.Auth(readiness.Snapshot))
 http.HandleFunc("/api/payments/capabilities", auth.Middleware(payments.CheckoutCapabilities))
 http.HandleFunc("/api/community/terms", auth.Middleware(safety.Policy))
 http.HandleFunc("/api/community/blocks", auth.Middleware(safety.Blocks))
 http.HandleFunc("/api/community/reports", auth.Middleware(safety.Reports))
 http.HandleFunc("/api/admin/community/reports", admin.Auth(safety.AdminReports))
 http.HandleFunc("/api/admin/community/action", admin.Auth(safety.AdminAction))
 http.HandleFunc("/api/states", states.GetStates)
	http.HandleFunc("/api/states/", states.GetLGAs)

	http.HandleFunc("/api/teams", teams.HandleTeams)
	http.HandleFunc("/api/teams/", auth.Middleware(teams.GetPublicTeamProfile))

	http.HandleFunc("/api/squad", auth.Middleware(safety.RequirePolicy(teams.Squad)))
	http.HandleFunc("/api/squad/", auth.Middleware(safety.RequirePolicy(teams.SquadByID)))
	http.HandleFunc("/api/team/settings", auth.Middleware(safety.RequirePolicy(teams.AccountSettings)))
	http.HandleFunc("/api/team/football-category", auth.Middleware(safety.RequirePolicy(teams.FootballCategory)))
	http.HandleFunc("/api/team/logo", auth.Middleware(safety.RequirePolicy(teams.TeamLogo)))
	http.HandleFunc("/api/teams/logo", teams.PublicTeamLogo)

	http.HandleFunc(
		"/api/admin/teams/pending-review",
		admin.Auth(teams.ListPendingReviewTeams),
	)

	http.HandleFunc("/api/admin/teams/registration-classification", admin.Auth(teams.ClassifyRegistration))

	http.HandleFunc(
		"/api/teams/approve",
		admin.Auth(teams.ApproveTeam),
	)

	http.HandleFunc(
		"/api/teams/reject",
		admin.Auth(teams.RejectTeam),
	)

	http.HandleFunc(
		"/api/teams/submit-review",
		auth.Middleware(auth.RequireTeamOwnership(teams.SubmitForReviewWithPayment)),
	)

	http.HandleFunc(
		"/api/verification/documents",
		auth.Middleware(safety.RequirePolicy(verification.UploadDocument)),
	)

	http.HandleFunc(
		"/api/verification/status",
		auth.Middleware(verification.GetTeamVerificationStatus),
	)

	http.HandleFunc(
		"/api/admin/verification/documents",
		admin.Auth(verification.ListDocuments),
	)

	http.HandleFunc(
		"/api/admin/verification/documents/view",
		admin.Auth(verification.ViewDocument),
	)

	http.HandleFunc(
		"/api/admin/verification/documents/approve",
		admin.Auth(verification.ApproveDocument),
	)

	http.HandleFunc(
		"/api/admin/verification/documents/reject",
		admin.Auth(verification.RejectDocument),
	)

	http.HandleFunc(
		"/api/matches",
		auth.Middleware(safety.RequirePolicy(safety.GuardInteraction(matches.CreateMatchRequest, true))),
	)

	http.HandleFunc(
		"/api/matches/accept",
		auth.Middleware(safety.RequirePolicy(safety.GuardInteraction(matches.AcceptMatchRequest, false))),
	)

	http.HandleFunc(
		"/api/matches/decline",
		auth.Middleware(matches.DeclineMatchRequest),
	)

	http.HandleFunc(
		"/api/matches/cancel",
		auth.Middleware(matches.CancelMatchRequest),
	)

	http.HandleFunc("/api/matches/result", auth.Middleware(safety.RequirePolicy(matches.SubmitMatchResult)))
	http.HandleFunc(
		"/api/matches/complete",
		auth.Middleware(matches.CompleteMatchForTeam),
	)

	http.HandleFunc("/api/matches/fixtures", auth.Middleware(matches.AcceptedFixtures))

	http.HandleFunc(
		"/api/matches/team",
		auth.Middleware(matches.GetTeamMatches),
	)

	http.HandleFunc(
		"/api/chat/messages",
		auth.Middleware(safety.RequirePolicy(safety.GuardInteraction(chat.HandleMessages, false))),
	)

	http.HandleFunc(
		"/api/auth/login",
		auth.Login,
	)

	http.HandleFunc("/api/auth/me",auth.Middleware(accountsecurity.Me))
 http.HandleFunc("/api/auth/sessions",auth.Middleware(accountsecurity.Sessions))
 http.HandleFunc("/api/auth/sessions/revoke",auth.Middleware(accountsecurity.Revoke))
 http.HandleFunc("/api/auth/sessions/revoke-all",auth.Middleware(accountsecurity.RevokeAll))
 http.HandleFunc("/api/auth/logout",auth.Middleware(accountsecurity.Logout))
 http.HandleFunc("/api/account/export",auth.Middleware(accountsecurity.Export))
 http.HandleFunc("/api/auth/forgot-password", auth.ForgotPassword)
	http.HandleFunc("/api/auth/reset-password", auth.ResetPassword)
	http.HandleFunc("/api/auth/request-email-change", auth.Middleware(auth.RequestEmailChange))
	http.HandleFunc("/api/auth/confirm-email-change", auth.ConfirmEmailChange)

	http.HandleFunc(
		"/api/payments",
		auth.Middleware(auth.RequireTeamOwnership(payments.CreatePayment)),
	)

	http.HandleFunc("/api/payments/status", auth.Middleware(payments.GetPaymentStatus))

	http.HandleFunc(
		"/api/payments/verify",
		auth.Middleware(payments.VerifyPayment),
	)

	http.HandleFunc(
		"/api/payments/webhook",
		payments.PaystackWebhook,
	)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fmt.Println("Server running on port", port)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           http.DefaultServeMux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	err = server.ListenAndServe()
	if err != nil {
		fmt.Println("Server error:", err)
	}
}




