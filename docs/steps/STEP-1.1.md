# STEP 1.1 — `create_call` v1: persistência SQLite

## Objetivo

- Implementar criação e recuperação de chamados no pacote Go de aplicação.

## Paths

- `internal/app/store.go`
- `internal/app/models.go`
- `data/schema.sql`

## Contrato Go

- `OpenStore(dbPath string) (*Store, error)`
- `CreateCall(ctx context.Context, input CreateCallInput) (Call, error)`
- `GetCall(ctx context.Context, id string) (Call, error)`
- `GetCallDetail(ctx context.Context, id string) (CallDetail, error)`
- `AddMessage(ctx context.Context, callID, text, author string) (Message, error)`

## Regras

- Validar `name`, `contact`, `category` e `description`.
- Gerar ID `CH-<base36>-<rand>`.
- Criar chamados com status `aberto`.
- Calcular `sla_due_at` conforme categoria.
- Persistir em `data/app.db` por padrão.

## Testes

```sh
go test ./internal/app ./cmd/server
```

## Critério de aceite

- `CreateCall` retorna `Call` persistido e `GetCallDetail` recupera chamado com mensagens em ordem cronológica.
