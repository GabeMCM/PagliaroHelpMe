# STEP 1.2 — `create_call` v1: endpoint `POST /calls`

## Objetivo

- Expor endpoint HTTP para criação de chamados.

## Path

- `cmd/server/main.go`

## Contrato HTTP

- `POST /calls`
- Request: `{ "name": "...", "contact": "11987654321", "category": "acesso", "description": "..." }`
- Response 201: `{ "id": "CH-..." }`
- Response 400: `{ "error": "..." }`
- Response 500: `{ "error": "..." }`

## Regras

- Handler valida e normaliza payload antes de chamar `Store.CreateCall`.
- API responde JSON.
- Erros de validação retornam 400.

## Verificação

```sh
curl -s -X POST http://127.0.0.1:8000/calls \
  -H 'Content-Type: application/json' \
  -d '{"name":"Cliente","contact":"11987654321","category":"suporte_geral","description":"Preciso de ajuda"}'
```

## Critério de aceite

- `POST /calls` retorna 201 com ID publico aleatorio, e o registro fica persistido no SQLite.
