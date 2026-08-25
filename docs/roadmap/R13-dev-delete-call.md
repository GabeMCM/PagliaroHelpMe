# R13 - Exclusao de chamado por dev

Status: implementado.

## Objetivo

Permitir a exclusao permanente de chamados apenas para o papel `dev`.

## Escopo

- Adicionar `DELETE /admin/calls/{id}`.
- Validar a permissao no backend, sem confiar na ocultacao do botao.
- Excluir mensagens e eventos de auditoria vinculados antes do chamado.
- Exibir o botao Apagar apenas para `dev` no painel administrativo.

## Regras

- `gerente` e `atendente` recebem erro de autorizacao.
- A exclusao e permanente e nao pode ser desfeita.
- O mesmo contato pode possuir varios chamados; cada chamado e uma entidade independente.

## Testes

- Gerente nao consegue apagar chamado.
- Dev consegue apagar chamado.
- Chamado apagado deixa de estar acessivel publicamente.
