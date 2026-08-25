# R05 — Hardening de sessão

Status: implementado.

## Objetivo

Reduzir impacto de roubo de token e permitir logout real.

## Dependências

- R01.
- R02.

## Escopo

- Guardar hash do token em `sessions`, não o token puro.
- Criar `POST /admin/logout`.
- Apagar ou invalidar sessão no logout.
- Manter resposta de login com token em claro apenas uma vez.

## Modelo

Alterar `sessions`:

```text
token_hash TEXT PRIMARY KEY
user_id TEXT NOT NULL
expires_at TEXT NOT NULL
created_at TEXT NOT NULL
revoked_at TEXT
```

## Regras

- `UserBySession` calcula hash do Bearer recebido e busca por hash.
- Sessões expiradas ou revogadas não autenticam.
- Logout revoga a sessão atual.

## Testes

- Login retorna token.
- `GET /admin/me` funciona com token válido.
- Logout revoga token.
- Token revogado retorna 401.

## Critério de aceite

- Banco não armazena sessão reutilizável em texto puro.
- Logout server-side funciona.
