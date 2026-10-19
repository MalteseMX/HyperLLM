package app.maltese.hyperllm.gateway.auth;

import org.springframework.http.HttpHeaders;
import org.springframework.web.server.ServerWebExchange;

public final class ApiKeyExtractor {

    private ApiKeyExtractor() {
    }

    public static String extract(ServerWebExchange exchange) {
        HttpHeaders headers = exchange.getRequest().getHeaders();
        String authorization = headers.getFirst(HttpHeaders.AUTHORIZATION);
        if (authorization != null && authorization.startsWith("Bearer ")) {
            return authorization.substring("Bearer ".length()).trim();
        }
        String apiKey = headers.getFirst("x-api-key");
        return apiKey == null ? null : apiKey.trim();
    }
}
