package app.maltese.hyperllm.admin.logging;

import app.maltese.hyperllm.common.archive.ArchiveStore;
import app.maltese.hyperllm.common.archive.RustFsArchiveClient;
import app.maltese.hyperllm.common.clickhouse.ClickHouseRequestLogStore;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import tools.jackson.databind.ObjectMapper;

@Configuration
public class ClickHouseConfiguration {

    @Bean
    public ClickHouseRequestLogStore clickHouseRequestLogStore(
            @Value("${hyperllm.clickhouse.url:http://localhost:8123}") String url,
            @Value("${hyperllm.clickhouse.database:hyperllm}") String database,
            @Value("${hyperllm.clickhouse.username:hyperllm}") String username,
            @Value("${hyperllm.clickhouse.password:hyperllm}") String password,
            ObjectMapper objectMapper
    ) {
        return new ClickHouseRequestLogStore(url, database, username, password, objectMapper);
    }

    @Bean(destroyMethod = "close")
    public ArchiveStore archiveStore(
            @Value("${hyperllm.archive.endpoint:http://localhost:9000}") String endpoint,
            @Value("${hyperllm.archive.access-key:hyperllm}") String accessKey,
            @Value("${hyperllm.archive.secret-key:hyperllm-secret}") String secretKey,
            @Value("${hyperllm.archive.region:us-east-1}") String region
    ) {
        return new RustFsArchiveClient(endpoint, accessKey, secretKey, region);
    }
}
