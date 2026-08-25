# Roadmap de segurança e evolução

Este roadmap quebra as correções de segurança e melhorias de utilidade em passos pequenos, isolados e executáveis em ordem.

Regra principal: cada passo pode depender apenas dos passos anteriores. Nenhum passo exige algo de um passo futuro para funcionar.

## Ordem de execução

1. `R01-security-headers.md`
   - Adiciona hardening HTTP sem alterar regras de negocio.
2. `R02-rate-limit.md`
   - Protege endpoints públicos e login contra abuso.
3. `R03-atomic-assign.md`
   - Corrige corrida ao assumir chamados.
4. `R04-csv-download-safe.md`
   - Torna o CSV baixável e seguro contra formula injection.
5. `R05-session-hardening.md`
   - Reduz impacto de vazamento de sessão e adiciona logout server-side.
6. `R06-public-tracking-token.md`
   - Fortalece acompanhamento público com token secreto do cliente.
7. `R07-audit-events.md`
   - Registra histórico de ações por usuário.
8. `R08-categories.md`
   - Adiciona categorias de chamado.
9. `R09-internal-sla.md`
   - Adiciona SLA interno e tempo até resolução.
10. `R10-internal-notes.md`
   - Adiciona observação interna invisível ao cliente.
11. `R11-reopen-call.md`
   - Permite reabrir chamados encerrados.
12. `R12-assignee-search-and-my-calls.md`
   - Adiciona busca por responsável e visão “meus chamados”.
13. `R13-dev-delete-call.md`
   - Permite exclusao permanente de chamados pelo papel dev.
14. `R14-chat-and-help-request.md`
   - Adiciona visualizacao em chat, participantes e pedido de ajuda com destaque na fila.

## Por que esta ordem

- Primeiro entram proteções que reduzem risco sem mexer no modelo público: headers, rate limit, assign atômico e CSV seguro.
- Depois vem sessão mais segura, porque ela muda autenticação sem depender de mudanças de produto.
- O numero publico de acompanhamento usa alta aleatoriedade antes das features internas para limitar enumeracao no fluxo do cliente.
- Auditoria vem antes das novas ações úteis para que categorias, SLA, observações e reabertura já possam registrar histórico.
- Categorias e SLA vêm antes do dashboard avançado porque alimentam métricas internas.
- Busca por responsável e “meus chamados” ficam por último porque dependem de ownership e ficam melhores com os metadados anteriores.

## Convenções para todos os passos

- Atualizar `SPEC.md` quando o contrato público, modelo de dados ou regra mudar.
- Atualizar `docs/steps/` se o passo alterar algo que contradiga os steps existentes.
- Adicionar ou ajustar testes em `cmd/server/main_test.go` ou criar testes focados em `internal/app`.
- Rodar:

```sh
nix develop -c gofmt -w <arquivos-go>
nix develop -c go test ./...
```

- Preservar SQLite local e Postgres opcional via `DATABASE_URL`.
