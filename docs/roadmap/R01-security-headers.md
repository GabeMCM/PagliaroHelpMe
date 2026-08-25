# R01 — Headers HTTP de segurança

Status: implementado.

## Objetivo

Adicionar headers de segurança em todas as respostas sem alterar fluxos de negócio.

## Dependências

- Nenhuma.

## Escopo

- Criar middleware em `cmd/server/main.go`.
- Envolver o mux com esse middleware antes do logger ou junto dele.
- Aplicar headers em páginas e APIs.

## Headers mínimos

```text
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
Referrer-Policy: same-origin
Content-Security-Policy: default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'
```

Adicionar HSTS apenas quando houver HTTPS no deploy:

```text
Strict-Transport-Security: max-age=31536000; includeSubDomains
```

## Testes

- `GET /create` inclui headers.
- `GET /admin` inclui headers.
- `POST /calls` inclui headers.

## Critério de aceite

- Todas as respostas passam pelos headers.
- `go test ./...` passa.
