package app.maltese.hyperllm.console.web;

import app.maltese.hyperllm.common.response.ApiResponse;
import app.maltese.hyperllm.common.web.RequestId;
import org.springframework.http.HttpHeaders;
import org.springframework.http.ResponseEntity;

public final class ConsoleResponses {

    private ConsoleResponses() {
    }

    public static <T> ResponseEntity<ApiResponse<T>> ok(T data) {
        return ResponseEntity.ok(ApiResponse.ok(data, RequestId.currentOrGenerate()));
    }

    public static <T> ResponseEntity<ApiResponse<T>> created(T data, String location) {
        return ResponseEntity.status(201)
                .header(HttpHeaders.LOCATION, location)
                .body(ApiResponse.ok(data, RequestId.currentOrGenerate()));
    }

    public static ResponseEntity<Void> noContent() {
        return ResponseEntity.noContent().build();
    }
}
