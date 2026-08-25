# R14 - Chat e pedido de ajuda

## Objetivo

Transformar a visualizacao do chamado em uma conversa e permitir atendimento compartilhado quando o responsavel solicitar apoio interno.

## Escopo implementado

- Acompanhamento publico em formato de chat somente leitura.
- Detalhe admin em formato de atendimento, com conversa, metadados, equipe no chamado, historico e acoes.
- Tabela `call_participants` para registrar todos os usuarios internos que assumiram ou entraram em um chamado.
- Campos internos `help_requested_at`, `help_requested_by_user_id` e `help_request_reason`.
- Endpoint `POST /admin/calls/{id}/request-help`.
- Regra de seguranca: resposta ao cliente exige participacao no chamado.
- Fila `Disponiveis` inclui chamados abertos sem responsavel e chamados com pedido de ajuda aberto.
- Chamado com pedido de ajuda aparece destacado no painel admin.

## Regras

- O primeiro usuario que assume um chamado vira responsavel principal e participante.
- O responsavel/participante pode pedir ajuda em chamado ativo.
- Outro colaborador pode abrir o chamado destacado e entrar no atendimento junto com o primeiro responsavel.
- Ao entrar um novo participante, o pedido de ajuda e removido da fila destacada.
- Gerente/dev continuam vendo todos os chamados, mas tambem precisam entrar no atendimento para responder ao cliente.

## Validacao

- `go test ./...` deve passar.
- O teste `TestHelpRequestAllowsSharedAssignmentAndBlocksUnassignedMessage` cobre bloqueio de resposta sem participacao, pedido de ajuda, fila disponivel destacada, entrada conjunta e auditoria.
