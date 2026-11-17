package archive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/klauspost/compress/zstd"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

// MaxDecompressedBlockBytes guards against malformed Zstd frames claiming oversized allocations.
const MaxDecompressedBlockBytes uint64 = 64 << 20

// Reader performs Byte-Range fetches and Zstd micro-block decompression for Admin payload inspection.
type Reader struct {
	store ObjectStore
	pool  sync.Pool
}

func NewReader(store ObjectStore) (*Reader, error) {
	if store == nil {
		return nil, errors.New("archive ObjectStore is required")
	}
	return &Reader{
		store: store,
		pool: sync.Pool{
			New: func() any {
				dec, _ := zstd.NewReader(nil, zstd.WithDecoderMaxMemory(MaxDecompressedBlockBytes))
				return dec
			},
		},
	}, nil
}

// ReadPayload reads and reassembles metadata and request body from 1 or 2 Byte-Range requests.
// If reqPtr belongs to a 7-day ZDR segment that has expired while 30-day zdr_flagged metadata
// remains available, RequestBody is returned as nil with RequestBodyExpired=true.
func (r *Reader) ReadPayload(ctx context.Context, reqPtr, metaPtr *ArchivePointer) (*RequestArchivePayload, error) {
	if metaPtr == nil || metaPtr.Key == "" || metaPtr.Length == 0 {
		return nil, domain.NewError(domain.ErrNotFound, "archived response metadata not available")
	}

	metaCompressed, err := r.store.GetRange(ctx, metaPtr.Bucket, metaPtr.Key, metaPtr.Offset, metaPtr.Length)
	if err != nil {
		return nil, err
	}
	metaBlock, err := r.decompressMicroBlock(metaCompressed)
	if err != nil {
		return nil, err
	}
	metaRecord, err := sliceRecord(metaBlock, metaPtr.RecordOffset, metaPtr.RecordLength)
	if err != nil {
		return nil, err
	}

	var payload RequestArchivePayload
	if err := json.Unmarshal(metaRecord, &payload); err != nil {
		return nil, fmt.Errorf("decode archived metadata: %w", err)
	}

	if reqPtr != nil && reqPtr.Key != "" && reqPtr.Length > 0 {
		var reqBlock []byte
		if reqPtr.SameBlock(metaPtr) {
			reqBlock = metaBlock
		} else {
			reqCompressed, getErr := r.store.GetRange(ctx, reqPtr.Bucket, reqPtr.Key, reqPtr.Offset, reqPtr.Length)
			if getErr != nil {
				if errors.Is(getErr, domain.ErrNotFound) {
					payload.RequestBody = nil
					payload.RequestBodyExpired = true
					return &payload, nil
				}
				return nil, getErr
			}
			reqBlock, err = r.decompressMicroBlock(reqCompressed)
			if err != nil {
				return nil, err
			}
		}

		reqRecord, sliceErr := sliceRecord(reqBlock, reqPtr.RecordOffset, reqPtr.RecordLength)
		if sliceErr != nil {
			return nil, sliceErr
		}
		bodyStr := string(reqRecord)
		payload.RequestBody = &bodyStr
		payload.RequestBodyExpired = false
	}

	return &payload, nil
}

func (r *Reader) decompressMicroBlock(compressed []byte) ([]byte, error) {
	var hdr zstd.Header
	if err := hdr.Decode(compressed); err != nil {
		return nil, fmt.Errorf("invalid zstd micro-block header: %w", err)
	}
	if hdr.HasFCS && (hdr.FrameContentSize == 0 || hdr.FrameContentSize > MaxDecompressedBlockBytes) {
		return nil, fmt.Errorf("invalid zstd frame content size %d", hdr.FrameContentSize)
	}

	dec := r.pool.Get().(*zstd.Decoder)
	defer r.pool.Put(dec)

	initCap := uint64(4096)
	if hdr.HasFCS {
		initCap = hdr.FrameContentSize
	}
	dst := make([]byte, 0, initCap)
	decompressed, err := dec.DecodeAll(compressed, dst)
	if err != nil {
		return nil, fmt.Errorf("decompress zstd micro-block: %w", err)
	}
	if uint64(len(decompressed)) > MaxDecompressedBlockBytes {
		return nil, fmt.Errorf("decompressed micro-block exceeds limit %d", MaxDecompressedBlockBytes)
	}
	return decompressed, nil
}

func sliceRecord(block []byte, offset, length uint32) ([]byte, error) {
	end := uint64(offset) + uint64(length)
	if end > uint64(len(block)) {
		return nil, fmt.Errorf("archive record bounds [%d:%d] exceed micro-block size %d", offset, end, len(block))
	}
	return block[offset:end], nil
}
