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


func TestListDocumentsRejectsNonGETBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/admin/verification/documents", nil)
	rec := httptest.NewRecorder()

	ListDocuments(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestApproveDocumentRejectsNonPOSTBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/admin/verification/documents/approve", nil)
	rec := httptest.NewRecorder()

	ApproveDocument(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestApproveDocumentValidatesRequestBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/admin/verification/documents/approve", strings.NewReader(`{"document_id":0,"reviewed_by":""}`))
	rec := httptest.NewRecorder()

	ApproveDocument(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestRejectDocumentRequiresRejectionReasonBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/admin/verification/documents/reject", strings.NewReader(`{"document_id":1,"reviewed_by":"admin","rejection_reason":"   "}`))
	rec := httptest.NewRecorder()

	RejectDocument(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestRejectDocumentRejectsNonPOSTBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/admin/verification/documents/reject", nil)
	rec := httptest.NewRecorder()

	RejectDocument(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}


func TestViewDocumentRejectsInvalidDocumentIDBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/admin/verification/documents/view?document_id=abc", nil)
	rec := httptest.NewRecorder()

	ViewDocument(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestViewDocumentRejectsMissingDocumentIDBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/admin/verification/documents/view", nil)
	rec := httptest.NewRecorder()

	ViewDocument(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestViewDocumentRejectsUnsupportedMethodBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/admin/verification/documents/view?document_id=1", nil)
	rec := httptest.NewRecorder()

	ViewDocument(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}


func TestGetTeamVerificationStatusRejectsNonGETBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/verification/status", nil)
	rec := httptest.NewRecorder()

	GetTeamVerificationStatus(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestGetTeamVerificationStatusRequiresAuthenticatedTeamBeforeDatabaseAccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/verification/status", nil)
	rec := httptest.NewRecorder()

	GetTeamVerificationStatus(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}


func TestUploadDocumentRejectsNonPOSTBeforeValidation(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/verification/documents", nil)
	rec := httptest.NewRecorder()

	UploadDocument(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestUploadDocumentRequiresAuthenticatedTeamBeforeStorageOrDatabase(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/verification/documents", strings.NewReader(""))
	rec := httptest.NewRecorder()

	UploadDocument(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestValidateUploadAcceptsCoachAppointmentLetter(t *testing.T) {
 png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0}, 600)...)
 req := multipartRequest(t, "coach-appointment.png", "COACH_LETTER", png)
 doc, err := ValidateUpload(req)
 if err != nil { t.Fatalf("expected coach appointment letter to be accepted, got %v", err) }
 if doc.DocumentType != "COACH_LETTER" { t.Fatalf("unexpected document type: %s", doc.DocumentType) }
}
