package encurtador

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// RegistradorSincrono grava cada clique na hora, com prazo curto.
//
// É o modo usado na função serverless da Vercel: lá a instância pode ser
// congelada assim que a resposta termina, então uma goroutine com lote
// perderia cliques. O custo é alguns milissegundos a mais por redirecionamento.
type RegistradorSincrono struct {
	Repo   GravadorDeCliques
	Prazo  time.Duration
	Logger *slog.Logger
}

// Registrar grava o clique e devolve false se não conseguiu dentro do prazo.
func (r *RegistradorSincrono) Registrar(c Clique) bool {
	prazo := r.Prazo
	if prazo <= 0 {
		prazo = 1500 * time.Millisecond
	}
	ctx, cancelar := context.WithTimeout(context.Background(), prazo)
	defer cancelar()
	if err := r.Repo.GravarCliques(ctx, []Clique{c}); err != nil {
		log := r.Logger
		if log == nil {
			log = slog.Default()
		}
		log.Error("falha ao gravar clique", "erro", err)
		return false
	}
	return true
}

// ResolverServerless trata uma requisição vinda de um rewrite da Vercel.
// O vercel.json manda "/{codigo}" para "/api?codigo={codigo}"; aqui
// recuperamos o código da query (ou do caminho, se a plataforma preservar a
// URL original) e reaproveitamos as mesmas rotas do modo servidor.
func (s *Servidor) ResolverServerless() func(w http.ResponseWriter, r *http.Request) {
	h := s.Handler()
	return func(w http.ResponseWriter, r *http.Request) {
		caminho := r.URL.Path
		if codigo := r.URL.Query().Get("codigo"); codigo != "" {
			caminho = "/" + codigo
		} else if caminho == "/api" || caminho == "/api/" || caminho == "/api/index" {
			caminho = "/"
		}
		if caminho != r.URL.Path {
			r2 := r.Clone(r.Context())
			r2.URL.Path = caminho
			r2.URL.RawPath = ""
			r = r2
		}
		h.ServeHTTP(w, r)
	}
}
