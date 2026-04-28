package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/config"
)

// Pool wraps pgxpool to expose a Ping method matching handler.pinger.
type Pool struct {
	*pgxpool.Pool
}

func NewPostgresPool(ctx context.Context, cfg config.DatabaseConfig) (*Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse postgres url: %w", err)
	}

	poolCfg.MaxConns        = cfg.MaxConns
	poolCfg.MinConns        = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &Pool{pool}, nil
}

// Ping satisfies the handler.pinger interface.
func (p *Pool) Ping(ctx context.Context) error {
	return p.Pool.Ping(ctx)
}
