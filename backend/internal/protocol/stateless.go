package protocol

// validateStatelessRequest enforces the conversion scope shared by all
// protocol request entry points.
func validateStatelessRequest(req *Request) error {
	if req == nil {
		return NewInvalidRequestError("request is required", "")
	}
	for _, tool := range req.Tools {
		switch tool.Type {
		case ToolWebSearch, ToolFileSearch, ToolComputerUse, ToolCodeInterpreter:
			return NewUnsupportedCapabilityError("server-hosted tools are outside the stateless conversion scope")
		}
	}
	if req.State.PreviousResponseID != "" {
		return NewUnsupportedCapabilityError("previous_response_id is outside the stateless conversion scope")
	}
	if req.State.Store != nil && *req.State.Store {
		return NewUnsupportedCapabilityError("store=true is outside the stateless conversion scope")
	}
	if req.State.Background != nil && *req.State.Background {
		return NewUnsupportedCapabilityError("background=true is outside the stateless conversion scope")
	}
	return nil
}
