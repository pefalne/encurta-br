// Comando redirecionador: serviço HTTP que resolve /{codigo} para a URL
// de destino e registra o clique de forma assíncrona.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pefalne/encurta-br/redirecionador/internal/encurtador"
	"github.com/pefalne/encurta-br/redirecionador/internal/postgres"
)

func main() {
	checarSaude := flag.Bool("checar-saude", false, "consulta /saude no próprio contêiner e sai (útil no healthcheck)")
	flag.Parse()

	porta := variavel("PORTA", "8080")
	if *checarSaude {
		os.Exit(checar(porta))
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := rodar(porta, log); err != nil {
		log.Error("encerrando com erro", "erro", err)
		os.Exit(1)
	}
}

func rodar(porta string, log *slog.Logger) error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("defina DATABASE_URL (ex.: postgres://usuario:senha@db:5432/encurta)")
	}
	ttl, err := time.ParseDuration(variavel("CACHE_TTL", "30s"))
	if err != nil {
		return fmt.Errorf("CACHE_TTL inválido: %w", err)
	}

	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	pool, err := postgres.NovoPool(ctx, dsn, false)
	if err != nil {
		return fmt.Errorf("conectando ao Postgres: %w", err)
	}
	defer pool.Close()

	repo := postgres.Novo(pool)
	gravador := encurtador.NovoGravador(repo, encurtador.ConfigGravador{
		Capacidade:  10000,
		TamanhoLote: 200,
		Intervalo:   time.Second,
	}, log)
	gravador.Iniciar()

	servidor := encurtador.NovoServidor(encurtador.Opcoes{
		Repositorio: repo,
		Cache:       encurtador.NovoCache(ttl, 50000),
		Registrador: gravador,
		URLPainel:   os.Getenv("URL_PAINEL"),
		Logger:      log,
	})

	srv := &http.Server{
		Addr:              ":" + porta,
		Handler:           servidor.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	erros := make(chan error, 1)
	go func() {
		log.Info("redirecionador no ar", "porta", porta, "cache_ttl", ttl.String())
		erros <- srv.ListenAndServe()
	}()

	select {
	case err := <-erros:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}

	log.Info("desligando: terminando requisições e gravando cliques pendentes")
	ctxFim, cancelar := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelar()
	if err := srv.Shutdown(ctxFim); err != nil {
		log.Warn("shutdown do HTTP", "erro", err)
	}
	if err := gravador.Encerrar(ctxFim); err != nil {
		log.Warn("cliques pendentes não gravados", "erro", err)
	}
	gravados, descartados, falhas := gravador.Estatisticas()
	log.Info("fim", "cliques_gravados", gravados, "cliques_descartados", descartados, "cliques_com_falha", falhas)
	return nil
}

func checar(porta string) int {
	cliente := http.Client{Timeout: 3 * time.Second}
	resp, err := cliente.Get("http://127.0.0.1:" + porta + "/saude")
	if err != nil {
		fmt.Fprintln(os.Stderr, "sem resposta:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "status", resp.StatusCode)
		return 1
	}
	return 0
}

func variavel(nome, padrao string) string {
	if v := os.Getenv(nome); v != "" {
		return v
	}
	return padrao
}
