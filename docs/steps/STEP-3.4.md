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
- Detalhe em formato de atendimento com contato completo, descrição como primeira mensagem, categoria, SLA, equipe no chamado, histórico, observação interna e status.
- Formulário para criar usuario visivel apenas para `gerente` e `dev`.
- Botao para assumir chamado aberto ou entrar em chamado com pedido de ajuda.
- Botao para pedir ajuda em chamado ativo assumido.
- Formulário para enviar mensagem.
- Campo para salvar observação interna.
- Controle para salvar status.
- Botão para reabrir chamado encerrado.
- Botão para baixar CSV.

## Testes manuais

- Entrar com usuario criado pelo bootstrap.
- Listar chamados.
- Abrir detalhe.
- Pedir ajuda em um chamado assumido e conferir destaque em disponíveis.
- Entrar como segundo colaborador em chamado com pedido de ajuda.
- Enviar mensagem.
- Salvar observação interna.
- Alterar status.
- Reabrir chamado encerrado.
- Baixar CSV.

## Critério de aceite

- Admin consegue gerenciar chamados pela UI e ações refletem no SQLite.
