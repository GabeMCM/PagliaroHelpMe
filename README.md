# Pagliaro Help Me

Sistema de chamados dividido em duas aplicações independentes:

- `backend/`: API REST em Go, preparada para rodar na Oracle VM.
- `frontend/`: aplicação Next.js com App Router, preparada para a Vercel.

O navegador acessa somente o domínio do Next. O Route Handler em `frontend/src/app/api/[...path]/route.ts` encaminha as requisições para a API Go e mantém a sessão em cookie `HttpOnly` no domínio do front-end. Assim, não é necessário expor token no JavaScript nem habilitar CORS no backend.

## Desenvolvimento local

Entre no ambiente com Go e Node 22:

```sh
nix develop
```

Terminal 1, API:

```sh
cd backend
cp .env.example .env
set -a; source .env; set +a
go run ./cmd/server
```

Terminal 2, interface:

```sh
cd frontend
cp .env.local.example .env.local
npm install
npm run dev
```

Abra `http://localhost:3000`. A API responde em `http://127.0.0.1:8000/healthz` e suas rotas ficam sob `/api/v1`.

## Build e testes

```sh
cd backend && go test ./...
cd frontend && npm run lint && npm run build
```

Para gerar o binário da API:

```sh
cd backend
go build -o bin/pagliaro ./cmd/server
```

## Deploy

Consulte [docs/DEPLOY_VERCEL_ORACLE.md](docs/DEPLOY_VERCEL_ORACLE.md). Resumo:

1. Publique `backend/bin/pagliaro` na Oracle VM atrás de HTTPS.
2. Na Vercel, selecione `frontend` como Root Directory.
3. Configure `GO_API_URL=https://api.seudominio.com` no projeto da Vercel.

## Estrutura

- `backend/cmd/server/`: inicialização do executável e testes de integração.
- `backend/cmd/server/internal/app/`: domínio, autenticação, permissões e persistência.
- `backend/cmd/server/internal/httpapi/routes/`: rotas isoladas com handlers, serviços e contratos de repositório locais.
- `backend/cmd/server/internal/httpapi/global/`: sessão, respostas e middlewares compartilhados.
- `backend/data/`: schemas SQLite/Postgres e dados locais ignorados pelo Git.
- `frontend/src/app/`: rotas, páginas, estilos e proxy BFF.
- `frontend/src/components/`: componentes públicos, administrativos e compartilhados.
- `frontend/src/lib/`: cliente HTTP, tipos e formatação.
- `frontend/public/brand/`: marca Pagliaro sem elementos decorativos.

## Perfis

- `atendente`: atende chamados e não visualiza a gestão de usuários.
- `gerente`: cria e edita usuários permitidos.
- `dev`: cria, edita, redefine segurança e exclui usuários e chamados.

Novas contas trocam a senha provisória no primeiro acesso. Gerentes e desenvolvedores precisam configurar MFA.

## Aprendendo Go com o projeto

O material bilíngue que explica o backend como um curso começa em [backend/docs/curso-go/README.md](backend/docs/curso-go/README.md). As aulas usam o código real com pseudocódigo PT-BR/EN sem poluir os arquivos de produção.
