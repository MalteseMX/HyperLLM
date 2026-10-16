package app.maltese.hyperllm.console.exception;

import app.maltese.hyperllm.console.web.RequestId;
import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.console.error.FieldError;
import app.maltese.hyperllm.common.logging.LogFields;
import app.maltese.hyperllm.console.response.ApiResponse;
import jakarta.validation.ConstraintViolationException;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.MissingServletRequestParameterException;
import org.springframework.web.bind.annotation.ExceptionHandler;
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
    public ResponseEntity<ApiResponse<Void>> handleApiException(ApiException exception) {
        return error(
                exception.errorCode(),
                exception.getMessage(),
                exception.errors(),
                requestId());
    }

    @ExceptionHandler(MethodArgumentNotValidException.class)
    public ResponseEntity<ApiResponse<Void>> handleMethodArgumentNotValid(
            MethodArgumentNotValidException exception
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
                requestId());
    }

    @ExceptionHandler(ConstraintViolationException.class)
    public ResponseEntity<ApiResponse<Void>> handleConstraintViolation(
            ConstraintViolationException exception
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
                requestId());
    }

    @ExceptionHandler(HttpMessageNotReadableException.class)
    public ResponseEntity<ApiResponse<Void>> handleUnreadableBody(
            HttpMessageNotReadableException exception
    ) {
        return error(
                ErrorCode.VALIDATION_FAILED,
                "Malformed request body",
                List.of(),
                requestId());
    }

    @ExceptionHandler(MissingServletRequestParameterException.class)
    public ResponseEntity<ApiResponse<Void>> handleMissingParameter(
            MissingServletRequestParameterException exception
    ) {
        return error(
                ErrorCode.VALIDATION_FAILED,
                "Required parameter is missing",
                List.of(new FieldError(exception.getParameterName(), "required", "required")),
                requestId());
    }

    @ExceptionHandler(MethodArgumentTypeMismatchException.class)
    public ResponseEntity<ApiResponse<Void>> handleTypeMismatch(
            MethodArgumentTypeMismatchException exception
    ) {
        return error(
                ErrorCode.VALIDATION_FAILED,
                "Request parameter has an invalid type",
                List.of(new FieldError(exception.getName(), "invalid_type", "invalid value")),
                requestId());
    }

    @ExceptionHandler(DataIntegrityViolationException.class)
    public ResponseEntity<ApiResponse<Void>> handleDataIntegrity(
            DataIntegrityViolationException exception
    ) {
        log.atWarn()
                .addKeyValue(LogFields.REQUEST_ID, requestId())
                .setCause(exception)
                .log("database constraint violation");
        return error(
                ErrorCode.CONFLICT,
                "Data conflicts with an existing resource",
                List.of(),
                requestId());
    }

    @ExceptionHandler(IllegalArgumentException.class)
    public ResponseEntity<ApiResponse<Void>> handleIllegalArgument(
            IllegalArgumentException exception
    ) {
        String message = exception.getMessage() == null || exception.getMessage().isBlank()
                ? "Invalid request"
                : exception.getMessage();
        return error(
                ErrorCode.VALIDATION_FAILED,
                message,
                List.of(),
                requestId());
    }

    @ExceptionHandler(Exception.class)
    public ResponseEntity<ApiResponse<Void>> handleUnexpected(Exception exception) {
        String requestId = requestId();
        log.atError()
                .addKeyValue(LogFields.REQUEST_ID, requestId)
                .setCause(exception)
                .log("unhandled API exception");
        return error(
                ErrorCode.INTERNAL_ERROR,
                ErrorCode.INTERNAL_ERROR.title(),
                List.of(),
                requestId);
    }

    private ResponseEntity<ApiResponse<Void>> error(
            ErrorCode errorCode,
            String message,
            List<FieldError> errors,
            String requestId
    ) {
        return ResponseEntity.status(errorCode.httpStatus())
                .header(RequestId.HEADER, requestId)
                .body(ApiResponse.error(errorCode, message, errors, requestId));
    }

    private static String requestId() {
        return RequestId.currentOrGenerate();
    }

    private static String fieldName(String propertyPath) {
        return propertyPath == null || propertyPath.isBlank() ? "request" : propertyPath;
    }
}
