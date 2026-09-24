package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"football-team-network/internal/database"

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

// SetPassword sets a hashed password for a team.
func SetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(
			w,
			"Method not allowed",
			http.StatusMethodNotAllowed,
		)
		return
	}

	var request struct {
		TeamID   int    `json:"team_id"`
		Password string `json:"password"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(
			w,
			"Invalid request body",
			http.StatusBadRequest,
		)
		return
	}

	if request.TeamID <= 0 || request.Password == "" {
		http.Error(
			w,
			"Team ID and password are required",
			http.StatusBadRequest,
		)
		return
	}

	if len(request.Password) < 8 {
		http.Error(
			w,
			"Password must be at least 8 characters",
			http.StatusBadRequest,
		)
		return
	}

	hashedPassword, err := HashPassword(request.Password)
	if err != nil {
		http.Error(
			w,
			"Failed to secure password",
			http.StatusInternalServerError,
		)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	result, err := conn.Exec(
		context.Background(),
		`UPDATE teams
		SET password_hash = $1
		WHERE id = $2`,
		hashedPassword,
		request.TeamID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to set password",
			http.StatusInternalServerError,
		)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Team not found",
			http.StatusNotFound,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Password set successfully",
	})
}

// Login checks email and password and returns a JWT token.
func Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(
			w,
			"Method not allowed",
			http.StatusMethodNotAllowed,
		)
		return
	}

	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(
			w,
			"Invalid request body",
			http.StatusBadRequest,
		)
		return
	}

	if request.Email == "" || request.Password == "" {
		http.Error(
			w,
			"Email and password are required",
			http.StatusBadRequest,
		)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	var teamID int
	var teamName string
	var passwordHash string

	err = conn.QueryRow(
		context.Background(),
		`SELECT id, team_name, password_hash
		FROM teams
		WHERE email = $1`,
		request.Email,
	).Scan(
		&teamID,
		&teamName,
		&passwordHash,
	)

	if err != nil {
		http.Error(
			w,
			"Invalid email or password",
			http.StatusUnauthorized,
		)
		return
	}

	if !CheckPassword(request.Password, passwordHash) {
		http.Error(
			w,
			"Invalid email or password",
			http.StatusUnauthorized,
		)
		return
	}

	token, err := GenerateToken(teamID)
	if err != nil {
		http.Error(
			w,
			"Failed to generate token",
			http.StatusInternalServerError,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":   "Login successful",
		"team_id":   teamID,
		"team_name": teamName,
		"token":     token,
	})
}

// Middleware protects routes using JWT authentication.
func Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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

		ctx := context.WithValue(
			r.Context(),
			"team_id",
			strconv.Itoa(teamID),
		)

		next(w, r.WithContext(ctx))
	}
}