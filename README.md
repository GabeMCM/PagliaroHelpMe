# Pagliaro Help Me

Sistema simples de chamados em Go com SQLite e telas HTML estáticas.

## Rodar

```sh
BOOTSTRAP_DEV_EMAIL="dev@example.com" \
BOOTSTRAP_DEV_PASSWORD="troque-esta-senha" \
go run ./cmd/server
```

Abrir:

- `http://127.0.0.1:8000/create`
- `http://127.0.0.1:8000/track`
- `http://127.0.0.1:8000/admin`

O bootstrap acima cria o primeiro usuario `dev` somente quando a tabela `users` estiver vazia. Depois disso, usuarios `dev` e `gerente` podem criar novos usuarios pelo painel.

Por padrão o app usa SQLite em `data/app.db`. Se `DATABASE_URL` existir, o app usa Postgres, útil para Neon/Vercel.

## Hospedar na própria máquina

Veja [docs/DEPLOY_LOCAL.md](docs/DEPLOY_LOCAL.md).

## Testes

```sh
go test ./...
```

## Estrutura

- `cmd/server/`: servidor HTTP e rotas.
- `internal/app/`: modelos, validações, regras e SQLite.
- `static/`: telas públicas e admin.
- `data/`: schema SQLite, banco local, logs e exportações.
- `docs/steps/`: plano incremental em Go.
