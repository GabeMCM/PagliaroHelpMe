# STEP 1.3 — `create_call` v1: UI pública

## Objetivo

- Criar página pública para abrir chamado e exibir o ID retornado.

## Path

- `static/create.html`

## Requisitos

- Formulário com `name`, telefone de 11 digitos, `category` e `description`; todos obrigatorios.
- `description` limitado a 1000 caracteres.
- Envio via `fetch` para `POST /calls`.
- Botão desabilitado durante envio.
- Exibição de erros e sucesso sem inserir HTML vindo da API.

## Verificação manual

```sh
go run ./cmd/server
```

- Abrir `http://127.0.0.1:8000/create`.
- Preencher o formulário.
- Confirmar que um modal aparece apos o envio, mostra o numero `CH-...` e oferece um botao para copia-lo.

## Critério de aceite

- Cliente consegue criar chamado categorizado pela pagina e recebe um numero de acompanhamento.
