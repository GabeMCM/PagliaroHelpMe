# Central de atendimento e chamados

Gestão de chamados com API Go, interface Next.js, mensagens e trilha de acompanhamento.

**Estado:** Aplicação em evolução.

## Tecnologias

Go, TypeScript, Next.js, SQL.

## Problema e abordagem

Centraliza o acompanhamento de solicitações, mensagens e responsáveis. O backend separa rotas HTTP, serviços e armazenamento; o frontend encaminha as requisições à API pelo servidor Next.js.

- API REST implementada em Go.
- Interface Next.js em aplicação separada.
- Registro de mensagens e operações transacionais sobre chamados.
- Módulos de usuários, notificações, indicadores e auditoria.
- Testes de integração versionados em `backend/cmd/server`.

## Desenvolvimento local

Prepare a configuração da API a partir de `backend/.env.example` e exporte as variáveis no terminal. Para a interface, use `frontend/.env.local.example`.

```sh
# Terminal da API
cd backend
go run ./cmd/server
```

```sh
# Outro terminal, a partir da raiz
cd frontend
npm install
npm run dev
```

O comando de testes da API é `go test ./...`, a partir de `backend`. Configure bancos e integrações de desenvolvimento antes da execução. A documentação anterior contém os detalhes de implantação.

## Como o projeto está organizado

- [`backend/cmd/server/internal/app/calls_mutation.go`](backend/cmd/server/internal/app/calls_mutation.go)
- [`backend/cmd/server/internal/httpapi/router.go`](backend/cmd/server/internal/httpapi/router.go)
- [`frontend/package.json`](frontend/package.json)

## Exploração e execução

Dependências e comandos estão definidos em [`backend/go.mod`](backend/go.mod), [`frontend/package.json`](frontend/package.json), [`flake.nix`](flake.nix).

As instruções técnicas anteriores foram preservadas em [Documentação anterior](https://github.com/GabeMCM/PagliaroHelpMe/blob/4991ec80420adab3440a92f97e116b9061237b60/README.md). Elas podem conter referências específicas do ambiente original.

Esta apresentação foi preparada a partir de leitura estática do código. A execução, as integrações externas e os testes da aplicação não foram validados nesta revisão.

## Escopo e limitações

Configurar backend e frontend separadamente; integrações dependem de ambiente próprio.
