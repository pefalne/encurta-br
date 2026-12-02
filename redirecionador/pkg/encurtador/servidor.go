package encurtador

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Mesmo formato aceito pelo painel (Django): letras, números, "-" e "_".
var padraoCodigo = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// Opcoes reúne as dependências do Servidor.
type Opcoes struct {
	Repositorio Repositorio
	Cache       *Cache
	Registrador Registrador
	URLPainel   string           // para onde mandar quem acessa "/"
	Agora       func() time.Time // relógio (substituível nos testes)
	Logger      *slog.Logger
}

// Servidor implementa as rotas HTTP do redirecionador.
type Servidor struct {
	repo      Repositorio
	cache     *Cache
	reg       Registrador
	urlPainel string
	agora     func() time.Time
	log       *slog.Logger
}

// NovoServidor monta o servidor com valores padrão para o que faltar.
func NovoServidor(o Opcoes) *Servidor {
	if o.Agora == nil {
		o.Agora = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Servidor{
		repo:      o.Repositorio,
		cache:     o.Cache,
		reg:       o.Registrador,
		urlPainel: o.URLPainel,
		agora:     o.Agora,
		log:       o.Logger,
	}
}

// Handler devolve o roteador HTTP.
func (s *Servidor) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /saude", s.saude)
	mux.HandleFunc("GET /{codigo}", s.redirecionar)
	mux.HandleFunc("/", s.raiz)
	return mux
}

func (s *Servidor) saude(w http.ResponseWriter, r *http.Request) {
	ctx, cancelar := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancelar()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.repo.Ping(ctx); err != nil {
		s.log.Warn("saúde: banco indisponível", "erro", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `{"status":"erro","banco":"indisponivel"}`)
		return
	}
	fmt.Fprint(w, `{"status":"ok","banco":"ok"}`)
}

func (s *Servidor) raiz(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead) && s.urlPainel != "" {
		http.Redirect(w, r, s.urlPainel, http.StatusFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		pagina(w, http.StatusMethodNotAllowed, "Método não permitido", "O redirecionador só aceita GET.")
		return
	}
	pagina(w, http.StatusNotFound, "Link não encontrado", "Confira se o endereço foi digitado corretamente.")
}

func (s *Servidor) redirecionar(w http.ResponseWriter, r *http.Request) {
	codigo := r.PathValue("codigo")
	if !padraoCodigo.MatchString(codigo) {
		pagina(w, http.StatusNotFound, "Link não encontrado", "Confira se o endereço foi digitado corretamente.")
		return
	}

	link, err := s.buscar(r.Context(), codigo)
	switch {
	case errors.Is(err, ErrNaoEncontrado):
		pagina(w, http.StatusNotFound, "Link não encontrado", "Confira se o endereço foi digitado corretamente.")
		return
	case err != nil:
		s.log.Error("erro ao buscar link", "codigo", codigo, "erro", err)
		pagina(w, http.StatusServiceUnavailable, "Serviço indisponível", "Tente de novo em alguns instantes.")
		return
	}

	agora := s.agora()
	if !link.Ativo {
		pagina(w, http.StatusGone, "Link desativado", "O dono deste link o desativou.")
		return
	}
	if link.Expirado(agora) {
		pagina(w, http.StatusGone, "Link expirado", "Este link tinha prazo de validade e ele já passou.")
		return
	}
	if !destinoSeguro(link.URLDestino) {
		// Defesa em profundidade: o painel já valida, mas nunca redirecionamos
		// para esquemas como javascript: ou data: mesmo se o banco for alterado à mão.
		s.log.Warn("destino recusado por esquema inseguro", "codigo", codigo)
		pagina(w, http.StatusNotFound, "Link não encontrado", "Confira se o endereço foi digitado corretamente.")
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "unsafe-url")
	http.Redirect(w, r, link.URLDestino, http.StatusFound)

	if r.Method == http.MethodGet && s.reg != nil {
		s.reg.Registrar(Clique{
			LinkID:    link.ID,
			CriadoEm:  agora.UTC(),
			Referer:   truncar(r.Referer(), 2000),
			UserAgent: truncar(r.UserAgent(), 1000),
			Pais:      PaisDoCabecalho(r.Header.Get("CF-IPCountry")),
		})
	}
}

// buscar consulta o cache e, se preciso, o repositório.
func (s *Servidor) buscar(ctx context.Context, codigo string) (*Link, error) {
	if link, ok := s.cache.Obter(codigo); ok {
		if link == nil {
			return nil, ErrNaoEncontrado
		}
		return link, nil
	}
	link, err := s.repo.BuscarLink(ctx, codigo)
	if errors.Is(err, ErrNaoEncontrado) {
		s.cache.Guardar(codigo, nil)
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	s.cache.Guardar(codigo, link)
	return link, nil
}

// PaisDoCabecalho normaliza o valor de CF-IPCountry (código ISO de 2 letras).
// Valores especiais da Cloudflare (XX = desconhecido, T1 = Tor) viram vazio.
func PaisDoCabecalho(valor string) string {
	v := strings.ToUpper(strings.TrimSpace(valor))
	if len(v) != 2 || v == "XX" || v == "T1" {
		return ""
	}
	for _, c := range v {
		if c < 'A' || c > 'Z' {
			return ""
		}
	}
	return v
}

func destinoSeguro(destino string) bool {
	u, err := url.Parse(destino)
	if err != nil || u.Host == "" {
		return false
	}
	esquema := strings.ToLower(u.Scheme)
	return esquema == "http" || esquema == "https"
}

// truncar corta o texto em no máximo n bytes sem quebrar caracteres UTF-8.
func truncar(texto string, n int) string {
	if len(texto) <= n {
		return texto
	}
	corte := n
	for corte > 0 && !utf8Inicio(texto[corte]) {
		corte--
	}
	return texto[:corte]
}

func utf8Inicio(b byte) bool { return b&0xC0 != 0x80 }

func pagina(w http.ResponseWriter, status int, titulo, texto string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>%[1]s · Encurta</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0B0F12;color:#E8ECEF;font:16px/1.5 system-ui,sans-serif;padding:16px}
main{max-width:420px}b{color:#FFD60A;font-size:56px;display:block;line-height:1}h1{margin:.4em 0 .2em;font-size:22px}p{color:#9AA4AD;margin:0}</style>
</head><body><main><b>%[2]d</b><h1>%[1]s</h1><p>%[3]s</p></main></body></html>`,
		html.EscapeString(titulo), status, html.EscapeString(texto))
}
