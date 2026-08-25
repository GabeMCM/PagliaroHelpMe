# STEP 4.2 — `shared` v1: export CSV

## Objetivo

- Exportar chamados filtrados para CSV.

## Paths

- `internal/app/store.go`
- `cmd/server/main.go`

## Contratos

- Go: `BuildCallsCSVForUser(ctx context.Context, viewer User, filter ListCallsFilter) (filename string, data []byte, err error)`
- HTTP: `GET /admin/calls?export=csv&status=&category=&from=&to=&q=`
- Response 200: corpo CSV com `Content-Disposition: attachment`.

## Regras

- CSV em UTF-8.
- Cabeçalho: `id,name,contact,category,status,assigned_user,created_at,updated_at`.
- Respeita os mesmos filtros da listagem.
- Respeita as mesmas permissões da listagem.
- Registra auditoria `call.export_csv`.
- Células iniciadas por `=`, `+`, `-` ou `@` recebem apóstrofo inicial.

## Testes

- Criar conjunto de chamados.
- Exportar com filtro.
- Validar cabeçalho e linhas do CSV.
- Rejeitar export sem token admin.
- Validar `Content-Type: text/csv`.
- Validar `Content-Disposition: attachment`.

## Critério de aceite

- CSV é baixado com conteúdo compatível com filtros e permissões.
