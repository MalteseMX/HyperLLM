package app.maltese.hyperllm.domain.shared;

/**
 * Enum stored in the database as a stable lower-case wire value.
 */
public interface WireEnum {

    String wireValue();
}
