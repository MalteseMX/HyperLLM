package billing

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

const (
	walActiveName   = "billing.wal"
	walDrainingName = "billing.wal.draining"
	walTempName     = "billing.wal.draining.tmp"
)

// BillingWAL persists failed Kafka BillingSettlementEvent payloads to local
// fsynced disk with lock-free dual-file rotation for replay.
type BillingWAL struct {
	dir          string
	activePath   string
	drainingPath string
	tempPath     string
	maxPending   int64
	logger       *slog.Logger

	mu           sync.Mutex
	activeFile   *os.File
	pendingCount atomic.Int64
}

func NewBillingWAL(dir string, maxPending int64, logger *slog.Logger) (*BillingWAL, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("billing wal directory is required")
	}
	if maxPending <= 0 {
		maxPending = 10000
	}
	if logger == nil {
		logger = slog.Default()
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create billing wal dir %q: %w", dir, err)
	}

	w := &BillingWAL{
		dir:          dir,
		activePath:   filepath.Join(dir, walActiveName),
		drainingPath: filepath.Join(dir, walDrainingName),
		tempPath:     filepath.Join(dir, walTempName),
		maxPending:   maxPending,
		logger:       logger,
	}
	if err := w.recoverPendingCount(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *BillingWAL) PendingCount() int64 {
	return w.pendingCount.Load()
}

func (w *BillingWAL) IsBackpressured() bool {
	return w.pendingCount.Load() >= w.maxPending
}

// Append writes one "<wallet_id>\t<singleLineJSON>\n" entry and calls fsync.
func (w *BillingWAL) Append(walletID uuid.UUID, singleLineJSON []byte) error {
	cleanJSON := bytes.ReplaceAll(singleLineJSON, []byte("\n"), nil)
	cleanJSON = bytes.ReplaceAll(cleanJSON, []byte("\r"), nil)

	line := make([]byte, 0, 36+1+len(cleanJSON)+1)
	line = append(line, walletID.String()...)
	line = append(line, '\t')
	line = append(line, cleanJSON...)
	line = append(line, '\n')

	w.mu.Lock()
	defer w.mu.Unlock()

	if w.activeFile == nil {
		f, err := os.OpenFile(w.activePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
		if err != nil {
			return fmt.Errorf("open billing wal: %w", err)
		}
		w.activeFile = f
	}

	if _, err := w.activeFile.Write(line); err != nil {
		return fmt.Errorf("write billing wal: %w", err)
	}
	if err := w.activeFile.Sync(); err != nil {
		return fmt.Errorf("sync billing wal: %w", err)
	}
	w.pendingCount.Add(1)
	return nil
}

// ReplayOnce rotates billing.wal to billing.wal.draining (if absent) and replays
// entries synchronously through sendSync with per-record 10s timeouts.
func (w *BillingWAL) ReplayOnce(ctx context.Context, sendSync func(ctx context.Context, walletID uuid.UUID, payload []byte) error) error {
	if sendSync == nil {
		return errors.New("wal replay sender is required")
	}
	if err := w.rotateActiveIfReady(); err != nil {
		return err
	}

	entries, err := readWALEntries(w.drainingPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if len(entries) == 0 {
		_ = os.Remove(w.drainingPath)
		return nil
	}

	sent := 0
	var replayErr error
	for _, entry := range entries {
		sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := sendSync(sendCtx, entry.walletID, entry.payload)
		cancel()
		if err != nil {
			replayErr = err
			break
		}
		sent++
	}

	if sent == len(entries) {
		if remErr := os.Remove(w.drainingPath); remErr != nil && !errors.Is(remErr, os.ErrNotExist) {
			return remErr
		}
		w.addPending(-int64(sent))
		return nil
	}

	remaining := entries[sent:]
	if writeErr := writeWALEntriesAtomic(w.tempPath, w.drainingPath, remaining); writeErr != nil {
		return fmt.Errorf("rewrite remaining wal draining file (replay err: %w): %v", replayErr, writeErr)
	}
	if sent > 0 {
		w.addPending(-int64(sent))
	}
	return replayErr
}

// StartReplayLoop runs ReplayOnce on interval until ctx is canceled.
func (w *BillingWAL) StartReplayLoop(ctx context.Context, interval time.Duration, sendSync func(ctx context.Context, walletID uuid.UUID, payload []byte) error) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.ReplayOnce(ctx, sendSync); err != nil && ctx.Err() == nil {
				w.logger.WarnContext(ctx, "billing wal replay failed", "error", err)
			}
		}
	}
}

func (w *BillingWAL) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.activeFile == nil {
		return nil
	}
	_ = w.activeFile.Sync()
	err := w.activeFile.Close()
	w.activeFile = nil
	return err
}

func (w *BillingWAL) rotateActiveIfReady() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if _, err := os.Stat(w.drainingPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	info, err := os.Stat(w.activePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.Size() == 0 {
		return nil
	}

	if w.activeFile != nil {
		_ = w.activeFile.Sync()
		_ = w.activeFile.Close()
		w.activeFile = nil
	}
	return os.Rename(w.activePath, w.drainingPath)
}

func (w *BillingWAL) recoverPendingCount() error {
	_ = os.Remove(w.tempPath)
	var total int64
	for _, p := range []string{w.drainingPath, w.activePath} {
		entries, err := readWALEntries(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		total += int64(len(entries))
	}
	w.pendingCount.Store(total)
	return nil
}

func (w *BillingWAL) addPending(delta int64) {
	for {
		cur := w.pendingCount.Load()
		next := cur + delta
		if next < 0 {
			next = 0
		}
		if w.pendingCount.CompareAndSwap(cur, next) {
			return
		}
	}
}

type walEntry struct {
	walletID uuid.UUID
	payload  []byte
}

func readWALEntries(path string) ([]walEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = f.Close()
	}()

	reader := bufio.NewReaderSize(f, 64*1024)
	var entries []walEntry
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 {
				tab := bytes.IndexByte(trimmed, '\t')
				if tab > 0 {
					id, parseErr := uuid.Parse(string(trimmed[:tab]))
					if parseErr == nil {
						payload := make([]byte, len(trimmed[tab+1:]))
						copy(payload, trimmed[tab+1:])
						entries = append(entries, walEntry{walletID: id, payload: payload})
					}
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return nil, readErr
		}
	}
	return entries, nil
}

func writeWALEntriesAtomic(tempPath, targetPath string, entries []walEntry) error {
	f, err := os.OpenFile(tempPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 64*1024)
	for _, e := range entries {
		if _, err := bw.WriteString(e.walletID.String()); err != nil {
			_ = f.Close()
			return err
		}
		if err := bw.WriteByte('\t'); err != nil {
			_ = f.Close()
			return err
		}
		if _, err := bw.Write(e.payload); err != nil {
			_ = f.Close()
			return err
		}
		if err := bw.WriteByte('\n'); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, targetPath)
}
