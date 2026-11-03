# Deploy com Tailscale Funnel

> Este guia descreve o deploy legado em uma única máquina. Após a separação do projeto, use [DEPLOY_VERCEL_ORACLE.md](DEPLOY_VERCEL_ORACLE.md) para publicar a API e o Next em serviços distintos.

Este caminho publica o sistema pela internet sem abrir porta no roteador.

## Visão geral

- O app Go roda localmente em `127.0.0.1:8000`.
- O serviço `tailscaled` mantém sua máquina conectada à Tailscale.
- O `tailscale funnel` expõe `http://127.0.0.1:8000` em uma URL HTTPS pública.
- A máquina precisa ficar ligada.

## 1. Instalar/ativar Tailscale

Em NixOS, habilite o daemon no sistema:

```nix
services.tailscale.enable = true;
```

Depois aplique sua configuração:

```sh
sudo nixos-rebuild switch
```

Se não for NixOS, instale pelo método oficial da sua distribuição e garanta que o serviço `tailscaled` esteja ativo.

## 2. Entrar na Tailscale

```sh
sudo tailscale up
```

O comando abre uma URL para login. Depois confira:

```sh
tailscale status
```

## 3. Habilitar Funnel

O Funnel precisa estar permitido na sua tailnet. Normalmente o primeiro comando abaixo abre uma confirmação no painel da Tailscale:

```sh
tailscale funnel --https=443 http://127.0.0.1:8000
```

Quando funcionar, pare com `Ctrl+C` e rode em background:

```sh
tailscale funnel --bg --https=443 http://127.0.0.1:8000
```

Para ver a URL pública:

```sh
tailscale funnel status
```

## 4. Rodar o app persistente

Compile o binário:

```sh
mkdir -p bin
go build -o bin/pagliaro ./cmd/server
```

Crie `~/.config/systemd/user/pagliaro.service`:

```ini
[Unit]
Description=Pagliaro Help Me

[Service]
WorkingDirectory="/home/caspgestec/Projetos/Pagliaro Help Me"
ExecStart="/home/caspgestec/Projetos/Pagliaro Help Me/bin/pagliaro"
Restart=always
RestartSec=3
Environment=ADDR=127.0.0.1:8000
Environment="PAGLIARO_DB=/home/caspgestec/Projetos/Pagliaro Help Me/data/app.db"

[Install]
WantedBy=default.target
```

Ative:

```sh
systemctl --user daemon-reload
systemctl --user enable --now pagliaro
systemctl --user status pagliaro
```

Para iniciar mesmo depois de reboot sem login gráfico:

```sh
sudo loginctl enable-linger $USER
```

## 5. Comandos úteis

```sh
systemctl --user restart pagliaro
journalctl --user -u pagliaro -f
tailscale funnel status
tailscale funnel --https=443 off
```

## Observações

- Não use `direnv` dentro do `systemd`; compile o binário e rode pelo caminho absoluto.
- Não precisa abrir porta no roteador.
- O domínio público será o domínio da sua tailnet, não um domínio próprio.
