# Curso de Go usando o Pagliaro

Este material acompanha o código real sem inserir comentários didáticos em cada linha dos arquivos de produção. Isso mantém o binário legível e permite que a explicação evolua sem alterar a aplicação.

Cada aula contém:

- caminho do arquivo estudado;
- fluxo da requisição;
- código numerado;
- pseudocódigo em PT-BR e EN;
- origem dos nomes e tipos;
- exercícios de leitura.

## Aulas

1. [Como uma rota é montada](01-rota-admin-calls.md): `mux`, `handler`, `service`, `repository`, autenticação e resposta HTTP.

## Ordem recomendada

1. `cmd/server/main.go`: início do processo.
2. `internal/httpapi/router.go`: montagem da API.
3. `routes/<feature>/register.go`: ligação entre URL e handler.
4. `*_handler.go`: tradução HTTP.
5. `service.go`: regra/orquestração da feature.
6. `repository.go`: contrato de persistência.
7. `internal/app/*.go`: implementação do banco e regras de domínio.

## Como ler tipos desconhecidos

Ao encontrar um nome como `mux`, procure nesta ordem:

1. A linha onde aparece `:=` ou `var` para descobrir onde foi criado.
2. O tipo à direita da atribuição.
3. O pacote importado no topo do arquivo.
4. A definição local com `type Nome ...`.
5. Os métodos com `func (valor Nome) metodo(...)`.

No editor, **Go to Definition** normalmente executa esses passos automaticamente.
