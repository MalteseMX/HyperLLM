package app.maltese.hyperllm.common.clickhouse;

import app.maltese.hyperllm.common.event.RequestLogEvent;

import java.util.List;

public record RequestLogPage(
        List<RequestLogEvent> items,
        int limit,
        int offset,
        boolean hasMore
) {
}
