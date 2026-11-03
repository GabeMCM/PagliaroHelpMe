package dashboard

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func Register(mux *http.ServeMux, store *app.Store, auth global.Authenticator) {
	h := handler{service: service{repository: store}, auth: auth}
	mux.HandleFunc(global.APIPrefix+"/admin/dashboard", h.handle)
}
