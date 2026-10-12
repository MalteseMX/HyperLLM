package app.maltese.hyperllm.protocol.ir;

/**
 * Optional stateful request controls.
 *
 * <p>Only protocols that declare the corresponding capability may accept
 * these fields. Adapters for stateless protocols must reject a non-empty
 * state.</p>
 */
public record IrState(String previousResponseId, Boolean store, Boolean background) {

    public IrState {
        if (previousResponseId != null && previousResponseId.isBlank()) {
            throw new IllegalArgumentException("previousResponseId must not be blank");
        }
    }

    public static IrState none() {
        return new IrState(null, null, null);
    }

    public boolean isEmpty() {
        return previousResponseId == null && store == null && background == null;
    }
}
