package admin

import (
	"net/http"
	"os"
)

func Auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		adminKey := os.Getenv("ADMIN_API_KEY")

		if adminKey == "" {
			http.Error(w, "Admin authentication is not configured", http.StatusInternalServerError)
			return
		}

		requestKey := r.Header.Get("X-Admin-Key")

		if requestKey != adminKey {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		next(w, r)
	}
}