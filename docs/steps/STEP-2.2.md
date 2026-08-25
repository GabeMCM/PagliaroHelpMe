# STEP 2.2 — `track_call` v1: UI pública

## Objetivo

- Criar página onde o cliente informa o numero do chamado e vê dados e mensagens.

## Path

- `static/track.html`

## Requisitos

- Input unico para o numero do chamado.
- Busca via `GET /calls/{id}`.
- Exibir status, criação, solicitante, descrição e mensagens.
- Mensagem clara quando o chamado não existe.
- Renderizar conteúdo com `textContent`.

## Verificação manual

- Criar chamado em `/create`.
- Abrir `/track`.
- Buscar o numero copiado na criacao.

## Critério de aceite

- UI mostra corretamente o estado publico do chamado quando o numero e valido.
