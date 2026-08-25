# STEP 4.1 — `shared` v1: notificações básicas

## Objetivo

- Registrar eventos simples de notificação sem bloquear respostas HTTP.

## Path

- `internal/app/store.go`

## Contrato Go

- `NotifyClient(callID, notificationType, payload string)`

## Implementação

- Escreve linhas em `data/notifications.log`.
- Eventos atuais:
  - `new_message`
  - `status_change`
- Chamadas são executadas em goroutine após persistência bem-sucedida.

## Testes

- Em banco real temporário, adicionar mensagem/status e validar log.
- Em `:memory:`, notificação não escreve arquivo.

## Critério de aceite

- Falha no log não interrompe fluxo principal de mensagem/status.
