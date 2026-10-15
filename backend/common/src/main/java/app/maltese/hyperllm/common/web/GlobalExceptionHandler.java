package app.maltese.hyperllm.common.web;

import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.common.error.FieldError;
import app.maltese.hyperllm.common.logging.LogFields;
import app.maltese.hyperllm.common.response.ApiResponse;
import jakarta.validation.ConstraintViolationException;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.MissingServletRequestParameterException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.method.annotation.MethodArgumentTypeMismatchException;

import java.util.List;

/**
 * Shared API exception mapping for control-plane and data-plane endpoints.
 *
 * <p>Both planes may register this advice. A data-plane protocol adapter can
 * still translate the resulting error into the downstream wire format when
 * the client requires OpenAI or Anthropic error JSON.
 */
@RestControllerAdvice
public class GlobalExceptionHandler {

    private static final Logger log = LoggerFactory.getLogger(GlobalExceptionHandler.class);

    @ExceptionHandler(ApiException.class)
    public ResponseEntity<ApiResponse<Void>> handleApiException(
            ApiException exception,
            @RequestHeader(name = RequestId.HEADER, required = false) String rawRequestId
    ) {
        return error(
                exception.errorCode(),
                exception.getMessage(),
                exception.errors(),
                rawRequestId);
    }

    @ExceptionHandler(MethodArgumentNotValidException.class)
    public ResponseEntity<ApiResponse<Void>> handleMethodArgumentNotValid(
            MethodArgumentNotValidException exception,
            @RequestHeader(name = RequestId.HEADER, required = false) String rawRequestId
    ) {
        List<FieldError> errors = exception.getBindingResult().getFieldErrors().stream()
                .map(field -> new FieldError(
                        field.getField(),
                        field.getCode() == null ? "invalid" : field.getCode(),
                        field.getDefaultMessage() == null
                                ? "invalid value"
                                : field.getDefaultMessage()))
                .toList();
        return error(
                ErrorCode.VALIDATION_FAILED,
                "Request validation failed",
                errors,
                rawRequestId);
    }

    @ExceptionHandler(ConstraintViolationException.class)
    public ResponseEntity<ApiResponse<Void>> handleConstraintViolation(
            ConstraintViolationException exception,
            @RequestHeader(name = RequestId.HEADER, required = false) String rawRequestId
    ) {
        List<FieldError> errors = exception.getConstraintViolations().stream()
                .map(violation -> new FieldError(
                        fieldName(violation.getPropertyPath().toString()),
                        "invalid",
                        violation.getMessage()))
                .toList();
        return error(
                ErrorCode.VALIDATION_FAILED,
                "Request validation failed",
                errors,
                rawRequestId);
    }

    @ExceptionHandler(HttpMessageNotReadableException.class)
    public ResponseEntity<ApiResponse<Void>> handleUnreadableBody(
            HttpMessageNotReadableException exception,
            @RequestHeader(name = RequestId.HEADER, required = false) String rawRequestId
    ) {
        return error(
                ErrorCode.VALIDATION_FAILED,
                "Malformed request body",
                List.of(),
                rawRequestId);
    }

    @ExceptionHandler(MissingServletRequestParameterException.class)
    public ResponseEntity<ApiResponse<Void>> handleMissingParameter(
            MissingServletRequestParameterException exception,
            @RequestHeader(name = RequestId.HEADER, required = false) String rawRequestId
    ) {
        return error(
                ErrorCode.VALIDATION_FAILED,
                "Required parameter is missing",
                List.of(new FieldError(exception.getParameterName(), "required", "required")),
                rawRequestId);
    }

    @ExceptionHandler(MethodArgumentTypeMismatchException.class)
    public ResponseEntity<ApiResponse<Void>> handleTypeMismatch(
            MethodArgumentTypeMismatchException exception,
            @RequestHeader(name = RequestId.HEADER, required = false) String rawRequestId
    ) {
        return error(
                ErrorCode.VALIDATION_FAILED,
                "Request parameter has an invalid type",
                List.of(new FieldError(exception.getName(), "invalid_type", "invalid value")),
                rawRequestId);
    }

    @ExceptionHandler(Exception.class)
    public ResponseEntity<ApiResponse<Void>> handleUnexpected(
            Exception exception,
            @RequestHeader(name = RequestId.HEADER, required = false) String rawRequestId
    ) {
        String requestId = RequestId.resolveOrGenerate(rawRequestId);
        log.atError()
                .addKeyValue(LogFields.REQUEST_ID, requestId)
                .setCause(exception)
                .log("unhandled API exception");
        return response(
                ErrorCode.INTERNAL_ERROR,
                ErrorCode.INTERNAL_ERROR.title(),
                List.of(),
                requestId);
    }

    private ResponseEntity<ApiResponse<Void>> error(
            ErrorCode errorCode,
            String message,
            List<FieldError> errors,
            String rawRequestId
    ) {
        return response(
                errorCode,
                message,
                errors,
                RequestId.resolveOrGenerate(rawRequestId));
    }

    private ResponseEntity<ApiResponse<Void>> response(
            ErrorCode errorCode,
            String message,
            List<FieldError> errors,
            String requestId
    ) {
        return ResponseEntity.status(errorCode.httpStatus())
                .header(RequestId.HEADER, requestId)
                .body(ApiResponse.error(errorCode, message, errors, requestId));
    }

    private static String fieldName(String propertyPath) {
        return propertyPath == null || propertyPath.isBlank() ? "request" : propertyPath;
    }
}
