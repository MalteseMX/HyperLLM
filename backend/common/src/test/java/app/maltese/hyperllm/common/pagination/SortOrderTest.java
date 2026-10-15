package app.maltese.hyperllm.common.pagination;

import org.junit.jupiter.api.Test;

import java.util.List;
import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class SortOrderTest {

    private static final Set<String> ALLOWED = Set.of("created_at", "name", "status");

    @Test
    void parsesDescendingAndAscendingTokens() {
        List<SortOrder> orders = SortOrder.parse("-created_at,name", ALLOWED);

        assertThat(orders).containsExactly(
                new SortOrder("created_at", SortOrder.Direction.DESC),
                new SortOrder("name", SortOrder.Direction.ASC));
        assertThat(orders.get(0).wireValue()).isEqualTo("-created_at");
    }

    @Test
    void returnsEmptyForBlankSort() {
        assertThat(SortOrder.parse(null, ALLOWED)).isEmpty();
        assertThat(SortOrder.parse(" ", ALLOWED)).isEmpty();
    }

    @Test
    void rejectsUnknownField() {
        assertThatThrownBy(() -> SortOrder.parse("password", ALLOWED))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsRepeatedField() {
        assertThatThrownBy(() -> SortOrder.parse("name,-name", ALLOWED))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void rejectsTooManyFields() {
        Set<String> allowed = Set.of("created_at", "name", "status", "updated_at");

        assertThatThrownBy(() -> SortOrder.parse("created_at,name,status,updated_at", allowed))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
