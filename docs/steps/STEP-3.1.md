# STEP 3.1 — `admin_panel` v1: autenticação de usuarios

## Objetivo

- Proteger rotas internas usando login por e-mail/senha e sessao Bearer.

## Path

- `cmd/server/main.go`

## Contrato

- Header obrigatório nas rotas internas: `Authorization: Bearer <session_token>`.
- `POST /admin/login` recebe `{ "email": "...", "password": "..." }`.
- `POST /admin/logout` revoga a sessão atual.
- `GET /admin/me` retorna o usuario logado.

## Regras

- Senhas ficam persistidas com hash PBKDF2.
- Tokens de sessão ficam persistidos apenas como hash.
- Sessao expira em 12 horas.
- Sessao revogada não autentica.
- Sem sessao valida, rotas admin retornam 401.
- O primeiro usuario `dev` pode ser criado por `BOOTSTRAP_DEV_EMAIL` e `BOOTSTRAP_DEV_PASSWORD` quando a tabela `users` estiver vazia.

## Testes

- Sem sessao: 401.
- Login incorreto: 401.
- Login correto: retorna token e usuario.
- Logout invalida o token.

## Critério de aceite

- Nenhuma rota `/admin/calls...`, `/admin/users` ou `/admin/dashboard` executa sem autenticação.
