# R11 — Reabrir chamado encerrado

Status: implementado.

## Objetivo

Permitir continuidade de atendimento quando um chamado encerrado precisa voltar.

## Dependências

- R07.
- R09.

## Escopo

- Criar endpoint de reabertura.
- Atualizar transições de status.
- Atualizar UI admin.
- Registrar auditoria.

## API proposta

```text
POST /admin/calls/{id}/reopen
```

Response:

```json
{ "call": Call }
```

## Regras

- `encerrado -> em_tratamento`.
- Permitido para gerente/dev.
- Permitido para o responsável original do chamado.
- Limpar `resolved_at` e `resolution_minutes`.
- Criar mensagem `system` opcional informando reabertura.

## Testes

- Responsável reabre chamado encerrado.
- Gerente/dev reabre qualquer chamado encerrado.
- Outro atendente não reabre.
- Chamado aberto não deve ser reaberto.

## Critério de aceite

- Reabertura preserva histórico e volta o chamado para atendimento.
