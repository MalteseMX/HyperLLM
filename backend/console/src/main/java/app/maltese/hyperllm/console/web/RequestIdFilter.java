package app.maltese.hyperllm.console.web;

import app.maltese.hyperllm.common.logging.LogContext;
import app.maltese.hyperllm.common.logging.LogFields;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.web.filter.OncePerRequestFilter;

import java.io.IOException;

/**
 * Resolves the request ID once, writes it to MDC and the response, and exposes
 * it as a request attribute for the shared exception handler.
 */
public class RequestIdFilter extends OncePerRequestFilter {

    @Override
    protected void doFilterInternal(
            HttpServletRequest request,
            HttpServletResponse response,
            FilterChain filterChain
    ) throws ServletException, IOException {
        String requestId = RequestId.resolveOrGenerate(request.getHeader(RequestId.HEADER));
        request.setAttribute(RequestId.ATTRIBUTE, requestId);
        response.setHeader(RequestId.HEADER, requestId);
        try (LogContext ignored = LogContext.open(LogFields.REQUEST_ID, requestId)) {
            filterChain.doFilter(request, response);
        }
    }
}
