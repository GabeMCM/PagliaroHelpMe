# STEP 0.2 — Inicializar infraestrutura compartilhada

## Objetivo

- Criar os artefatos compartilhados usados pelos demais steps: modelos Go, validações e diretório de dados.

## Entregas

- `internal/app/models.go`
  - `Call`
  - `Message`
  - `CallDetail`
  - `AuditEvent`
  - `CreateCallInput`
  - validações de campos, categoria, status e ID
- `data/README.md`
- `data/schema.sql`
- diretório `data/exports/` criado sob demanda

## Contratos

- Status permitidos: `aberto`, `em_tratamento`, `encerrado`.
- Categorias permitidas: `acesso`, `financeiro`, `tecnico`, `suporte_geral`.
- Autores de mensagem permitidos: `admin`, `system`.
- Timestamps em UTC no formato ISO 8601/RFC3339.
- IDs de chamados começam com `CH-`.

## Verificação

```sh
go test ./...
sqlite3 data/app.db ".schema"
```

## Critério de aceite

- O pacote `internal/app` compila e o schema SQLite cria as tabelas centrais do sistema.
