# STEP 1.4 — `create_call` v1: testes

## Objetivo

- Automatizar o fluxo básico de criação de chamado.

## Paths

- `cmd/server/main_test.go`
- testes adicionais futuros em `internal/app/*_test.go`

## Casos mínimos

- `GET /` serve a tela de abertura.
- `POST /calls` retorna 201 e `{ id }`.
- `GET /calls/{id}` recupera o chamado criado.

## Comando

```sh
go test ./...
```

## Critério de aceite

- Testes Go passam e cobrem o contrato de criação pública.
