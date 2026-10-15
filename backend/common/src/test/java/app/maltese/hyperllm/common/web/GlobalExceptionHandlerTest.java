package app.maltese.hyperllm.common.web;

import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.common.response.ApiResponse;
import org.junit.jupiter.api.Test;
import org.springframework.http.ResponseEntity;

import static org.assertj.core.api.Assertions.assertThat;

class GlobalExceptionHandlerTest {

    private final GlobalExceptionHandler handler = new GlobalExceptionHandler();

    @Test
    void mapsApiException() {
        ResponseEntity<ApiResponse<Void>> response = handler.handleApiException(
                new ApiException(ErrorCode.NOT_FOUND, "workspace not found"),
                "req-1");

        assertThat(response.getStatusCode().value()).isEqualTo(404);
        assertThat(response.getHeaders().getFirst(RequestId.HEADER)).isEqualTo("req-1");
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("not_found");
        assertThat(response.getBody().message()).isEqualTo("workspace not found");
        assertThat(response.getBody().requestId()).isEqualTo("req-1");
    }

    @Test
    void generatesRequestIdWhenHeaderIsMissing() {
        ResponseEntity<ApiResponse<Void>> response = handler.handleUnexpected(
                new IllegalStateException("boom"),
                null);

        assertThat(response.getStatusCode().value()).isEqualTo(500);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("internal_error");
        assertThat(response.getBody().requestId()).isNotBlank();
        assertThat(response.getHeaders().getFirst(RequestId.HEADER))
                .isEqualTo(response.getBody().requestId());
    }
}
