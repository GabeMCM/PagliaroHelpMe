# Deploy: Oracle VM + Vercel

## Arquitetura

```text
Navegador
  -> HTTPS Vercel (Next.js em frontend/)
  -> /api/* Route Handler
  -> HTTPS Oracle VM (Go em backend/)
  -> SQLite ou PostgreSQL
```

O cookie de sessão pertence ao domínio da Vercel. O proxy Next repassa esse cookie à API em cada requisição. Não configure `NEXT_PUBLIC_GO_API_URL`: o endereço da API deve permanecer somente no ambiente do servidor.

## 1. Compilar a API

Na raiz do repositório:

```sh
nix develop -c sh -c 'cd backend && go test ./... && go build -o bin/pagliaro ./cmd/server'
```

Envie o conteúdo necessário de `backend/` para a VM. O processo precisa iniciar com o diretório de trabalho apontando para `backend`, pois os schemas ficam em `backend/data/`.

## 2. Serviço na Oracle VM

Exemplo de `~/.config/systemd/user/pagliaro.service`:

```ini
[Unit]
Description=Pagliaro API
After=network-online.target

[Service]
WorkingDirectory=/opt/pagliaro/backend
ExecStart=/opt/pagliaro/backend/bin/pagliaro
Environment=ADDR=127.0.0.1:8000
Environment=PAGLIARO_DB=/opt/pagliaro/backend/data/app.db
Environment=BOOTSTRAP_DEV_NAME=Administrador
Environment=BOOTSTRAP_DEV_EMAIL=dev@example.com
Environment=BOOTSTRAP_DEV_PASSWORD=troque-esta-senha-forte
Restart=always
RestartSec=3

[Install]
WantedBy=default.target
```

Ative com:

```sh
systemctl --user daemon-reload
systemctl --user enable --now pagliaro
curl http://127.0.0.1:8000/healthz
```

O bootstrap só cria o primeiro desenvolvedor quando não existe nenhum usuário.

## 3. HTTPS para a API

Use Caddy, Nginx ou o proxy já adotado na VM. Exemplo Caddy:

```caddyfile
api.seudominio.com {
    reverse_proxy 127.0.0.1:8000
}
```

Mantenha a porta `8000` fechada para a internet e exponha apenas `80/443`. Valide:

```sh
curl https://api.seudominio.com/healthz
```

## 4. Projeto na Vercel

1. Importe o repositório.
2. Em **Root Directory**, escolha `frontend`.
3. Mantenha o framework detectado como Next.js.
4. Crie a variável `GO_API_URL` com `https://api.seudominio.com` para Production, Preview e Development conforme necessário.
5. Faça o deploy.

O comando de build é `npm run build` e o lockfile está em `frontend/package-lock.json`.

## 5. Atualizações

Backend:

```sh
cd /opt/pagliaro/backend
go build -o bin/pagliaro ./cmd/server
systemctl --user restart pagliaro
journalctl --user -u pagliaro -n 100 --no-pager
```

Frontend: faça push para o repositório conectado; a Vercel gera um novo deploy automaticamente.

## Checklist

- API acessível por HTTPS e `/healthz` retornando `{"status":"ok"}`.
- Porta `8000` não exposta publicamente.
- `GO_API_URL` sem `/api/v1` e sem barra final.
- Root Directory da Vercel definida como `frontend`.
- Senha provisória substituída e MFA configurado.
- Backup periódico do banco configurado fora da pasta de deploy.
