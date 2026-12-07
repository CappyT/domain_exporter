package refresher

import (
	"context"
	"time"

	"github.com/caarlos0/domain_exporter/internal/client"
	"github.com/caarlos0/domain_exporter/internal/safeconfig"
	cache "github.com/patrickmn/go-cache"
	"github.com/rs/zerolog/log"
)

// Refresher keeps the cache warm, so a scrape reads cached results instead of
// waiting on live whois or rdap lookups.
type Refresher struct {
	ticker  *time.Ticker
	client  client.Client
	store   *cache.Cache
	domains []safeconfig.Domain
	timeout time.Duration
}

// New returns a Refresher that queries client for every domain on each tick
// and stores the results in store. timeout applies to each domain.
func New(interval time.Duration, client client.Client, store *cache.Cache, timeout time.Duration, domains ...safeconfig.Domain) Refresher {
	ticker := time.NewTicker(interval)
	return Refresher{
		ticker:  ticker,
		client:  client,
		store:   store,
		domains: domains,
		timeout: timeout,
	}
}

func (r Refresher) Stop() {
	r.ticker.Stop()
}

func (r Refresher) Run(ctx context.Context) {
	log.Info().Msg("run refresher")
	r.Refresh(ctx)

	for {
		select {
		case <-r.ticker.C:
			r.Refresh(ctx)
		case <-ctx.Done():
			log.Info().Msg("refresher is finished")
			return
		}
	}
}

// Refresh queries every domain with its own timeout, so one slow lookup cannot
// starve the others. A failed lookup keeps the cached value until it expires.
func (r Refresher) Refresh(ctx context.Context) {
	for _, domain := range r.domains {
		if ctx.Err() != nil {
			return
		}
		r.refresh(ctx, domain)
	}
	log.Debug().Msg("refresh is done")
}

func (r Refresher) refresh(ctx context.Context, domain safeconfig.Domain) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	date, err := r.client.ExpireTime(ctx, domain.Name, domain.Host)
	if err != nil {
		log.Error().Err(err).Msgf("failed to get expire time for %s", domain)
		return
	}
	r.store.Set(domain.Name, date, cache.DefaultExpiration)
}
