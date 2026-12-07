# Encurta

[![CI](https://img.shields.io/github/actions/workflow/status/pefalne/encurta-br/ci.yml?branch=main&label=CI)](https://github.com/pefalne/encurta-br/actions/workflows/ci.yml) [![CodeQL](https://img.shields.io/github/actions/workflow/status/pefalne/encurta-br/codeql.yml?branch=main&label=CodeQL)](https://github.com/pefalne/encurta-br/actions/workflows/codeql.yml)

Encurtador de links com estatísticas, feito em dois serviços que dividem o mesmo PostgreSQL:

- **painel/**: Django 6 (Python 3.12). Conta de usuário, criação e gestão dos links, estatísticas e Django admin.
- **redirecionador/**: Go (só biblioteca padrão + [pgx](https://github.com/jackc/pgx)). Responde `GET /{codigo}` com 302 e registra o clique.

**No ar:** painel em https://encurta-painel-pefalne.vercel.app · redirecionador em https://encurta-pefalne.vercel.app (teste: [encurta-pefalne.vercel.app/repo](https://encurta-pefalne.vercel.app/repo) leva a este repositório).

![Página de estatísticas de um link](docs/painel.png)

## O que ele faz

- Cadastro, login e logout (autenticação nativa do Django).
- Link curto com código aleatório (7 caracteres, sem letras ambíguas como `0/O` e `1/l`) ou personalizado (`/natal`).
- Validação da URL de destino: só `http://` e `https://`. Esquemas perigosos (`javascript:`, `data:`, `vbscript:`, `file:`…) são bloqueados, inclusive com truques como `java\tscript:`. Também recusa encurtar um link do próprio encurtador, o que criaria um laço.
- Expiração opcional e botão de ativar/desativar. O redirecionador responde **410** para link expirado ou desativado e **404** para código inexistente.
- Estatísticas por link: cliques por dia nos últimos 30 dias (gráfico em SVG gerado no template, sem biblioteca de gráficos), por país (cabeçalho `CF-IPCountry`), por origem (referer) e por tipo de aparelho (a partir do user-agent).
- Django admin configurado para links e cliques.
- Dados de exemplo com `python manage.py semear`.

## Arquitetura

```mermaid
flowchart LR
    U[Visitante] -- "GET /natal" --> R[Redirecionador Go]
    R -- "302 Location" --> U
    R -- "SELECT links (com cache)" --> DB[(PostgreSQL)]
    R -- "INSERT cliques (lote ou síncrono)" --> DB
    D[Dono do link] -- "navegador" --> P[Painel Django]
    P -- "migrações, CRUD, estatísticas" --> DB
```

Em texto: o painel é o **dono do esquema**. As tabelas `links` e `cliques` são criadas pelas migrações do Django, com os nomes fixados por `db_table` em [`painel/links/models.py`](painel/links/models.py). O redirecionador só lê `links` e grava em `cliques`, com as colunas escritas explicitamente em [`redirecionador/pkg/postgres/repositorio.go`](redirecionador/pkg/postgres/repositorio.go).

| Tabela | Colunas usadas pelo Go |
|---|---|
| `links` | `id`, `codigo`, `url_destino`, `ativo`, `expira_em` |
| `cliques` | `link_id`, `criado_em`, `referer`, `user_agent`, `pais` |

O redirecionador roda de dois jeitos, com o mesmo pacote de regras (`pkg/encurtador`):

| Modo | Onde | Como grava o clique |
|---|---|---|
| Servidor (`main.go`) | Docker local ou qualquer VPS | Canal + goroutine que grava em lote (até 200 cliques ou a cada 1 s) com `COPY`. Se a fila encher, descarta e conta, sem travar o redirecionamento. |
| Serverless (`api/index.go`) | Vercel | Síncrono e curto (prazo de 1,5 s), porque a função pode ser congelada logo depois da resposta e uma goroutine perderia cliques. |

Nos dois modos há cache em memória com TTL curto (padrão 30 s; resultados "não existe" ficam no máximo 5 s) e `GET /saude` para healthcheck.

### Estrutura

```
encurta-br/
├── docker-compose.yml      # ambiente local: postgres + painel + redirecionador
├── render.yaml             # deploy grátis do painel no Render
├── painel/                 # Django
│   ├── config/             # settings, urls, wsgi
│   ├── links/              # app: models, forms, views, estatísticas, admin, testes
│   │   └── management/commands/semear.py
│   ├── templates/  static/
│   ├── Dockerfile  entrypoint.sh  build.sh
└── redirecionador/         # Go
    ├── main.go             # modo servidor
    ├── api/index.go        # modo serverless (Vercel)
    ├── vercel.json
    ├── pkg/encurtador # regras, cache, gravador, handlers (testado sem banco)
    ├── pkg/postgres   # implementação do repositório com pgx
    └── Dockerfile          # multi-stage, imagem final distroless
```

## Rodar localmente com Docker

Precisa só do Docker.

```bash
cp .env.example .env        # opcional: sem .env valem os padrões do compose
docker compose up -d --build
```

- Painel: <http://localhost:8000> (usuário `demo`, senha `demo12345`, criados porque `SEMEAR_DEMO=1`)
- Redirecionador: <http://localhost:8080>, por exemplo <http://localhost:8080/docs-django>

Testando o redirecionamento na linha de comando:

```bash
curl -i http://localhost:8080/docs-django        # 302 + Location
curl -i http://localhost:8080/rascunho           # 410 (desativado)
curl -i http://localhost:8080/nao-existe         # 404
curl http://localhost:8080/saude                 # {"status":"ok","banco":"ok"}
```

Outros comandos úteis:

```bash
docker compose exec painel python manage.py createsuperuser   # acesso ao /admin/
docker compose exec painel python manage.py semear --limpar    # recria os dados de exemplo
docker compose down            # para tudo (os dados ficam no volume)
docker compose down -v         # para e apaga o banco
```

## Testes

```bash
# Redirecionador (não precisa de banco: o repositório é uma interface com versão falsa nos testes)
cd redirecionador && go test -race ./...
# ou, sem Go instalado:
docker run --rm -v "$PWD/redirecionador":/app -w /app golang:1.23 go test ./...

# Painel contra o Postgres do compose
docker compose run --rm painel python manage.py test

# Painel sem Docker (usa SQLite quando não há DATABASE_URL)
cd painel && pip install -r requirements.txt && python manage.py test
```

## Variáveis de ambiente

| Variável | Serviço | Padrão | Para quê |
|---|---|---|---|
| `DATABASE_URL` | os dois | — | `postgres://usuario:senha@host:5432/banco`. Parâmetros como `?sslmode=require` são respeitados. Sem ela, o painel usa SQLite. |
| `DJANGO_SECRET_KEY` | painel | — | Obrigatória fora do modo debug. |
| `DJANGO_DEBUG` | painel | `0` | `1` liga o modo de desenvolvimento. |
| `DJANGO_ALLOWED_HOSTS` | painel | `localhost,127.0.0.1` | Hosts aceitos, separados por vírgula. No Render o host público entra sozinho. |
| `DJANGO_CSRF_TRUSTED_ORIGINS` | painel | `http://localhost:8000,…` | Origens confiáveis para formulários. |
| `DJANGO_COOKIES_SEGUROS` | painel | `0` | `1` marca cookies como `Secure` (use com HTTPS). |
| `DJANGO_TIME_ZONE` | painel | `America/Sao_Paulo` | Fuso usado para agrupar cliques por dia. |
| `ENCURTA_URL_BASE` | painel | `http://localhost:8080` | Endereço público do redirecionador, usado para montar o link curto. |
| `SEMEAR_DEMO` | painel (Docker) | `1` no compose | Cria o usuário demo e os links de exemplo ao subir. |
| `CACHE_TTL` | redirecionador | `30s` | Tempo de vida do cache em memória (`0` desliga). |
| `URL_PAINEL` | redirecionador | vazio | Para onde vai quem abre `/` no domínio curto. |
| `PORTA` | redirecionador | `8080` | Porta HTTP no modo servidor. |
| `PAINEL_PORTA` / `REDIRECIONADOR_PORTA` | compose | `8000` / `8080` | Portas expostas no seu computador. Se mudar, ajuste também `ENCURTA_URL_BASE`, `URL_PAINEL` e `DJANGO_CSRF_TRUSTED_ORIGINS`. |

## Publicar de graça (Neon + Vercel + Render)

O Docker é só para desenvolvimento. Em produção cada parte vai para um serviço com plano gratuito:

| Parte | Onde | Plano |
|---|---|---|
| Banco PostgreSQL | [Neon](https://neon.tech) | Free |
| Redirecionador (Go) | [Vercel](https://vercel.com), runtime Go nativo | Hobby |
| Painel (Django) | [Render](https://render.com), runtime Python nativo | Free |

O painel ficou no Render e não na Vercel porque o Django precisa de `migrate`, arquivos estáticos e sessões, e isso é mais simples num processo gunicorn comum do que adaptado para funções serverless. O redirecionador, que é a parte acessada pelo público, fica na Vercel, que responde rápido e não "dorme".

### 1. Banco na Neon

1. Crie um projeto na Neon (região `sa-east-1`, São Paulo, se o público for brasileiro).
2. Copie duas connection strings no painel da Neon:
   - **direta** (sem `-pooler` no host), para o painel Django;
   - **com pooling** (host com `-pooler`), para o redirecionador na Vercel.
   As duas terminam com `?sslmode=require`.

### 2. Painel no Render

1. Publique este repositório no GitHub.
2. No Render: **New → Blueprint**, escolha o repositório. Ele lê o [`render.yaml`](render.yaml) e cria o serviço `encurta-painel` no plano free.
3. Preencha as variáveis pedidas:
   - `DATABASE_URL`: a string **direta** da Neon;
   - `ENCURTA_URL_BASE`: o endereço que a Vercel vai dar ao redirecionador (por exemplo `https://encurta-br.vercel.app`; dá para ajustar depois).
4. O build roda [`painel/build.sh`](painel/build.sh): instala dependências, `collectstatic` (servido pelo WhiteNoise) e `migrate`, que cria as tabelas também usadas pelo Go.
5. Crie o administrador rodando no seu computador, apontando para a Neon (o plano free do Render não tem shell):
   ```bash
   cd painel
   DATABASE_URL='postgresql://…neon.tech/encurta?sslmode=require' DJANGO_DEBUG=1 python manage.py createsuperuser
   ```

> **Opção sem Render:** o painel também roda na Vercel. Crie outro projeto com **Root Directory** `painel` (Framework: Other). O `painel/app.py` expõe a aplicação WSGI, e com a variável `VERCEL` (a Vercel define sozinha) o painel libera os endereços `.vercel.app` e serve os estáticos pelo WhiteNoise sem `collectstatic`. Variáveis: `DATABASE_URL`, `DJANGO_SECRET_KEY`, `DJANGO_ALLOWED_HOSTS`, `DJANGO_CSRF_TRUSTED_ORIGINS` e `DJANGO_DEBUG=0`. As tabelas são criadas rodando `python manage.py migrate` uma vez, apontando para o banco.

### 3. Redirecionador na Vercel

1. Na Vercel: **Add New → Project**, importe o mesmo repositório.
2. Em **Root Directory**, escolha `redirecionador`. Framework preset: **Other**. Não precisa de build command.
3. Variáveis de ambiente:
   - `DATABASE_URL`: a string **com pooling** da Neon;
   - `URL_PAINEL`: o endereço do painel no Render (por exemplo `https://encurta-painel.onrender.com/`);
   - `CACHE_TTL` (opcional): `30s`.
4. Deploy. A Vercel compila `api/index.go` como função Go, e o [`vercel.json`](redirecionador/vercel.json) reescreve `/{codigo}` e `/saude` para ela.
5. Teste: `curl -i https://SEU-PROJETO.vercel.app/saude` e depois um código criado no painel.

### Limites dos planos gratuitos

- **Render free**: o painel "dorme" após 15 minutos sem acesso e leva uns 30 a 60 segundos para acordar. Os links curtos não são afetados, porque quem redireciona é a Vercel.
- **Neon free**: o banco suspende quando fica ocioso e acorda em menos de um segundo no primeiro acesso. O armazenamento gratuito é limitado; acompanhe o tamanho da tabela `cliques`.
- **Vercel Hobby**: uso pessoal e não comercial, com cota mensal de execuções de função.

Esses limites mudam com o tempo: confira as páginas de preço de cada serviço antes de publicar.

## Decisões

- **Go no redirecionamento.** É o caminho quente: cada clique passa por ali. Um binário Go estático consome poucos MB de memória, sobe instantaneamente (bom para serverless), aguenta muita concorrência com goroutines e dispensa framework. O cache em memória e a gravação em lote tiram o banco do caminho crítico.
- **Django no painel.** O painel tem formulários, autenticação, admin e migrações: tudo isso o Django entrega pronto e testado. Escrever isso em Go seria código a mais sem ganho real.
- **Um banco, um dono do esquema.** Só o Django cria e altera tabelas. O Go depende de cinco colunas, documentadas nos dois lados. Isso evita duas ferramentas de migração brigando.
- **Classificação de aparelho na leitura.** O Go grava o user-agent bruto e o Django classifica ao montar as estatísticas. Melhorar a classificação não exige reprocessar dados nem mexer no redirecionador.
- **Repositório como interface.** Os testes do Go rodam sem Postgres, com um repositório falso em memória.
- **302, não 301.** O 301 fica em cache no navegador e o clique seguinte não chegaria ao servidor, o que estragaria as estatísticas e impediria desativar o link.
- **Defesa em profundidade.** O painel valida a URL, e o redirecionador também se recusa a redirecionar para qualquer coisa que não seja `http`/`https`, mesmo que alguém altere o banco à mão.

## Licença

[MIT](LICENSE) © 2026 Pedro Alves
