package app.maltese.hyperllm.common.archive;

import tools.jackson.databind.ObjectMapper;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.nio.file.Path;
import java.util.zip.GZIPInputStream;

public interface ArchiveStore {

    void ensureBucketAndLifecycle(String bucket);

    void uploadSegment(String bucket, String key, Path segmentFile);

    byte[] downloadRange(String bucket, String key, long offset, int length);

    default RequestArchivePayload readPayload(ArchivePointer pointer, ObjectMapper objectMapper) {
        byte[] compressed = downloadRange(
                pointer.bucket(), pointer.key(), pointer.offset(), pointer.length());
        try (GZIPInputStream gzip = new GZIPInputStream(new ByteArrayInputStream(compressed))) {
            byte[] jsonBytes = gzip.readAllBytes();
            return objectMapper.readValue(jsonBytes, RequestArchivePayload.class);
        } catch (IOException e) {
            throw new IllegalStateException(
                    "failed to decompress archived payload at " + pointer.key()
                            + "@" + pointer.offset() + "+" + pointer.length(), e);
        }
    }
}
