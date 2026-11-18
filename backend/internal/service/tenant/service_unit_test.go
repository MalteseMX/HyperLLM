package tenant

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

func TestTenantInputValidations(t *testing.T) {
	svc := &Service{}

	if _, _, err := svc.ListAdmins(context.Background(), 10, -1); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for negative offset, got %v", err)
	}
	if _, err := svc.CreateAdmin(context.Background(), Actor{}, "bad-email", nil, domain.AdminRoleAdmin, "password123"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid email, got %v", err)
	}
	if _, err := svc.CreateAdmin(context.Background(), Actor{}, "ok@example.com", nil, domain.AdminRole("root"), "password123"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid role, got %v", err)
	}
	if _, err := svc.CreateUser(context.Background(), Actor{}, "ok@example.com", nil, "short"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for short password, got %v", err)
	}
	if _, err := svc.CreateWorkspace(context.Background(), Actor{}, "", "slug", nil, false); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for empty workspace name, got %v", err)
	}
	if _, err := svc.AddMember(context.Background(), Actor{}, uuid.New(), nil, nil, domain.MemberRole("superuser")); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid member role, got %v", err)
	}
	if _, _, err := svc.CreateAPIKey(context.Background(), Actor{}, uuid.New(), "   ", nil); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for empty api key name, got %v", err)
	}
}
