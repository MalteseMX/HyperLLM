package app.maltese.hyperllm.gateway.archive;

import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.RequestArchivePayload;

public interface RequestArchiver {

    /**
     * Returns whether payload archiving is active. Callers may omit retaining
     * raw request bodies when this returns {@code false}.
     */
    default boolean isEnabled() {
        return true;
    }

    /**
     * Archives a single request/response payload and returns its byte-range pointer,
     * or {@code null} when archiving is disabled or temporarily unavailable.
     */
    ArchivePointer archive(RequestArchivePayload payload);
}
