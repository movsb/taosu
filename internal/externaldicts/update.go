// Package externaldicts coordinates independently maintained external dictionaries.
package externaldicts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"taosu/internal/externaldicts/engine"
	"taosu/internal/externaldicts/wanxiang"
)

// Provider owns data selection, conversion, merging and publication rules.
type Provider interface {
	Name() string
	Check(ctx context.Context, now time.Time, directory string, client *http.Client) (time.Duration, error)
}

type Updater struct {
	Directory string
	Client    *http.Client
	Providers []Provider
}

func (u Updater) Run(ctx context.Context) { engine.Run(ctx, u.Check) }

// Each dictionary has its own cache and publication. A failed provider does not
// prevent the others from updating; schedule the earliest requested retry.
func (u Updater) Check(ctx context.Context, now time.Time) (time.Duration, error) {
	providers := u.Providers
	if providers == nil {
		providers = []Provider{wanxiang.Provider{}}
	}
	delay := engine.CheckInterval
	var failures []error
	for _, provider := range providers {
		if err := ctx.Err(); err != nil {
			return engine.RetryInterval, err
		}
		next, err := provider.Check(ctx, now, u.Directory, u.Client)
		delay = min(delay, next)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", provider.Name(), err))
		}
	}
	return delay, errors.Join(failures...)
}
