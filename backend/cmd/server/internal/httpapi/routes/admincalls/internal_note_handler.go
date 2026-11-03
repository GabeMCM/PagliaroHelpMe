package admincalls

import (
	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
	"net/http"
)

func (h handler) handleInternalNote(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	if r.Method != http.MethodPatch {
		global.MethodNotAllowed(w)
		return
	}
	var input struct {
		InternalNote string `json:"internal_note"`
	}
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	call, err := h.service.internalNote(r.Context(), user, id, input.InternalNote)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]app.Call{"call": call})
}
