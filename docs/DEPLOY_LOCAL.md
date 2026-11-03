# Hospedar na própria máquina

> Este guia descreve o deploy legado em uma única máquina. Após a separação do projeto, use [DEPLOY_VERCEL_ORACLE.md](DEPLOY_VERCEL_ORACLE.md) para publicar a API e o Next em serviços distintos.

Este guia publica o app Go usando sua máquina como servidor.

## Resumo

Fluxo recomendado:

```text
Internet
  -> domínio ou DDNS
  -> IP público da sua internet
  -> roteador com port forwarding 80/443
  -> Caddy na sua máquina
  -> app Go em 127.0.0.1:8000
  -> SQLite em data/app.db
```

Evite expor o app Go diretamente para a internet. Deixe o Caddy receber HTTP/HTTPS e repassar para `127.0.0.1:8000`.

## 1. Rodar o app localmente

```sh
nix develop -c go build -o bin/pagliaro ./cmd/server
BOOTSTRAP_DEV_EMAIL="dev@example.com" \
BOOTSTRAP_DEV_PASSWORD="troque-esta-senha" \
ADDR="127.0.0.1:8000" \
./bin/pagliaro
```

Teste na própria máquina:

```text
http://127.0.0.1:8000/create
http://127.0.0.1:8000/track
http://127.0.0.1:8000/admin
```

O bootstrap cria o primeiro usuario `dev` apenas se ainda nao existir nenhum usuario no banco. Use uma senha com pelo menos 15 caracteres e configure o aplicativo autenticador no primeiro acesso ao painel.

## 2. Descobrir o IP local da máquina

```sh
ip addr
```

Procure o IP da sua rede, algo como:

```text
192.168.0.50
192.168.1.50
10.0.0.50
```

No roteador, reserve esse IP para sua máquina usando DHCP reservation.

## 3. Verificar se existe CGNAT

Compare:

```sh
curl ifconfig.me
```

com o IP WAN mostrado no painel do roteador.

Se forem diferentes, ou se o WAN do roteador começar com `10.`, `100.64.`, `172.16.` até `172.31.` ou `192.168.`, provavelmente sua internet está atrás de CGNAT.

Com CGNAT, port forwarding comum não funciona. Use túnel, por exemplo Cloudflare Tunnel, ou peça IP público ao provedor.

## 4. Apontar domínio ou DDNS

Se tiver domínio:

```text
Tipo: A
Nome: chamados
Valor: seu IP público
```

Se o IP muda, use DDNS como DuckDNS ou No-IP e aponte o domínio/subdomínio para ele.

## 5. Configurar port forwarding no roteador

No roteador, crie regras:

```text
WAN TCP 80  -> IP_DA_MAQUINA TCP 80
WAN TCP 443 -> IP_DA_MAQUINA TCP 443
```

Não precisa expor a porta `8000` se estiver usando Caddy.

## 6. Instalar e configurar Caddy

Exemplo de `Caddyfile`:

```caddyfile
chamados.seudominio.com.br {
    reverse_proxy 127.0.0.1:8000
}
```

O Caddy pega certificado HTTPS automaticamente quando o domínio aponta para sua máquina e as portas `80`/`443` estão abertas.

O app confia em `X-Forwarded-For` apenas quando a conexão chega de loopback, que é o caso desse Caddy local. Se o proxy rodar em outra máquina ou rede, configure `TRUSTED_PROXY_CIDRS` com os CIDRs desses proxies.

## 7. Rodar como serviço

Exemplo de `/etc/systemd/system/pagliaro.service`:

```ini
[Unit]
Description=Pagliaro Help Me
After=network.target

[Service]
WorkingDirectory=/home/seu-usuario/Projetos/Pagliaro Help Me
ExecStart=/home/seu-usuario/Projetos/Pagliaro Help Me/bin/pagliaro
Environment=BOOTSTRAP_DEV_EMAIL=dev@example.com
Environment=BOOTSTRAP_DEV_PASSWORD=troque-esta-senha
Environment=ADDR=127.0.0.1:8000
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

Ativar:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now pagliaro
sudo systemctl status pagliaro
```

## 8. Backup do SQLite

```sh
mkdir -p data/backups
sqlite3 data/app.db ".backup data/backups/app-$(date +%Y%m%d-%H%M%S).db"
```

Faça backup antes de deploys e periodicamente.

## Checklist de produção caseira

- Senha forte para o primeiro usuario dev.
- Aplicativo autenticador configurado para gerente e dev.
- Criar usuarios nominais para gerente/dev/atendente.
- Máquina não pode dormir.
- Firewall liberando apenas `80` e `443`.
- Roteador com IP local fixo para a máquina.
- Backup periódico de `data/app.db`.
- Caddy ativo com HTTPS.
