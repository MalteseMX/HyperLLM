package app.maltese.hyperllm.admin.api;

import app.maltese.hyperllm.common.response.ApiResponse;
import app.maltese.hyperllm.common.web.RequestId;
import org.springframework.http.HttpHeaders;
import org.springframework.http.ResponseEntity;

final class AdminResponses {

    private AdminResponses() {
    }

    static <T> ResponseEntity<ApiResponse<T>> ok(T data) {
        return ResponseEntity.ok(ApiResponse.ok(data, RequestId.currentOrGenerate()));
    }

    static <T> ResponseEntity<ApiResponse<T>> created(T data, String location) {
        return ResponseEntity.status(201)
                .header(HttpHeaders.LOCATION, location)
                .body(ApiResponse.ok(data, RequestId.currentOrGenerate()));
    }

    static ResponseEntity<Void> noContent() {
        return ResponseEntity.noContent().build();
    }
}
