package reader

import (
	"context"
	"fmt"

	apperrors "github.com/koda-claw/web-tools/internal/errors"
	"github.com/koda-claw/web-tools/internal/provider"
)

// ShouldProviderFallbackError reports whether a reader error may benefit from
// trying the next configured provider in an auto chain.
func ShouldProviderFallbackError(err error) bool {
	var appErr *apperrors.AppError
	if !apperrors.As(err, &appErr) {
		return false
	}
	switch appErr.Category {
	case "network", "extract", "engine":
		return true
	default:
		return false
	}
}

type ProviderReadQuality struct {
	Usable        bool
	NeedsFallback bool
	WordCount     int
}

// RunProviderChain 保留可用的低质量正文，但不会掩盖取消或不可回退错误。
func RunProviderChain[T any](ctx context.Context, providers []provider.Provider, auto bool,
	read func(context.Context, provider.Provider) (T, error), quality func(T) ProviderReadQuality,
	onFallback func(from, to string, cause error),
) (result T, degraded bool, err error) {
	var best T
	var bestWords int
	var hasBest bool
	for i, selected := range providers {
		if err := ctx.Err(); err != nil {
			return result, false, err
		}
		value, err := read(ctx, selected)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return result, false, ctxErr
		}
		if !auto {
			return value, false, err
		}
		last := i == len(providers)-1
		if err != nil {
			if !ShouldProviderFallbackError(err) {
				return result, false, err
			}
			if last {
				if hasBest {
					return best, true, nil
				}
				return result, false, err
			}
		} else {
			q := quality(value)
			if q.Usable && !q.NeedsFallback {
				return value, false, nil
			}
			if q.Usable && (!hasBest || q.WordCount > bestWords) {
				best, bestWords, hasBest = value, q.WordCount, true
			}
			if last {
				if hasBest {
					return best, i > 0, nil
				}
				return value, false, nil
			}
		}
		if onFallback != nil {
			onFallback(selected.ID, providers[i+1].ID, err)
		}
	}
	return result, false, fmt.Errorf("reader provider chain is empty")
}
