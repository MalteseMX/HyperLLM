package app.maltese.hyperllm.common.archive;

import java.util.Objects;

/**
 * Byte-range locator for an archived record stored inside a Zstd-compressed
 * micro-block within a segment object.
 *
 * <p>{@code offset} and {@code length} locate the compressed Zstd micro-block
 * in the segment object; {@code recordOffset} and {@code recordLength} locate
 * the record's byte slice inside the decompressed block (when {@code recordLength == 0},
 * the entire decompressed block is the record).</p>
 */
public record ArchivePointer(
        String bucket,
        String key,
        long offset,
        int length,
        int recordOffset,
        int recordLength
) {

    public ArchivePointer {
        Objects.requireNonNull(bucket, "bucket");
        Objects.requireNonNull(key, "key");
        if (offset < 0) {
            throw new IllegalArgumentException("offset must be >= 0");
        }
        if (length <= 0) {
            throw new IllegalArgumentException("length must be > 0");
        }
        if (recordOffset < 0) {
            throw new IllegalArgumentException("recordOffset must be >= 0");
        }
        if (recordLength < 0) {
            throw new IllegalArgumentException("recordLength must be >= 0");
        }
    }

    public ArchivePointer(String bucket, String key, long offset, int length) {
        this(bucket, key, offset, length, 0, 0);
    }

    public boolean sameBlock(ArchivePointer other) {
        return other != null
                && offset == other.offset
                && length == other.length
                && bucket.equals(other.bucket)
                && key.equals(other.key);
    }
}
