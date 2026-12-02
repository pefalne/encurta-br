package encurtador

import (
	"sync"
	"time"
)

// Cache guarda links em memória por um tempo curto (TTL) para poupar o
// banco em links muito acessados. Também guarda resultados negativos
// ("não existe") por um tempo ainda menor, para aguentar varreduras de
// códigos inexistentes sem martelar o Postgres.
type Cache struct {
	mu          sync.RWMutex
	ttl         time.Duration
	ttlNegativo time.Duration
	maximo      int
	itens       map[string]itemCache
	agora       func() time.Time
}

type itemCache struct {
	link   *Link // nil = resultado negativo
	expira time.Time
}

// NovoCache cria um cache com o TTL e o número máximo de itens informados.
// TTL zero ou negativo desliga o cache.
func NovoCache(ttl time.Duration, maximo int) *Cache {
	if maximo <= 0 {
		maximo = 10000
	}
	negativo := 5 * time.Second
	if ttl < negativo {
		negativo = ttl
	}
	return &Cache{
		ttl:         ttl,
		ttlNegativo: negativo,
		maximo:      maximo,
		itens:       make(map[string]itemCache),
		agora:       time.Now,
	}
}

// Ativo informa se o cache está ligado.
func (c *Cache) Ativo() bool { return c != nil && c.ttl > 0 }

// Obter devolve (link, true) se o código está no cache e não venceu.
// Um link nil com ok=true significa "sabidamente inexistente".
func (c *Cache) Obter(codigo string) (*Link, bool) {
	if !c.Ativo() {
		return nil, false
	}
	c.mu.RLock()
	item, ok := c.itens[codigo]
	c.mu.RUnlock()
	if !ok || !c.agora().Before(item.expira) {
		return nil, false
	}
	return item.link, true
}

// Guardar coloca o link (ou nil, para negativo) no cache.
func (c *Cache) Guardar(codigo string, link *Link) {
	if !c.Ativo() {
		return
	}
	ttl := c.ttl
	if link == nil {
		ttl = c.ttlNegativo
	}
	agora := c.agora()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.itens) >= c.maximo {
		c.limparVencidos(agora)
		if len(c.itens) >= c.maximo {
			// Estratégia simples: esvazia tudo. O cache é só uma otimização.
			c.itens = make(map[string]itemCache)
		}
	}
	c.itens[codigo] = itemCache{link: link, expira: agora.Add(ttl)}
}

// Tamanho devolve quantos itens estão guardados (vencidos ou não).
func (c *Cache) Tamanho() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.itens)
}

func (c *Cache) limparVencidos(agora time.Time) {
	for k, v := range c.itens {
		if !agora.Before(v.expira) {
			delete(c.itens, k)
		}
	}
}
