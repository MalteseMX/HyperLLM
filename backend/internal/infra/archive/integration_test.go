//go:build integration

package archive

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

func testS3Config() (S3Config, string) {
	endpoint := os.Getenv("HYPERLLM_ARCHIVE_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:9000"
	}
	region := os.Getenv("HYPERLLM_ARCHIVE_REGION")
	if region == "" {
		region = "us-east-1"
	}
	accessKey := os.Getenv("HYPERLLM_ARCHIVE_ACCESS_KEY")
	if accessKey == "" {
		accessKey = "hyperllm"
	}
	secretKey := os.Getenv("HYPERLLM_ARCHIVE_SECRET_KEY")
	if secretKey == "" {
		secretKey = "hyperllm-secret"
	}
	bucket := os.Getenv("HYPERLLM_ARCHIVE_BUCKET")
	if bucket == "" {
		bucket = "hyperllm-archive"
	}
	return S3Config{
		Endpoint:  endpoint,
		Region:    region,
		AccessKey: accessKey,
		SecretKey: secretKey,
	}, bucket
}

func TestRustFSBucketLifecycleBundlerAndRangeRead(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cfg, bucket := testS3Config()
	store, err := NewS3ObjectStore(ctx, cfg)
	if err != nil {
		t.Fatalf("NewS3ObjectStore: %v", err)
	}
	if err := store.EnsureBucketAndLifecycle(ctx, bucket); err != nil {
		t.Fatalf("EnsureBucketAndLifecycle: %v", err)
	}

	spoolDir := t.TempDir()
	archiver, err := NewArchiver(true, bucket, "it-gw-1", spoolDir, store, nil)
	if err != nil {
		t.Fatalf("NewArchiver: %v", err)
	}

	reqID := uuid.New()
	reqBody := []byte(`{"model":"gpt-5","messages":[{"role":"user","content":"rustfs test"}]}`)
	reqCh := archiver.ArchiveRequestBody(domain.RetentionZDR, reqBody)

	// Force separate blocks for request vs response to verify 2-range S3 read.
	time.Sleep(80 * time.Millisecond)

	metaCh := archiver.ArchiveMetadata(domain.RetentionZDR, RequestArchivePayload{
		RequestID:        reqID,
		InboundProtocol:  "openai_chat",
		UpstreamProtocol: "anthropic_messages",
		Model:            "gpt-5",
		Response: ArchivedResponse{
			Text:         "rustfs ok",
			Thinking:     "step 1",
			FinishReason: "stop",
		},
	})

	reqPtr := <-reqCh
	metaPtr := <-metaCh
	if reqPtr == nil || metaPtr == nil {
		t.Fatalf("expected non-nil archive pointers: req=%v meta=%v", reqPtr, metaPtr)
	}
	if err := archiver.Close(ctx); err != nil {
		t.Fatalf("archiver.Close: %v", err)
	}

	reader, err := NewReader(store)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := reader.ReadPayload(ctx, reqPtr, metaPtr)
	if err != nil {
		t.Fatalf("ReadPayload: %v", err)
	}
	if payload.RequestBody == nil || *payload.RequestBody != string(reqBody) {
		t.Fatalf("unexpected restored request body: %+v", payload)
	}
	if payload.Response.Text != "rustfs ok" || payload.Response.Thinking != "step 1" {
		t.Fatalf("unexpected restored response: %+v", payload.Response)
	}
}
