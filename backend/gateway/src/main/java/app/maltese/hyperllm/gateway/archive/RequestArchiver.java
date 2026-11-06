package app.maltese.hyperllm.gateway.archive;

import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.RequestArchivePayload;

public interface RequestArchiver {

    /**
     * Archives a single request/response payload and returns its byte-range pointer,
     * or {@code null} when archiving is disabled or temporarily unavailable.
     */
    ArchivePointer archive(RequestArchivePayload payload);
}
