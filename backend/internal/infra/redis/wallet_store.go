package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

const (
	DefaultWalletAvailableTTL = 24 * time.Hour
	DefaultHoldTTL            = 1 * time.Hour
	DefaultAdjustmentIdemTTL  = 300 * time.Second
)

// WalletBalanceLoader loads the persisted wallet balance in fixed-point units from PostgreSQL.
type WalletBalanceLoader func(ctx context.Context, workspaceID uuid.UUID) (domain.Money, error)

// WalletStore manages real-time workspace available balances and credit holds in Redis.
type WalletStore struct {
	client       *goredis.Client
	keys         KeyBuilder
	availableTTL time.Duration
	holdTTL      time.Duration
	idemTTL      time.Duration
	group        singleflight.Group
}

func NewWalletStore(client *goredis.Client, keys KeyBuilder) *WalletStore {
	return &WalletStore{
		client:       client,
		keys:         keys,
		availableTTL: DefaultWalletAvailableTTL,
		holdTTL:      DefaultHoldTTL,
		idemTTL:      DefaultAdjustmentIdemTTL,
	}
}

func (s *WalletStore) GetAvailable(ctx context.Context, workspaceID uuid.UUID) (domain.Money, bool, error) {
	raw, err := s.client.Get(ctx, s.keys.WalletAvailable(workspaceID)).Result()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return 0, false, nil
		}
		return 0, false, err
	}
	units, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("parse redis wallet balance %q: %w", raw, err)
	}
	return domain.Money(units), true, nil
}

// EnsureAvailable populates Redis from PostgreSQL via singleflight using SET NX EX.
func (s *WalletStore) EnsureAvailable(ctx context.Context, workspaceID uuid.UUID, loader WalletBalanceLoader) (domain.Money, error) {
	if loader == nil {
		return 0, errors.New("wallet balance loader is required")
	}
	val, err, _ := s.group.Do(workspaceID.String(), func() (any, error) {
		balance, loadErr := loader(ctx, workspaceID)
		if loadErr != nil {
			return domain.Money(0), loadErr
		}
		key := s.keys.WalletAvailable(workspaceID)
		if setErr := s.client.SetNX(ctx, key, strconv.FormatInt(int64(balance), 10), s.availableTTL).Err(); setErr != nil {
			return domain.Money(0), setErr
		}
		return balance, nil
	})
	if err != nil {
		return 0, err
	}
	return val.(domain.Money), nil
}

// ReserveHold atomically verifies admission and deducts estimated units into a request hold.
func (s *WalletStore) ReserveHold(
	ctx context.Context,
	workspaceID, requestID uuid.UUID,
	estimated, systemLimit domain.Money,
	loader WalletBalanceLoader,
) error {
	run := func() (int64, error) {
		res, err := holdReserveScript.Run(ctx, s.client,
			[]string{s.keys.WalletAvailable(workspaceID), s.keys.Hold(requestID)},
			int64(estimated),
			int64(systemLimit),
			int64(s.holdTTL.Seconds()),
			int64(s.availableTTL.Seconds()),
		).Int64()
		return res, err
	}

	code, err := run()
	if err != nil {
		return err
	}
	if code == -1 {
		if _, ensureErr := s.EnsureAvailable(ctx, workspaceID, loader); ensureErr != nil {
			return ensureErr
		}
		code, err = run()
		if err != nil {
			return err
		}
	}

	switch code {
	case 0:
		return nil
	case -2, -3:
		return domain.NewError(domain.ErrInsufficientBalance, "insufficient workspace wallet balance")
	case -1:
		return domain.NewError(domain.ErrServiceUnavailable, "wallet balance cache unavailable")
	default:
		return fmt.Errorf("unexpected hold_reserve result %d", code)
	}
}

// SettleHold reconciles the held amount against actual cost and deletes the hold key.
func (s *WalletStore) SettleHold(ctx context.Context, workspaceID, requestID uuid.UUID, actual domain.Money) error {
	_, err := holdSettleScript.Run(ctx, s.client,
		[]string{s.keys.WalletAvailable(workspaceID), s.keys.Hold(requestID)},
		int64(actual),
		int64(s.availableTTL.Seconds()),
	).Result()
	return err
}

// ReleaseHold refunds the entire held amount back to available balance and deletes the hold key.
func (s *WalletStore) ReleaseHold(ctx context.Context, workspaceID, requestID uuid.UUID) error {
	_, err := holdReleaseScript.Run(ctx, s.client,
		[]string{s.keys.WalletAvailable(workspaceID), s.keys.Hold(requestID)},
		int64(s.availableTTL.Seconds()),
	).Result()
	return err
}

// AdjustAvailable applies an idempotent signed delta to the cached workspace balance.
func (s *WalletStore) AdjustAvailable(ctx context.Context, workspaceID, adjustmentID uuid.UUID, signedDelta domain.Money) (bool, error) {
	res, err := walletAdjustScript.Run(ctx, s.client,
		[]string{s.keys.WalletAvailable(workspaceID), s.keys.WalletAdjustment(adjustmentID)},
		int64(signedDelta),
		int64(s.availableTTL.Seconds()),
		int64(s.idemTTL.Seconds()),
	).Int64()
	if err != nil {
		return false, err
	}
	return res == 1, nil
}

// DeleteAvailable invalidates the cached balance so the next read/reserve reloads from PG.
func (s *WalletStore) DeleteAvailable(ctx context.Context, workspaceID uuid.UUID) error {
	return s.client.Del(ctx, s.keys.WalletAvailable(workspaceID)).Err()
}
