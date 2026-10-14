package app.maltese.hyperllm.domain.tenancy;

import app.maltese.hyperllm.domain.shared.WireEnum;

/**
 * Matches the workspace_member.role database check.
 */
public enum WorkspaceRole implements WireEnum {
    OWNER("owner"),
    ADMIN("admin"),
    MEMBER("member");

    private final String wireValue;

    WorkspaceRole(String wireValue) {
        this.wireValue = wireValue;
    }

    @Override
    public String wireValue() {
        return wireValue;
    }
}
