# STEP 3.4 — `admin_panel` v1: UI admin

## Objetivo

- Criar painel administrativo para operar chamados.

## Path

- `static/admin.html`

## Funcionalidades

- Login por e-mail/senha com `POST /admin/login`.
- Token de sessao salvo em `localStorage`.
- Logout chama `POST /admin/logout` antes de limpar a sessão local.
- Lista de chamados com filtros por escopo, responsável, status, categoria e texto.
- Contato mascarado na lista.
- Detalhe com contato completo, descrição, categoria, SLA, mensagens, histórico, observação interna e status.
- Formulário para criar usuario visivel apenas para `gerente` e `dev`.
- Botao para assumir chamado aberto.
- Formulário para enviar mensagem.
- Campo para salvar observação interna.
- Controle para salvar status.
- Botão para reabrir chamado encerrado.
- Botão para baixar CSV.

## Testes manuais

- Entrar com usuario criado pelo bootstrap.
- Listar chamados.
- Abrir detalhe.
- Enviar mensagem.
- Salvar observação interna.
- Alterar status.
- Reabrir chamado encerrado.
- Baixar CSV.

## Critério de aceite

- Admin consegue gerenciar chamados pela UI e ações refletem no SQLite.
