package app.maltese.hyperllm.common.archive;

import com.github.luben.zstd.Zstd;
import com.github.luben.zstd.ZstdCompressCtx;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import tools.jackson.databind.ObjectMapper;

import java.io.BufferedOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.nio.file.StandardOpenOption;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.List;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicLong;
import java.util.stream.Stream;

/**
 * Micro-block Zstd archive bundler for a single {@link RetentionTier}.
 *
 * <p>Callers submit raw UTF-8 record bytes via non-blocking {@link #appendAsync(byte[])}
 * under a strict {@code maxQueuedBytes} memory ceiling. A dedicated single writer thread
 * batches records up to {@code maxBlockRawBytes} (default 2 MiB) or {@code maxBlockLinger}
 * (default 50 ms), compresses the entire micro-block in a single Zstd frame using a reused
 * {@link ZstdCompressCtx}, appends it sequentially to the local spool segment, completes all
 * record {@link ArchivePointer} futures, and releases raw input buffers immediately.</p>
 */
public class SegmentArchiveBundler implements AutoCloseable {

    public static final long DEFAULT_MAX_BUNDLE_BYTES = 100L * 1024L * 1024L;
    public static final Duration DEFAULT_MAX_FLUSH_INTERVAL = Duration.ofSeconds(30);
    public static final int DEFAULT_MAX_BLOCK_RAW_BYTES = 2 * 1024 * 1024;
    public static final Duration DEFAULT_MAX_BLOCK_LINGER = Duration.ofMillis(50);
    public static final long DEFAULT_MAX_QUEUED_BYTES = 64L * 1024L * 1024L;
    public static final int DEFAULT_COMPRESSION_LEVEL = 1;

    private static final Logger log = LoggerFactory.getLogger(SegmentArchiveBundler.class);
    private static final DateTimeFormatter DATE_FORMAT =
            DateTimeFormatter.ofPattern("yyyy-MM-dd").withZone(ZoneOffset.UTC);
    private static final String PART_SUFFIX = ".part";
    private static final String READY_SUFFIX = ".ready";
    private static final String NAME_SEP = "__";

    private final String bucket;
    private final RetentionTier tier;
    private final String nodeId;
    private final Path tierDir;
    private final long maxBundleBytes;
    private final Duration maxFlushInterval;
    private final int maxBlockRawBytes;
    private final long maxBlockLingerNanos;
    private final long maxQueuedBytes;
    private final int compressionLevel;
    private final ArchiveStore store;
    private final ObjectMapper objectMapper;
    private final Clock clock;

    private final AtomicBoolean closed = new AtomicBoolean(false);
    private final AtomicLong queuedBytes = new AtomicLong();
    private final AtomicLong droppedCount = new AtomicLong();
    private final LinkedBlockingQueue<QueueItem> ingressQueue = new LinkedBlockingQueue<>();
    private final Set<Path> inflightUploads = ConcurrentHashMap.newKeySet();
    private final ExecutorService uploadExecutor;
    private final Thread writerThread;

    // Writer-thread-confined active segment state
    private Path activeFile;
    private OutputStream activeOut;
    private String activeKey;
    private long activeOffset;
    private Instant activeOpenedAt;
    private long lastRetryScanNs;

    public SegmentArchiveBundler(
            String bucket,
            RetentionTier tier,
            String nodeId,
            Path spoolDir,
            long maxBundleBytes,
            Duration maxFlushInterval,
            ArchiveStore store,
            ObjectMapper objectMapper
    ) {
        this(bucket, tier, nodeId, spoolDir, maxBundleBytes, maxFlushInterval,
                DEFAULT_MAX_BLOCK_RAW_BYTES, DEFAULT_MAX_BLOCK_LINGER,
                DEFAULT_MAX_QUEUED_BYTES, DEFAULT_COMPRESSION_LEVEL,
                store, objectMapper, Clock.systemUTC());
    }

    public SegmentArchiveBundler(
            String bucket,
            RetentionTier tier,
            String nodeId,
            Path spoolDir,
            long maxBundleBytes,
            Duration maxFlushInterval,
            ArchiveStore store,
            ObjectMapper objectMapper,
            Clock clock
    ) {
        this(bucket, tier, nodeId, spoolDir, maxBundleBytes, maxFlushInterval,
                DEFAULT_MAX_BLOCK_RAW_BYTES, DEFAULT_MAX_BLOCK_LINGER,
                DEFAULT_MAX_QUEUED_BYTES, DEFAULT_COMPRESSION_LEVEL,
                store, objectMapper, clock);
    }

    public SegmentArchiveBundler(
            String bucket,
            RetentionTier tier,
            String nodeId,
            Path spoolDir,
            long maxBundleBytes,
            Duration maxFlushInterval,
            int maxBlockRawBytes,
            Duration maxBlockLinger,
            long maxQueuedBytes,
            int compressionLevel,
            ArchiveStore store,
            ObjectMapper objectMapper,
            Clock clock
    ) {
        this.bucket = Objects.requireNonNull(bucket, "bucket");
        this.tier = Objects.requireNonNull(tier, "tier");
        this.nodeId = sanitizeNodeId(nodeId);
        this.tierDir = Objects.requireNonNull(spoolDir, "spoolDir").resolve(tier.wireValue());
        if (maxBundleBytes <= 0) {
            throw new IllegalArgumentException("maxBundleBytes must be > 0");
        }
        this.maxBundleBytes = maxBundleBytes;
        this.maxFlushInterval = Objects.requireNonNull(maxFlushInterval, "maxFlushInterval");
        if (maxFlushInterval.isZero() || maxFlushInterval.isNegative()) {
            throw new IllegalArgumentException("maxFlushInterval must be > 0");
        }
        if (maxBlockRawBytes <= 0) {
            throw new IllegalArgumentException("maxBlockRawBytes must be > 0");
        }
        this.maxBlockRawBytes = maxBlockRawBytes;
        Objects.requireNonNull(maxBlockLinger, "maxBlockLinger");
        if (maxBlockLinger.isNegative()) {
            throw new IllegalArgumentException("maxBlockLinger must be >= 0");
        }
        this.maxBlockLingerNanos = maxBlockLinger.toNanos();
        if (maxQueuedBytes <= 0) {
            throw new IllegalArgumentException("maxQueuedBytes must be > 0");
        }
        this.maxQueuedBytes = maxQueuedBytes;
        this.compressionLevel = compressionLevel;
        this.store = Objects.requireNonNull(store, "store");
        this.objectMapper = Objects.requireNonNull(objectMapper, "objectMapper");
        this.clock = Objects.requireNonNull(clock, "clock");

        try {
            Files.createDirectories(this.tierDir);
        } catch (IOException e) {
            throw new IllegalStateException("failed to create archive spool dir: " + this.tierDir, e);
        }

        this.uploadExecutor = Executors.newSingleThreadExecutor(r -> {
            Thread t = new Thread(r, "archive-upload-" + tier.wireValue());
            t.setDaemon(true);
            return t;
        });

        recoverPendingSegments();
        this.lastRetryScanNs = System.nanoTime();

        this.writerThread = new Thread(this::writerLoop, "archive-writer-" + tier.wireValue());
        this.writerThread.setDaemon(true);
        this.writerThread.start();
    }

    /**
     * Enqueues raw record bytes for micro-block Zstd compression without blocking the caller.
     * Returns a future that resolves to the {@link ArchivePointer} once the micro-block is
     * compressed and written to the local segment spool, or resolves to {@code null} if
     * dropped due to {@code maxQueuedBytes} backpressure.
     */
    public CompletableFuture<ArchivePointer> appendAsync(byte[] rawBytes) {
        return enqueue(rawBytes, false);
    }

    /**
     * Synchronous convenience entry point that serializes a full {@link RequestArchivePayload},
     * seals a micro-block immediately, and returns its {@link ArchivePointer}.
     */
    public ArchivePointer append(RequestArchivePayload payload) {
        Objects.requireNonNull(payload, "payload");
        if (closed.get()) {
            throw new IllegalStateException("archive bundler is closed");
        }
        byte[] json = objectMapper.writeValueAsBytes(payload);
        CompletableFuture<ArchivePointer> future = enqueue(json, true);
        try {
            return future.get();
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("interrupted waiting for archive append", e);
        } catch (ExecutionException e) {
            if (e.getCause() instanceof RuntimeException runtime) {
                throw runtime;
            }
            throw new IllegalStateException("failed archiving payload", e.getCause());
        }
    }

    public long queuedBytes() {
        return queuedBytes.get();
    }

    public long droppedCount() {
        return droppedCount.get();
    }

    public void flushSync() {
        if (!closed.get()) {
            CompletableFuture<PendingSegment> barrier = new CompletableFuture<>();
            ingressQueue.offer(new FlushBarrier(barrier));
            PendingSegment rotated;
            try {
                rotated = barrier.get(30, TimeUnit.SECONDS);
            } catch (Exception e) {
                throw new IllegalStateException("failed to flush active archive segment", e);
            }
            List<Future<?>> futures = new ArrayList<>();
            if (rotated != null) {
                futures.add(submitUpload(rotated));
            }
            for (Path ready : listReadyFiles()) {
                futures.add(submitExistingReadyFile(ready));
            }
            awaitUploads(futures);
            return;
        }
        List<Future<?>> futures = new ArrayList<>();
        for (Path ready : listReadyFiles()) {
            futures.add(submitExistingReadyFile(ready));
        }
        awaitUploads(futures);
    }

    private CompletableFuture<ArchivePointer> enqueue(byte[] rawBytes, boolean flushImmediately) {
        if (rawBytes == null || rawBytes.length == 0) {
            return CompletableFuture.completedFuture(null);
        }
        if (closed.get()) {
            throw new IllegalStateException("archive bundler is closed");
        }
        if (!tryReserveBytes(rawBytes.length)) {
            long dropped = droppedCount.incrementAndGet();
            if (dropped == 1 || dropped % 100 == 0) {
                log.warn("Archive queue byte budget full for tier '{}' (queuedBytes={}, maxQueuedBytes={}, dropped={}); skipping archive record",
                        tier.wireValue(), queuedBytes.get(), maxQueuedBytes, dropped);
            }
            return CompletableFuture.completedFuture(null);
        }
        CompletableFuture<ArchivePointer> future = new CompletableFuture<>();
        if (!ingressQueue.offer(new PendingRecord(rawBytes, flushImmediately, future))) {
            queuedBytes.addAndGet(-rawBytes.length);
            future.complete(null);
        }
        return future;
    }

    private boolean tryReserveBytes(int bytes) {
        while (true) {
            long current = queuedBytes.get();
            if (current + bytes > maxQueuedBytes) {
                return false;
            }
            if (queuedBytes.compareAndSet(current, current + bytes)) {
                return true;
            }
        }
    }

    private void writerLoop() {
        ZstdCompressCtx compressCtx = new ZstdCompressCtx();
        compressCtx.setLevel(compressionLevel);
        compressCtx.setContentSize(true);
        byte[] rawScratch = new byte[Math.min(maxBlockRawBytes, 256 * 1024)];
        byte[] compScratch = new byte[(int) Zstd.compressBound(rawScratch.length)];
        List<PendingRecord> batch = new ArrayList<>(32);
        List<FlushBarrier> barriers = new ArrayList<>(4);

        try {
            while (!closed.get() || !ingressQueue.isEmpty()) {
                QueueItem first;
                try {
                    first = ingressQueue.poll(100, TimeUnit.MILLISECONDS);
                } catch (InterruptedException e) {
                    if (closed.get()) {
                        break;
                    }
                    continue;
                }

                if (first == null) {
                    maybeRotateExpiredAndRetry();
                    continue;
                }

                batch.clear();
                barriers.clear();
                int batchRawBytes = 0;
                boolean flushNow = false;

                if (first instanceof PendingRecord rec) {
                    batch.add(rec);
                    batchRawBytes += rec.bytes.length;
                    flushNow = rec.flushImmediately;
                } else if (first instanceof FlushBarrier barrier) {
                    barriers.add(barrier);
                    flushNow = true;
                } else if (first instanceof ShutdownSentinel) {
                    break;
                }

                long deadlineNs = System.nanoTime() + maxBlockLingerNanos;
                while (!flushNow && batchRawBytes < maxBlockRawBytes && !closed.get()) {
                    long remainingNs = deadlineNs - System.nanoTime();
                    if (remainingNs <= 0L) {
                        break;
                    }
                    QueueItem next;
                    try {
                        next = ingressQueue.poll(remainingNs, TimeUnit.NANOSECONDS);
                    } catch (InterruptedException e) {
                        break;
                    }
                    if (next == null) {
                        break;
                    }
                    if (next instanceof PendingRecord rec) {
                        if (!batch.isEmpty() && batchRawBytes + rec.bytes.length > maxBlockRawBytes) {
                            // Compress current batch first, then process this record cleanly in next pass
                            rawScratch = ensureRawCapacity(rawScratch, batchRawBytes);
                            compScratch = ensureCompCapacity(compScratch, batchRawBytes);
                            flushBatch(batch, batchRawBytes, compressCtx, rawScratch, compScratch);
                            batch.clear();
                            batchRawBytes = 0;
                            deadlineNs = System.nanoTime() + maxBlockLingerNanos;
                        }
                        batch.add(rec);
                        batchRawBytes += rec.bytes.length;
                        if (rec.flushImmediately) {
                            flushNow = true;
                        }
                    } else if (next instanceof FlushBarrier barrier) {
                        barriers.add(barrier);
                        flushNow = true;
                    } else if (next instanceof ShutdownSentinel) {
                        flushNow = true;
                        break;
                    }
                }

                if (!batch.isEmpty()) {
                    rawScratch = ensureRawCapacity(rawScratch, batchRawBytes);
                    compScratch = ensureCompCapacity(compScratch, batchRawBytes);
                    flushBatch(batch, batchRawBytes, compressCtx, rawScratch, compScratch);
                    batch.clear();
                    // Trim oversized scratch buffers after an unusually large single record
                    if (rawScratch.length > maxBlockRawBytes * 2) {
                        rawScratch = new byte[maxBlockRawBytes];
                        compScratch = new byte[(int) Zstd.compressBound(rawScratch.length)];
                    }
                }

                if (!barriers.isEmpty()) {
                    PendingSegment rotated = null;
                    try {
                        if (activeFile != null && activeOffset > 0) {
                            rotated = closeActiveSegment();
                        }
                        for (FlushBarrier barrier : barriers) {
                            barrier.done.complete(rotated);
                        }
                    } catch (Throwable t) {
                        for (FlushBarrier barrier : barriers) {
                            barrier.done.completeExceptionally(t);
                        }
                    }
                } else {
                    maybeRotateExpiredAndRetry();
                }
            }

            // Final drain on shutdown
            if (activeFile != null && activeOffset > 0) {
                try {
                    PendingSegment rotated = closeActiveSegment();
                    if (rotated != null) {
                        submitUpload(rotated);
                    }
                } catch (IOException e) {
                    log.warn("Failed closing active archive segment during shutdown for tier '{}': {}",
                            tier.wireValue(), e.getMessage());
                }
            }
        } finally {
            compressCtx.close();
        }
    }

    private void flushBatch(
            List<PendingRecord> batch,
            int batchRawBytes,
            ZstdCompressCtx compressCtx,
            byte[] rawScratch,
            byte[] compScratch
    ) {
        int count = batch.size();
        int[] recordOffsets = new int[count];
        int[] recordLengths = new int[count];

        int pos = 0;
        for (int i = 0; i < count; i++) {
            PendingRecord rec = batch.get(i);
            byte[] data = rec.bytes;
            int len = data.length;
            System.arraycopy(data, 0, rawScratch, pos, len);
            recordOffsets[i] = pos;
            recordLengths[i] = len;
            pos += len;
            // Release caller's raw byte[] reference immediately before compression & disk I/O
            rec.bytes = null;
        }
        queuedBytes.addAndGet(-batchRawBytes);

        int compressedLen;
        try {
            compressedLen = compressCtx.compressByteArray(
                    compScratch, 0, compScratch.length,
                    rawScratch, 0, batchRawBytes);
            if (Zstd.isError(compressedLen)) {
                throw new IllegalStateException("zstd compression failed: "
                        + Zstd.getErrorName(compressedLen));
            }
        } catch (Throwable t) {
            for (int i = 0; i < count; i++) {
                batch.get(i).future.completeExceptionally(t);
            }
            return;
        }

        PendingSegment rotatedBefore = null;
        PendingSegment rotatedAfter = null;
        String key;
        long blockOffset;
        try {
            if (activeFile != null
                    && activeOffset > 0
                    && activeOffset + compressedLen > maxBundleBytes) {
                rotatedBefore = closeActiveSegment();
            }
            if (activeFile == null) {
                openNewSegment();
            }
            blockOffset = activeOffset;
            key = activeKey;
            activeOut.write(compScratch, 0, compressedLen);
            activeOffset += compressedLen;
            if (activeOffset >= maxBundleBytes) {
                rotatedAfter = closeActiveSegment();
            }
        } catch (Throwable t) {
            for (int i = 0; i < count; i++) {
                batch.get(i).future.completeExceptionally(t);
            }
            return;
        }

        for (int i = 0; i < count; i++) {
            batch.get(i).future.complete(new ArchivePointer(
                    bucket, key, blockOffset, compressedLen, recordOffsets[i], recordLengths[i]));
        }

        if (rotatedBefore != null) {
            submitUpload(rotatedBefore);
        }
        if (rotatedAfter != null) {
            submitUpload(rotatedAfter);
        }
    }

    private void maybeRotateExpiredAndRetry() {
        if (activeFile != null
                && activeOffset > 0
                && !Duration.between(activeOpenedAt, clock.instant())
                        .minus(maxFlushInterval)
                        .isNegative()) {
            try {
                PendingSegment expired = closeActiveSegment();
                if (expired != null) {
                    submitUpload(expired);
                }
            } catch (IOException e) {
                log.warn("Failed to rotate expired archive segment for tier '{}': {}",
                        tier.wireValue(), e.getMessage());
            }
        }
        long nowNs = System.nanoTime();
        long retryIntervalNs = Math.max(500_000_000L, Math.min(5_000_000_000L, maxFlushInterval.toNanos() / 2L));
        if (nowNs - lastRetryScanNs >= retryIntervalNs) {
            lastRetryScanNs = nowNs;
            for (Path ready : listReadyFiles()) {
                submitExistingReadyFile(ready);
            }
        }
    }

    private static byte[] ensureRawCapacity(byte[] current, int required) {
        if (current.length >= required) {
            return current;
        }
        return new byte[Math.max(required, current.length * 2)];
    }

    private static byte[] ensureCompCapacity(byte[] current, int rawBytes) {
        int bound = (int) Zstd.compressBound(rawBytes);
        if (current.length >= bound) {
            return current;
        }
        return new byte[bound];
    }

    private void recoverPendingSegments() {
        try (Stream<Path> files = Files.list(tierDir)) {
            List<Path> existing = files.filter(Files::isRegularFile).toList();
            for (Path file : existing) {
                String name = file.getFileName().toString();
                if (!name.endsWith(PART_SUFFIX) && !name.endsWith(READY_SUFFIX)) {
                    continue;
                }
                long size = Files.size(file);
                if (size == 0) {
                    Files.deleteIfExists(file);
                    continue;
                }
                Path ready = file;
                if (name.endsWith(PART_SUFFIX)) {
                    ready = tierDir.resolve(
                            name.substring(0, name.length() - PART_SUFFIX.length()) + READY_SUFFIX);
                    Files.move(file, ready, StandardCopyOption.REPLACE_EXISTING);
                }
                submitExistingReadyFile(ready);
            }
        } catch (IOException e) {
            log.warn("Failed to scan archive spool directory '{}': {}", tierDir, e.getMessage());
        }
    }

    private void openNewSegment() throws IOException {
        Instant now = clock.instant();
        String date = DATE_FORMAT.format(now);
        String segmentId = UUID.randomUUID().toString();
        String baseName = date + NAME_SEP + nodeId + NAME_SEP + segmentId;
        this.activeKey = buildObjectKey(date, nodeId, segmentId);
        this.activeFile = tierDir.resolve(baseName + PART_SUFFIX);
        this.activeOut = new BufferedOutputStream(
                Files.newOutputStream(
                        activeFile, StandardOpenOption.CREATE_NEW, StandardOpenOption.WRITE),
                256 * 1024);
        this.activeOffset = 0L;
        this.activeOpenedAt = now;
    }

    private PendingSegment closeActiveSegment() throws IOException {
        Path partFile = activeFile;
        String key = activeKey;
        long bytes = activeOffset;
        OutputStream out = activeOut;

        activeFile = null;
        activeOut = null;
        activeKey = null;
        activeOffset = 0L;
        activeOpenedAt = null;

        if (out != null) {
            out.flush();
            out.close();
        }
        if (partFile == null || bytes == 0) {
            if (partFile != null) {
                Files.deleteIfExists(partFile);
            }
            return null;
        }
        String name = partFile.getFileName().toString();
        Path readyFile = tierDir.resolve(
                name.substring(0, name.length() - PART_SUFFIX.length()) + READY_SUFFIX);
        Files.move(partFile, readyFile, StandardCopyOption.REPLACE_EXISTING);
        return new PendingSegment(readyFile, key);
    }

    private Future<?> submitUpload(PendingSegment segment) {
        if (!inflightUploads.add(segment.file())) {
            return CompletableFutureHolder.DONE;
        }
        return uploadExecutor.submit(() -> {
            try {
                if (!Files.exists(segment.file())) {
                    return;
                }
                store.uploadSegment(bucket, segment.key(), segment.file());
                Files.deleteIfExists(segment.file());
                log.debug("Uploaded archive segment '{}' to bucket '{}'", segment.key(), bucket);
            } catch (Exception e) {
                log.error("Failed to upload archive segment '{}' (will retry): {}",
                        segment.key(), e.getMessage());
            } finally {
                inflightUploads.remove(segment.file());
            }
        });
    }

    private Future<?> submitExistingReadyFile(Path readyFile) {
        String key = parseObjectKey(readyFile.getFileName().toString());
        if (key == null) {
            log.warn("Ignoring unrecognized archive spool file '{}'", readyFile);
            return CompletableFutureHolder.DONE;
        }
        return submitUpload(new PendingSegment(readyFile, key));
    }

    private List<Path> listReadyFiles() {
        try (Stream<Path> files = Files.list(tierDir)) {
            return files
                    .filter(Files::isRegularFile)
                    .filter(p -> p.getFileName().toString().endsWith(READY_SUFFIX))
                    .toList();
        } catch (IOException e) {
            return List.of();
        }
    }

    private void awaitUploads(List<Future<?>> futures) {
        for (Future<?> future : futures) {
            try {
                future.get(30, TimeUnit.SECONDS);
            } catch (Exception e) {
                log.warn("Archive flush upload failed for tier '{}': {}", tier.wireValue(), e.getMessage());
            }
        }
    }

    private String buildObjectKey(String date, String node, String segmentId) {
        return tier.keyPrefix() + "dt=" + date + "/" + node + "-" + segmentId + ".seg";
    }

    private String parseObjectKey(String fileName) {
        String base;
        if (fileName.endsWith(READY_SUFFIX)) {
            base = fileName.substring(0, fileName.length() - READY_SUFFIX.length());
        } else if (fileName.endsWith(PART_SUFFIX)) {
            base = fileName.substring(0, fileName.length() - PART_SUFFIX.length());
        } else {
            return null;
        }
        String[] parts = base.split(NAME_SEP, 3);
        if (parts.length != 3) {
            return null;
        }
        return buildObjectKey(parts[0], parts[1], parts[2]);
    }

    private static String sanitizeNodeId(String raw) {
        if (raw == null || raw.isBlank()) {
            return "node";
        }
        String cleaned = raw.replaceAll("[^a-zA-Z0-9-]", "-");
        return cleaned.isBlank() ? "node" : cleaned;
    }

    @Override
    public void close() {
        if (!closed.compareAndSet(false, true)) {
            return;
        }
        ingressQueue.offer(ShutdownSentinel.INSTANCE);
        try {
            writerThread.join(15_000L);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
        try {
            flushSync();
        } catch (RuntimeException e) {
            log.warn("Error flushing archive bundler on close: {}", e.getMessage());
        }
        uploadExecutor.shutdown();
        try {
            uploadExecutor.awaitTermination(15, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    private sealed interface QueueItem permits PendingRecord, FlushBarrier, ShutdownSentinel {
    }

    private static final class PendingRecord implements QueueItem {
        byte[] bytes;
        final boolean flushImmediately;
        final CompletableFuture<ArchivePointer> future;

        PendingRecord(byte[] bytes, boolean flushImmediately, CompletableFuture<ArchivePointer> future) {
            this.bytes = bytes;
            this.flushImmediately = flushImmediately;
            this.future = future;
        }
    }

    private record FlushBarrier(CompletableFuture<PendingSegment> done) implements QueueItem {
    }

    private static final class ShutdownSentinel implements QueueItem {
        static final ShutdownSentinel INSTANCE = new ShutdownSentinel();
    }

    private record PendingSegment(Path file, String key) {
    }

    private static final class CompletableFutureHolder {
        private static final Future<?> DONE = CompletableFuture.completedFuture(null);
    }
}
