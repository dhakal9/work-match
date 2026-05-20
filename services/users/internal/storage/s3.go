// Package storage provides object storage operations for the users service.
package storage

import (
	"context"
	"fmt"
	"io"
	"path"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	maxFileSize    = 10 << 20 // 10 MB
	presignExpiry  = 15 * time.Minute
)

// AllowedMimeTypes lists accepted document MIME types.
var AllowedMimeTypes = map[string]string{
	"application/pdf":                                                  "pdf",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": "docx",
	"application/msword": "doc",
}

// S3StorageService handles file uploads and deletions using an S3-compatible backend.
type S3StorageService struct {
	client    *s3.Client
	bucket    string
	publicURL string
	logger    *zap.Logger
}

func NewS3StorageService(client *s3.Client, bucket, publicURL string, logger *zap.Logger) *S3StorageService {
	return &S3StorageService{
		client:    client,
		bucket:    bucket,
		publicURL: publicURL,
		logger:    logger,
	}
}

// UploadInput contains metadata for an upload operation.
type UploadInput struct {
	Body        io.Reader
	ContentType string
	Filename    string
	UserID      string
	DocType     string
}

// UploadResult contains the resulting storage key and public URL.
type UploadResult struct {
	R2Key     string
	PublicURL string
	SizeBytes int64
}

// Upload streams a file to the object store and returns its storage key.
// Files are namespaced by userID to enforce access isolation.
func (s *S3StorageService) Upload(ctx context.Context, input UploadInput) (*UploadResult, error) {
	ext, ok := AllowedMimeTypes[input.ContentType]
	if !ok {
		return nil, fmt.Errorf("unsupported MIME type: %s", input.ContentType)
	}

	// Build the storage key: documents/{userID}/{docType}/{uuid}.{ext}
	key := path.Join("documents", input.UserID, input.DocType,
		uuid.New().String()+"."+ext)

	// Buffer the body to get size (S3 requires content-length for non-multipart)
	body, size, err := bufferWithSizeLimit(input.Body, maxFileSize)
	if err != nil {
		if err == errFileTooLarge {
			return nil, fmt.Errorf("file exceeds maximum size of %d MB", maxFileSize>>20)
		}
		return nil, fmt.Errorf("read upload body: %w", err)
	}

	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          body,
		ContentType:   aws.String(input.ContentType),
		ContentLength: aws.Int64(size),
		Metadata: map[string]string{
			"user-id":   input.UserID,
			"doc-type":  input.DocType,
			"filename":  input.Filename,
			"uploaded":  time.Now().UTC().Format(time.RFC3339),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("s3 put object: %w", err)
	}

	publicURL := s.publicURL + "/" + key

	s.logger.Info("File uploaded",
		zap.String("key", key),
		zap.Int64("bytes", size),
		zap.String("user_id", input.UserID),
	)

	return &UploadResult{
		R2Key:     key,
		PublicURL: publicURL,
		SizeBytes: size,
	}, nil
}

// Delete removes a file from the object store by its key.
func (s *S3StorageService) Delete(ctx context.Context, r2Key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(r2Key),
	})
	if err != nil {
		return fmt.Errorf("s3 delete object %s: %w", r2Key, err)
	}
	s.logger.Info("File deleted", zap.String("key", r2Key))
	return nil
}

// PublicURLFor returns the public URL for an already-stored key.
func (s *S3StorageService) PublicURLFor(r2Key string) string {
	if r2Key == "" {
		return ""
	}
	return s.publicURL + "/" + r2Key
}

// ─── helpers ──────────────────────────────────────────────────────

var errFileTooLarge = fmt.Errorf("file too large")

func bufferWithSizeLimit(r io.Reader, maxBytes int64) (io.Reader, int64, error) {
	buf := make([]byte, 0, 512*1024) // start with 512KB
	total := int64(0)
	chunk := make([]byte, 32*1024)
	for {
		n, err := r.Read(chunk)
		if n > 0 {
			total += int64(n)
			if total > maxBytes {
				return nil, 0, errFileTooLarge
			}
			buf = append(buf, chunk[:n]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, err
		}
	}
	return newBytesReader(buf), total, nil
}

type bytesReader struct {
	data []byte
	pos  int
}

func newBytesReader(data []byte) *bytesReader { return &bytesReader{data: data} }
func (b *bytesReader) Read(p []byte) (int, error) {
	if b.pos >= len(b.data) {
		return 0, io.EOF
	}
	n := copy(p, b.data[b.pos:])
	b.pos += n
	return n, nil
}
