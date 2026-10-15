package app.maltese.hyperllm.common.logging;

import org.junit.jupiter.api.Test;

import java.util.Map;

import static org.assertj.core.api.Assertions.assertThatThrownBy;

class LogContextTest {

    @Test
    void opensAndClosesScope() {
        try (LogContext ignored = LogContext.open(
                Map.of(LogFields.REQUEST_ID, "req-1", LogFields.METHOD, "GET"))) {
            // scope only; MDC binding is provided by the application
        }
    }

    @Test
    void rejectsBlankKey() {
        assertThatThrownBy(() -> LogContext.open(" ", "value"))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
