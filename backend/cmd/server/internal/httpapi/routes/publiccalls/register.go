package publiccalls

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

type handler struct {
	service service
}

func Register(mux *http.ServeMux, store *app.Store) {
	h := handler{service: service{repository: store}}
	mux.HandleFunc(global.APIPrefix+"/calls", h.handleCreate)
	mux.HandleFunc(global.APIPrefix+"/calls/", h.handleDetail)
}
