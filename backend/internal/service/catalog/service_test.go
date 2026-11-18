package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

func TestCatalogInputValidations(t *testing.T) {
	svc := &Service{}
	dsID := uuid.New()
	pmID := uuid.New()

	if _, err := svc.CreateProvider(context.Background(), Actor{}, "", "https://api.openai.com", nil); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for empty provider name, got %v", err)
	}
	if _, err := svc.CreateProviderModel(context.Background(), Actor{}, uuid.New(), "gpt-5", "bad_proto", nil); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for bad protocol, got %v", err)
	}
	if _, err := svc.CreateModelGroup(context.Background(), Actor{}, "grp", nil, domain.RoutingStrategy("random")); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for bad routing strategy, got %v", err)
	}
	zero := 0
	if _, err := svc.CreateRoute(context.Background(), Actor{}, dsID, pmID, 1, 1, &zero); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for non-positive max_concurrency, got %v", err)
	}

	// Price scope mutual exclusion
	if _, err := svc.CreatePriceVersion(context.Background(), Actor{}, CreatePriceInput{
		Scope:             domain.PriceScopeDownstream,
		DownstreamModelID: &dsID,
		ProviderModelID:   &pmID,
		Currency:          "USD",
		EffectiveAt:       time.Now().UTC(),
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation when both model IDs provided, got %v", err)
	}
	if _, err := svc.CreatePriceVersion(context.Background(), Actor{}, CreatePriceInput{
		Scope:             domain.PriceScopeDownstream,
		DownstreamModelID: &dsID,
		Currency:          "USD",
		InputPerMillion:   "-1.00",
		EffectiveAt:       time.Now().UTC(),
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for negative price, got %v", err)
	}
}
