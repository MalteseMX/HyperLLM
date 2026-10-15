package app.maltese.hyperllm.common.response;

import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.common.error.FieldError;
import org.junit.jupiter.api.Test;

import java.util.ArrayList;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class ApiResponseTest {

    @Test
    void buildsSuccessResponse() {
        ApiResponse<String> response = ApiResponse.ok("value", "req-1");

        assertThat(response.success()).isTrue();
        assertThat(response.code()).isEqualTo(ApiResponse.OK_CODE);
        assertThat(response.data()).isEqualTo("value");
        assertThat(response.errors()).isEmpty();
        assertThat(response.requestId()).isEqualTo("req-1");
    }

    @Test
    void buildsErrorResponse() {
        ApiResponse<Void> response = ApiResponse.error(
                ErrorCode.VALIDATION_FAILED,
                "invalid",
                List.of(new FieldError("name", "required", "name is required")),
                "req-1");

        assertThat(response.success()).isFalse();
        assertThat(response.code()).isEqualTo("validation_failed");
        assertThat(response.data()).isNull();
        assertThat(response.errors()).hasSize(1);
    }

    @Test
    void copiesErrors() {
        List<FieldError> errors = new ArrayList<>();
        errors.add(new FieldError("name", "required", "name is required"));

        ApiResponse<Void> response = ApiResponse.error(
                ErrorCode.VALIDATION_FAILED, "invalid", errors, "req-1");
        errors.clear();

        assertThat(response.errors()).hasSize(1);
    }

    @Test
    void requiresRequestId() {
        assertThatThrownBy(() -> ApiResponse.ok("value", " "))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
