package app.maltese.hyperllm.gateway.web;

import app.maltese.hyperllm.gateway.pipeline.GatewayPipeline;
import app.maltese.hyperllm.protocol.capability.Protocol;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ServerWebExchange;
import org.springframework.core.io.buffer.DataBuffer;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;

@RestController
public class GatewayController {

    private final GatewayPipeline pipeline;

    public GatewayController(GatewayPipeline pipeline) {
        this.pipeline = pipeline;
    }

    @PostMapping(
            path = "/v1/chat/completions",
            consumes = MediaType.APPLICATION_JSON_VALUE)
    public Mono<ResponseEntity<Flux<DataBuffer>>> chatCompletions(
            @RequestBody String body,
            ServerWebExchange exchange
    ) {
        return pipeline.handle(Protocol.OPENAI_CHAT, body, exchange);
    }

    @PostMapping(
            path = "/v1/responses",
            consumes = MediaType.APPLICATION_JSON_VALUE)
    public Mono<ResponseEntity<Flux<DataBuffer>>> responses(
            @RequestBody String body,
            ServerWebExchange exchange
    ) {
        return pipeline.handle(Protocol.OPENAI_RESPONSES, body, exchange);
    }

    @PostMapping(
            path = "/v1/messages",
            consumes = MediaType.APPLICATION_JSON_VALUE)
    public Mono<ResponseEntity<Flux<DataBuffer>>> messages(
            @RequestBody String body,
            ServerWebExchange exchange
    ) {
        return pipeline.handle(Protocol.ANTHROPIC_MESSAGES, body, exchange);
    }
}
