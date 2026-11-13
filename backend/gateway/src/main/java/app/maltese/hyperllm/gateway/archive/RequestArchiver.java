package app.maltese.hyperllm.gateway.archive;

import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.RequestArchivePayload;
import app.maltese.hyperllm.common.archive.RetentionTier;

import java.util.concurrent.CompletableFuture;

public interface RequestArchiver {

    /**
     * Returns whether payload archiving is active. Callers may omit retaining
     * raw request bodies and assembling streaming responses when this returns {@code false}.
     */
    default boolean isEnabled() {
        return true;
    }

    /**
     * Non-blocking submission of raw UTF-8 inbound request bytes for immediate micro-block
     * Zstd spooling so the gateway does not retain large request bodies across SSE stream lifetimes.
     */
    default CompletableFuture<ArchivePointer> archiveRequestBody(
            RetentionTier tier,
            byte[] rawUtf8Body
    ) {
        return CompletableFuture.completedFuture(null);
    }

    /**
     * Non-blocking submission of request metadata and response payload (with {@code requestBody == null})
     * for micro-block Zstd spooling.
     */
    default CompletableFuture<ArchivePointer> archiveMetadata(
            RequestArchivePayload metadataPayload
    ) {
        return CompletableFuture.completedFuture(archive(metadataPayload));
    }

    /**
     * Archives a single request/response payload synchronously and returns its byte-range pointer,
     * or {@code null} when archiving is disabled or temporarily unavailable.
     */
    ArchivePointer archive(RequestArchivePayload payload);
}
