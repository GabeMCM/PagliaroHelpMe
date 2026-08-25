# R02 — Rate limit

Status: implementado.

## Objetivo

Reduzir risco de brute force, enumeração de chamados e spam.

## Dependências

- R01.

## Escopo

- Criar middleware ou helper em `cmd/server/main.go`.
- Limitar por IP e rota.
- Manter implementação em memória para MVP.

## Rotas protegidas

- `POST /calls`: limite menor para evitar spam.
- `POST /admin/login`: limite rígido contra brute force.
- `GET /calls/{id}`: limite moderado contra enumeração.

## Regras sugeridas

```text
POST /admin/login: 5 tentativas por 5 minutos por IP
POST /calls: 10 criações por 10 minutos por IP
GET /calls/{id}: 60 consultas por minuto por IP
```

## Resposta em excesso

```json
{ "error": "rate limit exceeded" }
```

Status:

```text
429 Too Many Requests
```

## Testes

- Exceder limite de login retorna 429.
- Exceder limite de criação retorna 429.
- Limites de uma rota não bloqueiam outra rota.

## Critério de aceite

- Abuso básico é bloqueado por IP.
- Testes passam.
