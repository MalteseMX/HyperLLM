package app.maltese.hyperllm.common.archive;

import com.github.luben.zstd.Zstd;
import tools.jackson.databind.ObjectMapper;

import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.Arrays;

public interface ArchiveStore {

    int MAX_DECOMPRESSED_BLOCK_BYTES = 64 * 1024 * 1024;

    void ensureBucketAndLifecycle(String bucket);

    void uploadSegment(String bucket, String key, Path segmentFile);

    byte[] downloadRange(String bucket, String key, long offset, int length);

    default byte[] readRecord(ArchivePointer pointer) {
        byte[] block = readDecompressedBlock(pointer);
        return sliceRecord(block, pointer);
    }

    default RequestArchivePayload readPayload(ArchivePointer pointer, ObjectMapper objectMapper) {
        return readPayload(null, pointer, objectMapper);
    }

    default RequestArchivePayload readPayload(
            ArchivePointer requestPointer,
            ArchivePointer metadataPointer,
            ObjectMapper objectMapper
    ) {
        if (metadataPointer == null) {
            return null;
        }
        byte[] metaBlock = readDecompressedBlock(metadataPointer);
        int metaOff = metadataPointer.recordOffset();
        int metaLen = resolveRecordLength(metaBlock, metadataPointer);
        RequestArchivePayload payload = objectMapper.readValue(
                metaBlock, metaOff, metaLen, RequestArchivePayload.class);
        if (requestPointer == null) {
            return payload;
        }
        byte[] reqBlock = requestPointer.sameBlock(metadataPointer)
                ? metaBlock
                : readDecompressedBlock(requestPointer);
        int reqOff = requestPointer.recordOffset();
        int reqLen = resolveRecordLength(reqBlock, requestPointer);
        String requestBody = new String(reqBlock, reqOff, reqLen, StandardCharsets.UTF_8);
        return payload.withRequestBody(requestBody);
    }

    private byte[] readDecompressedBlock(ArchivePointer pointer) {
        byte[] compressed = downloadRange(
                pointer.bucket(), pointer.key(), pointer.offset(), pointer.length());
        long contentSize = Zstd.getFrameContentSize(compressed);
        if (contentSize < 0 || contentSize > MAX_DECOMPRESSED_BLOCK_BYTES) {
            throw new IllegalStateException(
                    "invalid zstd archive block at " + pointer.key()
                            + "@" + pointer.offset() + "+" + pointer.length()
                            + " (contentSize=" + contentSize + ")");
        }
        byte[] decompressed = new byte[(int) contentSize];
        long result = Zstd.decompress(decompressed, compressed);
        if (Zstd.isError(result)) {
            throw new IllegalStateException(
                    "failed to decompress zstd archive block at " + pointer.key()
                            + "@" + pointer.offset() + "+" + pointer.length()
                            + ": " + Zstd.getErrorName(result));
        }
        return decompressed;
    }

    private static byte[] sliceRecord(byte[] block, ArchivePointer pointer) {
        int off = pointer.recordOffset();
        int len = resolveRecordLength(block, pointer);
        if (off == 0 && len == block.length) {
            return block;
        }
        return Arrays.copyOfRange(block, off, off + len);
    }

    private static int resolveRecordLength(byte[] block, ArchivePointer pointer) {
        int off = pointer.recordOffset();
        int len = pointer.recordLength() == 0 ? block.length - off : pointer.recordLength();
        if (off < 0 || len < 0 || off + len > block.length) {
            throw new IllegalStateException(
                    "archive record bounds out of range: offset=" + off
                            + " length=" + len + " blockSize=" + block.length);
        }
        return len;
    }
}
