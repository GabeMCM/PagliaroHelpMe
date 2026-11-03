package auth

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

type handler struct {
	service service
	guard   *loginGuard
}

func Register(mux *http.ServeMux, store *app.Store) {
	h := handler{service: service{repository: store}, guard: newLoginGuard()}
	mux.HandleFunc(global.APIPrefix+"/admin/login", h.handleLogin)
	mux.HandleFunc(global.APIPrefix+"/admin/logout", h.handleLogout)
}
