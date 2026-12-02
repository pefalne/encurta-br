package encurtador

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var instante = time.Date(2026, 3, 10, 15, 0, 0, 0, time.UTC)

func montar(t *testing.T, repo *repoFalso) (*Servidor, *registradorFalso) {
	t.Helper()
	reg := &registradorFalso{}
	s := NovoServidor(Opcoes{
		Repositorio: repo,
		Cache:       NovoCache(time.Minute, 100),
		Registrador: reg,
		URLPainel:   "http://localhost:8000/",
		Agora:       func() time.Time { return instante },
	})
	return s, reg
}

func requisitar(s *Servidor, metodo, caminho string, cabecalhos map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, caminho, nil)
	for k, v := range cabecalhos {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestRedirecionaERegistraClique(t *testing.T) {
	repo := novoRepoFalso(&Link{ID: 42, Codigo: "abc", URLDestino: "https://exemplo.com.br/pagina", Ativo: true})
	s, reg := montar(t, repo)

	rec := requisitar(s, http.MethodGet, "/abc", map[string]string{
		"Referer":      "https://www.google.com/",
		"User-Agent":   "Mozilla/5.0 (iPhone)",
		"CF-IPCountry": "br",
	})

	if rec.Code != http.StatusFound {
		t.Fatalf("esperava 302, veio %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "https://exemplo.com.br/pagina" {
		t.Fatalf("Location errado: %q", got)
	}
	if len(reg.cliques) != 1 {
		t.Fatalf("esperava 1 clique, veio %d", len(reg.cliques))
	}
	c := reg.cliques[0]
	if c.LinkID != 42 || c.Pais != "BR" || c.Referer != "https://www.google.com/" || c.UserAgent != "Mozilla/5.0 (iPhone)" || !c.CriadoEm.Equal(instante) {
		t.Fatalf("clique gravado com dados errados: %+v", c)
	}
}

func TestHeadNaoContaClique(t *testing.T) {
	repo := novoRepoFalso(&Link{ID: 1, Codigo: "abc", URLDestino: "https://exemplo.com", Ativo: true})
	s, reg := montar(t, repo)
	rec := requisitar(s, http.MethodHead, "/abc", nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("esperava 302, veio %d", rec.Code)
	}
	if len(reg.cliques) != 0 {
		t.Fatal("HEAD não deveria registrar clique")
	}
}

func TestCodigoInexistente404(t *testing.T) {
	s, reg := montar(t, novoRepoFalso())
	rec := requisitar(s, http.MethodGet, "/naoexiste", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, veio %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Link não encontrado") {
		t.Fatal("a página de erro deveria estar em português")
	}
	if len(reg.cliques) != 0 {
		t.Fatal("404 não registra clique")
	}
}

func TestCodigoInvalidoNemConsultaBanco(t *testing.T) {
	repo := novoRepoFalso()
	s, _ := montar(t, repo)
	rec := requisitar(s, http.MethodGet, "/"+strings.Repeat("a", 40), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, veio %d", rec.Code)
	}
	if repo.totalBuscas() != 0 {
		t.Fatal("código inválido não deveria chegar ao banco")
	}
}

func TestLinkDesativado410(t *testing.T) {
	repo := novoRepoFalso(&Link{ID: 1, Codigo: "off", URLDestino: "https://exemplo.com", Ativo: false})
	s, reg := montar(t, repo)
	rec := requisitar(s, http.MethodGet, "/off", nil)
	if rec.Code != http.StatusGone {
		t.Fatalf("esperava 410, veio %d", rec.Code)
	}
	if len(reg.cliques) != 0 {
		t.Fatal("link desativado não registra clique")
	}
}

func TestLinkExpirado410(t *testing.T) {
	ontem := instante.Add(-24 * time.Hour)
	amanha := instante.Add(24 * time.Hour)
	repo := novoRepoFalso(
		&Link{ID: 1, Codigo: "velho", URLDestino: "https://exemplo.com", Ativo: true, ExpiraEm: &ontem},
		&Link{ID: 2, Codigo: "novo", URLDestino: "https://exemplo.com", Ativo: true, ExpiraEm: &amanha},
	)
	s, _ := montar(t, repo)
	if rec := requisitar(s, http.MethodGet, "/velho", nil); rec.Code != http.StatusGone {
		t.Fatalf("esperava 410 para link expirado, veio %d", rec.Code)
	}
	if rec := requisitar(s, http.MethodGet, "/novo", nil); rec.Code != http.StatusFound {
		t.Fatalf("esperava 302 para link ainda válido, veio %d", rec.Code)
	}
}

func TestDestinoPerigosoNuncaRedireciona(t *testing.T) {
	repo := novoRepoFalso(&Link{ID: 1, Codigo: "xss", URLDestino: "javascript:alert(1)", Ativo: true})
	s, _ := montar(t, repo)
	rec := requisitar(s, http.MethodGet, "/xss", nil)
	if rec.Code == http.StatusFound {
		t.Fatal("não pode redirecionar para javascript:")
	}
}

func TestUsaCache(t *testing.T) {
	repo := novoRepoFalso(&Link{ID: 1, Codigo: "abc", URLDestino: "https://exemplo.com", Ativo: true})
	s, _ := montar(t, repo)
	for i := 0; i < 5; i++ {
		requisitar(s, http.MethodGet, "/abc", nil)
	}
	if repo.totalBuscas() != 1 {
		t.Fatalf("esperava 1 consulta ao banco, veio %d", repo.totalBuscas())
	}
	// Resultado negativo também fica no cache.
	requisitar(s, http.MethodGet, "/zzz", nil)
	requisitar(s, http.MethodGet, "/zzz", nil)
	if repo.totalBuscas() != 2 {
		t.Fatalf("esperava 2 consultas ao banco, veio %d", repo.totalBuscas())
	}
}

func TestErroDoBanco503(t *testing.T) {
	repo := novoRepoFalso()
	repo.erroBusca = errors.New("conexão recusada")
	s, _ := montar(t, repo)
	if rec := requisitar(s, http.MethodGet, "/abc", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, veio %d", rec.Code)
	}
}

func TestSaude(t *testing.T) {
	repo := novoRepoFalso()
	s, _ := montar(t, repo)
	if rec := requisitar(s, http.MethodGet, "/saude", nil); rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, veio %d", rec.Code)
	}
	repo.erroPing = errors.New("fora do ar")
	if rec := requisitar(s, http.MethodGet, "/saude", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, veio %d", rec.Code)
	}
}

func TestRaizVaiParaOPainel(t *testing.T) {
	s, _ := montar(t, novoRepoFalso())
	rec := requisitar(s, http.MethodGet, "/", nil)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "http://localhost:8000/" {
		t.Fatalf("raiz deveria redirecionar para o painel: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestPostNaoPermitido(t *testing.T) {
	s, _ := montar(t, novoRepoFalso())
	if rec := requisitar(s, http.MethodPost, "/abc", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("esperava 405, veio %d", rec.Code)
	}
}

func TestPaisDoCabecalho(t *testing.T) {
	casos := map[string]string{"br": "BR", " PT ": "PT", "XX": "", "T1": "", "BRA": "", "1A": "", "": ""}
	for entrada, esperado := range casos {
		if got := PaisDoCabecalho(entrada); got != esperado {
			t.Errorf("PaisDoCabecalho(%q) = %q, esperava %q", entrada, got, esperado)
		}
	}
}

func TestTruncarRespeitaUTF8(t *testing.T) {
	texto := "ação"
	got := truncar(texto, 2) // "a" + primeiro byte de "ç"
	if got != "a" {
		t.Fatalf("truncar quebrou UTF-8: %q", got)
	}
}
