package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

const defaultRegion = "ru-central1"

// Config — настройки S3 из окружения (имена как в Meridian).
type Config struct {
	Endpoint  string // S3_ENDPOINT
	Region    string // S3_REGION
	Bucket    string // S3_BUCKET
	AccessKey string // S3_ACCESS_KEY
	SecretKey string // S3_SECRET_KEY
	PathStyle bool   // S3_PATH_STYLE (по умолчанию true при заданном S3_ENDPOINT, см. ParsePathStyle)
	Prefix    string // S3_PREFIX, по умолчанию "hubtender/"
}

// Enabled — заданы бакет и оба ключа; иначе S3 выключен и всё хранится в bytea.
func (c Config) Enabled() bool {
	return strings.TrimSpace(c.Bucket) != "" && strings.TrimSpace(c.AccessKey) != "" && strings.TrimSpace(c.SecretKey) != ""
}

// ParsePathStyle разбирает S3_PATH_STYLE. Пусто → как у boto3 в Meridian: при заданном
// кастомном эндпоинте адресация path-style (bucket в пути), иначе virtual-hosted.
func ParsePathStyle(raw, endpoint string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return strings.TrimSpace(endpoint) != ""
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return strings.TrimSpace(endpoint) != ""
	}
	return v
}

// NewFromConfig возвращает nil, nil при выключенном S3, иначе готовое хранилище.
func NewFromConfig(ctx context.Context, c Config) (*Storage, error) {
	if !c.Enabled() {
		return nil, nil
	}
	st, err := NewS3Store(ctx, c)
	if err != nil {
		return nil, err
	}
	return New(st, c.Prefix), nil
}

// S3Store — FileStore на aws-sdk-go-v2.
type S3Store struct {
	client *s3.Client
	bucket string
}

// NewS3Store создаёт клиента; сетевых вызовов не делает.
func NewS3Store(ctx context.Context, c Config) (*S3Store, error) {
	region := strings.TrimSpace(c.Region)
	if region == "" {
		region = defaultRegion
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, "")),
		// S3-совместимые хранилища не всегда понимают CRC-чексуммы новых версий SDK.
		awsconfig.WithRequestChecksumCalculation(aws.RequestChecksumCalculationWhenRequired),
		awsconfig.WithResponseChecksumValidation(aws.ResponseChecksumValidationWhenRequired),
	)
	if err != nil {
		return nil, fmt.Errorf("storage: s3 config: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if ep := strings.TrimSpace(c.Endpoint); ep != "" {
			o.BaseEndpoint = aws.String(ep)
		}
		o.UsePathStyle = c.PathStyle
	})
	return &S3Store{client: client, bucket: c.Bucket}, nil
}

func isNotFound(err error) bool {
	var ae smithy.APIError
	if errors.As(err, &ae) {
		switch ae.ErrorCode() {
		case "NoSuchKey", "NotFound", "404":
			return true
		}
	}
	return false
}

// Put implements FileStore.
func (s *S3Store) Put(ctx context.Context, key, contentType string, r io.Reader, size int64) error {
	in := &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          r,
		ContentLength: aws.Int64(size),
	}
	if contentType != "" {
		in.ContentType = aws.String(contentType)
	}
	if _, err := s.client.PutObject(ctx, in); err != nil {
		return fmt.Errorf("%w: put: %v", ErrUnavailable, err)
	}
	return nil
}

// Get implements FileStore.
func (s *S3Store) Get(ctx context.Context, key string) (io.ReadCloser, int64, string, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		if isNotFound(err) {
			return nil, 0, "", ErrNotFound
		}
		return nil, 0, "", fmt.Errorf("%w: get: %v", ErrUnavailable, err)
	}
	return out.Body, aws.ToInt64(out.ContentLength), aws.ToString(out.ContentType), nil
}

// Delete implements FileStore (S3 сам идемпотентен; NotFound — успех).
func (s *S3Store) Delete(ctx context.Context, key string) error {
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}); err != nil {
		if isNotFound(err) {
			return nil
		}
		return fmt.Errorf("%w: delete: %v", ErrUnavailable, err)
	}
	return nil
}

// Ping implements FileStore (HeadBucket).
func (s *S3Store) Ping(ctx context.Context) error {
	if _, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)}); err != nil {
		return fmt.Errorf("%w: head bucket: %v", ErrUnavailable, err)
	}
	return nil
}

// EnsureBucket создаёт бакет, если его нет (для локальных стендов и тестов на MinIO).
func (s *S3Store) EnsureBucket(ctx context.Context) error {
	if _, err := s.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(s.bucket)}); err != nil {
		var ae smithy.APIError
		if errors.As(err, &ae) && (ae.ErrorCode() == "BucketAlreadyOwnedByYou" || ae.ErrorCode() == "BucketAlreadyExists") {
			return nil
		}
		return fmt.Errorf("storage: create bucket: %w", err)
	}
	return nil
}
