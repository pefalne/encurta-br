package encurtador

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// GravadorDeCliques é a parte do repositório usada pelo Gravador.
type GravadorDeCliques interface {
	GravarCliques(ctx context.Context, cliques []Clique) error
}

// ConfigGravador ajusta o comportamento do Gravador.
type ConfigGravador struct {
	Capacidade  int           // tamanho do canal (fila em memória)
	TamanhoLote int           // grava assim que juntar este número de cliques
	Intervalo   time.Duration // ou a cada intervalo, o que vier primeiro
}

// Gravador recebe cliques por um canal e grava em lotes numa goroutine
// separada, para que o redirecionamento nunca espere o banco.
type Gravador struct {
	repo   GravadorDeCliques
	cfg    ConfigGravador
	canal  chan Clique
	feito  chan struct{}
	log    *slog.Logger
	mu     sync.RWMutex
	fechou bool

	descartados atomic.Int64
	gravados    atomic.Int64
	falhas      atomic.Int64
}

// NovoGravador cria o gravador; chame Iniciar para começar a consumir.
func NovoGravador(repo GravadorDeCliques, cfg ConfigGravador, log *slog.Logger) *Gravador {
	if cfg.Capacidade <= 0 {
		cfg.Capacidade = 10000
	}
	if cfg.TamanhoLote <= 0 {
		cfg.TamanhoLote = 100
	}
	if cfg.Intervalo <= 0 {
		cfg.Intervalo = time.Second
	}
	if log == nil {
		log = slog.Default()
	}
	return &Gravador{
		repo:  repo,
		cfg:   cfg,
		canal: make(chan Clique, cfg.Capacidade),
		feito: make(chan struct{}),
		log:   log,
	}
}

// Iniciar dispara a goroutine que consome o canal.
func (g *Gravador) Iniciar() { go g.laco() }

// Registrar enfileira o clique sem bloquear. Se a fila estiver cheia (banco
// lento ou fora do ar), o clique é descartado e contabilizado.
func (g *Gravador) Registrar(c Clique) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.fechou {
		g.descartados.Add(1)
		return false
	}
	select {
	case g.canal <- c:
		return true
	default:
		g.descartados.Add(1)
		return false
	}
}

// Encerrar fecha a fila e espera o último lote ser gravado (ou o contexto acabar).
func (g *Gravador) Encerrar(ctx context.Context) error {
	g.mu.Lock()
	if !g.fechou {
		g.fechou = true
		close(g.canal)
	}
	g.mu.Unlock()
	select {
	case <-g.feito:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Estatisticas devolve contadores para logs e testes.
func (g *Gravador) Estatisticas() (gravados, descartados, falhas int64) {
	return g.gravados.Load(), g.descartados.Load(), g.falhas.Load()
}

func (g *Gravador) laco() {
	defer close(g.feito)
	relogio := time.NewTicker(g.cfg.Intervalo)
	defer relogio.Stop()
	lote := make([]Clique, 0, g.cfg.TamanhoLote)

	descarregar := func() {
		if len(lote) == 0 {
			return
		}
		g.gravar(lote)
		lote = make([]Clique, 0, g.cfg.TamanhoLote)
	}

	for {
		select {
		case c, ok := <-g.canal:
			if !ok {
				descarregar()
				return
			}
			lote = append(lote, c)
			if len(lote) >= g.cfg.TamanhoLote {
				descarregar()
			}
		case <-relogio.C:
			descarregar()
		}
	}
}

func (g *Gravador) gravar(lote []Clique) {
	var err error
	for tentativa := 1; tentativa <= 2; tentativa++ {
		ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
		err = g.repo.GravarCliques(ctx, lote)
		cancelar()
		if err == nil {
			g.gravados.Add(int64(len(lote)))
			return
		}
	}
	g.falhas.Add(int64(len(lote)))
	g.log.Error("falha ao gravar lote de cliques", "quantidade", len(lote), "erro", err)
}
