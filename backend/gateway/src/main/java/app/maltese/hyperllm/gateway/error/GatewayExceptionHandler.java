package app.maltese.hyperllm.gateway.error;

import app.maltese.hyperllm.protocol.adapter.ProtocolAdapterRegistry;
import app.maltese.hyperllm.protocol.capability.Protocol;
import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrErrorType;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.core.io.buffer.DataBufferLimitException;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.server.ContentTooLargeException;
import org.springframework.web.server.ServerWebExchange;
import tools.jackson.databind.JsonNode;

@RestControllerAdvice
public class GatewayExceptionHandler {

    private static final Logger log = LoggerFactory.getLogger(GatewayExceptionHandler.class);

    private final ProtocolAdapterRegistry adapters;

    public GatewayExceptionHandler(ProtocolAdapterRegistry adapters) {
        this.adapters = adapters;
    }

    @ExceptionHandler(GatewayException.class)
    public ResponseEntity<JsonNode> handle(
            GatewayException exception,
            ServerWebExchange exchange
    ) {
        Protocol protocol = Protocols.fromPath(
                exchange.getRequest().getPath().value());
        JsonNode body = adapters.get(protocol).writeError(exception.error());
        return ResponseEntity.status(exception.httpStatus())
                .contentType(MediaType.APPLICATION_JSON)
                .body(body);
    }

    @ExceptionHandler(app.maltese.hyperllm.protocol.error.ProtocolException.class)
    public ResponseEntity<JsonNode> handleProtocol(
            app.maltese.hyperllm.protocol.error.ProtocolException exception,
            ServerWebExchange exchange
    ) {
        return handle(GatewayException.invalidRequest(exception.getMessage()), exchange);
    }

    @ExceptionHandler({ContentTooLargeException.class, DataBufferLimitException.class})
    public ResponseEntity<JsonNode> handlePayloadTooLarge(
            Exception exception,
            ServerWebExchange exchange
    ) {
        IrError error = new IrError(
                IrErrorType.INVALID_REQUEST,
                "payload_too_large",
                "request body exceeds maximum allowed size",
                false,
                null);
        return handle(new GatewayException(error, 413), exchange);
    }

    @ExceptionHandler(Exception.class)
    public ResponseEntity<JsonNode> handleUnexpected(
            Exception exception,
            ServerWebExchange exchange
    ) {
        log.error("Unexpected gateway error for {} {}",
                exchange.getRequest().getMethod(),
                exchange.getRequest().getPath().value(),
                exception);
        Protocol protocol = Protocols.fromPath(
                exchange.getRequest().getPath().value());
        IrError error = new IrError(
                IrErrorType.INTERNAL, null, "internal gateway error", false, null);
        return ResponseEntity.status(500)
                .contentType(MediaType.APPLICATION_JSON)
                .body(adapters.get(protocol).writeError(error));
    }
}
