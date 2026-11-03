package admincalls

import (
	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
	"net/http"
)

func (h handler) handleDelete(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	if user.Role != app.RoleDev {
		global.WriteDomainError(w, app.ErrUnauthorized)
		return
	}
	var input app.DeleteUserInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.service.delete(r.Context(), user, id, input.CurrentPassword); err != nil {
		global.WriteDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
