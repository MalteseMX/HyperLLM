package app.maltese.hyperllm.gateway.archive;

import app.maltese.hyperllm.common.archive.SegmentArchiveBundler;
import org.springframework.boot.context.properties.ConfigurationProperties;

import java.time.Duration;

@ConfigurationProperties(prefix = "hyperllm.archive")
public class ArchiveProperties {

    private boolean enabled = true;
    private String endpoint = "http://localhost:9000";
    private String bucket = "hyperllm-archive";
    private String accessKey = "hyperllm";
    private String secretKey = "hyperllm-secret";
    private String region = "us-east-1";
    private String nodeId = "gateway-1";
    private String spoolDir = System.getProperty("java.io.tmpdir") + "/hyperllm-archive-spool";
    private long maxBundleBytes = SegmentArchiveBundler.DEFAULT_MAX_BUNDLE_BYTES;
    private Duration flushInterval = SegmentArchiveBundler.DEFAULT_MAX_FLUSH_INTERVAL;
    private int maxBlockRawBytes = SegmentArchiveBundler.DEFAULT_MAX_BLOCK_RAW_BYTES;
    private Duration maxBlockLinger = SegmentArchiveBundler.DEFAULT_MAX_BLOCK_LINGER;
    private long maxQueuedBytes = SegmentArchiveBundler.DEFAULT_MAX_QUEUED_BYTES;
    private int compressionLevel = SegmentArchiveBundler.DEFAULT_COMPRESSION_LEVEL;

    public boolean isEnabled() {
        return enabled;
    }

    public void setEnabled(boolean enabled) {
        this.enabled = enabled;
    }

    public String getEndpoint() {
        return endpoint;
    }

    public void setEndpoint(String endpoint) {
        this.endpoint = endpoint;
    }

    public String getBucket() {
        return bucket;
    }

    public void setBucket(String bucket) {
        this.bucket = bucket;
    }

    public String getAccessKey() {
        return accessKey;
    }

    public void setAccessKey(String accessKey) {
        this.accessKey = accessKey;
    }

    public String getSecretKey() {
        return secretKey;
    }

    public void setSecretKey(String secretKey) {
        this.secretKey = secretKey;
    }

    public String getRegion() {
        return region;
    }

    public void setRegion(String region) {
        this.region = region;
    }

    public String getNodeId() {
        return nodeId;
    }

    public void setNodeId(String nodeId) {
        this.nodeId = nodeId;
    }

    public String getSpoolDir() {
        return spoolDir;
    }

    public void setSpoolDir(String spoolDir) {
        this.spoolDir = spoolDir;
    }

    public long getMaxBundleBytes() {
        return maxBundleBytes;
    }

    public void setMaxBundleBytes(long maxBundleBytes) {
        this.maxBundleBytes = maxBundleBytes;
    }

    public Duration getFlushInterval() {
        return flushInterval;
    }

    public void setFlushInterval(Duration flushInterval) {
        this.flushInterval = flushInterval;
    }

    public int getMaxBlockRawBytes() {
        return maxBlockRawBytes;
    }

    public void setMaxBlockRawBytes(int maxBlockRawBytes) {
        this.maxBlockRawBytes = maxBlockRawBytes;
    }

    public Duration getMaxBlockLinger() {
        return maxBlockLinger;
    }

    public void setMaxBlockLinger(Duration maxBlockLinger) {
        this.maxBlockLinger = maxBlockLinger;
    }

    public long getMaxQueuedBytes() {
        return maxQueuedBytes;
    }

    public void setMaxQueuedBytes(long maxQueuedBytes) {
        this.maxQueuedBytes = maxQueuedBytes;
    }

    public int getCompressionLevel() {
        return compressionLevel;
    }

    public void setCompressionLevel(int compressionLevel) {
        this.compressionLevel = compressionLevel;
    }
}
