package app.maltese.hyperllm.common.pagination;

import java.util.List;

/**
 * Control-plane list page. {@code total} is nullable when the query does not
 * count all matching rows.
 */
public record PageResult<T>(
        List<T> items,
        int limit,
        int offset,
        Long total
) {

    public PageResult {
        if (items == null) {
            throw new IllegalArgumentException("items must not be null");
        }
        new PageRequest(limit, offset);
        if (total != null && total < 0) {
            throw new IllegalArgumentException("total must not be negative");
        }
        items = List.copyOf(items);
    }

    public static <T> PageResult<T> of(List<T> items, PageRequest page, Long total) {
        return new PageResult<>(items, page.limit(), page.offset(), total);
    }

    public static <T> PageResult<T> empty(PageRequest page) {
        return new PageResult<>(List.of(), page.limit(), page.offset(), 0L);
    }

    public boolean hasMore() {
        if (total != null) {
            return (long) offset + items.size() < total;
        }
        return items.size() == limit;
    }
}
