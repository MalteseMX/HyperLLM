package archive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

type memoryObjectStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	gets    atomic.Int32
}

func newMemoryObjectStore() *memoryObjectStore {
	return &memoryObjectStore{objects: make(map[string][]byte)}
}

func (m *memoryObjectStore) EnsureBucketAndLifecycle(_ context.Context, _ string) error {
	return nil
}

func (m *memoryObjectStore) PutSegmentFile(_ context.Context, bucket, key, filePath string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.objects[bucket+"/"+key] = data
	m.mu.Unlock()
	return nil
}

func (m *memoryObjectStore) GetRange(_ context.Context, bucket, key string, offset int64, length uint32) ([]byte, error) {
	m.gets.Add(1)
	m.mu.Lock()
	data, ok := m.objects[bucket+"/"+key]
	m.mu.Unlock()
	if !ok {
		return nil, domain.NewError(domain.ErrNotFound, "object not found")
	}
	end := offset + int64(length)
	if offset < 0 || end > int64(len(data)) {
		return nil, errors.New("range out of bounds")
	}
	out := make([]byte, length)
	copy(out, data[offset:end])
	return out, nil
}

func TestBundlerSameBlockReadAndZDRExpiredGrace(t *testing.T) {
	store := newMemoryObjectStore()
	spoolDir := t.TempDir()

	archiver, err := NewArchiver(true, "test-bucket", "gw-1", spoolDir, store, nil)
	if err != nil {
		t.Fatalf("NewArchiver: %v", err)
	}

	reqID := uuid.New()
	reqBody := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hello"}]}`)
	reqCh := archiver.ArchiveRequestBody(domain.RetentionStandard, reqBody)
	metaCh := archiver.ArchiveMetadata(domain.RetentionStandard, RequestArchivePayload{
		RequestID:        reqID,
		InboundProtocol:  "anthropic_messages",
		UpstreamProtocol: "openai_chat",
		Model:            "claude-sonnet-4-5",
		Response: ArchivedResponse{
			Text:         "world",
			FinishReason: "stop",
		},
	})

	reqPtr := <-reqCh
	metaPtr := <-metaCh
	if reqPtr == nil || metaPtr == nil {
		t.Fatalf("expected non-nil pointers: req=%v meta=%v", reqPtr, metaPtr)
	}
	if !reqPtr.SameBlock(metaPtr) {
		t.Fatalf("expected same-block micro-batching for back-to-back submits: req=%+v meta=%+v", reqPtr, metaPtr)
	}

	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := archiver.Close(closeCtx); err != nil {
		t.Fatalf("archiver.Close: %v", err)
	}

	reader, err := NewReader(store)
	if err != nil {
		t.Fatal(err)
	}

	payload, err := reader.ReadPayload(context.Background(), reqPtr, metaPtr)
	if err != nil {
		t.Fatalf("ReadPayload: %v", err)
	}
	if payload.RequestBody == nil || *payload.RequestBody != string(reqBody) || payload.RequestBodyExpired {
		t.Fatalf("unexpected request body restoration: %+v", payload)
	}
	if payload.Response.Text != "world" || payload.Response.FinishReason != "stop" {
		t.Fatalf("unexpected response restoration: %+v", payload.Response)
	}
	if gets := store.gets.Load(); gets != 1 {
		t.Fatalf("expected 1 GetRange call due to same-block optimization, got %d", gets)
	}

	// Simulate ZDR 7-day request body expired while 30-day zdr_flagged metadata remains.
	expiredReqPtr := &ArchivePointer{
		Bucket: "test-bucket",
		Key:    "zdr/dt=2026-12-01/gw-1-gone.seg",
		Offset: 0,
		Length: 100,
	}
	payload2, err := reader.ReadPayload(context.Background(), expiredReqPtr, metaPtr)
	if err != nil {
		t.Fatalf("ReadPayload with expired ZDR req body: %v", err)
	}
	if payload2.RequestBody != nil || !payload2.RequestBodyExpired || payload2.Response.Text != "world" {
		t.Fatalf("unexpected ZDR expired fallback: %+v", payload2)
	}
}

func TestBundlerBackpressureAndRecovery(t *testing.T) {
	store := newMemoryObjectStore()
	spoolDir := t.TempDir()

	b, err := NewSegmentArchiveBundler(BundlerConfig{
		Tier:           domain.RetentionZDR,
		Bucket:         "test-bucket",
		NodeID:         "gw/node.1",
		SpoolDir:       spoolDir,
		MaxQueuedBytes: 64,
		MaxBatchBytes:  32,
		MaxBatchWait:   10 * time.Millisecond,
		Store:          store,
	})
	if err != nil {
		t.Fatal(err)
	}

	oversized := make([]byte, 65)
	ch := b.Submit(oversized)
	if ptr := <-ch; ptr != nil {
		t.Fatalf("expected dropped nil pointer when exceeding MaxQueuedBytes, got %+v", ptr)
	}
	if b.DroppedCount() != 1 {
		t.Fatalf("expected DroppedCount=1, got %d", b.DroppedCount())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := b.Close(ctx); err != nil {
		t.Fatal(err)
	}

	// Simulate orphaned .part crash residue and verify startup recovery uploads it.
	partFile := filepath.Join(spoolDir, "zdr", "2026-12-30__gw-node-1__0195f3e0-0000-7000-8000-000000000001.part")
	if err := os.WriteFile(partFile, []byte("orphan-segment"), 0o600); err != nil {
		t.Fatal(err)
	}
	b2, err := NewSegmentArchiveBundler(BundlerConfig{
		Tier:     domain.RetentionZDR,
		Bucket:   "test-bucket",
		NodeID:   "gw/node.1",
		SpoolDir: spoolDir,
		Store:    store,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := b2.Close(ctx); err != nil {
		t.Fatal(err)
	}

	expectedKey := "test-bucket/zdr/dt=2026-12-30/gw-node-1-0195f3e0-0000-7000-8000-000000000001.seg"
	store.mu.Lock()
	_, ok := store.objects[expectedKey]
	store.mu.Unlock()
	if !ok {
		t.Fatalf("expected recovered segment uploaded to %q", expectedKey)
	}
}
