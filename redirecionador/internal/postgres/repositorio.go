// Package postgres implementa encurtador.Repositorio com pgx.
//
// As tabelas "links" e "cliques" são criadas pelas migrações do Django
// (painel/links/models.py, com db_table explícito). Se mudar um nome de
// coluna lá, mude aqui também.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pefalne/encurta-br/redirecionador/internal/encurtador"
)

// Repositorio acessa o Postgres compartilhado com o painel.
type Repositorio struct {
	pool *pgxpool.Pool
}

// Novo cria o repositório a partir de um pool já configurado.
func Novo(pool *pgxpool.Pool) *Repositorio { return &Repositorio{pool: pool} }

const sqlBuscarLink = `SELECT id, codigo, url_destino, ativo, expira_em FROM links WHERE codigo = $1`

// BuscarLink implementa encurtador.Repositorio.
func (r *Repositorio) BuscarLink(ctx context.Context, codigo string) (*encurtador.Link, error) {
	var (
		l      encurtador.Link
		expira *time.Time
	)
	err := r.pool.QueryRow(ctx, sqlBuscarLink, codigo).Scan(&l.ID, &l.Codigo, &l.URLDestino, &l.Ativo, &expira)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, encurtador.ErrNaoEncontrado
	}
	if err != nil {
		return nil, err
	}
	l.ExpiraEm = expira
	return &l, nil
}

var colunasClique = []string{"link_id", "criado_em", "referer", "user_agent", "pais"}

// GravarCliques usa COPY, a forma mais rápida de inserir lotes no Postgres.
func (r *Repositorio) GravarCliques(ctx context.Context, cliques []encurtador.Clique) error {
	if len(cliques) == 0 {
		return nil
	}
	_, err := r.pool.CopyFrom(ctx, pgx.Identifier{"cliques"}, colunasClique,
		pgx.CopyFromSlice(len(cliques), func(i int) ([]any, error) {
			c := cliques[i]
			return []any{c.LinkID, c.CriadoEm, c.Referer, c.UserAgent, c.Pais}, nil
		}))
	return err
}

// Ping verifica a conexão.
func (r *Repositorio) Ping(ctx context.Context) error { return r.pool.Ping(ctx) }
