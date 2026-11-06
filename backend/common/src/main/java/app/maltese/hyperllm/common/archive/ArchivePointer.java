package app.maltese.hyperllm.common.archive;

import java.util.Objects;

public record ArchivePointer(
        String bucket,
        String key,
        long offset,
        int length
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
    }
}
