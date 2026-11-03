package admincalls

import (
	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
	"net/http"
)

func (h handler) handleAssign(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	if r.Method != http.MethodPost {
		global.MethodNotAllowed(w)
		return
	}
	call, err := h.service.assign(r.Context(), user, id)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]app.Call{"call": call})
}
