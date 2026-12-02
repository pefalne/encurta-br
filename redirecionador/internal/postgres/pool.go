package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NovoPool cria o pool de conexões.
//
// serverless=true é para a Vercel + Neon: poucas conexões por instância e
// sem prepared statements nomeados, compatível com o pooler (PgBouncer) da Neon.
func NovoPool(ctx context.Context, dsn string, serverless bool) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL inválida: %w", err)
	}
	if serverless {
		cfg.MaxConns = 2
		cfg.MinConns = 0
		cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
