package app.maltese.hyperllm.common.error;

import org.junit.jupiter.api.Test;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class ApiExceptionTest {

    @Test
    void usesErrorTitleWhenMessageIsBlank() {
        ApiException exception = new ApiException(ErrorCode.NOT_FOUND, " ");

        assertThat(exception.getMessage()).isEqualTo(ErrorCode.NOT_FOUND.title());
        assertThat(exception.errorCode()).isEqualTo(ErrorCode.NOT_FOUND);
    }

    @Test
    void carriesFieldErrors() {
        ApiException exception = new ApiException(
                ErrorCode.VALIDATION_FAILED,
                "invalid",
                List.of(new FieldError("name", "required", "name is required")));

        assertThat(exception.errors()).hasSize(1);
    }

    @Test
    void rejectsMissingErrorCode() {
        assertThatThrownBy(() -> new ApiException(null, "x"))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void resolvesErrorCodeByWireValue() {
        assertThat(ErrorCode.fromCode("rate_limited")).isEqualTo(ErrorCode.RATE_LIMITED);
        assertThat(ErrorCode.fromCode("insufficient_balance"))
                .isEqualTo(ErrorCode.INSUFFICIENT_BALANCE);
        assertThat(ErrorCode.RATE_LIMITED.retryable()).isTrue();
        assertThat(ErrorCode.UPSTREAM_TIMEOUT.retryable()).isTrue();
        assertThat(ErrorCode.VALIDATION_FAILED.retryable()).isFalse();
    }
}
