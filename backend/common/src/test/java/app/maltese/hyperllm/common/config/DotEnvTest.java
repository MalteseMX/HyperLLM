package app.maltese.hyperllm.common.config;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.core.env.MapPropertySource;
import org.springframework.core.env.StandardEnvironment;
import org.springframework.core.env.SystemEnvironmentPropertySource;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class DotEnvTest {

    @TempDir
    Path directory;

    @Test
    void readsValuesAndFindsTheNearestFile() throws Exception {
        Files.writeString(directory.resolve(".env"), """
                # Local settings
                export PLAIN=value # comment
                HASH=value#part
                SINGLE='a # b'
                DOUBLE="hello\\nworld" # comment
                EMPTY=
                """);
        Path module = Files.createDirectories(directory.resolve("backend/admin"));

        assertThat(DotEnv.load(module))
                .containsEntry("PLAIN", "value")
                .containsEntry("HASH", "value#part")
                .containsEntry("SINGLE", "a # b")
                .containsEntry("DOUBLE", "hello\nworld")
                .containsEntry("EMPTY", "");

        Files.writeString(module.resolve(".env"), "PLAIN=module\n");
        assertThat(DotEnv.load(module)).containsOnlyKeys("PLAIN").containsEntry("PLAIN", "module");
    }

    @Test
    void reportsMalformedEntriesWithoutIncludingTheirValues() throws Exception {
        Files.writeString(directory.resolve(".env"), "SECRET='unfinished\n");

        assertThatThrownBy(() -> DotEnv.load(directory))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("line 1")
                .hasMessageNotContaining("unfinished");
    }

    @Test
    void environmentOverridesFileAndFileOverridesApplicationConfiguration() {
        var environment = new StandardEnvironment();
        var sources = environment.getPropertySources();
        sources.replace(StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME,
                new MapPropertySource(StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME,
                        Map.of("HYPERLLM_DB_USER", "from-environment")));
        sources.addAfter(StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME,
                new SystemEnvironmentPropertySource("dotenv", Map.of(
                        "HYPERLLM_DB_USER", "from-file",
                        "SPRING_DATASOURCE_URL", "jdbc:from-file")));
        sources.addLast(new MapPropertySource("application", Map.of("spring.datasource.url", "jdbc:default")));

        assertThat(environment.getProperty("HYPERLLM_DB_USER")).isEqualTo("from-environment");
        assertThat(environment.getProperty("spring.datasource.url")).isEqualTo("jdbc:from-file");
    }
}
