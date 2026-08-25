# R03 — Assumir chamado de forma atômica

Status: implementado.

## Objetivo

Evitar que dois colaboradores assumam o mesmo chamado em condição de corrida.

## Dependências

- R01.

## Observações

- R02 ajuda a reduzir abuso, mas este passo funciona sozinho depois de R01.

## Escopo

- Alterar `Store.AssignCall`.
- Usar `UPDATE` condicional e checar `RowsAffected`.
- Manter compatibilidade SQLite/Postgres.

## Regra

Um chamado pode ser assumido se:

- existe;
- não está encerrado;
- não possui responsável; ou
- já pertence ao mesmo usuário.

## Estratégia SQL

Atualizar com condição:

```sql
UPDATE calls
SET assigned_user_id = ?, status = ?, updated_at = ?
WHERE id = ?
  AND status <> 'encerrado'
  AND (assigned_user_id IS NULL OR assigned_user_id = ?)
```

Adaptar placeholders para Postgres.

## Testes

- Dois usuários tentam assumir o mesmo chamado.
- Apenas um fica responsável.
- O outro recebe erro.
- O mesmo usuário pode chamar assign novamente sem quebrar.

## Critério de aceite

- Ownership não pode ser roubado por corrida.
- Testes passam.
