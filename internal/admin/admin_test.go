package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthRejectsMissingAdminKey(t *testing.T) {
	t.Setenv("ADMIN_API_KEY", "test-admin-key")

	called := false
	handler := Auth(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/admin/verification/documents", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if called {
		t.Fatal("protected handler must not run for an unauthorized request")
	}
}

func TestAuthRejectsWrongAdminKey(t *testing.T) {
	t.Setenv("ADMIN_API_KEY", "test-admin-key")

	handler := Auth(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("protected handler must not run for a wrong admin key")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/admin/verification/documents", nil)
	req.Header.Set("X-Admin-Key", "wrong-key")
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestAuthAllowsCorrectAdminKey(t *testing.T) {
	t.Setenv("ADMIN_API_KEY", "test-admin-key")

	called := false
	handler := Auth(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/admin/verification/documents", nil)
	req.Header.Set("X-Admin-Key", "test-admin-key")
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if !called {
		t.Fatal("expected protected handler to run")
	}
}

func TestAuthFailsClosedWhenNotConfigured(t *testing.T) {
	t.Setenv("ADMIN_API_KEY", "")

	handler := Auth(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("protected handler must not run without server admin configuration")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/admin/verification/documents", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}
