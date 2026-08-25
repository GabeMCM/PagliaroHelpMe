# R09 — SLA interno e tempo até resolução

Status: implementado.

## Objetivo

Medir prazo e tempo de resolução sem expor essa informação ao cliente.

## Dependências

- R08.

## Escopo

- Adicionar campos internos em `calls`.
- Calcular SLA na criação.
- Preencher resolução ao encerrar.
- Mostrar indicadores no admin/dashboard.
- Não retornar campos internos na rota pública.

## Campos

```text
sla_due_at TEXT
resolved_at TEXT
resolution_minutes INTEGER
```

## SLA inicial sugerido

```text
acesso: 8 horas
financeiro: 16 horas
tecnico: 24 horas
suporte_geral: 24 horas
```

## Regras

- `sla_due_at` é definido na criação.
- `resolved_at` e `resolution_minutes` são preenchidos quando status vira `encerrado`.
- O passo R11 deve limpar `resolved_at` e `resolution_minutes` ao reabrir chamado.
- Campo é interno: não aparece em `GET /calls/{id}` público.

## Testes

- Criar chamado define `sla_due_at`.
- Encerrar chamado define `resolved_at` e `resolution_minutes`.
- Resposta pública não contém campos de SLA.

## Critério de aceite

- Admin consegue analisar SLA; cliente não vê esses dados.
