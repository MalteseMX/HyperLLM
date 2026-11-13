package app.maltese.hyperllm.gateway.archive;

import app.maltese.hyperllm.common.archive.ArchivePointer;
import app.maltese.hyperllm.common.archive.RequestArchivePayload;
import app.maltese.hyperllm.common.archive.RetentionTier;
import app.maltese.hyperllm.common.archive.RustFsArchiveClient;
import app.maltese.hyperllm.common.archive.SegmentArchiveBundler;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.stereotype.Service;
import tools.jackson.databind.ObjectMapper;

import java.nio.file.Path;
import java.time.Clock;
import java.util.EnumMap;
import java.util.Map;
import java.util.concurrent.CompletableFuture;

@Service
public class RustFsRequestArchiver implements RequestArchiver, DisposableBean {

    private static final Logger log = LoggerFactory.getLogger(RustFsRequestArchiver.class);

    private final boolean enabled;
    private final ObjectMapper objectMapper;
    private final RustFsArchiveClient client;
    private final Map<RetentionTier, SegmentArchiveBundler> bundlers;

    public RustFsRequestArchiver(ArchiveProperties properties, ObjectMapper objectMapper) {
        this.enabled = properties.isEnabled();
        this.objectMapper = objectMapper;
        if (!this.enabled) {
            this.client = null;
            this.bundlers = Map.of();
            log.info("Request payload archiving is disabled");
            return;
        }

        this.client = new RustFsArchiveClient(
                properties.getEndpoint(),
                properties.getAccessKey(),
                properties.getSecretKey(),
                properties.getRegion());

        try {
            this.client.ensureBucketAndLifecycle(properties.getBucket());
        } catch (RuntimeException e) {
            log.warn("Could not initialize archive bucket '{}' at startup (segments will spool locally): {}",
                    properties.getBucket(), e.getMessage());
        }

        Path spoolDir = Path.of(properties.getSpoolDir());
        EnumMap<RetentionTier, SegmentArchiveBundler> map = new EnumMap<>(RetentionTier.class);
        for (RetentionTier tier : RetentionTier.values()) {
            map.put(tier, new SegmentArchiveBundler(
                    properties.getBucket(),
                    tier,
                    properties.getNodeId(),
                    spoolDir,
                    properties.getMaxBundleBytes(),
                    properties.getFlushInterval(),
                    properties.getMaxBlockRawBytes(),
                    properties.getMaxBlockLinger(),
                    properties.getMaxQueuedBytes(),
                    properties.getCompressionLevel(),
                    client,
                    objectMapper,
                    Clock.systemUTC()));
        }
        this.bundlers = map;
        log.info("Request payload archiving enabled: endpoint={}, bucket={}, maxBundleBytes={}, flushInterval={}, maxBlockRawBytes={}, maxBlockLinger={}, maxQueuedBytes={}, zstdLevel={}",
                properties.getEndpoint(), properties.getBucket(),
                properties.getMaxBundleBytes(), properties.getFlushInterval(),
                properties.getMaxBlockRawBytes(), properties.getMaxBlockLinger(),
                properties.getMaxQueuedBytes(), properties.getCompressionLevel());
    }

    @Override
    public boolean isEnabled() {
        return enabled;
    }

    @Override
    public CompletableFuture<ArchivePointer> archiveRequestBody(
            RetentionTier tier,
            byte[] rawUtf8Body
    ) {
        if (!enabled || tier == null || rawUtf8Body == null || rawUtf8Body.length == 0) {
            return CompletableFuture.completedFuture(null);
        }
        SegmentArchiveBundler bundler = bundlers.get(tier);
        if (bundler == null) {
            return CompletableFuture.completedFuture(null);
        }
        try {
            return bundler.appendAsync(rawUtf8Body);
        } catch (RuntimeException e) {
            log.error("Failed to enqueue request body archive for tier '{}': {}",
                    tier.wireValue(), e.getMessage());
            return CompletableFuture.completedFuture(null);
        }
    }

    @Override
    public CompletableFuture<ArchivePointer> archiveMetadata(
            RequestArchivePayload metadataPayload
    ) {
        if (!enabled || metadataPayload == null) {
            return CompletableFuture.completedFuture(null);
        }
        try {
            RetentionTier tier = RetentionTier.fromWire(metadataPayload.retentionTier());
            SegmentArchiveBundler bundler = bundlers.get(tier);
            if (bundler == null) {
                return CompletableFuture.completedFuture(null);
            }
            byte[] json = objectMapper.writeValueAsBytes(metadataPayload);
            return bundler.appendAsync(json);
        } catch (RuntimeException e) {
            log.error("Failed to enqueue metadata archive for request {}: {}",
                    metadataPayload.requestId(), e.getMessage());
            return CompletableFuture.completedFuture(null);
        }
    }

    @Override
    public ArchivePointer archive(RequestArchivePayload payload) {
        if (!enabled || payload == null) {
            return null;
        }
        try {
            RetentionTier tier = RetentionTier.fromWire(payload.retentionTier());
            SegmentArchiveBundler bundler = bundlers.get(tier);
            if (bundler == null) {
                return null;
            }
            return bundler.append(payload);
        } catch (RuntimeException e) {
            log.error("Failed to archive request {}: {}", payload.requestId(), e.getMessage());
            return null;
        }
    }

    @Override
    public void destroy() {
        for (SegmentArchiveBundler bundler : bundlers.values()) {
            try {
                bundler.close();
            } catch (RuntimeException e) {
                log.warn("Failed closing archive bundler: {}", e.getMessage());
            }
        }
        if (client != null) {
            client.close();
        }
    }
}
