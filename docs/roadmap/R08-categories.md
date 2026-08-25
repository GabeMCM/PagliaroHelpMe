# R08 — Categorias de chamado

Status: implementado.

## Objetivo

Classificar chamados para triagem e métricas.

## Dependências

- R07.

## Escopo

- Adicionar `category` em `calls`.
- Atualizar formulário público.
- Atualizar admin/lista/detalhe/filtros.
- Incluir categoria no CSV.

## Valores

```text
acesso
financeiro
tecnico
suporte_geral
```

## Regras

- Categoria obrigatória em novos chamados.
- Para bancos antigos, usar `suporte_geral` como default.
- Categoria aparece no admin e no dashboard.
- Acompanhamento público pode mostrar categoria, se desejado; se houver dúvida, manter invisível inicialmente.

## Testes

- Criar chamado com categoria válida.
- Rejeitar categoria inválida.
- Filtrar por categoria.
- CSV inclui categoria.

## Critério de aceite

- Chamados possuem categoria persistida e filtrável.
