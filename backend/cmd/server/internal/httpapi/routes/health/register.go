package health

import "net/http"

func Register(mux *http.ServeMux) {
	mux.HandleFunc("/healthz", handle)
}
