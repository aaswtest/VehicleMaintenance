package attachments

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
)

// ObjectStore issues presigned URLs against S3 (or minio in development).
//
// The API never proxies file bytes: the browser PUTs straight to object storage
// and GETs straight back. That keeps a 12 MB phone photo off the API's memory
// and off its request timeout, and it is the same shape Phase 3's receipt
// pipeline needs.
type ObjectStore struct {
	client  *s3.Client
	presign *s3.PresignClient
	bucket  string
	enabled bool
}

const (
	uploadURLTTL   = 15 * time.Minute
	downloadURLTTL = 30 * time.Minute
)

func NewObjectStore(ctx context.Context, cfg config.S3) (*ObjectStore, error) {
	if cfg.Bucket == "" || cfg.AccessKey == "" {
		// Development without minio running: the module loads but every route
		// reports that storage is unconfigured rather than panicking at startup.
		return &ObjectStore{enabled: false}, nil
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		// minio serves buckets as path segments, not subdomains.
		o.UsePathStyle = cfg.UsePathStyle
	})

	return &ObjectStore{
		client:  client,
		presign: s3.NewPresignClient(client),
		bucket:  cfg.Bucket,
		enabled: true,
	}, nil
}

func (s *ObjectStore) Enabled() bool { return s.enabled }

// PresignUpload returns a URL the client PUTs the file to directly.
func (s *ObjectStore) PresignUpload(ctx context.Context, key, contentType string, size int64) (string, time.Time, error) {
	req, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
		IfNoneMatch:   aws.String("*"),
	}, s3.WithPresignExpires(uploadURLTTL))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("presign upload: %w", err)
	}
	// Fail closed if an SDK change drops the size or conditional write.
	u, err := url.Parse(req.URL)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("invalid upload URL")
	}
	signed := ";" + u.Query().Get("X-Amz-SignedHeaders") + ";"
	for _, name := range []string{"content-length", "if-none-match", "content-type"} {
		if !strings.Contains(signed, ";"+name+";") {
			return "", time.Time{}, fmt.Errorf("missing signed upload header %s", name)
		}
	}
	return req.URL, time.Now().Add(uploadURLTTL), nil
}

// PresignDownload returns a short-lived read URL. Receipts carry PII (§13), so
// these expire quickly and are never cached by the client.
func (s *ObjectStore) PresignDownload(ctx context.Context, key string) (string, time.Time, error) {
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(downloadURLTTL))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("presign download: %w", err)
	}
	return req.URL, time.Now().Add(downloadURLTTL), nil
}

// HeadObject reports the stored size, used to confirm an upload actually landed.
func (s *ObjectStore) HeadObject(ctx context.Context, key string) (int64, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return 0, fmt.Errorf("head object: %w", err)
	}
	if out.ContentLength == nil {
		return 0, nil
	}
	return *out.ContentLength, nil
}

// DeleteObject removes the stored file. Called only after the row is tombstoned,
// so a failure here leaves an orphan rather than a broken reference.
func (s *ObjectStore) DeleteObject(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}
