package app.maltese.hyperllm.protocol.ir;

/**
 * Canonical tool-choice policy.
 */
public sealed interface IrToolChoice
        permits IrToolChoice.Auto, IrToolChoice.None,
        IrToolChoice.Required, IrToolChoice.Named {

    record Auto() implements IrToolChoice {
    }

    record None() implements IrToolChoice {
    }

    record Required() implements IrToolChoice {
    }

    record Named(String name) implements IrToolChoice {

        public Named {
            if (name == null || name.isBlank()) {
                throw new IllegalArgumentException("name must not be blank");
            }
        }
    }

    static IrToolChoice auto() {
        return new Auto();
    }

    static IrToolChoice none() {
        return new None();
    }

    static IrToolChoice required() {
        return new Required();
    }

    static IrToolChoice named(String name) {
        return new Named(name);
    }
}
