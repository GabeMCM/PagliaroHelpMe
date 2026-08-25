# STEP 0.1 — Configurar ambiente Go

## Objetivo

- Garantir que o ambiente de desenvolvimento tenha Go, SQLite e Git disponíveis.

## Saída esperada

- `go version` retorna versão compatível com o `go.mod`.
- `go test ./...` consegue baixar/usar dependências do módulo.
- `sqlite3` está disponível para inspeção manual do banco.

## Comandos de verificação

```sh
go version
go env GOPATH
sqlite3 --version
go test ./...
```

## Arquivos relacionados

- `go.mod`
- `go.sum`
- `flake.nix`
- `.envrc`

## Critério de aceite

- Ambiente executa `go run ./cmd/server` e `go test ./...`.
