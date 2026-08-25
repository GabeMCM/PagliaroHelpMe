# STEP 3.3 — `admin_panel` v1: mensagens e status

## Objetivo

- Permitir que admin responda chamados e altere status.

## Paths

- `cmd/server/main.go`
- `internal/app/store.go`

## Contratos HTTP

- `POST /admin/calls/{id}/messages`
  - Request: `{ "text": "..." }`
  - Response 201: `{ "message": Message }`
- `POST /admin/calls/{id}/request-help`
  - Request: `{ "reason": "..." }`
  - Response 200: `{ "call": Call }`
- `PATCH /admin/calls/{id}`
  - Request: `{ "status": "em_tratamento" }`
  - Response 200: `{ "call": Call }`
- `PATCH /admin/calls/{id}/internal-note`
  - Request: `{ "internal_note": "..." }`
  - Response 200: `{ "call": Call }`
- `POST /admin/calls/{id}/reopen`
  - Response 200: `{ "call": Call }`

## Regras

- Mensagem admin usa `author: "admin"`.
- `text` é obrigatório e limitado a 2000 caracteres.
- Resposta ao cliente exige que o usuario interno participe do chamado.
- Pedido de ajuda exige chamado ativo e usuario participante.
- Pedido de ajuda marca o chamado para aparecer em `scope=available`; quando outro usuario entra no atendimento, o destaque é removido.
- Status aceita apenas `aberto`, `em_tratamento`, `encerrado`.
- Transições v1: mesmo status, `aberto -> em_tratamento`, `em_tratamento -> encerrado`.
- Atualizações preenchem `updated_at`.
- Mensagens e alterações de status registram auditoria.
- Ao encerrar chamado, preencher `resolved_at` e `resolution_minutes`.
- Observação interna é limitada a 4000 caracteres e não aparece na rota pública.
- Reabrir exige chamado encerrado e permissão de gerente/dev ou responsável.
- Reabrir limpa `resolved_at` e `resolution_minutes` e cria mensagem `system`.

## Testes

- Criar mensagem e recuperar no detalhe.
- Bloquear mensagem de usuario sem participação no chamado.
- Pedir ajuda e permitir que outro usuario entre como participante.
- Alterar status em transição permitida.
- Rejeitar transição inválida.
- Rejeitar operador sem token.
- Verificar evento de auditoria no detalhe administrativo.
- Editar observação interna como responsável.
- Reabrir chamado encerrado como responsável ou gerente/dev.

## Critério de aceite

- Mensagens, pedido de ajuda, status, observação interna e reabertura persistem com histórico no admin.
