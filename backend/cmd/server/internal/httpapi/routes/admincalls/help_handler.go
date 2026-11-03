package admincalls

import (
	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
	"net/http"
)

func (h handler) handleHelp(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	if r.Method != http.MethodPost {
		global.MethodNotAllowed(w)
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	call, err := h.service.requestHelp(r.Context(), user, id, input.Reason)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]app.Call{"call": call})
}
