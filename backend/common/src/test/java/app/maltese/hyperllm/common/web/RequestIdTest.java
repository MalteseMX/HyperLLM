package app.maltese.hyperllm.common.web;

import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class RequestIdTest {

    @Test
    void generatesValidRequestId() {
        RequestId requestId = RequestId.generate();

        assertThat(requestId.value()).isNotBlank();
        assertThat(requestId.toString()).isEqualTo(requestId.value());
    }

    @Test
    void resolvesValidHeaderValue() {
        assertThat(RequestId.resolveOrGenerate("req-1")).isEqualTo("req-1");
    }

    @Test
    void replacesInvalidHeaderValue() {
        String resolved = RequestId.resolveOrGenerate("bad id");

        assertThat(resolved).isNotBlank();
        assertThat(resolved).isNotEqualTo("bad id");
    }

    @Test
    void rejectsTooLongRequestId() {
        assertThatThrownBy(() -> new RequestId("a".repeat(129)))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
