package app.maltese.hyperllm.common.logging;

/**
 * MDC and structured log field names for control-plane requests.
 */
public final class LogFields {

    public static final String REQUEST_ID = "request_id";
    public static final String ACTOR_TYPE = "actor_type";
    public static final String ADMIN_ID = "admin_id";
    public static final String USER_ID = "user_id";
    public static final String WORKSPACE_ID = "workspace_id";
    public static final String PROJECT_ID = "project_id";
    public static final String METHOD = "method";
    public static final String PATH = "path";
    public static final String STATUS = "status";

    private LogFields() {
    }
}
