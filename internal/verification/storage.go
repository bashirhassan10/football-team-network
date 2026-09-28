package verification

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// DocumentStorage hides the physical storage implementation from HTTP handlers.
// Production can use private object storage while local development can use disk.
type DocumentStorage interface {
	Put(ctx context.Context, document *ValidatedDocument) error
	Delete(ctx context.Context, storageKey string) error
}

type LocalStorage struct {
	Root string
}

func NewStorageFromEnv() (DocumentStorage, error) {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("VERIFICATION_STORAGE_PROVIDER")))
	if provider == "" {
		provider = "local"
	}

	switch provider {
	case "local":
		root := strings.TrimSpace(os.Getenv("VERIFICATION_STORAGE_DIR"))
		if root == "" {
			return nil, errors.New("VERIFICATION_STORAGE_DIR is not configured")
		}
		return &LocalStorage{Root: root}, nil
	default:
		return nil, errors.New("unsupported verification storage provider")
	}
}

func (s *LocalStorage) safePath(storageKey string) (string, error) {
	if s == nil || strings.TrimSpace(s.Root) == "" {
		return "", errors.New("verification storage root is not configured")
	}
	cleanRoot, err := filepath.Abs(s.Root)
	if err != nil {
		return "", errors.New("invalid verification storage directory")
	}
	cleanDestination, err := filepath.Abs(filepath.Join(cleanRoot, filepath.FromSlash(storageKey)))
	if err != nil {
		return "", errors.New("invalid verification storage path")
	}
	if !strings.HasPrefix(cleanDestination, cleanRoot+string(os.PathSeparator)) {
		return "", errors.New("invalid verification storage key")
	}
	return cleanDestination, nil
}

func (s *LocalStorage) Put(ctx context.Context, document *ValidatedDocument) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	destination, err := s.safePath(document.StorageKey)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return errors.New("failed to prepare private document storage")
	}
	file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("failed to store verification document")
	}
	if _, err := file.Write(document.Data); err != nil {
		file.Close()
		_ = os.Remove(destination)
		return errors.New("failed to store verification document")
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(destination)
		return errors.New("failed to finalize verification document")
	}
	return nil
}

func (s *LocalStorage) Delete(ctx context.Context, storageKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := s.safePath(storageKey)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
