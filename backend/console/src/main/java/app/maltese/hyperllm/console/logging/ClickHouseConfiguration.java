package app.maltese.hyperllm.console.logging;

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
}
