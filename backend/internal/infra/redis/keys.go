package redis

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// KeyBuilder constructs all Redis keys and Pub/Sub channel names under the
// hyperllm:{env}: namespace.
type KeyBuilder struct {
	prefix string
}

// NewKeyBuilder validates env (must be non-empty without colons or whitespace)
// and returns a KeyBuilder for that environment.
func NewKeyBuilder(env string) (KeyBuilder, error) {
	trimmed := strings.TrimSpace(env)
	if trimmed == "" || strings.ContainsAny(trimmed, ": \t\r\n") {
		return KeyBuilder{}, fmt.Errorf("invalid redis env %q: must be non-empty without colons or whitespace", env)
	}
	return KeyBuilder{prefix: "hyperllm:" + trimmed + ":"}, nil
}

func (b KeyBuilder) AuthKey(sha256Hex string) string {
	return b.prefix + "auth:key:" + sha256Hex
}

func (b KeyBuilder) WalletAvailable(workspaceID uuid.UUID) string {
	return b.prefix + "wallet:" + workspaceID.String() + ":available"
}

func (b KeyBuilder) Hold(requestID uuid.UUID) string {
	return b.prefix + "hold:" + requestID.String()
}

func (b KeyBuilder) WalletAdjustment(adjustmentID uuid.UUID) string {
	return b.prefix + "wallet:adj:" + adjustmentID.String()
}

func (b KeyBuilder) ConfigReloadChannel() string {
	return b.prefix + "config:reload"
}
