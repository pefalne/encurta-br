package encurtador

import (
	"testing"
	"time"
)

func TestCacheGuardaEVence(t *testing.T) {
	agora := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	c := NovoCache(30*time.Second, 10)
	c.agora = func() time.Time { return agora }

	c.Guardar("abc", &Link{ID: 1, Codigo: "abc"})
	if l, ok := c.Obter("abc"); !ok || l.ID != 1 {
		t.Fatalf("esperava achar o link no cache, veio %v %v", l, ok)
	}

	agora = agora.Add(31 * time.Second)
	if _, ok := c.Obter("abc"); ok {
		t.Fatal("o item deveria ter vencido")
	}
}

func TestCacheNegativoDuraMenos(t *testing.T) {
	agora := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	c := NovoCache(30*time.Second, 10)
	c.agora = func() time.Time { return agora }

	c.Guardar("nada", nil)
	if l, ok := c.Obter("nada"); !ok || l != nil {
		t.Fatal("esperava resultado negativo no cache")
	}
	agora = agora.Add(6 * time.Second)
	if _, ok := c.Obter("nada"); ok {
		t.Fatal("negativo deveria vencer em 5s")
	}
}

func TestCacheDesligado(t *testing.T) {
	c := NovoCache(0, 10)
	c.Guardar("abc", &Link{ID: 1})
	if _, ok := c.Obter("abc"); ok {
		t.Fatal("cache com TTL zero não deveria guardar nada")
	}
}

func TestCacheRespeitaMaximo(t *testing.T) {
	c := NovoCache(time.Minute, 3)
	for _, k := range []string{"a", "b", "c", "d", "e"} {
		c.Guardar(k, &Link{Codigo: k})
	}
	if c.Tamanho() > 3 {
		t.Fatalf("cache passou do máximo: %d itens", c.Tamanho())
	}
	if _, ok := c.Obter("e"); !ok {
		t.Fatal("o último item guardado deveria estar presente")
	}
}
