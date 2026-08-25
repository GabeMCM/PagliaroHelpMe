# R04 — CSV baixável e seguro

Status: implementado.

## Objetivo

Responder o CSV diretamente no endpoint e proteger contra formula injection.

## Dependências

- R01.

## Escopo

- Alterar `GET /admin/calls?export=csv`.
- Em vez de retornar `{ "path": "..." }`, retornar arquivo CSV.
- Manter permissões por usuário usando `ListCallsForUser`.
- Escapar células perigosas.

## Headers

```text
Content-Type: text/csv; charset=utf-8
Content-Disposition: attachment; filename="calls-YYYYMMDDTHHMMSSZ.csv"
```

## Formula injection

Se qualquer célula começar com:

```text
=
+
-
@
```

prefixar com apóstrofo:

```text
'=valor
```

## Testes

- Export sem login retorna 401.
- Export autenticado retorna `text/csv`.
- Header `Content-Disposition` existe.
- Campos com `=`, `+`, `-`, `@` são escapados.

## Critério de aceite

- Browser baixa o CSV.
- Conteúdo respeita filtros e permissões.
- CSV não executa fórmulas ao abrir em planilha.
