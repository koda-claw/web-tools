package reader

import (
	"context"
	"testing"

	apperrors "github.com/koda-claw/web-tools/internal/errors"
	"github.com/koda-claw/web-tools/internal/provider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunProviderChainKeepsBestUsableResult(t *testing.T) {
	type response struct {
		name string
		q    ProviderReadQuality
	}
	best := response{"first", ProviderReadQuality{Usable: true, NeedsFallback: true, WordCount: 12}}
	weaker := response{"second", ProviderReadQuality{Usable: true, NeedsFallback: true, WordCount: 3}}
	transient := apperrors.NewNetworkError("unavailable", "mock error", nil, nil)
	providers := []provider.Provider{{ID: "first"}, {ID: "second"}, {ID: "third"}}
	for _, tc := range []struct {
		name     string
		last     response
		err      error
		want     response
		degraded bool
	}{
		{name: "backup error", err: transient, want: best, degraded: true},
		{name: "empty backup", want: best, degraded: true},
		{name: "weaker backup", last: weaker, want: best, degraded: true},
		{name: "good backup", last: response{"third", ProviderReadQuality{Usable: true, WordCount: 40}}, want: response{"third", ProviderReadQuality{Usable: true, WordCount: 40}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, degraded, err := RunProviderChain(context.Background(), providers, true,
				func(_ context.Context, p provider.Provider) (response, error) {
					switch p.ID {
					case "first":
						return best, nil
					case "second":
						return weaker, nil
					default:
						return tc.last, tc.err
					}
				}, func(value response) ProviderReadQuality { return value.q }, nil)
			require.NoError(t, err)
			assert.Equal(t, tc.want, result)
			assert.Equal(t, tc.degraded, degraded)
		})
	}
}

func TestRunProviderChainDoesNotMaskCancellationOrInputErrors(t *testing.T) {
	providers := []provider.Provider{{ID: "first"}, {ID: "second"}, {ID: "third"}}
	inputErr := apperrors.NewInputError("invalid options", "mock error", nil)
	for _, tc := range []struct {
		name  string
		auto  bool
		stop  error
		calls int
	}{
		{name: "automatic cancellation", auto: true, stop: context.Canceled, calls: 2},
		{name: "automatic input error", auto: true, stop: inputErr, calls: 2},
		{name: "explicit provider", auto: false, stop: inputErr, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			_, degraded, err := RunProviderChain(ctx, providers, tc.auto, func(ctx context.Context, p provider.Provider) (string, error) {
				calls++
				if tc.auto && calls == 1 {
					return "usable", nil
				}
				if tc.stop == context.Canceled {
					cancel()
				}
				return "", tc.stop
			}, func(string) ProviderReadQuality {
				return ProviderReadQuality{Usable: true, NeedsFallback: true, WordCount: 1}
			}, nil)
			require.ErrorIs(t, err, tc.stop)
			assert.False(t, degraded)
			assert.Equal(t, tc.calls, calls)
		})
	}
}
