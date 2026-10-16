package app.maltese.hyperllm.console.error;

/**
 * Field-level validation error in a control-plane response.
 */
public record FieldError(String field, String code, String message) {

    public FieldError {
        field = requireText(field, "field");
        code = requireText(code, "code");
        message = requireText(message, "message");
    }

    private static String requireText(String value, String name) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(name + " must not be blank");
        }
        return value.trim();
    }
}
