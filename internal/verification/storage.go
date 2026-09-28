package verification

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// StorePrivate writes a validated document outside the public web tree.
// VERIFICATION_STORAGE_DIR must point to a persistent private volume in production.
func StorePrivate(document *ValidatedDocument) (string, error) {
	root := strings.TrimSpace(os.Getenv("VERIFICATION_STORAGE_DIR"))
	if root == "" {
		return "", errors.New("VERIFICATION_STORAGE_DIR is not configured")
	}

	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return "", errors.New("invalid verification storage directory")
	}

	relativeKey := filepath.FromSlash(document.StorageKey)
	destination := filepath.Join(cleanRoot, relativeKey)
	cleanDestination, err := filepath.Abs(destination)
	if err != nil {
		return "", errors.New("invalid verification storage path")
	}

	prefix := cleanRoot + string(os.PathSeparator)
	if !strings.HasPrefix(cleanDestination, prefix) {
		return "", errors.New("invalid verification storage key")
	}

	if err := os.MkdirAll(filepath.Dir(cleanDestination), 0700); err != nil {
		return "", errors.New("failed to prepare private document storage")
	}

	file, err := os.OpenFile(cleanDestination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", errors.New("failed to store verification document")
	}

	if _, err := file.Write(document.Data); err != nil {
		file.Close()
		_ = os.Remove(cleanDestination)
		return "", errors.New("failed to store verification document")
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(cleanDestination)
		return "", errors.New("failed to finalize verification document")
	}

	return cleanDestination, nil
}

func RemovePrivate(path string) {
	if strings.TrimSpace(path) != "" {
		_ = os.Remove(path)
	}
}
