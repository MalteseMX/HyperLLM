package archive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

// ObjectStore abstracts S3/RustFS operations required by archive bundling and reading.
type ObjectStore interface {
	EnsureBucketAndLifecycle(ctx context.Context, bucket string) error
	PutSegmentFile(ctx context.Context, bucket, key, filePath string) error
	GetRange(ctx context.Context, bucket, key string, offset int64, length uint32) ([]byte, error)
}

// S3Config configures the AWS SDK Go v2 S3 client for RustFS/S3.
type S3Config struct {
	Endpoint  string
	Region    string
	AccessKey string
	SecretKey string
}

// S3ObjectStore implements ObjectStore using aws-sdk-go-v2/service/s3 with Path-Style addressing.
type S3ObjectStore struct {
	client *s3.Client
}

// NewS3ObjectStore constructs a Path-Style S3 client targeting cfg.Endpoint.
func NewS3ObjectStore(ctx context.Context, cfg S3Config) (*S3ObjectStore, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("archive s3 endpoint is required")
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}

	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(region),
	}
	if cfg.AccessKey != "" || cfg.SecretKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		))
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load aws s3 config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		o.UsePathStyle = true
	})

	return &S3ObjectStore{client: client}, nil
}

// EnsureBucketAndLifecycle idempotently verifies/creates bucket and configures
// 90d/7d/30d expiration lifecycle rules by tier prefix.
func (s *S3ObjectStore) EnsureBucketAndLifecycle(ctx context.Context, bucket string) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(bucket)})
	if err != nil {
		if !isS3NotFound(err) {
			return fmt.Errorf("head bucket %q: %w", bucket, err)
		}
		if _, createErr := s.client.CreateBucket(ctx, &s3.CreateBucketInput{
			Bucket: aws.String(bucket),
		}); createErr != nil && !isBucketAlreadyExists(createErr) {
			return fmt.Errorf("create bucket %q: %w", bucket, createErr)
		}
	}

	rules := []types.LifecycleRule{
		{
			ID:     aws.String("expire-standard-90d"),
			Status: types.ExpirationStatusEnabled,
			Filter: &types.LifecycleRuleFilter{Prefix: aws.String("standard/")},
			Expiration: &types.LifecycleExpiration{
				Days: aws.Int32(90),
			},
		},
		{
			ID:     aws.String("expire-zdr-7d"),
			Status: types.ExpirationStatusEnabled,
			Filter: &types.LifecycleRuleFilter{Prefix: aws.String("zdr/")},
			Expiration: &types.LifecycleExpiration{
				Days: aws.Int32(7),
			},
		},
		{
			ID:     aws.String("expire-zdr_flagged-30d"),
			Status: types.ExpirationStatusEnabled,
			Filter: &types.LifecycleRuleFilter{Prefix: aws.String("zdr-flagged/")},
			Expiration: &types.LifecycleExpiration{
				Days: aws.Int32(30),
			},
		},
	}

	if _, err := s.client.PutBucketLifecycleConfiguration(ctx, &s3.PutBucketLifecycleConfigurationInput{
		Bucket: aws.String(bucket),
		LifecycleConfiguration: &types.BucketLifecycleConfiguration{
			Rules: rules,
		},
	}); err != nil {
		return fmt.Errorf("put bucket lifecycle %q: %w", bucket, err)
	}
	return nil
}

// PutSegmentFile streams a finalized .ready segment file directly to S3.
func (s *S3ObjectStore) PutSegmentFile(ctx context.Context, bucket, key, filePath string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open segment file %q: %w", filePath, err)
	}
	defer func() {
		_ = f.Close()
	}()

	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat segment file %q: %w", filePath, err)
	}
	size := info.Size()

	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String(key),
		Body:          f,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String("application/zstd"),
	})
	if err != nil {
		return fmt.Errorf("put s3 object %s/%s: %w", bucket, key, err)
	}
	return nil
}

// GetRange fetches exact compressed micro-block bytes using HTTP Byte-Range.
func (s *S3ObjectStore) GetRange(ctx context.Context, bucket, key string, offset int64, length uint32) ([]byte, error) {
	if length == 0 {
		return nil, domain.NewError(domain.ErrValidation, "archive length must be positive")
	}
	end := offset + int64(length) - 1
	rangeHeader := fmt.Sprintf("bytes=%d-%d", offset, end)

	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Range:  aws.String(rangeHeader),
	})
	if err != nil {
		if isS3NotFound(err) {
			return nil, domain.WrapError(domain.ErrNotFound, "archive object not found", err)
		}
		return nil, domain.WrapError(domain.ErrServiceUnavailable, "archive object store unavailable", err)
	}
	defer func() {
		_ = out.Body.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(out.Body, int64(length)+1))
	if err != nil {
		return nil, domain.WrapError(domain.ErrServiceUnavailable, "read archive range body", err)
	}
	if len(data) != int(length) {
		return nil, fmt.Errorf("archive range length mismatch: got %d, want %d", len(data), length)
	}
	return data, nil
}

func isS3NotFound(err error) bool {
	var noSuchKey *types.NoSuchKey
	var notFound *types.NotFound
	if errors.As(err, &noSuchKey) || errors.As(err, &notFound) {
		return true
	}
	var respErr *awshttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		return code == "NoSuchKey" || code == "NoSuchBucket" || code == "NotFound"
	}
	return false
}

func isBucketAlreadyExists(err error) bool {
	var owned *types.BucketAlreadyOwnedByYou
	var exists *types.BucketAlreadyExists
	if errors.As(err, &owned) || errors.As(err, &exists) {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		return code == "BucketAlreadyOwnedByYou" || code == "BucketAlreadyExists"
	}
	return false
}
