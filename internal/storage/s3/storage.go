package s3

import (
	"context"
	"fmt"
	"io"
	"uuid"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type Storage struct {
	client *s3.Client
	bucket string
}

func New(ctx context.Context, cfg *config.Config) (*Storage, error) {
	s3Cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.S3.Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.S3.AccessKey, cfg.S3.SecretKey, ""),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("loading s3 client: %w", err)
	}

	s3Client := s3.NewFromConfig(s3Cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.S3.Endpoint)
		o.UsePathStyle = true
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired

		o.APIOptions = append(o.APIOptions, v4.SwapComputePayloadSHA256ForUnsignedPayloadMiddleware)
		o.Retryer = aws.NopRetryer{}
	})

	return &Storage{client: s3Client, bucket: cfg.S3.Bucket}, nil
}

func (s *Storage) UploadStream(
	ctx context.Context,
	userID, fileID uuid.UUID,
	body io.Reader,
	size int64,
	contentType string,
) error {
	ctx, span := otel.Tracer("s3.Storage").Start(
		ctx,
		"UploadStream",
		trace.WithAttributes(
			attribute.Stringer("userID", userID),
			attribute.Stringer("fileID", fileID),
			attribute.String("contentType", contentType),
			attribute.Int64("size", size),
		),
	)
	defer span.End()

	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(objectKey(userID, fileID)),
		Body:          body,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("s3 put object: %w", err))
	}

	return nil
}

func (s *Storage) Delete(ctx context.Context, userID, fileID uuid.UUID) error {
	ctx, span := otel.Tracer("s3.Storage").Start(
		ctx,
		"Delete",
		trace.WithAttributes(
			attribute.Stringer("userID", userID),
			attribute.Stringer("fileID", fileID),
		),
	)
	defer span.End()

	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objectKey(userID, fileID)),
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("s3 delete object: %w", err))
	}

	return nil
}

func objectKey(userID, fileID uuid.UUID) string {
	return fmt.Sprintf("%s/%s", userID.String(), fileID.String())
}
