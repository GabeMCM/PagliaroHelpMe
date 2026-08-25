# R06 — Numero publico de acompanhamento

Status: implementado.

## Objetivo

Permitir acompanhamento com um unico numero de chamado imprevisivel.

## Dependências

- R01.
- R02.

## Escopo

- `POST /calls` retorna `{ id }`.
- O ID publico usa 128 bits de aleatoriedade criptografica.
- UI `/create` mostra um modal com o numero e botao para copia-lo.
- UI `/track` recebe apenas o numero.
- Rota publica usa apenas o ID.

## API proposta

```text
POST /calls
```

Response:

```json
{ "id": "CH-..." }
```

Consulta:

```text
GET /calls/{id}
```

## Regras

- O ID de chamado deve ter 128 bits de aleatoriedade criptografica.
- IDs legados, com formato anterior, nao podem ser consultados publicamente.
- ID inexistente retorna 404 generico.
- Rota admin continua usando sessão.

## Testes

- Criar chamado retorna um ID publico aleatorio.
- Consultar com ID correto retorna dados.
- Consultar ID inexistente retorna 404.

## Critério de aceite

- O cliente acompanha o chamado com apenas um numero imprevisivel.
