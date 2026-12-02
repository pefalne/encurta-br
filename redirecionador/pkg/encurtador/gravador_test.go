package encurtador

import (
	"context"
	"testing"
	"time"
)

func TestGravadorJuntaEmLotes(t *testing.T) {
	repo := novoRepoFalso()
	g := NovoGravador(repo, ConfigGravador{Capacidade: 100, TamanhoLote: 10, Intervalo: time.Hour}, nil)
	g.Iniciar()

	for i := 0; i < 25; i++ {
		if !g.Registrar(Clique{LinkID: int64(i)}) {
			t.Fatalf("registro %d recusado", i)
		}
	}
	if err := g.Encerrar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(repo.copiaCliques()); n != 25 {
		t.Fatalf("esperava 25 cliques gravados, veio %d", n)
	}
	// 10 + 10 (por tamanho) + 5 (no encerramento)
	if repo.lotes != 3 {
		t.Fatalf("esperava 3 lotes, veio %d", repo.lotes)
	}
	gravados, descartados, falhas := g.Estatisticas()
	if gravados != 25 || descartados != 0 || falhas != 0 {
		t.Fatalf("contadores errados: %d %d %d", gravados, descartados, falhas)
	}
}

func TestGravadorDescarregaPorTempo(t *testing.T) {
	repo := novoRepoFalso()
	g := NovoGravador(repo, ConfigGravador{Capacidade: 100, TamanhoLote: 1000, Intervalo: 20 * time.Millisecond}, nil)
	g.Iniciar()
	defer g.Encerrar(context.Background())

	g.Registrar(Clique{LinkID: 7})
	prazo := time.Now().Add(2 * time.Second)
	for time.Now().Before(prazo) {
		if len(repo.copiaCliques()) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("o clique deveria ter sido gravado pelo intervalo")
}

func TestGravadorDescartaQuandoCheio(t *testing.T) {
	repo := novoRepoFalso()
	// Sem Iniciar: ninguém consome o canal.
	g := NovoGravador(repo, ConfigGravador{Capacidade: 2, TamanhoLote: 10, Intervalo: time.Hour}, nil)
	g.Registrar(Clique{})
	g.Registrar(Clique{})
	if g.Registrar(Clique{}) {
		t.Fatal("o terceiro registro deveria ser descartado")
	}
	if _, descartados, _ := g.Estatisticas(); descartados != 1 {
		t.Fatalf("esperava 1 descartado, veio %d", descartados)
	}
}

func TestGravadorTentaDeNovo(t *testing.T) {
	repo := novoRepoFalso()
	repo.falhasGravar = 1
	g := NovoGravador(repo, ConfigGravador{Capacidade: 10, TamanhoLote: 1, Intervalo: time.Hour}, nil)
	g.Iniciar()
	g.Registrar(Clique{LinkID: 1})
	g.Encerrar(context.Background())
	if len(repo.copiaCliques()) != 1 {
		t.Fatal("a segunda tentativa deveria ter gravado o clique")
	}
}

func TestRegistrarDepoisDeEncerrarNaoQuebra(t *testing.T) {
	g := NovoGravador(novoRepoFalso(), ConfigGravador{}, nil)
	g.Iniciar()
	g.Encerrar(context.Background())
	if g.Registrar(Clique{}) {
		t.Fatal("depois de encerrar, o registro deve ser recusado")
	}
}
