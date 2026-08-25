# STEP 3.2 — `admin_panel` v1: listar chamados e filtros

## Objetivo

- Permitir que admin liste chamados com filtros básicos.

## Paths

- `cmd/server/main.go`
- `internal/app/store.go`

## Contrato HTTP

- `GET /admin/calls?status=&category=&assigned_user_id=&scope=&from=&to=&q=&limit=&offset=`
- Response 200: `{ "calls": Call[] }`

## Regras

- `status` deve ser enum válido quando informado.
- `category` deve ser enum válido quando informado.
- `scope` aceita `available`, `mine` ou `all`.
- Atendente com `scope=all` recebe apenas seus chamados.
- `assigned_user_id` é filtro administrativo para `gerente` e `dev`.
- `from` e `to` aceitam ISO 8601/RFC3339 ou `YYYY-MM-DD`.
- `q` busca em ID, nome, contato e descrição.
- Usar prepared statements.
- Limitar a 50 resultados por padrão.

## Testes

- Filtro por status.
- Filtro por categoria.
- Filtro por responsável para gerente/dev.
- Scope `mine` e `available` para atendente.
- Rejeição de status inválido.
- Acesso sem token retorna 401.

## Critério de aceite

- Lista respeita filtros, escopo de acesso e não expõe rota sem autorização.
