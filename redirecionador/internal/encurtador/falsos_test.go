package encurtador

import (
	"context"
	"errors"
	"sync"
)

// repoFalso é um Repositorio em memória para os testes.
type repoFalso struct {
	mu           sync.Mutex
	links        map[string]*Link
	cliques      []Clique
	buscas       int
	erroBusca    error
	erroPing     error
	falhasGravar int // quantas chamadas a GravarCliques devem falhar
	lotes        int
}

func novoRepoFalso(links ...*Link) *repoFalso {
	r := &repoFalso{links: map[string]*Link{}}
	for _, l := range links {
		r.links[l.Codigo] = l
	}
	return r
}

func (r *repoFalso) BuscarLink(_ context.Context, codigo string) (*Link, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buscas++
	if r.erroBusca != nil {
		return nil, r.erroBusca
	}
	l, ok := r.links[codigo]
	if !ok {
		return nil, ErrNaoEncontrado
	}
	copia := *l
	return &copia, nil
}

func (r *repoFalso) GravarCliques(_ context.Context, c []Clique) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.falhasGravar > 0 {
		r.falhasGravar--
		return errors.New("banco fora do ar")
	}
	r.lotes++
	r.cliques = append(r.cliques, c...)
	return nil
}

func (r *repoFalso) Ping(context.Context) error { return r.erroPing }

func (r *repoFalso) totalBuscas() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buscas
}

func (r *repoFalso) copiaCliques() []Clique {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Clique(nil), r.cliques...)
}

// registradorFalso guarda os cliques de forma síncrona.
type registradorFalso struct {
	mu      sync.Mutex
	cliques []Clique
}

func (r *registradorFalso) Registrar(c Clique) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cliques = append(r.cliques, c)
	return true
}
