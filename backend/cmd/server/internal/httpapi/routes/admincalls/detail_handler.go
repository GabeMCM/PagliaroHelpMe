package admincalls

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleDetail(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	switch r.Method {
	case http.MethodGet:
		detail, err := h.service.detail(r.Context(), user, id)
		if err != nil {
			global.WriteDomainError(w, err)
			return
		}
		global.WriteJSON(w, http.StatusOK, detail)
	case http.MethodPatch:
		h.handleStatus(w, r, user, id)
	case http.MethodDelete:
		h.handleDelete(w, r, user, id)
	default:
		global.MethodNotAllowed(w)
	}
}
