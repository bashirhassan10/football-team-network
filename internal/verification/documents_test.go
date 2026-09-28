package verification

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func multipartRequest(t *testing.T, filename, documentType string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if documentType != "" {
		if err := writer.WriteField("document_type", documentType); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("document", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", "/api/verification/documents", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req.WithContext(context.WithValue(req.Context(), "team_id", "42"))
}

func TestValidateUploadAcceptsPNGAndUsesAuthenticatedTeam(t *testing.T) {
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0}, 600)...)
	req := multipartRequest(t, "badge.png", "TEAM_ID", png)
	doc, err := ValidateUpload(req)
	if err != nil {
		t.Fatalf("expected valid upload, got %v", err)
	}
	if doc.TeamID != 42 {
		t.Fatalf("expected authenticated team 42, got %d", doc.TeamID)
	}
	if doc.ContentType != "image/png" || !strings.HasPrefix(doc.StorageKey, "verification/42/") {
		t.Fatalf("unexpected validated document: %#v", doc)
	}
	if len(doc.SHA256) != 64 {
		t.Fatalf("expected SHA-256 hex digest")
	}
}

func TestValidateUploadRejectsDisguisedExecutable(t *testing.T) {
	req := multipartRequest(t, "proof.pdf", "REGISTRATION", []byte("MZ executable content"))
	if _, err := ValidateUpload(req); err == nil {
		t.Fatal("expected disguised executable to be rejected")
	}
}

func TestValidateUploadRejectsMismatchedExtension(t *testing.T) {
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0}, 600)...)
	req := multipartRequest(t, "proof.pdf", "REGISTRATION", png)
	if _, err := ValidateUpload(req); err == nil {
		t.Fatal("expected extension mismatch to be rejected")
	}
}

func TestValidateUploadRejectsInvalidDocumentType(t *testing.T) {
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0}, 600)...)
	req := multipartRequest(t, "proof.png", "PASSWORD_DUMP", png)
	if _, err := ValidateUpload(req); err == nil {
		t.Fatal("expected invalid document type to be rejected")
	}
}

func TestAuthenticatedTeamIDRejectsMissingContext(t *testing.T) {
	req := httptest.NewRequest("POST", "/", nil)
	if _, err := AuthenticatedTeamID(req); err == nil {
		t.Fatal("expected missing authenticated team to fail")
	}
}
