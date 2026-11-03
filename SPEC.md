# Spec: Sistema de Chamados

## Visão geral

- Projeto: sistema simples de chamados para empresa.
- Objetivo: permitir que clientes abram chamados via formulário público, acompanhem por número e que administradores tratem chamados em um painel.
- Stack adotada: Go, HTTP padrão, SQLite em `data/app.db` por padrão, Postgres opcional via `DATABASE_URL` e HTML/CSS/JS estático.

## Organização

- `cmd/server/`: composição HTTP, rotas e inicialização do processo.
- `internal/app/`: modelos, validações, regras de negócio e persistência SQLite.
- `static/`: páginas públicas e admin.
- `data/`: schema, banco local, logs de notificação e exportações.
- `docs/steps/`: plano incremental, já traduzido para Go.

## Princípios

- Entregar em etapas pequenas e verificáveis.
- Manter handlers HTTP finos; regras e SQL ficam em `internal/app`.
- Evitar dependência de CDN nas telas do MVP.
- Usar prepared statements e validação de entrada em todas as rotas.

## Atores

- Cliente anônimo: cria e acompanha chamados via número.
- Usuario interno: acessa painel dedicado com e-mail/senha, sessao e troca obrigatoria da senha provisoria.
- Gerente: ve todos os chamados e cria, edita, ativa, desativa e redefine a senha de atendentes.
- Dev: administra todos os perfis, exclui acessos e apaga chamados.
- Atendente: ve chamados abertos sem responsavel e chamados assumidos por ele.

## Modelo de dados

### `Call`

- `id: string`, ex.: `CH-<base36>-<rand>`
- `name: string`
- `contact: string`
- `description: string`
- `internal_note: string`; somente admin
- `category: "acesso" | "financeiro" | "tecnico" | "suporte_geral"`; omitido na rota pública
- `status: "aberto" | "em_tratamento" | "encerrado"`
- `assigned_user_id?: string`
- `assigned_user_name?: string`
- `help_requested_at?: string` em ISO 8601; somente admin
- `help_requested_by_user_id?: string`; somente admin
- `help_requested_by_user_name?: string`; somente admin
- `help_request_reason?: string`; somente admin
- `sla_due_at?: string` em ISO 8601; somente admin
- `resolved_at?: string` em ISO 8601; somente admin
- `resolution_minutes?: number`; somente admin
- `created_at: string` em ISO 8601
- `updated_at?: string` em ISO 8601

### `Message`

- `id: string`
- `call_id: string`
- `author: "admin" | "system"`
- `text: string`
- `timestamp: string` em ISO 8601

### `AuditEvent`

- `id: string`
- `actor_user_id?: string`
- `actor_user_name?: string`
- `call_id?: string`
- `action: string`
- `metadata?: string` JSON serializado
- `created_at: string` em ISO 8601

### `CallParticipant`

- `call_id: string`
- `user_id: string`
- `name: string`
- `email: string`
- `role: "atendente" | "gerente" | "dev"`
- `created_at: string` em ISO 8601

## API v1

- `POST /calls` cria chamado.
  - Request: `{ "name": "...", "contact": "11987654321", "category": "acesso", "description": "..." }`
  - Response 201: `{ "id": "CH-..." }`
- `GET /calls/{id}` retorna `{ "call": Call, "messages": Message[] }`.
- `POST /admin/login` autentica usuario interno.
  - Request: `{ "email": "...", "password": "...", "totp_code": "123456" }`
  - Response 200: `{ "token": "...", "expires_at": "...", "user": User }`
- `POST /admin/logout` revoga a sessão atual.
- `GET /admin/me` retorna usuario logado.
- `POST /admin/me/password` troca a propria senha e revoga as demais sessoes.
- `GET /admin/me/sessions` lista sessoes abertas; `DELETE /admin/me/sessions/{id}` revoga uma sessao.
- `POST /admin/mfa/setup` inicia TOTP; `POST /admin/mfa/confirm` confirma a configuracao.
- `GET /admin/users?q=&limit=&offset=` lista usuarios; permitido para `gerente` e `dev`.
- `POST /admin/users` cria usuario; gerente cria apenas atendente e dev cria qualquer perfil.
- `PATCH /admin/users/{id}` edita, ativa ou desativa conforme a hierarquia.
- `POST /admin/users/{id}/reset-password` redefine a senha provisoria e revoga as sessoes.
- `POST /admin/users/{id}/reset-mfa` remove o autenticador perdido e revoga as sessoes.
- `DELETE /admin/users/{id}` exclui logicamente o acesso; permitido apenas para `dev`.
- `GET /admin/dashboard` retorna chamados encerrados, por usuario, ativos por categoria, vencidos por SLA e média de resolução.
- `GET /admin/calls?status=&category=&assigned_user_id=&scope=&from=&to=&q=&limit=&offset=` lista chamados conforme permissao.
- `GET /admin/calls/{id}` retorna detalhe administrativo com `participants` e `audit_events`.
- `POST /admin/calls/{id}/assign` assume responsabilidade pelo chamado ou entra como participante quando houver pedido de ajuda.
- `POST /admin/calls/{id}/request-help` marca chamado como prioridade interna e devolve para a fila disponível com destaque.
  - Request: `{ "reason": "..." }`
- `POST /admin/calls/{id}/messages` cria resposta admin.
  - Request: `{ "text": "..." }`
- `PATCH /admin/calls/{id}` altera status.
  - Request: `{ "status": "em_tratamento" }`
- `PATCH /admin/calls/{id}/internal-note` altera observação interna.
  - Request: `{ "internal_note": "..." }`
- `POST /admin/calls/{id}/reopen` reabre chamado encerrado.
- `DELETE /admin/calls/{id}` apaga permanentemente um chamado; permitido apenas para `dev` e exige a senha atual.
- `GET /admin/calls?export=csv` baixa CSV com `Content-Disposition: attachment`.

Rotas admin aceitam cookie de sessão `HttpOnly` no navegador ou `Authorization: Bearer <session_token>` para clientes de API.

## Regras e validações

- `name`: obrigatório, máximo 200 caracteres.
- `contact`: telefone obrigatório com exatamente 11 digitos; a interface apresenta mascara brasileira.
- `description`: obrigatório, máximo 1000 caracteres.
- `internal_note`: máximo 4000 caracteres, somente admin, não exportado no CSV.
- `help_request_reason`: máximo 1000 caracteres, somente admin.
- `category`: obrigatório; apenas `acesso`, `financeiro`, `tecnico`, `suporte_geral`.
- `message.text`: obrigatório, máximo 2000 caracteres.
- `status`: apenas `aberto`, `em_tratamento`, `encerrado`.
- Transições v1: mesmo status é permitido; `aberto -> em_tratamento`; `em_tratamento -> encerrado`.
- IDs de chamado devem começar com `CH-`.
- Atendente nao lista nem gerencia usuarios.
- Gerente cria e edita apenas atendentes e nao exclui acessos.
- Dev cria e edita qualquer perfil e exclui acessos, mas nao desativa, rebaixa ou exclui a propria conta.
- Senhas aceitam espacos, tem entre 15 e 128 caracteres e sao comparadas sem remocao de espacos nas extremidades.
- Contas privilegiadas exigem TOTP; redefinicao de senha exige troca no proximo acesso.
- Desativacao, troca de perfil e redefinicao de senha revogam sessoes existentes.
- Resposta ao cliente exige que o usuário interno tenha assumido ou entrado como participante do chamado.
- Atendente só encerra, observa internamente ou pede ajuda em chamados em que participa.
- Atendente em `scope=available` vê chamados abertos sem responsável e chamados com pedido de ajuda aberto.
- Atendente em `scope=mine` ou `scope=all` vê apenas chamados em que participa.
- Gerente/dev podem usar `scope=all`, `scope=mine`, `scope=available` e `assigned_user_id`.
- Gerente/dev veem todos os chamados, mas também precisam entrar no atendimento para responder ao cliente.
- Pedido de ajuda só pode ser aberto por participante do chamado ativo; quando outro usuário entra no atendimento, o destaque de pedido de ajuda é removido.
- Acompanhamento público exige o ID aleatorio de 128 bits do chamado; IDs legados nao podem ser consultados publicamente.
- Tokens de sessão são persistidos apenas como hash.
- `sla_due_at` é calculado na criação e `resolved_at`/`resolution_minutes` são preenchidos ao encerrar.
- Campos de SLA, categoria e auditoria não são retornados no acompanhamento público.
- Campos de pedido de ajuda e participantes não são retornados no acompanhamento público.
- Observação interna não é retornada no acompanhamento público.
- Contato do solicitante não é retornado no acompanhamento público.
- Reabertura é permitida para gerente/dev ou responsável do chamado encerrado, limpa `resolved_at` e `resolution_minutes` e registra mensagem `system`.

## Persistência

- SQLite em `data/app.db` para desenvolvimento e hospedagem própria.
- Postgres via `DATABASE_URL` para deploys tipo Neon/Vercel.
- Schemas base em `data/schema.sql` e `data/schema.postgres.sql`.
- Tabelas:
  - `calls`
  - `messages`
  - `users`
  - `sessions`
  - `audit_events`
  - `call_participants`
- Índices:
  - `idx_calls_status`
  - `idx_calls_created_at`
  - `idx_calls_assigned_user`
  - `idx_calls_category`
  - `idx_calls_sla_due_at`
  - `idx_calls_help_requested`
  - `idx_call_participants_user_call`
  - `idx_messages_call_timestamp`
  - `idx_audit_events_call_created`
  - `idx_audit_events_action_created`

## UI

- `/create`: formulário público de abertura.
- `/track`: acompanhamento público pelo numero do chamado em formato de conversa.
- `/admin`: painel interno com login, dashboard, usuarios, filtros por escopo/responsável/categoria, SLA, histórico, observação interna, detalhe em formato de atendimento, responsabilidade compartilhada, pedido de ajuda, resposta, reabertura, status e exportação CSV.
- Front-end mobile-first dividido em páginas, estilos, componentes e módulos ES nativos, sem dependências de CDN.
- Navegação, formulários e controles usam texto legível, contraste alto, foco visível e alvos de toque amplos.
- Lista de chamados, conversa, histórico e gavetas de opções têm rolagem própria para preservar a altura da tela.
- No celular, o detalhe do chamado prioriza a conversa; informações abrem pelo número do chamado e ações secundárias ficam em uma gaveta inferior.

## Operação

```sh
go run ./cmd/server
BOOTSTRAP_DEV_EMAIL="dev@example.com" BOOTSTRAP_DEV_PASSWORD="troque-esta-senha" go run ./cmd/server
PAGLIARO_DB="data/app.db" ADDR="127.0.0.1:8000" go run ./cmd/server
go test ./...
```

## Critérios de aceite

- Cliente cria chamado com categoria e recebe um numero aleatorio de acompanhamento.
- Cliente consulta chamado e mensagens pelo numero do chamado.
- Usuario sem sessao recebe 401 em rotas internas.
- Gerente/dev criam usuarios e veem todos os chamados.
- Atendente assume chamado aberto e passa a operar apenas os seus chamados.
- Atendente alterna entre chamados disponíveis e meus chamados sem ver chamados de terceiros.
- Responsável pede ajuda, o chamado volta para disponíveis com destaque e outro colaborador pode entrar como participante.
- Usuário interno sem participação no chamado não envia resposta ao cliente.
- Gerente/dev filtram por responsável.
- Dashboard mostra encerrados no total e por usuario.
- Dashboard mostra indicadores por categoria e SLA.
- Ações críticas registram auditoria persistida.
- Observação interna e SLA não vazam no acompanhamento público.
- Dados persistem em SQLite.
- Testes Go passam com `go test ./...`.
