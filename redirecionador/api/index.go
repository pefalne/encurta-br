// Package handler é a função serverless do redirecionador na Vercel
// (runtime Go nativo). O vercel.json reescreve "/{codigo}" e "/saude" para cá.
//
// Diferenças em relação ao modo servidor (main.go, usado no Docker):
//   - o clique é gravado de forma síncrona (RegistradorSincrono), porque a
//     instância pode ser congelada logo depois da resposta;
//   - o pool usa poucas conexões e é criado uma vez por instância "quente".
//
// A regra de negócio é a mesma: pacote internal/encurtador.
package handler

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/pefalne/encurta-br/redirecionador/internal/encurtador"
	"github.com/pefalne/encurta-br/redirecionador/internal/postgres"
)

var (
	iniciar  sync.Once
	resolver func(http.ResponseWriter, *http.Request)
	erroIni  error
)

func preparar() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		erroIni = errSemBanco
		return
	}
	ttl, err := time.ParseDuration(variavel("CACHE_TTL", "30s"))
	if err != nil {
		ttl = 30 * time.Second
	}
	pool, err := postgres.NovoPool(context.Background(), dsn, true)
	if err != nil {
		erroIni = err
		return
	}
	repo := postgres.Novo(pool)
	srv := encurtador.NovoServidor(encurtador.Opcoes{
		Repositorio: repo,
		Cache:       encurtador.NovoCache(ttl, 10000),
		Registrador: &encurtador.RegistradorSincrono{Repo: repo, Prazo: 1500 * time.Millisecond, Logger: log},
		URLPainel:   os.Getenv("URL_PAINEL"),
		Logger:      log,
	})
	resolver = srv.ResolverServerless()
}

// Handler é o ponto de entrada chamado pela Vercel.
func Handler(w http.ResponseWriter, r *http.Request) {
	iniciar.Do(preparar)
	if erroIni != nil {
		slog.Error("redirecionador mal configurado", "erro", erroIni)
		http.Error(w, "Serviço mal configurado: confira DATABASE_URL.", http.StatusInternalServerError)
		return
	}
	resolver(w, r)
}

type erroTexto string

func (e erroTexto) Error() string { return string(e) }

const errSemBanco = erroTexto("defina DATABASE_URL nas variáveis de ambiente da Vercel")

func variavel(nome, padrao string) string {
	if v := os.Getenv(nome); v != "" {
		return v
	}
	return padrao
}
