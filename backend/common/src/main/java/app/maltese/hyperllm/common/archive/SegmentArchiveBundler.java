package app.maltese.hyperllm.common.archive;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import tools.jackson.databind.ObjectMapper;

import java.io.BufferedOutputStream;
import java.io.ByteArrayOutputStream;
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
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.locks.ReentrantLock;
import java.util.stream.Stream;
import java.util.zip.GZIPOutputStream;

public class SegmentArchiveBundler implements AutoCloseable {

    public static final long DEFAULT_MAX_BUNDLE_BYTES = 100L * 1024L * 1024L;
    public static final Duration DEFAULT_MAX_FLUSH_INTERVAL = Duration.ofSeconds(30);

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
    private final ArchiveStore store;
    private final ObjectMapper objectMapper;
    private final Clock clock;

    private final ReentrantLock lock = new ReentrantLock();
    private final AtomicBoolean closed = new AtomicBoolean(false);
    private final Set<Path> inflightUploads = ConcurrentHashMap.newKeySet();
    private final ExecutorService uploadExecutor;
    private final ScheduledExecutorService scheduler;

    private Path activeFile;
    private OutputStream activeOut;
    private String activeKey;
    private long activeOffset;
    private Instant activeOpenedAt;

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
        this.scheduler = Executors.newSingleThreadScheduledExecutor(r -> {
            Thread t = new Thread(r, "archive-flush-" + tier.wireValue());
            t.setDaemon(true);
            return t;
        });

        recoverPendingSegments();

        long tickMs = Math.max(500L, Math.min(5_000L, maxFlushInterval.toMillis() / 2L));
        this.scheduler.scheduleWithFixedDelay(
                this::periodicFlushAndRetry, tickMs, tickMs, TimeUnit.MILLISECONDS);
    }

    public ArchivePointer append(RequestArchivePayload payload) {
        Objects.requireNonNull(payload, "payload");
        if (closed.get()) {
            throw new IllegalStateException("archive bundler is closed");
        }

        byte[] frame = compressPayload(payload);
        PendingSegment rotatedBefore = null;
        PendingSegment rotatedAfter = null;
        ArchivePointer pointer;

        lock.lock();
        try {
            if (closed.get()) {
                throw new IllegalStateException("archive bundler is closed");
            }
            if (activeFile != null
                    && activeOffset > 0
                    && activeOffset + frame.length > maxBundleBytes) {
                rotatedBefore = closeActiveSegmentLocked();
            }
            if (activeFile == null) {
                openNewSegmentLocked();
            }
            long offset = activeOffset;
            activeOut.write(frame);
            activeOffset += frame.length;
            pointer = new ArchivePointer(bucket, activeKey, offset, frame.length);

            if (activeOffset >= maxBundleBytes) {
                rotatedAfter = closeActiveSegmentLocked();
            }
        } catch (IOException e) {
            throw new IllegalStateException("failed to write archive frame to spool file", e);
        } finally {
            lock.unlock();
        }

        if (rotatedBefore != null) {
            submitUpload(rotatedBefore);
        }
        if (rotatedAfter != null) {
            submitUpload(rotatedAfter);
        }
        return pointer;
    }

    public void flushSync() {
        PendingSegment rotated = null;
        lock.lock();
        try {
            if (activeFile != null && activeOffset > 0) {
                rotated = closeActiveSegmentLocked();
            }
        } catch (IOException e) {
            throw new IllegalStateException("failed to flush active archive segment", e);
        } finally {
            lock.unlock();
        }

        List<Future<?>> futures = new ArrayList<>();
        if (rotated != null) {
            futures.add(submitUpload(rotated));
        }
        for (Path ready : listReadyFiles()) {
            futures.add(submitExistingReadyFile(ready));
        }
        for (Future<?> future : futures) {
            try {
                future.get(30, TimeUnit.SECONDS);
            } catch (Exception e) {
                log.warn("Archive flush upload failed for tier '{}': {}", tier.wireValue(), e.getMessage());
            }
        }
    }

    private void periodicFlushAndRetry() {
        if (closed.get()) {
            return;
        }
        PendingSegment expired = null;
        lock.lock();
        try {
            if (activeFile != null
                    && activeOffset > 0
                    && !Duration.between(activeOpenedAt, clock.instant())
                            .minus(maxFlushInterval)
                            .isNegative()) {
                expired = closeActiveSegmentLocked();
            }
        } catch (IOException e) {
            log.warn("Failed to rotate expired archive segment for tier '{}': {}",
                    tier.wireValue(), e.getMessage());
        } finally {
            lock.unlock();
        }
        if (expired != null) {
            submitUpload(expired);
        }
        for (Path ready : listReadyFiles()) {
            submitExistingReadyFile(ready);
        }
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

    private void openNewSegmentLocked() throws IOException {
        Instant now = clock.instant();
        String date = DATE_FORMAT.format(now);
        String segmentId = UUID.randomUUID().toString();
        String baseName = date + NAME_SEP + nodeId + NAME_SEP + segmentId;
        this.activeKey = buildObjectKey(date, nodeId, segmentId);
        this.activeFile = tierDir.resolve(baseName + PART_SUFFIX);
        this.activeOut = new BufferedOutputStream(
                Files.newOutputStream(
                        activeFile, StandardOpenOption.CREATE_NEW, StandardOpenOption.WRITE),
                64 * 1024);
        this.activeOffset = 0L;
        this.activeOpenedAt = now;
    }

    private PendingSegment closeActiveSegmentLocked() throws IOException {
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

    private byte[] compressPayload(RequestArchivePayload payload) {
        byte[] json = objectMapper.writeValueAsBytes(payload);
        ByteArrayOutputStream baos = new ByteArrayOutputStream(Math.max(256, json.length / 2));
        try (GZIPOutputStream gzip = new GZIPOutputStream(baos)) {
            gzip.write(json);
        } catch (IOException e) {
            throw new IllegalStateException("failed to gzip archive payload", e);
        }
        return baos.toByteArray();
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
        scheduler.shutdownNow();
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

    private record PendingSegment(Path file, String key) {
    }

    private static final class CompletableFutureHolder {
        private static final Future<?> DONE = java.util.concurrent.CompletableFuture.completedFuture(null);
    }
}
