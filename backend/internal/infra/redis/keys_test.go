package redis

import (
	"testing"

	"github.com/google/uuid"
)

func TestKeyBuilderFormatsAndValidates(t *testing.T) {
	if _, err := NewKeyBuilder(""); err == nil {
		t.Fatal("expected error for empty env")
	}
	if _, err := NewKeyBuilder("prod:1"); err == nil {
		t.Fatal("expected error for colon in env")
	}
	if _, err := NewKeyBuilder("prod local"); err == nil {
		t.Fatal("expected error for whitespace in env")
	}

	kb, err := NewKeyBuilder("local")
	if err != nil {
		t.Fatalf("NewKeyBuilder: %v", err)
	}
	wsID := uuid.MustParse("0195f3a0-0000-7000-8000-000000000001")
	reqID := uuid.MustParse("0195f3e0-0000-7000-8000-000000000002")
	adjID := uuid.MustParse("0195f3f0-0000-7000-8000-000000000003")

	if got := kb.AuthKey("abc"); got != "hyperllm:local:auth:key:abc" {
		t.Fatalf("AuthKey = %q", got)
	}
	if got := kb.WalletAvailable(wsID); got != "hyperllm:local:wallet:"+wsID.String()+":available" {
		t.Fatalf("WalletAvailable = %q", got)
	}
	if got := kb.Hold(reqID); got != "hyperllm:local:hold:"+reqID.String() {
		t.Fatalf("Hold = %q", got)
	}
	if got := kb.WalletAdjustment(adjID); got != "hyperllm:local:wallet:adj:"+adjID.String() {
		t.Fatalf("WalletAdjustment = %q", got)
	}
	if got := kb.ConfigReloadChannel(); got != "hyperllm:local:config:reload" {
		t.Fatalf("ConfigReloadChannel = %q", got)
	}
}
