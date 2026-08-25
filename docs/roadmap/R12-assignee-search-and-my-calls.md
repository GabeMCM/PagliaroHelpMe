# R12 — Busca por responsável e visão “meus chamados”

Status: implementado.

## Objetivo

Melhorar operação diária do painel interno.

## Dependências

- R08.
- R09.

## Escopo

- Adicionar filtro por responsável.
- Adicionar modo de lista para colaboradores.
- Atualizar UI admin.
- Atualizar CSV para respeitar filtros.

## API

Adicionar query params:

```text
assigned_user_id=
scope=available|mine|all
```

## Regras

- Atendente:
  - `scope=available`: chamados abertos sem responsável.
  - `scope=mine`: chamados assumidos por ele.
  - `scope=all`: tratar como `mine`, nunca liberar todos.
- Gerente/dev:
  - podem usar `all`, `mine`, `available` e `assigned_user_id`.
- Busca por responsável deve combinar com status, categoria e texto.

## UI

- Adicionar seletor:
  - `Disponiveis`
  - `Meus`
  - `Todos` apenas gerente/dev
- Adicionar filtro de responsável para gerente/dev.

## Testes

- Atendente em `mine` vê apenas chamados próprios.
- Atendente em `available` vê abertos sem responsável.
- Atendente não consegue usar `all` para ver chamados de outros.
- Gerente/dev filtra por qualquer responsável.

## Critério de aceite

- Cada colaborador encontra seus chamados sem violar isolamento de acesso.
