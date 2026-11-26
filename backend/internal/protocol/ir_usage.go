package protocol

import "github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"

type CacheWriteBreakdown struct {
	Protocol       Protocol
	ShortTTLTokens uint64
	LongTTLTokens  uint64
}

type Usage struct {
	InputTokens         uint64
	OutputTokens        uint64
	CacheReadTokens     uint64
	CacheWriteTokens    uint64
	ReasoningTokens     uint64
	CacheWriteBreakdown *CacheWriteBreakdown
}

// NormalizeOpenAIUsage converts OpenAI inclusive input/prompt counters into
// non-overlapping canonical buckets.
func NormalizeOpenAIUsage(promptOrInputTokens, outputTokens, cachedTokens, cacheWriteTokens, reasoningTokens uint64) Usage {
	uncached := uint64(0)
	cacheTokens := cachedTokens
	if cacheWriteTokens > ^uint64(0)-cacheTokens {
		cacheTokens = ^uint64(0)
	} else {
		cacheTokens += cacheWriteTokens
	}
	if promptOrInputTokens > cacheTokens {
		uncached = promptOrInputTokens - cacheTokens
	}
	return Usage{
		InputTokens:      uncached,
		OutputTokens:     outputTokens,
		CacheReadTokens:  cachedTokens,
		CacheWriteTokens: cacheWriteTokens,
		ReasoningTokens:  reasoningTokens,
	}
}

func readUsageTokenCount(cur *jsonx.Cursor, field string) (uint64, error) {
	value, err := cur.ReadInt64()
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, NewProtocolViolationError(field + " must be non-negative")
	}
	return uint64(value), nil
}

func decodeCacheWriteBreakdown(cur *jsonx.Cursor, protocol Protocol, shortField, longField string) (*CacheWriteBreakdown, error) {
	if cur.TryConsumeNull() {
		return nil, nil
	}
	var details CacheWriteBreakdown
	var seen uint8
	err := cur.ReadObject(func(key []byte) error {
		field := string(key)
		switch field {
		case shortField:
			value, err := readUsageTokenCount(cur, "usage."+field)
			if err == nil {
				details.ShortTTLTokens = value
				seen |= 1
			}
			return err
		case longField:
			value, err := readUsageTokenCount(cur, "usage."+field)
			if err == nil {
				details.LongTTLTokens = value
				seen |= 2
			}
			return err
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return nil, err
	}
	if seen != 3 {
		return nil, NewProtocolViolationError("cache write breakdown is missing a retention bucket")
	}
	details.Protocol = protocol
	return &details, nil
}

func cacheWriteBreakdownTotal(details *CacheWriteBreakdown) (uint64, error) {
	if details == nil {
		return 0, nil
	}
	if details.ShortTTLTokens > ^uint64(0)-details.LongTTLTokens {
		return 0, NewProtocolViolationError("cache write breakdown overflows")
	}
	return details.ShortTTLTokens + details.LongTTLTokens, nil
}

func validateCacheWriteBreakdown(target Protocol, usage *Usage) error {
	if usage == nil || usage.CacheWriteBreakdown == nil {
		return nil
	}
	details := usage.CacheWriteBreakdown
	if details.Protocol != ProtocolAnthropicMessages && details.Protocol != ProtocolOpenAIResponses {
		return NewInvalidRequestError("invalid cache write breakdown protocol", "usage")
	}
	total, err := cacheWriteBreakdownTotal(details)
	if err != nil {
		return NewInvalidRequestError("cache write breakdown overflows", "usage")
	}
	if total != usage.CacheWriteTokens {
		return NewInvalidRequestError("cache write breakdown does not match cache_write_tokens", "usage")
	}
	if details.Protocol == target || total == 0 {
		return nil
	}
	return NewUnsupportedCapabilityError("cache write retention details cannot be represented in the target protocol")
}

// OpenAIPromptTotal reconstructs inclusive prompt_tokens/input_tokens from canonical non-overlapping buckets.
func (u Usage) OpenAIPromptTotal() uint64 {
	return u.InputTokens + u.CacheReadTokens + u.CacheWriteTokens
}
