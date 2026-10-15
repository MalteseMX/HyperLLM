package app.maltese.hyperllm.common.pagination;

import org.junit.jupiter.api.Test;

import java.util.ArrayList;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class PaginationTest {

    @Test
    void appliesPaginationDefaults() {
        PageRequest page = PageRequest.of(null, null);

        assertThat(page.limit()).isEqualTo(PageRequest.DEFAULT_LIMIT);
        assertThat(page.offset()).isZero();
    }

    @Test
    void rejectsLimitAboveMaximum() {
        assertThatThrownBy(() -> new PageRequest(PageRequest.MAX_LIMIT + 1, 0))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsNegativeOffset() {
        assertThatThrownBy(() -> new PageRequest(10, -1))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void copiesPageItems() {
        List<String> source = new ArrayList<>(List.of("a", "b"));
        PageResult<String> result = new PageResult<>(source, 10, 0, 2L);
        source.add("c");

        assertThat(result.items()).containsExactly("a", "b");
        assertThatThrownBy(() -> result.items().add("d"))
                .isInstanceOf(UnsupportedOperationException.class);
    }

    @Test
    void reportsMorePages() {
        assertThat(new PageResult<>(List.of("a"), 1, 0, 2L).hasMore()).isTrue();
        assertThat(new PageResult<>(List.of("a"), 1, 1, 2L).hasMore()).isFalse();
        assertThat(new PageResult<>(List.of("a"), 1, 0, null).hasMore()).isTrue();
    }
}
