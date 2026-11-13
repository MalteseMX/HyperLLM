package app.maltese.hyperllm.common.archive;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import tools.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

import static org.assertj.core.api.Assertions.assertThat;

class SegmentArchiveBundlerTest {

    private final ObjectMapper objectMapper = new ObjectMapper();

    @Test
    void bundlesMultipleRecordsAndReadsEachIndependentlyByByteRange(@TempDir Path spoolDir) {
        InMemoryArchiveStore store = new InMemoryArchiveStore();
        Clock fixedClock = Clock.fixed(Instant.parse("2026-04-01T10:00:00Z"), ZoneOffset.UTC);

        try (SegmentArchiveBundler bundler = new SegmentArchiveBundler(
                "hyperllm-archive",
                RetentionTier.STANDARD,
                "gw-1",
                spoolDir,
                1024 * 1024,
                Duration.ofSeconds(60),
                store,
                objectMapper,
                fixedClock)) {

            RequestArchivePayload first = samplePayload("hello first", false);
            RequestArchivePayload second = samplePayload("hello second with tool", false);

            ArchivePointer p1 = bundler.append(first);
            ArchivePointer p2 = bundler.append(second);

            assertThat(p1.key()).startsWith("standard/dt=2026-04-01/gw-1-").endsWith(".seg");
            assertThat(p2.key()).isEqualTo(p1.key());
            assertThat(p1.offset()).isZero();
            assertThat(p2.offset()).isEqualTo(p1.length());

            bundler.flushSync();

            assertThat(store.objects).hasSize(1);
            RequestArchivePayload read1 = store.readPayload(p1, objectMapper);
            RequestArchivePayload read2 = store.readPayload(p2, objectMapper);

            assertThat(read1).isEqualTo(first);
            assertThat(read2).isEqualTo(second);
        }

        assertThat(Files.exists(spoolDir.resolve("standard"))).isTrue();
        try (var files = Files.list(spoolDir.resolve("standard"))) {
            assertThat(files.toList()).isEmpty();
        } catch (IOException e) {
            throw new RuntimeException(e);
        }
    }

    @Test
    void batchesAsyncRecordsIntoSingleZstdMicroBlockAndMergesSameBlockRangeRead(@TempDir Path spoolDir) throws Exception {
        InMemoryArchiveStore store = new InMemoryArchiveStore();
        Clock fixedClock = Clock.fixed(Instant.parse("2026-04-01T10:00:00Z"), ZoneOffset.UTC);

        try (SegmentArchiveBundler bundler = new SegmentArchiveBundler(
                "hyperllm-archive",
                RetentionTier.STANDARD,
                "gw-batch",
                spoolDir,
                10 * 1024 * 1024,
                Duration.ofSeconds(60),
                2 * 1024 * 1024,
                Duration.ofMillis(40),
                16 * 1024 * 1024,
                1,
                store,
                objectMapper,
                fixedClock)) {

            String rawReq = "{\"model\":\"bench\",\"messages\":[{\"role\":\"user\",\"content\":\""
                    + "repeated context ".repeat(1000) + "\"}]}";
            RequestArchivePayload full = samplePayload("reply body", false).withRequestBody(rawReq);
            RequestArchivePayload metaOnly = full.withRequestBody(null);

            byte[] reqBytes = rawReq.getBytes(StandardCharsets.UTF_8);
            byte[] metaBytes = objectMapper.writeValueAsBytes(metaOnly);

            CompletableFuture<ArchivePointer> reqFuture = bundler.appendAsync(reqBytes);
            CompletableFuture<ArchivePointer> metaFuture = bundler.appendAsync(metaBytes);

            ArchivePointer reqPtr = reqFuture.get(5, TimeUnit.SECONDS);
            ArchivePointer metaPtr = metaFuture.get(5, TimeUnit.SECONDS);

            assertThat(reqPtr).isNotNull();
            assertThat(metaPtr).isNotNull();
            assertThat(reqPtr.sameBlock(metaPtr)).isTrue();
            assertThat(reqPtr.recordOffset()).isZero();
            assertThat(reqPtr.recordLength()).isEqualTo(reqBytes.length);
            assertThat(metaPtr.recordOffset()).isEqualTo(reqBytes.length);
            assertThat(metaPtr.recordLength()).isEqualTo(metaBytes.length);
            assertThat(bundler.queuedBytes()).isZero();

            bundler.flushSync();

            store.downloadCalls.set(0);
            RequestArchivePayload reconstructed = store.readPayload(reqPtr, metaPtr, objectMapper);
            assertThat(reconstructed).isEqualTo(full);
            // Same-block optimization: only 1 S3 range download needed for both request and metadata!
            assertThat(store.downloadCalls.get()).isEqualTo(1);
        }
    }

    @Test
    void readsSplitRequestAndResponseAcrossDifferentBlocks(@TempDir Path spoolDir) throws Exception {
        InMemoryArchiveStore store = new InMemoryArchiveStore();
        Clock fixedClock = Clock.fixed(Instant.parse("2026-04-01T10:00:00Z"), ZoneOffset.UTC);

        try (SegmentArchiveBundler bundler = new SegmentArchiveBundler(
                "hyperllm-archive",
                RetentionTier.STANDARD,
                "gw-split",
                spoolDir,
                10 * 1024 * 1024,
                Duration.ofSeconds(60),
                1024,
                Duration.ofMillis(10),
                16 * 1024 * 1024,
                1,
                store,
                objectMapper,
                fixedClock)) {

            String rawReq = "{\"prompt\":\"" + "x".repeat(2048) + "\"}";
            RequestArchivePayload full = samplePayload("later response", false).withRequestBody(rawReq);
            RequestArchivePayload metaOnly = full.withRequestBody(null);

            ArchivePointer reqPtr = bundler.appendAsync(rawReq.getBytes(StandardCharsets.UTF_8))
                    .get(5, TimeUnit.SECONDS);
            ArchivePointer metaPtr = bundler.appendAsync(objectMapper.writeValueAsBytes(metaOnly))
                    .get(5, TimeUnit.SECONDS);

            assertThat(reqPtr.sameBlock(metaPtr)).isFalse();
            bundler.flushSync();

            RequestArchivePayload reconstructed = store.readPayload(reqPtr, metaPtr, objectMapper);
            assertThat(reconstructed).isEqualTo(full);
        }
    }

    @Test
    void dropsRecordsWhenByteBudgetIsExceededWithoutBlocking(@TempDir Path spoolDir) throws Exception {
        InMemoryArchiveStore store = new InMemoryArchiveStore();

        try (SegmentArchiveBundler bundler = new SegmentArchiveBundler(
                "hyperllm-archive",
                RetentionTier.STANDARD,
                "gw-budget",
                spoolDir,
                10 * 1024 * 1024,
                Duration.ofSeconds(60),
                1024 * 1024,
                Duration.ofMillis(50),
                1024, // 1KB byte budget
                1,
                store,
                objectMapper,
                Clock.systemUTC())) {

            // Single record exceeding entire byte budget is immediately dropped
            ArchivePointer dropped = bundler.appendAsync(new byte[2048]).get(2, TimeUnit.SECONDS);
            assertThat(dropped).isNull();
            assertThat(bundler.droppedCount()).isEqualTo(1);
            assertThat(bundler.queuedBytes()).isZero();
        }
    }

    @Test
    void rotatesSegmentWhenMaxBundleBytesIsReached(@TempDir Path spoolDir) throws Exception {
        InMemoryArchiveStore store = new InMemoryArchiveStore();
        Clock fixedClock = Clock.fixed(Instant.parse("2026-04-01T10:00:00Z"), ZoneOffset.UTC);

        try (SegmentArchiveBundler bundler = new SegmentArchiveBundler(
                "hyperllm-archive",
                RetentionTier.ZDR,
                "gw-2",
                spoolDir,
                200,
                Duration.ofSeconds(60),
                store,
                objectMapper,
                fixedClock)) {

            RequestArchivePayload p1Payload = samplePayload("a".repeat(200), true);
            RequestArchivePayload p2Payload = samplePayload("b".repeat(200), true);
            RequestArchivePayload p3Payload = samplePayload("c".repeat(200), true);

            ArchivePointer p1 = bundler.append(p1Payload);
            ArchivePointer p2 = bundler.append(p2Payload);
            ArchivePointer p3 = bundler.append(p3Payload);

            assertThat(p1.key()).startsWith("zdr/dt=2026-04-01/gw-2-");
            assertThat(p2.key()).isNotEqualTo(p1.key());
            assertThat(p3.key()).isNotEqualTo(p2.key());

            bundler.flushSync();

            assertThat(store.objects).hasSize(3);
            assertThat(store.readPayload(p1, objectMapper)).isEqualTo(p1Payload);
            assertThat(store.readPayload(p2, objectMapper)).isEqualTo(p2Payload);
            assertThat(store.readPayload(p3, objectMapper)).isEqualTo(p3Payload);
        }
    }

    @Test
    void recoversLeftoverReadyFilesAfterUploadOutage(@TempDir Path spoolDir) throws Exception {
        InMemoryArchiveStore store = new InMemoryArchiveStore();
        store.failNextUploads.set(1);

        RequestArchivePayload payload = samplePayload("survives crash", true);
        ArchivePointer pointer;

        try (SegmentArchiveBundler bundler1 = new SegmentArchiveBundler(
                "hyperllm-archive",
                RetentionTier.ZDR,
                "gw-crash",
                spoolDir,
                1024 * 1024,
                Duration.ofSeconds(60),
                store,
                objectMapper)) {
            pointer = bundler1.append(payload);
        }

        // Upload failed during shutdown flush, so the .ready file must remain on disk
        assertThat(store.objects).isEmpty();

        try (SegmentArchiveBundler bundler2 = new SegmentArchiveBundler(
                "hyperllm-archive",
                RetentionTier.ZDR,
                "gw-crash",
                spoolDir,
                1024 * 1024,
                Duration.ofSeconds(60),
                store,
                objectMapper)) {
            bundler2.flushSync();
        }

        assertThat(store.objects).containsKey(pointer.key());
        assertThat(store.readPayload(pointer, objectMapper)).isEqualTo(payload);
    }

    private static RequestArchivePayload samplePayload(String text, boolean zdr) {
        RetentionTier tier = RetentionTier.resolve(zdr, false);
        return new RequestArchivePayload(
                UUID.randomUUID(),
                Instant.parse("2026-04-01T10:00:00.123Z"),
                UUID.randomUUID(),
                UUID.randomUUID(),
                UUID.randomUUID(),
                "smart-chat",
                "openai_chat",
                "openai_chat",
                true,
                zdr,
                false,
                tier.wireValue(),
                200,
                "success",
                null,
                "{\"model\":\"smart-chat\",\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}",
                new RequestArchivePayload.ArchivedResponse(
                        text,
                        "step-1",
                        List.of(new RequestArchivePayload.ToolCall("call_1", "lookup", "{\"q\":1}")),
                        "stop",
                        null,
                        null));
    }

    private static final class InMemoryArchiveStore implements ArchiveStore {
        private final Map<String, byte[]> objects = new ConcurrentHashMap<>();
        private final AtomicInteger failNextUploads = new AtomicInteger(0);
        private final AtomicInteger downloadCalls = new AtomicInteger(0);

        @Override
        public void ensureBucketAndLifecycle(String bucket) {
        }

        @Override
        public void uploadSegment(String bucket, String key, Path segmentFile) {
            if (failNextUploads.getAndDecrement() > 0) {
                throw new IllegalStateException("simulated upload outage");
            }
            try {
                objects.put(key, Files.readAllBytes(segmentFile));
            } catch (IOException e) {
                throw new RuntimeException(e);
            }
        }

        @Override
        public byte[] downloadRange(String bucket, String key, long offset, int length) {
            downloadCalls.incrementAndGet();
            byte[] data = objects.get(key);
            if (data == null) {
                throw new IllegalArgumentException("missing key: " + key);
            }
            return Arrays.copyOfRange(data, (int) offset, (int) offset + length);
        }
    }
}
