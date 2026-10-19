package app.maltese.hyperllm.gateway.error;

import app.maltese.hyperllm.protocol.ir.IrError;
import app.maltese.hyperllm.protocol.ir.IrErrorType;

public class GatewayException extends RuntimeException {

    private final IrError error;
    private final int httpStatus;

    public GatewayException(IrError error, int httpStatus) {
        super(error.message());
        this.error = error;
        this.httpStatus = httpStatus;
    }

    public IrError error() {
        return error;
    }

    public int httpStatus() {
        return httpStatus;
    }

    public static GatewayException of(IrErrorType type, String message) {
        return new GatewayException(
                new IrError(type, null, message, false, null),
                status(type));
    }

    public static GatewayException unauthenticated(String message) {
        return of(IrErrorType.AUTHENTICATION, message);
    }

    public static GatewayException forbidden(String message) {
        return of(IrErrorType.PERMISSION, message);
    }

    public static GatewayException notFound(String message) {
        return of(IrErrorType.NOT_FOUND, message);
    }

    public static GatewayException invalidRequest(String message) {
        return of(IrErrorType.INVALID_REQUEST, message);
    }

    public static GatewayException upstream(String message) {
        return new GatewayException(
                new IrError(IrErrorType.UPSTREAM_ERROR, null, message, true, null),
                502);
    }

    public static GatewayException internal(String message) {
        return of(IrErrorType.INTERNAL, message);
    }

    public static GatewayException insufficientBalance(String message) {
        return new GatewayException(
                new IrError(IrErrorType.PERMISSION, "insufficient_balance", message, false, null),
                402);
    }

    public static int status(IrErrorType type) {
        return switch (type) {
            case INVALID_REQUEST -> 400;
            case AUTHENTICATION -> 401;
            case PERMISSION -> 403;
            case NOT_FOUND -> 404;
            case RATE_LIMIT -> 429;
            case TIMEOUT -> 504;
            case UPSTREAM_ERROR -> 502;
            case OVERLOADED -> 503;
            case CANCELLED -> 499;
            case INTERNAL -> 500;
        };
    }
}
