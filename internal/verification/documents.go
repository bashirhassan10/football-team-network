package verification

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

const MaxDocumentSize int64 = 10 * 1024 * 1024

var allowedContentTypes = map[string]string{
	"application/pdf": ".pdf",
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
}

var allowedDocumentTypes = map[string]bool{
	"REGISTRATION": true,
	"TEAM_ID":      true,
	"COACH_LETTER": true,
	"OWNER_ID":     true,
	"OTHER":        true,
}

type ValidatedDocument struct {
	TeamID           int
	DocumentType     string
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	SHA256           string
	StorageKey       string
	Data             []byte
}

func AuthenticatedTeamID(r *http.Request) (int, error) {
	value, ok := r.Context().Value("team_id").(string)
	if !ok || strings.TrimSpace(value) == "" {
		return 0, errors.New("team ID not found in token")
	}

	teamID, err := strconv.Atoi(value)
	if err != nil || teamID <= 0 {
		return 0, errors.New("invalid team ID in token")
	}
	return teamID, nil
}

func ValidateUpload(r *http.Request) (*ValidatedDocument, error) {
	teamID, err := AuthenticatedTeamID(r)
	if err != nil {
		return nil, err
	}

	// Keep a small allowance for multipart headers while enforcing the file's
	// own 10 MiB limit below.
	r.Body = http.MaxBytesReader(nil, r.Body, MaxDocumentSize+(1<<20))
	if err := r.ParseMultipartForm(MaxDocumentSize + (1 << 20)); err != nil {
		return nil, errors.New("invalid multipart upload or request too large")
	}

	documentType := strings.ToUpper(strings.TrimSpace(r.FormValue("document_type")))
	if !allowedDocumentTypes[documentType] {
		return nil, errors.New("invalid document type")
	}

	file, header, err := r.FormFile("document")
	if err != nil {
		return nil, errors.New("document file is required")
	}
	defer file.Close()

	return validateFile(teamID, documentType, file, header)
}

func validateFile(teamID int, documentType string, file multipart.File, header *multipart.FileHeader) (*ValidatedDocument, error) {
	if header.Size <= 0 || header.Size > MaxDocumentSize {
		return nil, errors.New("document must be between 1 byte and 10 MiB")
	}

	// Read one byte beyond the maximum so a dishonest multipart size cannot
	// bypass the limit.
	data, err := io.ReadAll(io.LimitReader(file, MaxDocumentSize+1))
	if err != nil {
		return nil, errors.New("failed to read document")
	}
	if int64(len(data)) == 0 || int64(len(data)) > MaxDocumentSize {
		return nil, errors.New("document must be between 1 byte and 10 MiB")
	}

	detected := http.DetectContentType(data)
	ext, ok := allowedContentTypes[detected]
	if !ok {
		return nil, errors.New("only PDF, JPEG, and PNG documents are allowed")
	}

	originalName := filepath.Base(strings.TrimSpace(header.Filename))
	if originalName == "." || originalName == "" {
		return nil, errors.New("invalid filename")
	}

	// Extension is not trusted for MIME detection, but requiring consistency
	// prevents misleading names such as executable.exe containing image bytes.
	originalExt := strings.ToLower(filepath.Ext(originalName))
	if detected == "image/jpeg" {
		if originalExt != ".jpg" && originalExt != ".jpeg" {
			return nil, errors.New("filename extension does not match document content")
		}
	} else if originalExt != ext {
		return nil, errors.New("filename extension does not match document content")
	}

	randomBytes := make([]byte, 24)
	if _, err := rand.Read(randomBytes); err != nil {
		return nil, errors.New("failed to generate secure storage key")
	}
	storageKey := fmt.Sprintf("verification/%d/%s%s", teamID, hex.EncodeToString(randomBytes), ext)

	hash := sha256.Sum256(data)
	return &ValidatedDocument{
		TeamID:           teamID,
		DocumentType:     documentType,
		OriginalFilename: originalName,
		ContentType:      detected,
		SizeBytes:        int64(len(data)),
		SHA256:           hex.EncodeToString(hash[:]),
		StorageKey:       storageKey,
		Data:             data,
	}, nil
}
