package app.maltese.hyperllm.common.archive;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import software.amazon.awssdk.auth.credentials.AwsBasicCredentials;
import software.amazon.awssdk.auth.credentials.StaticCredentialsProvider;
import software.amazon.awssdk.core.sync.RequestBody;
import software.amazon.awssdk.http.urlconnection.UrlConnectionHttpClient;
import software.amazon.awssdk.regions.Region;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.S3Configuration;
import software.amazon.awssdk.services.s3.model.BucketLifecycleConfiguration;
import software.amazon.awssdk.services.s3.model.CreateBucketRequest;
import software.amazon.awssdk.services.s3.model.ExpirationStatus;
import software.amazon.awssdk.services.s3.model.GetObjectRequest;
import software.amazon.awssdk.services.s3.model.HeadBucketRequest;
import software.amazon.awssdk.services.s3.model.LifecycleExpiration;
import software.amazon.awssdk.services.s3.model.LifecycleRule;
import software.amazon.awssdk.services.s3.model.LifecycleRuleFilter;
import software.amazon.awssdk.services.s3.model.NoSuchBucketException;
import software.amazon.awssdk.services.s3.model.NoSuchKeyException;
import software.amazon.awssdk.services.s3.model.PutBucketLifecycleConfigurationRequest;
import software.amazon.awssdk.services.s3.model.PutObjectRequest;
import software.amazon.awssdk.services.s3.model.S3Exception;

import java.net.URI;
import java.nio.file.Path;
import java.time.Duration;
import java.util.Arrays;
import java.util.List;
import java.util.NoSuchElementException;

public class RustFsArchiveClient implements ArchiveStore, AutoCloseable {

    private static final Logger log = LoggerFactory.getLogger(RustFsArchiveClient.class);

    private final S3Client s3;

    public RustFsArchiveClient(
            String endpoint,
            String accessKey,
            String secretKey,
            String region
    ) {
        this.s3 = S3Client.builder()
                .endpointOverride(URI.create(endpoint))
                .region(Region.of(region == null || region.isBlank() ? "us-east-1" : region))
                .credentialsProvider(StaticCredentialsProvider.create(
                        AwsBasicCredentials.create(accessKey, secretKey)))
                .serviceConfiguration(S3Configuration.builder()
                        .pathStyleAccessEnabled(true)
                        .build())
                .httpClientBuilder(UrlConnectionHttpClient.builder()
                        .connectionTimeout(Duration.ofSeconds(5))
                        .socketTimeout(Duration.ofSeconds(60)))
                .build();
    }

    RustFsArchiveClient(S3Client s3) {
        this.s3 = s3;
    }

    @Override
    public void ensureBucketAndLifecycle(String bucket) {
        if (!bucketExists(bucket)) {
            s3.createBucket(CreateBucketRequest.builder().bucket(bucket).build());
            log.info("Created archive bucket '{}'", bucket);
        }

        List<LifecycleRule> rules = Arrays.stream(RetentionTier.values())
                .map(tier -> LifecycleRule.builder()
                        .id("expire-" + tier.wireValue() + "-" + tier.retentionDays() + "d")
                        .status(ExpirationStatus.ENABLED)
                        .filter(LifecycleRuleFilter.builder().prefix(tier.keyPrefix()).build())
                        .expiration(LifecycleExpiration.builder()
                                .days(tier.retentionDays())
                                .build())
                        .build())
                .toList();
        try {
            s3.putBucketLifecycleConfiguration(PutBucketLifecycleConfigurationRequest.builder()
                    .bucket(bucket)
                    .lifecycleConfiguration(BucketLifecycleConfiguration.builder()
                            .rules(rules)
                            .build())
                    .build());
            log.info("Applied {} retention lifecycle rules on bucket '{}'", rules.size(), bucket);
        } catch (RuntimeException e) {
            log.warn("Failed to apply lifecycle configuration on bucket '{}': {}",
                    bucket, e.getMessage());
        }
    }

    @Override
    public void uploadSegment(String bucket, String key, Path segmentFile) {
        s3.putObject(
                PutObjectRequest.builder()
                        .bucket(bucket)
                        .key(key)
                        .contentType("application/octet-stream")
                        .build(),
                RequestBody.fromFile(segmentFile));
    }

    @Override
    public byte[] downloadRange(String bucket, String key, long offset, int length) {
        long end = offset + length - 1L;
        try {
            return s3.getObjectAsBytes(GetObjectRequest.builder()
                            .bucket(bucket)
                            .key(key)
                            .range("bytes=" + offset + "-" + end)
                            .build())
                    .asByteArray();
        } catch (NoSuchKeyException e) {
            throw new NoSuchElementException("archive object not found: " + key);
        } catch (S3Exception e) {
            if (e.statusCode() == 404) {
                throw new NoSuchElementException("archive object not found: " + key);
            }
            throw e;
        }
    }

    private boolean bucketExists(String bucket) {
        try {
            s3.headBucket(HeadBucketRequest.builder().bucket(bucket).build());
            return true;
        } catch (NoSuchBucketException e) {
            return false;
        } catch (S3Exception e) {
            if (e.statusCode() == 404) {
                return false;
            }
            throw e;
        }
    }

    @Override
    public void close() {
        s3.close();
    }
}
