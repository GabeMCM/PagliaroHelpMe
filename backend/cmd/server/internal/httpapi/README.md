# Organização da API HTTP

Esta árvore é organizada por feature de rota. Cada pasta em `routes/` deve conter somente o necessário para seu conjunto de URLs.

## Convenção

- `register.go`: registra as URLs da feature no `http.ServeMux` e monta suas dependências.
- `*_handler.go`: valida HTTP, chama o serviço e escreve a resposta. Ações diferentes ficam em arquivos diferentes.
- `service.go`: contém a orquestração específica da feature.
- `repository.go`: define o menor contrato de persistência necessário para a feature.
- Arquivos utilitários locais, como `filter.go` ou `login_guard.go`, permanecem na própria rota.

Código usado por várias features fica em `global/`:

- `middleware.go`: headers de segurança, logging, rate limit e IP de proxy.
- `response.go`: leitura e escrita HTTP e tradução de erros do domínio.
- `session.go`: cookie, autenticação da requisição e bloqueio de setup de segurança.

## Rotas

- `health/`: `GET /healthz`.
- `publiccalls/`: criação e consulta pública de chamados.
- `auth/`: login, logout e proteção contra tentativas repetidas.
- `me/`: perfil, senha, sessões e MFA do usuário autenticado.
- `users/`: administração de usuários.
- `dashboard/`: indicadores operacionais.
- `admincalls/`: fila interna e ações de atendimento. Cada ação possui seu próprio handler.

`router.go` é somente o composition root HTTP: cria dependências compartilhadas e registra as features.
