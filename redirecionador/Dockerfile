# Redirecionador do Encurta (Go) — build em duas etapas.
FROM golang:1.23-alpine AS construcao
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /saida/redirecionador .

# Imagem final: só o binário estático, sem shell, usuário sem privilégios.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=construcao /saida/redirecionador /redirecionador
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/redirecionador"]
