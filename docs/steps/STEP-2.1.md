# STEP 2.1 — `track_call` v3: endpoint `GET /calls/{id}`

## Objetivo

- Implementar leitura pública de um chamado e sua thread de mensagens.

## Paths

- `cmd/server/main.go`
- `internal/app/store.go`

## Contrato HTTP

- `GET /calls/{id}`
- Response 200: `{ "call": Call, "messages": Message[] }`
- Response 404: `{ "error": "not found" }`

## Regras

- Validar formato do ID antes de consultar.
- Ordenar mensagens por `timestamp ASC`.
- Não exigir autenticação admin nessa rota.
- Usar ID de chamado com alta aleatoriedade criptografica.
- Retornar 404 generico para ID inexistente.
- Omitir campos internos como categoria, SLA e auditoria.

## Testes

- ID existente retorna chamado e mensagens.
- ID inexistente retorna 404.

## Critério de aceite

- Cliente consulta o chamado criado pelo numero de acompanhamento.
