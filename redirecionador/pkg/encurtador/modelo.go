// Package encurtador contém a regra de negócio do redirecionador:
// busca do link, cache em memória, gravação assíncrona dos cliques e
// os handlers HTTP. Nada aqui depende do banco: o acesso a dados fica
// atrás da interface Repositorio, o que permite testar sem Postgres.
package encurtador

import (
	"context"
	"errors"
	"time"
)

// ErrNaoEncontrado indica que não existe link com o código pedido.
var ErrNaoEncontrado = errors.New("link não encontrado")

// Link é o recorte da tabela "links" (criada pelas migrações do Django)
// de que o redirecionador precisa.
type Link struct {
	ID         int64
	Codigo     string
	URLDestino string
	Ativo      bool
	ExpiraEm   *time.Time
}

// Expirado informa se o link já passou da data de expiração no instante dado.
func (l *Link) Expirado(agora time.Time) bool {
	return l.ExpiraEm != nil && !agora.Before(*l.ExpiraEm)
}

// Clique é uma linha da tabela "cliques".
type Clique struct {
	LinkID    int64
	CriadoEm  time.Time
	Referer   string
	UserAgent string
	Pais      string
}

// Repositorio abstrai o banco de dados.
type Repositorio interface {
	// BuscarLink devolve o link pelo código ou ErrNaoEncontrado.
	BuscarLink(ctx context.Context, codigo string) (*Link, error)
	// GravarCliques insere um lote de cliques de uma vez.
	GravarCliques(ctx context.Context, cliques []Clique) error
	// Ping verifica se o banco responde (usado no /saude).
	Ping(ctx context.Context) error
}

// Registrador recebe cliques para gravação posterior. Registrar nunca
// deve bloquear a resposta HTTP; devolve false se o clique foi descartado.
type Registrador interface {
	Registrar(c Clique) bool
}
