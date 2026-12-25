package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// DefaultHTTPTimeout bounds S3 network requests so hung providers cannot stall API workers or pools.
const DefaultHTTPTimeout = 30 * time.Second

// S3Config holds runtime configuration for S3-compatible providers (MinIO, Cloudflare R2).
type S3Config struct {
	Endpoint        string
	PresignEndpoint string
	PublicBaseURL   string
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	UsePathStyle    bool
	PresignTTL      time.Duration
	HTTPClient      *http.Client
	Clock           func() time.Time
}

// S3Storage implements ObjectStorage on top of aws-sdk-go-v2's S3 client.
type S3Storage struct {
	client        *s3.Client
	presignClient *s3.PresignClient
	bucket        string
	publicBaseURL string
	defaultTTL    time.Duration
	now           func() time.Time
}

// NewS3Storage initializes an S3Storage instance for MinIO or Cloudflare R2.
func NewS3Storage(ctx context.Context, cfg S3Config) (*S3Storage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	endpoint := strings.TrimSuffix(strings.TrimSpace(cfg.Endpoint), "/")
	if endpoint == "" {
		return nil, fmt.Errorf("%w: endpoint is required", ErrInvalidInput)
	}
	presignEndpoint := strings.TrimSuffix(strings.TrimSpace(cfg.PresignEndpoint), "/")
	if presignEndpoint == "" {
		presignEndpoint = endpoint
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, fmt.Errorf("%w: bucket is required", ErrInvalidInput)
	}
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
		return nil, fmt.Errorf("%w: access key ID and secret access key are required", ErrInvalidInput)
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "us-east-1"
	}
	ttl := cfg.PresignTTL
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	clock := cfg.Clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: DefaultHTTPTimeout}
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(region),
		awsconfig.WithHTTPClient(httpClient),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.AccessKeyID,
			cfg.SecretAccessKey,
			"",
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("storage: load s3 config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = cfg.UsePathStyle
	})

	presignBase := client
	if presignEndpoint != endpoint {
		presignBase = s3.NewFromConfig(awsCfg, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(presignEndpoint)
			o.UsePathStyle = cfg.UsePathStyle
		})
	}

	return &S3Storage{
		client:        client,
		presignClient: s3.NewPresignClient(presignBase),
		bucket:        bucket,
		publicBaseURL: strings.TrimSuffix(strings.TrimSpace(cfg.PublicBaseURL), "/"),
		defaultTTL:    ttl,
		now:           clock,
	}, nil
}

// PresignPutObject generates a short-lived signed HTTP PUT URL bound to ContentType and ContentLength.
func (s *S3Storage) PresignPutObject(ctx context.Context, input PresignPutInput) (PresignedURL, error) {
	key, err := cleanObjectKey(input.ObjectKey)
	if err != nil {
		return PresignedURL{}, err
	}
	if strings.TrimSpace(input.ContentType) == "" {
		return PresignedURL{}, fmt.Errorf("%w: content type is required", ErrInvalidInput)
	}
	if input.ContentLength <= 0 {
		return PresignedURL{}, fmt.Errorf("%w: content length must be positive", ErrInvalidInput)
	}

	expires := input.Expires
	if expires <= 0 {
		expires = s.defaultTTL
	}

	req, err := s.presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(input.ContentType),
		ContentLength: aws.Int64(input.ContentLength),
	}, s3.WithPresignExpires(expires))
	if err != nil {
		return PresignedURL{}, fmt.Errorf("storage: presign put object: %w", err)
	}

	return PresignedURL{
		URL:       req.URL,
		Method:    req.Method,
		ExpiresAt: s.now().Add(expires),
		Headers: map[string]string{
			"Content-Type": input.ContentType,
		},
	}, nil
}

// PresignGetObject generates a short-lived signed HTTP GET URL for reading private objects.
func (s *S3Storage) PresignGetObject(ctx context.Context, objectKey string, expires time.Duration) (PresignedURL, error) {
	key, err := cleanObjectKey(objectKey)
	if err != nil {
		return PresignedURL{}, err
	}
	if expires <= 0 {
		expires = s.defaultTTL
	}

	req, err := s.presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(expires))
	if err != nil {
		return PresignedURL{}, fmt.Errorf("storage: presign get object: %w", err)
	}

	return PresignedURL{
		URL:       req.URL,
		Method:    req.Method,
		ExpiresAt: s.now().Add(expires),
	}, nil
}

// HeadObject inspects stored object size and metadata without downloading its body.
func (s *S3Storage) HeadObject(ctx context.Context, objectKey string) (ObjectMetadata, error) {
	key, err := cleanObjectKey(objectKey)
	if err != nil {
		return ObjectMetadata{}, err
	}

	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		if isS3NotFound(err) {
			return ObjectMetadata{}, ErrNotFound
		}
		return ObjectMetadata{}, fmt.Errorf("storage: head object: %w", err)
	}

	var size int64
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	var contentType string
	if out.ContentType != nil {
		contentType = *out.ContentType
	}
	var etag string
	if out.ETag != nil {
		etag = strings.Trim(*out.ETag, `"`)
	}

	return ObjectMetadata{
		Size:        size,
		ContentType: contentType,
		ETag:        etag,
	}, nil
}

// PutObject uploads verified server-controlled bytes directly to objectKey.
// When input.OnlyIfAbsent is true, If-None-Match: * is attached for providers that support it.
func (s *S3Storage) PutObject(ctx context.Context, input PutObjectInput) (ObjectMetadata, error) {
	key, err := cleanObjectKey(input.ObjectKey)
	if err != nil {
		return ObjectMetadata{}, err
	}
	if strings.TrimSpace(input.ContentType) == "" {
		return ObjectMetadata{}, fmt.Errorf("%w: content type is required", ErrInvalidInput)
	}
	if len(input.Body) == 0 {
		return ObjectMetadata{}, fmt.Errorf("%w: body must not be empty", ErrInvalidInput)
	}

	putIn := &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(input.ContentType),
		ContentLength: aws.Int64(int64(len(input.Body))),
		Body:          bytes.NewReader(input.Body),
	}
	if cc := strings.TrimSpace(input.CacheControl); cc != "" {
		putIn.CacheControl = aws.String(cc)
	}
	if input.OnlyIfAbsent {
		putIn.IfNoneMatch = aws.String("*")
	}

	out, err := s.client.PutObject(ctx, putIn)
	if err != nil {
		if isS3PreconditionFailed(err) {
			return ObjectMetadata{}, ErrPreconditionFailed
		}
		return ObjectMetadata{}, fmt.Errorf("storage: put object: %w", err)
	}

	var etag string
	if out.ETag != nil {
		etag = strings.Trim(*out.ETag, `"`)
	}
	return ObjectMetadata{
		Size:        int64(len(input.Body)),
		ContentType: input.ContentType,
		ETag:        etag,
	}, nil
}

// GetObjectBounded reads at most maxBytes+1 bytes from objectKey to validate magic headers
// and image dimensions without buffering unbounded objects in memory.
func (s *S3Storage) GetObjectBounded(ctx context.Context, objectKey string, maxBytes int64) ([]byte, error) {
	data, _, err := s.GetObjectBoundedIfMatch(ctx, objectKey, "", maxBytes)
	return data, err
}

// GetObjectBoundedIfMatch reads at most maxBytes+1 bytes from objectKey, optionally requiring
// ETag equality via If-Match to prevent TOCTOU object replacement between HEAD and GET.
func (s *S3Storage) GetObjectBoundedIfMatch(ctx context.Context, objectKey, ifMatchETag string, maxBytes int64) ([]byte, ObjectMetadata, error) {
	key, err := cleanObjectKey(objectKey)
	if err != nil {
		return nil, ObjectMetadata{}, err
	}
	if maxBytes <= 0 {
		return nil, ObjectMetadata{}, fmt.Errorf("%w: maxBytes must be positive", ErrInvalidInput)
	}

	getIn := &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}
	if etag := strings.Trim(strings.TrimSpace(ifMatchETag), `"`); etag != "" {
		getIn.IfMatch = aws.String(`"` + etag + `"`)
	}

	out, err := s.client.GetObject(ctx, getIn)
	if err != nil {
		if isS3PreconditionFailed(err) {
			return nil, ObjectMetadata{}, ErrPreconditionFailed
		}
		if isS3NotFound(err) {
			return nil, ObjectMetadata{}, ErrNotFound
		}
		return nil, ObjectMetadata{}, fmt.Errorf("storage: get object: %w", err)
	}
	defer func() { _ = out.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(out.Body, maxBytes+1))
	if err != nil {
		return nil, ObjectMetadata{}, fmt.Errorf("storage: read object body: %w", err)
	}

	var size int64
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	var contentType string
	if out.ContentType != nil {
		contentType = *out.ContentType
	}
	var etag string
	if out.ETag != nil {
		etag = strings.Trim(*out.ETag, `"`)
	}

	return data, ObjectMetadata{
		Size:        size,
		ContentType: contentType,
		ETag:        etag,
	}, nil
}

// DeleteObject removes an object from the bucket.
func (s *S3Storage) DeleteObject(ctx context.Context, objectKey string) error {
	key, err := cleanObjectKey(objectKey)
	if err != nil {
		return err
	}

	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}); err != nil {
		if isS3NotFound(err) {
			return nil
		}
		return fmt.Errorf("storage: delete object: %w", err)
	}
	return nil
}

// ObjectExists reports whether objectKey exists in the bucket.
func (s *S3Storage) ObjectExists(ctx context.Context, objectKey string) (bool, error) {
	_, err := s.HeadObject(ctx, objectKey)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return false, err
}

// ObjectURL returns the canonical URL for objectKey when PublicBaseURL is configured.
// Private staging keys are never exposed via public delivery URLs.
func (s *S3Storage) ObjectURL(objectKey string) string {
	key := strings.TrimPrefix(strings.TrimSpace(objectKey), "/")
	if s.publicBaseURL == "" || key == "" || strings.HasPrefix(key, "staging/") {
		return ""
	}
	return s.publicBaseURL + "/" + key
}

func cleanObjectKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "..") || strings.ContainsRune(key, '\\') {
		return "", fmt.Errorf("%w: invalid object key", ErrInvalidInput)
	}
	return key, nil
}

func isS3PreconditionFailed(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		if code == "PreconditionFailed" || code == "ConditionalRequestConflict" {
			return true
		}
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && (respErr.HTTPStatusCode() == http.StatusPreconditionFailed || respErr.HTTPStatusCode() == http.StatusConflict) {
		return true
	}
	return false
}

func isS3NotFound(err error) bool {
	var notFound *types.NotFound
	if errors.As(err, &notFound) {
		return true
	}
	var noSuchKey *types.NoSuchKey
	if errors.As(err, &noSuchKey) {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		if code == "NotFound" || code == "NoSuchKey" {
			return true
		}
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	return false
}
