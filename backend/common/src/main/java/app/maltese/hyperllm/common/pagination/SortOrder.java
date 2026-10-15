package app.maltese.hyperllm.common.pagination;

import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.regex.Pattern;

/**
 * Control-plane sort token, for example {@code created_at} or {@code -name}.
 */
public record SortOrder(String field, Direction direction) {

    private static final int MAX_FIELDS = 3;
    private static final Pattern FIELD_PATTERN = Pattern.compile("^[a-z][a-z0-9_]*$");

    public enum Direction {
        ASC,
        DESC
    }

    public SortOrder {
        if (field == null || field.isBlank()) {
            throw new IllegalArgumentException("sort field must not be blank");
        }
        if (!FIELD_PATTERN.matcher(field).matches()) {
            throw new IllegalArgumentException("sort field contains invalid characters");
        }
        if (direction == null) {
            throw new IllegalArgumentException("sort direction must not be null");
        }
    }

    public static List<SortOrder> parse(String value, Set<String> allowedFields) {
        if (allowedFields == null) {
            throw new IllegalArgumentException("allowedFields must not be null");
        }
        if (value == null || value.isBlank()) {
            return List.of();
        }

        String[] tokens = value.split(",", -1);
        if (tokens.length > MAX_FIELDS) {
            throw new IllegalArgumentException("at most " + MAX_FIELDS + " sort fields are allowed");
        }

        Set<String> seen = new LinkedHashSet<>();
        List<SortOrder> orders = new ArrayList<>(tokens.length);
        for (String token : tokens) {
            String trimmed = token.trim();
            if (trimmed.isEmpty()) {
                throw new IllegalArgumentException("sort token must not be blank");
            }

            Direction direction = Direction.ASC;
            if (trimmed.startsWith("-")) {
                direction = Direction.DESC;
                trimmed = trimmed.substring(1);
            } else if (trimmed.startsWith("+")) {
                trimmed = trimmed.substring(1);
            }

            SortOrder order = new SortOrder(trimmed, direction);
            if (!allowedFields.contains(order.field())) {
                throw new IllegalArgumentException(
                        "sort field is not allowed: " + order.field());
            }
            if (!seen.add(order.field())) {
                throw new IllegalArgumentException(
                        "sort field is repeated: " + order.field());
            }
            orders.add(order);
        }
        return List.copyOf(orders);
    }

    public String wireValue() {
        return direction == Direction.DESC ? "-" + field : field;
    }

    @Override
    public String toString() {
        return wireValue();
    }
}
