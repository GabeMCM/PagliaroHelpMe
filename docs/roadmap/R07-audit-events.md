# R07 — Histórico e auditoria

Status: implementado.

## Objetivo

Registrar ações relevantes por usuário para rastreabilidade.

## Dependências

- R05.

## Escopo

- Criar tabela `audit_events`.
- Criar função `RecordAuditEvent`.
- Registrar ações já existentes.
- Mostrar histórico no detalhe admin.

## Modelo

```text
id TEXT PRIMARY KEY
actor_user_id TEXT
call_id TEXT
action TEXT NOT NULL
metadata TEXT
created_at TEXT NOT NULL
```

## Ações mínimas

- `user.login`
- `user.create`
- `call.assign`
- `call.message`
- `call.status_change`
- `call.export_csv`

## API

Incluir em `GET /admin/calls/{id}`:

```json
{ "audit_events": [...] }
```

Ou criar endpoint:

```text
GET /admin/calls/{id}/audit
```

## Testes

- Login registra evento.
- Criar usuário registra evento.
- Assumir chamado registra evento.
- Alterar status registra evento.
- Atendente só vê auditoria dos chamados que pode ver.

## Critério de aceite

- Ações críticas têm rastro persistido.
