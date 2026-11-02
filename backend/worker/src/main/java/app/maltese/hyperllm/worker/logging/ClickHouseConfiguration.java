package app.maltese.hyperllm.worker.logging;

import app.maltese.hyperllm.common.clickhouse.ClickHouseRequestLogStore;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import tools.jackson.databind.ObjectMapper;

@Configuration
public class ClickHouseConfiguration {

    private static final Logger log = LoggerFactory.getLogger(ClickHouseConfiguration.class);

    @Bean
    public ClickHouseRequestLogStore clickHouseRequestLogStore(
            @Value("${hyperllm.clickhouse.url:http://localhost:8123}") String url,
            @Value("${hyperllm.clickhouse.database:hyperllm}") String database,
            @Value("${hyperllm.clickhouse.username:hyperllm}") String username,
            @Value("${hyperllm.clickhouse.password:hyperllm}") String password,
            @Value("${hyperllm.clickhouse.ensure-schema:true}") boolean ensureSchema,
            ObjectMapper objectMapper
    ) {
        ClickHouseRequestLogStore store = new ClickHouseRequestLogStore(
                url, database, username, password, objectMapper);
        if (ensureSchema) {
            try {
                store.ensureSchema();
            } catch (RuntimeException e) {
                log.warn("Could not initialize ClickHouse schema at startup (will retry on writes): {}",
                        e.getMessage());
            }
        }
        return store;
    }
}
