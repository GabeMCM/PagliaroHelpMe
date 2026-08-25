# R10 — Observação interna

Status: implementado.

## Objetivo

Permitir anotações internas em chamados sem expor ao cliente.

## Dependências

- R07 para auditar alterações.

## Escopo

- Adicionar `internal_note` em `calls`.
- Criar endpoint admin para atualizar observação.
- Mostrar campo no detalhe admin.
- Garantir ausência na resposta pública.

## API proposta

```text
PATCH /admin/calls/{id}/internal-note
```

Request:

```json
{ "internal_note": "..." }
```

Response:

```json
{ "call": Call }
```

## Regras

- Apenas usuários que podem operar o chamado podem editar observação.
- Gerente/dev podem editar qualquer chamado.
- Limite sugerido: 4000 caracteres.
- Não exportar observação no CSV por padrão.

## Testes

- Responsável edita observação.
- Outro atendente recebe 401.
- Gerente/dev edita qualquer observação.
- Rota pública não retorna `internal_note`.

## Critério de aceite

- Observação interna existe apenas no painel interno.
