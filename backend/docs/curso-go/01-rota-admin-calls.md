# Aula 1: como a rota `admin/calls` funciona

## Objetivo

Entender o caminho:

```text
main -> router -> register -> handler -> service -> repository -> app.Store -> resposta HTTP
```

Em inglês:

```text
main -> router -> register -> handler -> service -> repository -> app.Store -> HTTP response
```

## 1. De onde vem `mux`?

Arquivo: `cmd/server/internal/httpapi/router.go`.

| Linha | Código | Pseudocódigo PT-BR | Pseudocode EN |
|---|---|---|---|
| 1 | `package httpapi` | Este arquivo pertence ao pacote `httpapi`. | This file belongs to the `httpapi` package. |
| 3 | `import (` | Comece a lista de pacotes usados neste arquivo. | Start the list of packages used by this file. |
| 4 | `"net/http"` | Importe a biblioteca HTTP da própria linguagem Go. | Import Go's standard HTTP library. |
| 6 | `.../internal/app` | Importe os tipos e o banco da aplicação. O nome local é `app`. | Import application types and storage. Its local name is `app`. |
| 7 | `.../global` | Importe infraestrutura HTTP compartilhada. | Import shared HTTP infrastructure. |
| 8-14 | imports de rotas | Importe cada feature que sabe registrar suas próprias URLs. | Import each feature that knows how to register its own URLs. |
| 17 | `func New(store *app.Store) http.Handler` | Declare uma função chamada `New`. Ela recebe um ponteiro para `Store` e devolve algo capaz de atender HTTP. | Declare `New`. It receives a pointer to `Store` and returns something that can handle HTTP. |
| 18 | `mux := http.NewServeMux()` | Crie um roteador HTTP e guarde seu endereço na variável local `mux`. | Create an HTTP router and store its address in the local variable `mux`. |
| 19 | `authenticator := ...` | Crie o componente compartilhado que transforma cookie/token em usuário. | Create the shared component that turns a cookie/token into a user. |
| 20 | `health.Register(mux)` | Entregue o roteador à feature de health para ela registrar `/healthz`. | Give the router to the health feature so it can register `/healthz`. |
| 21-26 | outros `Register` | Cada feature adiciona suas URLs ao mesmo roteador. | Each feature adds its URLs to the same router. |
| 27 | `return global.Wrap(mux)` | Envolva o roteador com logging, segurança e rate limit; depois devolva o resultado. | Wrap the router with logging, security, and rate limiting; then return it. |

### O tipo real de `mux`

`http.NewServeMux()` vem do pacote padrão `net/http` e retorna `*http.ServeMux`.

- `ServeMux`: estrutura que relaciona padrões de URL a handlers.
- `*ServeMux`: ponteiro para essa estrutura.
- `mux`: apenas o nome escolhido para a variável. É abreviação comum de **multiplexer**.

```go
mux := http.NewServeMux()
```

Equivalente mais explícito:

```go
var mux *http.ServeMux = http.NewServeMux()
```

O operador `:=` pede ao compilador para inferir o tipo.

## 2. Como `admincalls` recebe o roteador?

Arquivo: `routes/admincalls/register.go`.

| Linha | Código | Pseudocódigo PT-BR | Pseudocode EN |
|---|---|---|---|
| 1 | `package admincalls` | Este arquivo pertence à feature `admincalls`. | This file belongs to the `admincalls` feature. |
| 10 | `type handler struct {` | Declare um novo tipo interno chamado `handler`. | Declare a new private type named `handler`. |
| 11 | `service service` | O handler possui um campo chamado `service`, cujo tipo também se chama `service`. | The handler has a field named `service`, whose type is also named `service`. |
| 12 | `auth global.Authenticator` | O handler possui o autenticador compartilhado. | The handler has the shared authenticator. |
| 15 | `func Register(...)` | Declare a função pública que monta esta feature. | Declare the public function that wires this feature. |
| 15 | `mux *http.ServeMux` | Receba o mesmo ponteiro de roteador criado em `router.go`. | Receive the same router pointer created in `router.go`. |
| 15 | `store *app.Store` | Receba o banco concreto da aplicação. | Receive the application's concrete store. |
| 15 | `auth global.Authenticator` | Receba o autenticador já construído pelo router. | Receive the authenticator already built by the router. |
| 16 | `h := handler{...}` | Construa um valor do tipo `handler` e chame-o de `h`. | Build a value of type `handler` and name it `h`. |
| 17 | `mux.HandleFunc(..., h.handleCollection)` | Para a URL exata `/admin/calls`, execute o método `handleCollection`. | For the exact `/admin/calls` URL, run `handleCollection`. |
| 18 | `mux.HandleFunc(..., h.handleItem)` | Para URLs iniciadas por `/admin/calls/`, execute `handleItem`. | For URLs beginning with `/admin/calls/`, run `handleItem`. |

## 3. Entendendo a construção de `h`

Código:

```go
h := handler{
    service: service{
        repository: store,
    },
    auth: auth,
}
```

Versão curta usada no projeto:

```go
h := handler{service: service{repository: store}, auth: auth}
```

As duas versões são idênticas para o compilador.

### PT-BR, passo a passo

1. Crie um `service`.
2. Coloque `store` no campo `repository` desse service.
3. Crie um `handler`.
4. Coloque o service recém-criado no campo `service` do handler.
5. Coloque o parâmetro `auth` no campo `auth` do handler.
6. Guarde o handler completo na variável `h`.

### EN, step by step

1. Create a `service`.
2. Put `store` into that service's `repository` field.
3. Create a `handler`.
4. Put the newly created service into the handler's `service` field.
5. Put the `auth` parameter into the handler's `auth` field.
6. Store the complete handler in the variable `h`.

### De onde vem o tipo `handler`?

Ele é declarado algumas linhas acima, no mesmo arquivo:

```go
type handler struct {
    service service
    auth    global.Authenticator
}
```

O nome começa com letra minúscula, portanto só pode ser usado dentro do pacote `admincalls`.

## 4. Por que `store` cabe em `repository`?

Arquivo: `routes/admincalls/repository.go`.

`repository` é uma interface. Ela lista os métodos necessários para esta feature:

```go
type repository interface {
    ListCallsForUser(...)
    AssignCall(...)
    // demais métodos exigidos pela feature
}
```

Em Go não existe `implements repository`. A implementação é implícita:

```text
Se *app.Store possui todos os métodos da interface repository,
então *app.Store pode ser usado como repository.
```

English:

```text
If *app.Store has every method required by the repository interface,
then *app.Store can be used as a repository.
```

Isso permite testar o service com um repositório falso sem abrir banco.

## 5. O que o `service` faz?

Arquivo: `routes/admincalls/service.go`.

```go
type service struct{ repository repository }
```

Aqui também existem um **campo** e um **tipo** com o mesmo nome:

- primeiro `repository`: nome do campo;
- segundo `repository`: tipo da interface declarada em `repository.go`.

Exemplo da listagem:

```go
func (s service) list(
    ctx context.Context,
    user app.User,
    filter app.ListCallsFilter,
) ([]app.Call, error) {
    return s.repository.ListCallsForUser(ctx, user, filter)
}
```

| Trecho | PT-BR | EN |
|---|---|---|
| `(s service)` | `s` é o receptor; este método pertence ao tipo `service`. | `s` is the receiver; this method belongs to `service`. |
| `ctx context.Context` | Carrega cancelamento, prazo e valores da requisição. | Carries cancellation, deadlines, and request values. |
| `user app.User` | Usuário autenticado usado nas regras de acesso. | Authenticated user used by access rules. |
| `filter app.ListCallsFilter` | Critérios da consulta. | Query criteria. |
| `([]app.Call, error)` | Retorne chamados ou um erro. | Return calls or an error. |
| `s.repository...` | Delegue a persistência ao contrato de repositório. | Delegate persistence to the repository contract. |

O método `delete` contém regra adicional: somente `dev`, senha válida e então exclusão. Essa é uma regra de serviço, não uma preocupação de JSON ou URL.

## 6. Como o handler usa tudo isso?

Arquivo: `routes/admincalls/collection_handler.go`.

| Linha | Pseudocódigo PT-BR | Pseudocode EN |
|---|---|---|
| 10 | Receba o writer da resposta e a requisição. | Receive the response writer and request. |
| 11-14 | Garanta que o caminho seja exatamente o esperado. | Ensure the path is exactly the expected one. |
| 15 | Peça ao autenticador para localizar o usuário. | Ask the authenticator to resolve the user. |
| 16-18 | Pare se a autenticação já escreveu um erro. | Stop if authentication already wrote an error. |
| 19-22 | Aceite somente `GET`. | Accept only `GET`. |
| 23-26 | Se `export=csv`, desvie para o fluxo de exportação. | If `export=csv`, branch to the export flow. |
| 27 | Converta query params em filtro e chame o service. | Convert query parameters into a filter and call the service. |
| 28-31 | Se houver erro, responda 400 e encerre. | On error, respond with 400 and stop. |
| 32 | Converta os chamados para JSON com status 200. | Encode the calls as JSON with status 200. |

### O receptor `(h handler)`

```go
func (h handler) handleCollection(...)
```

Significa: “declare `handleCollection` como método de `handler`; dentro dele, acesse o handler pelo nome `h`”.

English: “declare `handleCollection` as a method on `handler`; inside it, access the handler through the name `h`.”

Por isso funcionam:

```go
h.auth.RequireUser(...)
h.service.list(...)
```

## 7. Fluxo completo em pseudocódigo

### PT-BR

```text
ao iniciar o servidor:
    crie um roteador mux
    crie o autenticador
    peça para admincalls registrar suas URLs
        crie repository usando store
        crie service usando repository
        crie handler usando service e autenticação
        associe URL ao método do handler

quando chegar GET /api/v1/admin/calls:
    roteador encontra handleCollection
    handler autentica usuário
    handler valida método e parâmetros HTTP
    handler chama service.list
    service chama repository.ListCallsForUser
    app.Store consulta o banco
    resultado volta pelo mesmo caminho
    handler escreve JSON
```

### EN

```text
when the server starts:
    create a mux router
    create the authenticator
    ask admincalls to register its URLs
        create repository using store
        create service using repository
        create handler using service and authentication
        associate URL with the handler method

when GET /api/v1/admin/calls arrives:
    router finds handleCollection
    handler authenticates the user
    handler validates HTTP method and parameters
    handler calls service.list
    service calls repository.ListCallsForUser
    app.Store queries the database
    result travels back through the same path
    handler writes JSON
```

## 8. Exercícios

1. Encontre onde `global.APIPrefix` é declarado.
2. Encontre a implementação concreta de `ListCallsForUser` em `internal/app`.
3. Siga o fluxo de `POST /admin/calls/{id}/assign` começando em `item_handler.go`.
4. Troque mentalmente `store` por um repositório falso. Quais métodos o falso precisaria implementar?
5. Explique por que `handler`, `service` e `repository` começam com letra minúscula.

## Glossário rápido

| Go | PT-BR | EN |
|---|---|---|
| `:=` | declare uma variável inferindo o tipo | declare a variable and infer its type |
| `*T` | ponteiro para um valor do tipo T | pointer to a value of type T |
| `&T{}` | crie T e obtenha seu endereço | create T and take its address |
| `T{campo: valor}` | literal de struct com campos nomeados | struct literal with named fields |
| `interface` | contrato de métodos | method contract |
| `(h handler)` | receptor de método | method receiver |
| `return` | encerre e devolva valores | stop and return values |
| `if err != nil` | trate o caminho de erro | handle the error path |
| `context.Context` | contexto/cancelamento da operação | operation context/cancellation |
