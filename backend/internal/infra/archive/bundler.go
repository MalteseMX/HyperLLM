package archive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/klauspost/compress/zstd"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

const (
	DefaultMaxQueuedBytes  int64 = 64 << 20 // 64 MiB per tier
	DefaultMaxBatchBytes   int   = 2 << 20  // 2 MiB micro-block
	DefaultMaxBatchWait          = 50 * time.Millisecond
	DefaultMaxSegmentBytes int64 = 100 << 20 // 100 MiB segment file
	DefaultMaxSegmentAge         = 30 * time.Second
	DefaultRetryInterval         = 15 * time.Second
)

// BundlerConfig tunes micro-block Zstd spooling and S3 uploading for one retention tier.
type BundlerConfig struct {
	Tier            domain.RetentionTier
	Bucket          string
	NodeID          string
	SpoolDir        string
	MaxQueuedBytes  int64
	MaxBatchBytes   int
	MaxBatchWait    time.Duration
	MaxSegmentBytes int64
	MaxSegmentAge   time.Duration
	RetryInterval   time.Duration
	Store           ObjectStore
	Logger          *slog.Logger
}

type submitItem struct {
	data []byte
	done chan *ArchivePointer
}

// SegmentArchiveBundler batches records into <=2MiB / 50ms Zstd micro-blocks in local
// NVMe .part files, rotates at 100MiB / 30s to .ready, and streams uploads to S3/RustFS.
type SegmentArchiveBundler struct {
	cfg        BundlerConfig
	tierDir    string
	tierPrefix string

	mu          sync.RWMutex
	closed      bool
	ingressCh   chan submitItem
	uploadCh    chan string
	queuedBytes atomic.Int64
	dropped     atomic.Int64

	wg      sync.WaitGroup
	closeMu sync.Mutex
}

// NewSegmentArchiveBundler initializes the spool directory, recovers any leftover .part/.ready
// files from a previous crash, and starts the writer and uploader goroutines.
func NewSegmentArchiveBundler(cfg BundlerConfig) (*SegmentArchiveBundler, error) {
	if cfg.Store == nil {
		return nil, errors.New("archive ObjectStore is required")
	}
	if cfg.Bucket == "" {
		return nil, errors.New("archive bucket is required")
	}
	if cfg.SpoolDir == "" {
		return nil, errors.New("archive spool directory is required")
	}
	if cfg.Tier == "" {
		cfg.Tier = domain.RetentionStandard
	}
	if cfg.MaxQueuedBytes <= 0 {
		cfg.MaxQueuedBytes = DefaultMaxQueuedBytes
	}
	if cfg.MaxBatchBytes <= 0 {
		cfg.MaxBatchBytes = DefaultMaxBatchBytes
	}
	if cfg.MaxBatchWait <= 0 {
		cfg.MaxBatchWait = DefaultMaxBatchWait
	}
	if cfg.MaxSegmentBytes <= 0 {
		cfg.MaxSegmentBytes = DefaultMaxSegmentBytes
	}
	if cfg.MaxSegmentAge <= 0 {
		cfg.MaxSegmentAge = DefaultMaxSegmentAge
	}
	if cfg.RetryInterval <= 0 {
		cfg.RetryInterval = DefaultRetryInterval
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	tierDir := filepath.Join(cfg.SpoolDir, string(cfg.Tier))
	if err := os.MkdirAll(tierDir, 0o750); err != nil {
		return nil, fmt.Errorf("create archive spool dir %q: %w", tierDir, err)
	}

	b := &SegmentArchiveBundler{
		cfg:        cfg,
		tierDir:    tierDir,
		tierPrefix: TierPrefix(cfg.Tier),
		ingressCh:  make(chan submitItem, 4096),
		uploadCh:   make(chan string, 256),
	}

	if err := b.recoverSpool(); err != nil {
		return nil, err
	}

	b.wg.Add(2)
	go b.writerLoop()
	go b.uploaderLoop()

	return b, nil
}

// Submit enqueues data for micro-block compression without blocking the caller when
// the 64 MiB memory budget is exhausted or the bundler is closed.
func (b *SegmentArchiveBundler) Submit(data []byte) <-chan *ArchivePointer {
	ch := make(chan *ArchivePointer, 1)
	if len(data) == 0 {
		close(ch)
		return ch
	}

	size := int64(len(data))
	if !b.tryReserveBudget(size) {
		b.dropped.Add(1)
		close(ch)
		return ch
	}

	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		b.queuedBytes.Add(-size)
		b.dropped.Add(1)
		close(ch)
		return ch
	}

	select {
	case b.ingressCh <- submitItem{data: data, done: ch}:
		b.mu.RUnlock()
		return ch
	default:
		b.mu.RUnlock()
		b.queuedBytes.Add(-size)
		b.dropped.Add(1)
		close(ch)
		return ch
	}
}

func (b *SegmentArchiveBundler) DroppedCount() int64 {
	return b.dropped.Load()
}

// Close stops accepting new items, flushes the final micro-block, promotes the active
// segment to .ready, and waits for uploads until ctx expires.
func (b *SegmentArchiveBundler) Close(ctx context.Context) error {
	b.closeMu.Lock()
	defer b.closeMu.Unlock()

	b.mu.Lock()
	if !b.closed {
		b.closed = true
		close(b.ingressCh)
	}
	b.mu.Unlock()

	done := make(chan struct{})
	go func() {
		b.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *SegmentArchiveBundler) tryReserveBudget(size int64) bool {
	for {
		cur := b.queuedBytes.Load()
		if cur+size > b.cfg.MaxQueuedBytes {
			return false
		}
		if b.queuedBytes.CompareAndSwap(cur, cur+size) {
			return true
		}
	}
}

func (b *SegmentArchiveBundler) recoverSpool() error {
	entries, err := os.ReadDir(b.tierDir)
	if err != nil {
		return fmt.Errorf("read archive spool dir %q: %w", b.tierDir, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		fullPath := filepath.Join(b.tierDir, name)
		info, statErr := entry.Info()
		if statErr != nil {
			continue
		}
		if info.Size() == 0 {
			_ = os.Remove(fullPath)
			continue
		}

		switch {
		case strings.HasSuffix(name, ".part"):
			readyPath := strings.TrimSuffix(fullPath, ".part") + ".ready"
			if renameErr := os.Rename(fullPath, readyPath); renameErr != nil {
				return fmt.Errorf("recover .part file %q: %w", fullPath, renameErr)
			}
			b.enqueueUpload(readyPath)
		case strings.HasSuffix(name, ".ready"):
			b.enqueueUpload(fullPath)
		}
	}
	return nil
}

type activeSegment struct {
	partPath  string
	objectKey string
	file      *os.File
	offset    int64
	openedAt  time.Time
}

func (b *SegmentArchiveBundler) writerLoop() {
	defer b.wg.Done()
	defer close(b.uploadCh)

	encoder, err := zstd.NewWriter(nil,
		zstd.WithEncoderLevel(zstd.SpeedFastest),
		zstd.WithSingleSegment(true),
		zstd.WithZeroFrames(false),
	)
	if err != nil {
		b.cfg.Logger.Error("create zstd encoder", "tier", b.cfg.Tier, "error", err)
		return
	}
	defer func() {
		_ = encoder.Close()
	}()

	var (
		batch       []submitItem
		batchBytes  int
		rawScratch  []byte
		compScratch []byte
		seg         *activeSegment
	)

	batchTimer := time.NewTimer(b.cfg.MaxBatchWait)
	batchTimer.Stop()
	defer batchTimer.Stop()

	segTicker := time.NewTicker(time.Second)
	defer segTicker.Stop()

	rotateSegment := func() {
		if seg == nil {
			return
		}
		_ = seg.file.Sync()
		_ = seg.file.Close()
		readyPath := strings.TrimSuffix(seg.partPath, ".part") + ".ready"
		if renameErr := os.Rename(seg.partPath, readyPath); renameErr != nil {
			b.cfg.Logger.Error("rename segment to ready", "path", seg.partPath, "error", renameErr)
		} else {
			b.enqueueUpload(readyPath)
		}
		seg = nil
	}

	ensureSegment := func() (*activeSegment, error) {
		if seg != nil {
			return seg, nil
		}
		segID, idErr := uuid.NewV7()
		if idErr != nil {
			segID = uuid.New()
		}
		now := time.Now().UTC()
		partName := formatSpoolBase(now, b.cfg.NodeID, segID) + ".part"
		partPath := filepath.Join(b.tierDir, partName)
		objectKey, keyErr := objectKeyFromSpoolFile(b.tierPrefix, partName)
		if keyErr != nil {
			return nil, keyErr
		}
		f, openErr := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if openErr != nil {
			return nil, openErr
		}
		seg = &activeSegment{
			partPath:  partPath,
			objectKey: objectKey,
			file:      f,
			openedAt:  now,
		}
		return seg, nil
	}

	flushBatch := func() {
		batchTimer.Stop()
		if len(batch) == 0 {
			return
		}

		rawScratch = rawScratch[:0]
		offsets := make([]uint32, len(batch))
		lengths := make([]uint32, len(batch))
		var released int64
		for i := range batch {
			offsets[i] = uint32(len(rawScratch))
			lengths[i] = uint32(len(batch[i].data))
			rawScratch = append(rawScratch, batch[i].data...)
			released += int64(len(batch[i].data))
			batch[i].data = nil
		}
		b.queuedBytes.Add(-released)

		compScratch = encoder.EncodeAll(rawScratch, compScratch[:0])

		curSeg, segErr := ensureSegment()
		if segErr != nil {
			b.cfg.Logger.Error("open archive segment", "tier", b.cfg.Tier, "error", segErr)
			failBatch(batch)
			batch = batch[:0]
			batchBytes = 0
			return
		}

		blockOffset := curSeg.offset
		if _, writeErr := curSeg.file.Write(compScratch); writeErr != nil {
			b.cfg.Logger.Error("write archive micro-block", "path", curSeg.partPath, "error", writeErr)
			failBatch(batch)
			batch = batch[:0]
			batchBytes = 0
			return
		}
		blockLen := uint32(len(compScratch))
		curSeg.offset += int64(blockLen)

		for i := range batch {
			batch[i].done <- &ArchivePointer{
				Bucket:       b.cfg.Bucket,
				Key:          curSeg.objectKey,
				Offset:       blockOffset,
				Length:       blockLen,
				RecordOffset: offsets[i],
				RecordLength: lengths[i],
			}
			close(batch[i].done)
		}

		batch = batch[:0]
		batchBytes = 0

		// Shrink oversized scratch buffers after spikes to bound RSS.
		if cap(rawScratch) > 8*b.cfg.MaxBatchBytes {
			rawScratch = nil
		}
		if cap(compScratch) > 8*b.cfg.MaxBatchBytes {
			compScratch = nil
		}

		if curSeg.offset >= b.cfg.MaxSegmentBytes {
			rotateSegment()
		}
	}

	for {
		select {
		case item, ok := <-b.ingressCh:
			if !ok {
				flushBatch()
				rotateSegment()
				return
			}
			if len(batch) == 0 {
				batchTimer.Reset(b.cfg.MaxBatchWait)
			}
			batch = append(batch, item)
			batchBytes += len(item.data)
			if batchBytes >= b.cfg.MaxBatchBytes {
				flushBatch()
			}

		case <-batchTimer.C:
			flushBatch()

		case <-segTicker.C:
			if seg != nil && time.Since(seg.openedAt) >= b.cfg.MaxSegmentAge {
				rotateSegment()
			}
		}
	}
}

func failBatch(batch []submitItem) {
	for i := range batch {
		close(batch[i].done)
	}
}

func (b *SegmentArchiveBundler) enqueueUpload(readyPath string) {
	select {
	case b.uploadCh <- readyPath:
	default:
		// Periodic retry scan will pick up any .ready file not immediately enqueued.
	}
}

func (b *SegmentArchiveBundler) uploaderLoop() {
	defer b.wg.Done()

	ticker := time.NewTicker(b.cfg.RetryInterval)
	defer ticker.Stop()

	uploadOne := func(readyPath string) {
		info, err := os.Stat(readyPath)
		if err != nil {
			return
		}
		if info.Size() == 0 {
			_ = os.Remove(readyPath)
			return
		}
		key, err := objectKeyFromSpoolFile(b.tierPrefix, filepath.Base(readyPath))
		if err != nil {
			b.cfg.Logger.Error("parse archive spool filename", "path", readyPath, "error", err)
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		if err := b.cfg.Store.PutSegmentFile(ctx, b.cfg.Bucket, key, readyPath); err != nil {
			b.cfg.Logger.Warn("upload archive segment failed, will retry", "key", key, "error", err)
			return
		}
		_ = os.Remove(readyPath)
	}

	scanReady := func() {
		entries, err := os.ReadDir(b.tierDir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".ready") {
				uploadOne(filepath.Join(b.tierDir, entry.Name()))
			}
		}
	}

	for {
		select {
		case readyPath, ok := <-b.uploadCh:
			if !ok {
				scanReady()
				return
			}
			uploadOne(readyPath)

		case <-ticker.C:
			scanReady()
		}
	}
}

// Archiver coordinates per-tier SegmentArchiveBundler instances.
type Archiver struct {
	enabled  bool
	bundlers map[domain.RetentionTier]*SegmentArchiveBundler
}

// NewArchiver initializes standard, zdr, and zdr_flagged bundlers when enabled.
func NewArchiver(enabled bool, bucket, nodeID, spoolDir string, store ObjectStore, logger *slog.Logger) (*Archiver, error) {
	if !enabled {
		return &Archiver{enabled: false}, nil
	}

	tiers := []domain.RetentionTier{
		domain.RetentionStandard,
		domain.RetentionZDR,
		domain.RetentionZDRFlagged,
	}
	bundlers := make(map[domain.RetentionTier]*SegmentArchiveBundler, len(tiers))
	for _, tier := range tiers {
		b, err := NewSegmentArchiveBundler(BundlerConfig{
			Tier:     tier,
			Bucket:   bucket,
			NodeID:   nodeID,
			SpoolDir: spoolDir,
			Store:    store,
			Logger:   logger,
		})
		if err != nil {
			closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			for _, created := range bundlers {
				_ = created.Close(closeCtx)
			}
			cancel()
			return nil, err
		}
		bundlers[tier] = b
	}

	return &Archiver{
		enabled:  true,
		bundlers: bundlers,
	}, nil
}

func (a *Archiver) Enabled() bool {
	return a != nil && a.enabled
}

func (a *Archiver) ArchiveRequestBody(tier domain.RetentionTier, rawBody []byte) <-chan *ArchivePointer {
	if !a.Enabled() {
		ch := make(chan *ArchivePointer)
		close(ch)
		return ch
	}
	b := a.bundlerFor(tier)
	return b.Submit(rawBody)
}

func (a *Archiver) ArchiveMetadata(tier domain.RetentionTier, payload RequestArchivePayload) <-chan *ArchivePointer {
	if !a.Enabled() {
		ch := make(chan *ArchivePointer)
		close(ch)
		return ch
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		ch := make(chan *ArchivePointer)
		close(ch)
		return ch
	}
	b := a.bundlerFor(tier)
	return b.Submit(raw)
}

func (a *Archiver) bundlerFor(tier domain.RetentionTier) *SegmentArchiveBundler {
	if b, ok := a.bundlers[tier]; ok {
		return b
	}
	return a.bundlers[domain.RetentionStandard]
}

func (a *Archiver) DroppedCount() int64 {
	if !a.Enabled() {
		return 0
	}
	var total int64
	for _, b := range a.bundlers {
		total += b.DroppedCount()
	}
	return total
}

func (a *Archiver) Close(ctx context.Context) error {
	if !a.Enabled() {
		return nil
	}
	var firstErr error
	for _, b := range a.bundlers {
		if err := b.Close(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
