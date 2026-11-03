package users

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

type handler struct {
	service service
	auth    global.Authenticator
}

func Register(mux *http.ServeMux, store *app.Store, auth global.Authenticator) {
	h := handler{service: service{repository: store}, auth: auth}
	mux.HandleFunc(global.APIPrefix+"/admin/users", h.handleCollection)
	mux.HandleFunc(global.APIPrefix+"/admin/users/", h.handleItem)
}
