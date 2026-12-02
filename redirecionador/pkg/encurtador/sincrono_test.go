package encurtador

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRegistradorSincronoGravaNaHora(t *testing.T) {
	repo := novoRepoFalso()
	reg := &RegistradorSincrono{Repo: repo}
	if !reg.Registrar(Clique{LinkID: 9}) {
		t.Fatal("deveria ter gravado")
	}
	if c := repo.copiaCliques(); len(c) != 1 || c[0].LinkID != 9 {
		t.Fatalf("clique não gravado: %+v", c)
	}
	repo.falhasGravar = 1
	if reg.Registrar(Clique{LinkID: 10}) {
		t.Fatal("com o banco falhando, deveria devolver false")
	}
}

func TestResolverServerless(t *testing.T) {
	repo := novoRepoFalso(&Link{ID: 3, Codigo: "abc", URLDestino: "https://exemplo.com", Ativo: true})
	s := NovoServidor(Opcoes{
		Repositorio: repo,
		Cache:       NovoCache(time.Minute, 10),
		Registrador: &RegistradorSincrono{Repo: repo},
		URLPainel:   "https://painel.exemplo.com/",
	})
	h := s.ResolverServerless()

	casos := []struct {
		url      string
		status   int
		location string
	}{
		{"/api?codigo=abc", http.StatusFound, "https://exemplo.com"},
		{"/abc", http.StatusFound, "https://exemplo.com"}, // URL original preservada
		{"/api?codigo=nada", http.StatusNotFound, ""},
		{"/api?codigo=saude", http.StatusOK, ""},
		{"/api", http.StatusFound, "https://painel.exemplo.com/"},
	}
	for _, c := range casos {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, c.url, nil))
		if rec.Code != c.status || rec.Header().Get("Location") != c.location {
			t.Errorf("%s: veio %d %q, esperava %d %q", c.url, rec.Code, rec.Header().Get("Location"), c.status, c.location)
		}
	}
	if n := len(repo.copiaCliques()); n != 2 {
		t.Fatalf("esperava 2 cliques gravados de forma síncrona, veio %d", n)
	}
}
