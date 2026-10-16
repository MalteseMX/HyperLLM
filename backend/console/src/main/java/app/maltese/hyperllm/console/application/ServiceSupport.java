package app.maltese.hyperllm.console.application;

import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.common.error.FieldError;
import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.WireEnum;
import app.maltese.hyperllm.domain.shared.WireEnums;

import java.util.List;
import java.util.Map;

final class ServiceSupport {

    private ServiceSupport() {
    }

    static <E extends Enum<E> & WireEnum> E parseWire(
            Class<E> type,
            String value,
            String field
    ) {
        try {
            return WireEnums.fromWire(type, value);
        } catch (IllegalArgumentException e) {
            throw new ApiException(
                    ErrorCode.VALIDATION_FAILED,
                    "Invalid " + field,
                    List.of(new FieldError(field, "invalid", "invalid value")));
        }
    }

    static JsonObject json(Map<String, Object> values) {
        try {
            return JsonObject.of(values);
        } catch (IllegalArgumentException e) {
            throw new ApiException(ErrorCode.VALIDATION_FAILED, "Invalid JSON value");
        }
    }
}
