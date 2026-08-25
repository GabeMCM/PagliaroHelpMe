# Data directory

Este diretório contém os artefatos locais de persistência do sistema.

## Arquivos

- `app.db`: banco SQLite usado pelo servidor Go.
- `schema.sql`: DDL aplicada automaticamente na inicialização.
- `notifications.log`: log simples de eventos gerado por mensagens/status.
- `exports/`: diretório legado para exportações locais; o painel admin baixa CSV diretamente.

## Criar ou inspecionar banco

```sh
mkdir -p data
sqlite3 data/app.db < data/schema.sql
sqlite3 data/app.db ".schema"
```

## Execução

```sh
PAGLIARO_DB="data/app.db" go run ./cmd/server
```

O processo precisa de permissão de leitura e escrita neste diretório.
