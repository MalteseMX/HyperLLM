package app.maltese.hyperllm.protocol.mapping;

import app.maltese.hyperllm.protocol.adapter.openai.OpenAiResponsesAdapter;
import app.maltese.hyperllm.protocol.json.JsonSupport;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class UsageEstimatorTest {

    @Test
    void includesRequestScopedInstructionsInEstimatedInput() {
        var adapter = new OpenAiResponsesAdapter();
        var request = adapter.readRequest(JsonSupport.parse("""
                {"model":"gpt-5","instructions":"abcdefghijklmnop","input":[]}
                """));
        assertThat(UsageEstimator.estimate(request, null).inputTokens()).isEqualTo(4);
    }
}
