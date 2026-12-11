package verification

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// DocumentStorage hides the physical storage implementation from HTTP handlers.
type DocumentStorage interface {
	Put(ctx context.Context, document *ValidatedDocument) error
	Delete(ctx context.Context, storageKey string) error
	Get(ctx context.Context, storageKey string) ([]byte, error)
}

type LocalStorage struct {
	Root string
}

type s3API interface {
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

type SupabaseStorage struct {
	client s3API
	bucket string
}

func requiredEnv(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return "", fmt.Errorf("%s is not configured", name)
	}
	return value, nil
}

func NewSupabaseStorageFromEnv() (*SupabaseStorage, error) {
	endpoint, err := requiredEnv("SUPABASE_S3_ENDPOINT")
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return nil, errors.New("SUPABASE_S3_ENDPOINT must be a valid HTTPS URL")
	}
	region, err := requiredEnv("SUPABASE_S3_REGION")
	if err != nil {
		return nil, err
	}
	accessKey, err := requiredEnv("SUPABASE_S3_ACCESS_KEY_ID")
	if err != nil {
		return nil, err
	}
	secretKey, err := requiredEnv("SUPABASE_S3_SECRET_ACCESS_KEY")
	if err != nil {
		return nil, err
	}
	bucket, err := requiredEnv("SUPABASE_STORAGE_BUCKET")
	if err != nil {
		return nil, err
	}

	client := s3.New(s3.Options{
		Region:       region,
		BaseEndpoint: aws.String(strings.TrimRight(endpoint, "/")),
		Credentials:  aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		UsePathStyle: true,
	})

	return &SupabaseStorage{client: client, bucket: bucket}, nil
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
	case "supabase":
		return NewSupabaseStorageFromEnv()
	default:
		return nil, errors.New("unsupported verification storage provider")
	}
}

func (s *SupabaseStorage) Put(ctx context.Context, document *ValidatedDocument) error {
	if s == nil || s.client == nil || strings.TrimSpace(s.bucket) == "" {
		return errors.New("supabase storage is not configured")
	}
	if document == nil || strings.TrimSpace(document.StorageKey) == "" {
		return errors.New("invalid verification document")
	}

	contentType := strings.TrimSpace(document.ContentType)
	if contentType == "" {
		contentType = http.DetectContentType(document.Data)
	}

	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(document.StorageKey),
		Body:        bytes.NewReader(document.Data),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		var apiError interface{ ErrorCode() string }
		var responseError interface{ HTTPStatusCode() int }
		var requestError interface{ ServiceRequestID() string }

		code := ""
		if errors.As(err, &apiError) {
			code = apiError.ErrorCode()
		}
		status := 0
		if errors.As(err, &responseError) {
			status = responseError.HTTPStatusCode()
		}
		requestID := ""
		if errors.As(err, &requestError) {
			requestID = requestError.ServiceRequestID()
		}
		log.Printf("verification S3 PutObject failed: status=%d code=%q request_id=%q error_type=%T canceled=%t deadline_exceeded=%t",
			status, code, requestID, err, errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded))
		return errors.New("failed to store verification document")
	}
	return nil
}

func (s *SupabaseStorage) Get(ctx context.Context, storageKey string) ([]byte, error) {
	if s == nil || s.client == nil || strings.TrimSpace(s.bucket) == "" {
		return nil, errors.New("supabase storage is not configured")
	}
	if strings.TrimSpace(storageKey) == "" {
		return nil, errors.New("invalid verification storage key")
	}

	output, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(storageKey),
	})
	if err != nil {
		return nil, errors.New("failed to retrieve verification document")
	}
	defer output.Body.Close()

	data, err := io.ReadAll(io.LimitReader(output.Body, 10485761))
	if err != nil {
		return nil, errors.New("failed to read verification document")
	}
	if len(data) > 10485760 {
		return nil, errors.New("verification document exceeds size limit")
	}
	return data, nil
}

func (s *SupabaseStorage) Delete(ctx context.Context, storageKey string) error {
	if s == nil || s.client == nil || strings.TrimSpace(s.bucket) == "" {
		return errors.New("supabase storage is not configured")
	}
	if strings.TrimSpace(storageKey) == "" {
		return errors.New("invalid verification storage key")
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(storageKey),
	})
	if err != nil {
		return errors.New("failed to delete verification document")
	}
	return nil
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

func (s *LocalStorage) Get(ctx context.Context, storageKey string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := s.safePath(storageKey)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("failed to retrieve verification document")
	}
	if len(data) > 10485760 {
		return nil, errors.New("verification document exceeds size limit")
	}
	return data, nil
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
