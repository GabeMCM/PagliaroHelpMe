package dashboard

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

type handler struct {
	service service
	auth    global.Authenticator
}

func (h handler) handle(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		global.MethodNotAllowed(w)
		return
	}
	result, err := h.service.dashboard(r.Context(), user)
	if err != nil {
		global.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	global.WriteJSON(w, http.StatusOK, result)
}
