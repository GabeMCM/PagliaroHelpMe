// PT-BR: Declara que este arquivo pertence ao pacote admincalls.
// EN: Declares that this file belongs to the admincalls package.
package admincalls

// PT-BR: Inicia a lista de pacotes externos usados neste arquivo.
// EN: Starts the list of external packages used in this file.
import (
	// PT-BR: Importa o pacote HTTP da biblioteca padrão para usar o roteador ServeMux.
	// EN: Imports the standard HTTP package to use the ServeMux router.
	"net/http"

	// PT-BR: Importa o pacote da aplicação que fornece o tipo Store.
	// EN: Imports the application package that provides the Store type.
	"example.com/pagliaro/cmd/server/internal/app"
	// PT-BR: Importa recursos compartilhados, como o autenticador e o prefixo da API.
	// EN: Imports shared resources, such as the authenticator and API prefix.
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

// PT-BR: Declara o tipo handler, que reúne as dependências usadas pelas rotas deste pacote.
// EN: Declares the handler type, which groups the dependencies used by this package's routes.
type handler struct {
	// PT-BR: Guarda o serviço que contém as regras dos chamados administrativos.
	// EN: Stores the service that contains the administrative call rules.
	service service
	// PT-BR: Guarda o componente responsável por autenticar o usuário da requisição.
	// EN: Stores the component responsible for authenticating the request user.
	auth global.Authenticator
}

// PT-BR: Declara Register, que recebe o roteador, o armazenamento e o autenticador.
// EN: Declares Register, which receives the router, storage, and authenticator.
func Register(mux *http.ServeMux, store *app.Store, auth global.Authenticator) {
	// PT-BR: Cria h; usa Store como repositório do serviço e guarda auth no handler.
	// EN: Creates h; uses Store as the service repository and stores auth in the handler.
	h := handler{service: service{repository: store}, auth: auth}
	// PT-BR: Liga a rota exata /admin/calls ao método que trata a coleção de chamados.
	// EN: Connects the exact /admin/calls route to the method that handles the call collection.
	mux.HandleFunc(global.APIPrefix+"/admin/calls", h.handleCollection)
	// PT-BR: Liga rotas após /admin/calls/ ao método que trata um chamado específico.
	// EN: Connects routes after /admin/calls/ to the method that handles a specific call.
	mux.HandleFunc(global.APIPrefix+"/admin/calls/", h.handleItem)
}

/*
DICIONÁRIO DE TERMOS E SINTAXE GO / GO TERMS AND SYNTAX DICTIONARY

PT-BR
- package: agrupa arquivos Go relacionados; arquivos do mesmo pacote compartilham tipos e funções.
- import: disponibiliza neste arquivo o código exportado por outro pacote.
- type ... struct: declara um tipo formado por campos relacionados.
- func: declara uma função.
- mux: abreviação de multiplexer; é o roteador que escolhe qual handler atende uma URL.
- *http.ServeMux: ponteiro para o roteador HTTP ServeMux da biblioteca padrão.
- *app.Store: ponteiro para o armazenamento central da aplicação.
- global.Authenticator: interface compartilhada que define como a autenticação deve funcionar.
- :=: cria uma variável local e atribui seu primeiro valor.
- handler{...}: cria uma instância de handler preenchendo os campos informados.
- service{repository: store}: cria um service e coloca store no campo repository.
- h.handleCollection: método do handler h que atende a coleção de chamados.
- h.handleItem: método do handler h que atende um chamado específico.
- HandleFunc: associa uma rota HTTP a uma função que processará suas requisições.

EN
- package: groups related Go files; files in the same package share types and functions.
- import: makes another package's exported code available in this file.
- type ... struct: declares a type composed of related fields.
- func: declares a function.
- mux: short for multiplexer; it is the router that selects which handler serves a URL.
- *http.ServeMux: pointer to the standard library's ServeMux HTTP router.
- *app.Store: pointer to the application's central storage.
- global.Authenticator: shared interface defining how authentication must work.
- :=: creates a local variable and assigns its first value.
- handler{...}: creates a handler instance and fills the specified fields.
- service{repository: store}: creates a service and places store in its repository field.
- h.handleCollection: method on handler h that serves the call collection.
- h.handleItem: method on handler h that serves a specific call.
- HandleFunc: associates an HTTP route with the function that processes its requests.
*/
